package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func hashVisit(secret []byte, value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}
func visitIP(r *http.Request) (string, any, string) {
	// The local service is directly bound to loopback. Forwarded headers are not trusted.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "", nil, "unresolved"
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return "", nil, "unresolved"
	}
	source := "unconfigured"
	if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		source = "local"
	}
	if v := ip.To4(); v != nil {
		return host, fmt.Sprintf("%d.%d.%d.0/24", v[0], v[1], v[2]), source
	}
	return host, fmt.Sprintf("%x:%x:%x::/48", uint16(ip[0])<<8|uint16(ip[1]), uint16(ip[2])<<8|uint16(ip[3]), uint16(ip[4])<<8|uint16(ip[5])), source
}
func (s service) publishPresence(ctx context.Context, id, presence string) error {
	row, err := readObject(ctx, s.db, `SELECT to_jsonb(u) FROM (SELECT `+userColumns+` FROM app_user WHERE id=$1) u`, id)
	if err != nil {
		return err
	}
	u, err := userFromRow(row)
	if err != nil {
		return err
	}
	view := u.public(false)
	view["presence"] = presence
	if presence == "online" {
		var inGame bool
		if err = s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player rp JOIN room r ON r.id=rp.room_id WHERE rp.user_id=$1 AND r.status='started')`, id).Scan(&inGame); err != nil {
			return err
		}
		if inGame {
			view["presence"] = "in_game"
		}
	}
	rows, err := s.db.Query(ctx, `SELECT CASE WHEN requester_id=$1 THEN recipient_id ELSE requester_id END FROM friendship WHERE status='accepted' AND (requester_id=$1 OR recipient_id=$1)`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	friends := []string{}
	for rows.Next() {
		var friend string
		if err = rows.Scan(&friend); err != nil {
			return err
		}
		friends = append(friends, friend)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, friend := range friends {
		if err = s.events.publish(ctx, "friends/users/"+friend, map[string]any{"type": "friend.presence.changed", "user": view}, false); err != nil {
			return err
		}
	}
	return nil
}

func (s service) recordActivity(ctx context.Context, r *http.Request, id string) (bool, error) {
	load := func() (bool, time.Time, error) {
		return s.persistActivity(ctx, r, id, time.Now().UTC().Truncate(time.Second))
	}
	// Mutations and privileged requests must verify the account in PostgreSQL.
	if s.activity == nil || r.Method != http.MethodGet || strings.HasPrefix(r.URL.Path, "/admin/") {
		eligible, _, err := load()
		if !eligible || err != nil {
			s.activity.invalidate(id)
		}
		return eligible, err
	}
	return s.activity.check(ctx, id, load)
}

func (s service) persistActivity(ctx context.Context, r *http.Request, id string, now time.Time) (bool, time.Time, error) {
	var previous *time.Time
	var visited bool
	err := s.db.QueryRow(ctx, `SELECT last_seen_at,EXISTS(SELECT 1 FROM user_daily_visit WHERE user_id=app_user.id AND visit_date=$2::timestamp::date) FROM app_user WHERE id=$1`, id, now).Scan(&previous, &visited)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, time.Time{}, nil
	}
	if err != nil {
		return false, time.Time{}, err
	}
	fresh := previous != nil && previous.After(now.Add(-activityWindow))
	if fresh && visited {
		return true, activityDeadline(*previous), nil
	}
	ip, prefix, source := visitIP(r)
	if !visited && len(s.visitSecret) == 0 {
		return false, time.Time{}, nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, time.Time{}, err
	}
	defer tx.Rollback(context.Background())
	offline := previous == nil || previous.Before(now.Add(-5*time.Minute))
	if !fresh {
		tag, err := tx.Exec(ctx, `UPDATE app_user SET last_seen_at=$2,updated_at=$2 WHERE id=$1 AND last_seen_at IS NOT DISTINCT FROM $3::timestamp`, id, now, previous)
		if err != nil {
			return false, time.Time{}, err
		}
		if tag.RowsAffected() != 1 {
			// Another request changed presence. Recheck on the next read.
			return true, time.Time{}, nil
		}
		previous = &now
	}
	if !visited {
		code, name, continent, geoSource := locateVisit(ip, source)
		ipHash := hashVisit(s.visitSecret, ip)
		tag, err := tx.Exec(ctx, `INSERT INTO user_daily_visit(id,user_id,visit_date,first_seen_at,ip_hash,ip_prefix,user_agent_hash,geo_source,country_code,country_name,continent_code,created_at) VALUES(gen_random_uuid()::text,$1,$2::timestamp::date,$2,$3,$4,$5,$6,$7,$8,$9,$2) ON CONFLICT(user_id,visit_date) DO NOTHING`, id, now, ipHash, prefix, hashVisit(s.visitSecret, r.UserAgent()), geoSource, code, name, continent)
		if err != nil {
			return false, time.Time{}, err
		}
		if tag.RowsAffected() == 1 {
			tag, err = tx.Exec(ctx, `UPDATE app_user SET last_seen_at=$2,last_seen_country_code=$4,last_seen_ip_hash=$3 WHERE id=$1 AND last_seen_at IS NOT DISTINCT FROM $5::timestamp`, id, now, ipHash, code, previous)
			if err != nil {
				return false, time.Time{}, err
			}
			if tag.RowsAffected() != 1 {
				return true, time.Time{}, nil
			}
		} else if fresh {
			// A concurrent daily insert may have changed last_seen_at.
			return true, time.Time{}, nil
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return false, time.Time{}, err
	}
	if offline {
		if err = s.publishPresence(ctx, id, "online"); err != nil {
			return true, time.Time{}, err
		}
	}
	return true, activityDeadline(now), nil
}
func (s service) offline(ctx context.Context, w http.ResponseWriter, id string) {
	tag, err := s.db.Exec(ctx, `UPDATE app_user SET last_seen_at=NULL,updated_at=CURRENT_TIMESTAMP AT TIME ZONE 'UTC' WHERE id=$1`, id)
	s.activity.invalidate(id)
	if err != nil || tag.RowsAffected() != 1 {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	if err = s.publishPresence(ctx, id, "offline"); err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	w.Header().Set("X-CZ-Backend", "go")
	w.WriteHeader(204)
}
