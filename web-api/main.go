package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"

	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type claims struct {
	ID           string `json:"id"`
	Exp          int64  `json:"exp"`
	Iat          int64  `json:"iat"`
	Nbf          int64  `json:"nbf"`
	Impersonated bool   `json:"impersonated"`
}

func authenticate(header string, secret []byte, now int64) (claims, bool) {
	var c claims
	if !strings.HasPrefix(header, "Bearer ") {
		return c, false
	}
	parts := strings.Split(strings.TrimPrefix(header, "Bearer "), ".")
	if len(parts) != 3 {
		return c, false
	}
	decode := base64.RawURLEncoding.DecodeString
	rawHeader, err := decode(parts[0])
	if err != nil {
		return c, false
	}
	var metadata struct {
		Alg string `json:"alg"`
	}
	if json.Unmarshal(rawHeader, &metadata) != nil || metadata.Alg != "HS256" {
		return c, false
	}
	signature, err := decode(parts[2])
	if err != nil {
		return c, false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return c, false
	}
	payload, err := decode(parts[1])
	if err != nil || json.Unmarshal(payload, &c) != nil {
		return c, false
	}
	return c, c.ID != "" && c.Exp > now && c.Iat <= now && c.Nbf <= now
}

const friendsSQL = `SELECT
 (SELECT count(*) FROM friendship f JOIN app_user a ON a.id = CASE WHEN f.requester_id=$1 THEN f.recipient_id ELSE f.requester_id END
 WHERE f.status='accepted' AND (f.requester_id=$1 OR f.recipient_id=$1) AND a.last_seen_at >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') - interval '5 minutes'),
 (SELECT count(*) FROM friendship WHERE recipient_id=$1 AND status='pending'),
 (SELECT count(*) FROM room_invite WHERE recipient_id=$1 AND status='pending')`
const messagesSQL = `SELECT count(*), count(*) FILTER (WHERE read_at IS NULL) FROM user_message WHERE recipient_id=$1`

type service struct {
	google           *googleVerifier
	registrationMail *registrationMail
	loginConfig      *loginConfig
	db               *pgxpool.Pool
	secret           []byte
	fallback         http.Handler
	events           publisher
	visitSecret      []byte
	catalog          *catalogCache
	cardViews        *cardViewCache
	activity         *activityCache
	communityCache   *communityReadCache
}

func (s service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.healthProbe(w, r) {
		return
	}
	if r.Method == "POST" && r.URL.Path == "/contact" {
		s.contact(w, r)
		return
	}
	if r.Method == "POST" && r.URL.Path == "/realtime/mercure-cookie" {
		s.mercureAuthorize(w, r)
		return
	}
	if internalCompactSnapshotPath(r) {
		s.internalCompactSnapshot(w, r)
		return
	}
	if gameDebugPath(r) {
		s.gameDebugHealth(w, r)
		return
	}
	if gameCommandPath(r) {
		s.gameCommand(w, r)
		return
	}
	if gameZonePath(r) {
		s.gameZone(w, r)
		return
	}
	if gameSnapshotPath(r) && (!bootstrapV2Path(r) || os.Getenv("GAMEPLAY_V2_BOOTSTRAP_ENABLED") != "0") {
		s.bootstrapV2(w, r)
		return
	}
	if gameServicePath(r.Method, r.URL.Path) {
		s.gameServices(w, r)
		return
	}
	if r.Method == "POST" && r.URL.Path == "/internal/runtime/lifecycle" && os.Getenv("GAME_RUNTIME_TICKET_SECRET") != "" {
		s.internalRuntimeLifecycle(w, r)
		return
	}
	if s.loginConfig != nil && r.Method == "POST" && r.URL.Path == "/reports" {
		s.submitReport(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/admin/") {
		if c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix()); ok && c.Impersonated {
			writeJSON(w, 403, map[string]string{"error": "Impersonated sessions cannot access administration."})
			return
		}
	}
	if permission := adminPermissionForRoute(r.Method, r.URL.Path); permission != 0 {
		if principal, ok := s.authorizeAdmin(w, r, permission); ok {
			if s.loginConfig != nil {
				switch {
				case permission == adminModeration && r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/admin/reports"):
					s.adminReadReports(w, r, principal)
					return
				case permission == adminModeration && r.Method != "GET":
					s.adminModerationWrite(w, r, principal)
					return
				case permission == adminModeration && r.Method == "GET":
					s.adminUserModeration(w, r, principal)
					return
				case permission == adminSendMessage:
					s.adminSendMessages(w, r, principal)
					return
				case permission == adminImpersonation:
					s.adminImpersonateUser(w, r, principal, strings.Split(r.URL.Path, "/")[3])
					return
				case permission == adminManageUsers && r.Method == "PATCH":
					s.adminUpdateUser(w, r, principal, strings.Split(r.URL.Path, "/")[3])
					return
				case permission == adminReadUsers:
					s.adminUsers(w, r, principal)
					return
				case permission == adminManageUsers && r.Method == "POST":
					s.adminRevokeSessions(w, r, principal, strings.Split(r.URL.Path, "/")[3])
					return
				case permission == adminManageUsers && r.Method == "DELETE":
					s.adminDeleteUser(w, r, principal, strings.Split(r.URL.Path, "/")[3])
					return
				}
			}
			s.nativeRouteFailure(w, r)
		}
		return
	}
	if s.loginConfig != nil && r.Method == "DELETE" && r.URL.Path == "/me" {
		s.deleteAccount(w, r)
		return
	}
	if id, ok := avatarImagePath(r.URL.Path); ok && r.Method == "GET" {
		s.profileAvatarImage(w, r, id)
		return
	}
	if s.loginConfig != nil && profilePath(r.Method, r.URL.Path) {
		s.profile(w, r)
		return
	}
	if s.loginConfig != nil && s.google != nil && r.Method == "POST" && r.URL.Path == "/auth/google/exchange" {
		s.googleExchange(w, r)
		return
	}
	if s.loginConfig != nil && ((r.Method == "PATCH" && r.URL.Path == "/me/password") || (r.Method == "POST" && (r.URL.Path == "/auth/password-reset/confirm" || (s.registrationMail != nil && r.URL.Path == "/auth/password-reset/request")))) {
		s.passwordAction(w, r)
		return
	}
	if s.loginConfig != nil && ((r.Method == "GET" && (r.URL.Path == "/auth/email-availability" || r.URL.Path == "/auth/display-name-availability")) || (r.Method == "POST" && (r.URL.Path == "/auth/email-verification/confirm" || (s.registrationMail != nil && (r.URL.Path == "/auth/register" || r.URL.Path == "/auth/email-verification/request"))))) {
		s.registration(w, r)
		return
	}
	if r.Method == http.MethodPost && (r.URL.Path == "/auth/refresh" || r.URL.Path == "/auth/logout") && s.loginConfig != nil {
		s.sessionAction(w, r)
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == "/auth/login" && s.loginConfig != nil {
		s.login(w, r)
		return
	}
	if r.Method == http.MethodGet && (r.URL.Path == "/landing/preview" || r.URL.Path == "/community" || r.URL.Path == "/community/indexable" || r.URL.Path == "/community/decks" || communityPreconPath(r.URL.Path) || communityDiscoveryPath(r.URL.Path) || communityUserPath(r.URL.Path) || communityDeckDetailPath(r.URL.Path)) {
		if r.Header.Get("Authorization") == "" {
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			defer cancel()
			s.cachedCommunityRead(ctx, w, r, "")
			return
		}
		c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
		if ok && c.Impersonated {
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			defer cancel()
			s.cachedCommunityRead(ctx, w, r, c.ID)
			return
		}
		if ok {
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			defer cancel()
			eligible, err := s.recordActivity(ctx, r, c.ID)
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": "Internal server error."})
				return
			}
			if eligible {
				s.cachedCommunityRead(ctx, w, r, c.ID)
				return
			}
		}
		rejectAuthentication(w, c, ok)
		return
	}
	if communityDeckWritePath(r.Method, r.URL.Path) {
		c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
		if !ok || c.Impersonated {
			rejectAuthentication(w, c, ok)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		eligible, err := s.recordActivity(ctx, r, c.ID)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "Internal server error."})
			return
		}
		if !eligible {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
			return
		}
		s.communityDeckWrite(ctx, w, r, c.ID)
		return
	}
	if (assistantRoomPath(r.Method, r.URL.Path) || assistantJoinPath(r.Method, r.URL.Path) || assistantActionPath(r.Method, r.URL.Path)) && (r.Method == http.MethodGet || s.events.endpoint != "" && len(s.events.secret) > 0) {
		c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
		if !ok || c.Impersonated {
			rejectAuthentication(w, c, ok)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		eligible, err := s.recordActivity(ctx, r, c.ID)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "Internal server error."})
			return
		}
		if !eligible {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
			return
		}
		if assistantActionPath(r.Method, r.URL.Path) {
			s.assistantAction(ctx, w, r, c.ID)
		} else if assistantJoinPath(r.Method, r.URL.Path) {
			s.joinAssistantRoom(ctx, w, r, c.ID)
		} else if r.Method == http.MethodPost {
			s.createAssistantRoom(ctx, w, r, c.ID)
		} else {
			s.showAssistantRoom(ctx, w, r, c.ID)
		}
		return
	}
	rematch := rematchPath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	roomStart := roomStartPath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	roomDelete := roomDeletePath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	roomDeparture := roomDeparturePath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	roomRoll := roomRollPath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	roomJoin := roomJoinPath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	roomUpdate := roomUpdatePath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	roomCreate := r.Method == "POST" && r.URL.Path == "/rooms" && s.events.endpoint != "" && len(s.events.secret) > 0
	roomList := r.Method == "GET" && r.URL.Path == "/rooms"
	roomDetail := r.Method == "GET" && roomReadPath(r.URL.Path) && !roomList
	roomPresence := roomPresencePath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	deckAnalysis := deckAnalysisRoute(r.Method, r.URL.Path)
	deckValidation := deckValidationRoute(r.Method, r.URL.Path)
	deckExport := deckExportRoute(r.Method, r.URL.Path)
	deckImport := importDeckRoute(r.Method, r.URL.Path)
	if r.Method == "POST" && r.URL.Path == "/decklists/parse" {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		s.previewDecklist(ctx, w, r)
		return
	}
	deckCardWrite := deckCardRoute(r.Method, r.URL.Path)
	deckVersion := deckVersionRoute(r.Method, r.URL.Path)
	deckWrite := deckMutation(r.Method, r.URL.Path)
	offlineWrite := r.Method == http.MethodPost && r.URL.Path == "/me/offline"
	friendAction := friendMutation(r.Method, r.URL.Path)
	if s.events.endpoint == "" || len(s.events.secret) == 0 {
		friendAction = ""
	}
	inviteResponse := inviteResponsePath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	inviteWrite := inviteSendPath(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	messageWrite := isMessageRead(r.Method, r.URL.Path) && s.events.endpoint != "" && len(s.events.secret) > 0
	if !rematch && !roomStart && !roomDelete && !roomDeparture && !roomRoll && !roomJoin && !roomDetail && !roomUpdate && !roomCreate && !roomList && !roomPresence && !deckAnalysis && !inviteResponse && !deckValidation && !deckExport && !deckImport && !deckCardWrite && !deckVersion && !deckWrite && !offlineWrite && !inviteWrite && friendAction == "" && !messageWrite && (r.Method != http.MethodGet || !isMigratedRead(r.URL.Path)) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Route not found."})
		return
	}
	if r.Method == http.MethodGet && cardReadPath(r.URL.Path) && r.Header.Get("Authorization") == "" {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if !s.catalogRead(ctx, w, r, "") {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
		}
		return
	}
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if ok && c.Impersonated && offlineWrite {
		w.Header().Set("X-CZ-Backend", "go")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !ok || c.Impersonated {
		rejectAuthentication(w, c, ok)
		return
	}
	timeout := 3 * time.Second
	if cardReadPath(r.URL.Path) || deckAnalysis || deckVersion || deckImport || inviteResponse || roomCreate || roomUpdate || roomDetail || roomJoin || roomRoll || roomDeparture || roomDelete || roomStart || rematch {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	if roomPresence {
		if !s.roomPresence(ctx, w, r, c.ID) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
		}
		return
	}
	if offlineWrite {
		s.offline(ctx, w, c.ID)
		return
	}
	eligible, activityErr := s.recordActivity(ctx, r, c.ID)
	if activityErr != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	if cardReadPath(r.URL.Path) {
		if !s.catalogRead(ctx, w, r, c.ID) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
		}
		return
	}
	if rematch {
		s.voteRematch(ctx, w, r, c.ID)
		return
	}
	if roomStart {
		s.startRoom(ctx, w, r, c.ID)
		return
	}
	if roomDelete {
		if !s.deleteRoom(ctx, w, r, c.ID) {
			s.nativeRouteFailure(w, r)
		}
		return
	}
	if roomDeparture {
		if !s.departRoom(ctx, w, r, c.ID) {
			s.nativeRouteFailure(w, r)
		}
		return
	}
	if roomRoll {
		s.rollRoomTurn(ctx, w, r, c.ID)
		return
	}
	if roomJoin {
		s.joinRoom(ctx, w, r, c.ID)
		return
	}
	if roomUpdate {
		s.updateRoom(ctx, w, r, c.ID)
		return
	}
	if roomCreate {
		s.createRoom(ctx, w, r, c.ID)
		return
	}
	if roomDetail {
		if !s.roomDetail(ctx, w, r, c.ID) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
		}
		return
	}
	if roomList {
		if !s.listRooms(ctx, w, r, c.ID) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
		}
		return
	}
	if deckAnalysis {
		if !s.analysisRead(ctx, w, r, c.ID) {
			s.nativeRouteFailure(w, r)
		}
		return
	}
	if deckValidation {
		s.validateDeck(ctx, w, r, c.ID)
		return
	}
	if deckVersion {
		s.deckVersions(ctx, w, r, c.ID)
		return
	}
	if deckExport {
		s.exportDeck(ctx, w, r, c.ID)
		return
	}
	if deckImport {
		s.importDeck(ctx, w, r, c.ID)
		return
	}
	if deckCardWrite {
		s.mutateDeckCards(ctx, w, r, c.ID)
		return
	}
	if deckWrite {
		s.mutateDeck(ctx, w, r, c.ID)
		return
	}
	if deckReadPath(r.URL.Path) {
		if !s.deckReads(ctx, w, r, c.ID) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
		}
		return
	}
	if inviteResponse {
		if !s.respondInvite(ctx, w, r, c.ID) {
			s.nativeRouteFailure(w, r)
		}
		return
	}
	if inviteWrite {
		s.sendInvite(ctx, w, r, c.ID)
		return
	}
	if friendAction != "" {
		s.mutateFriend(ctx, w, r, c.ID, friendAction)
		return
	}
	if messageWrite {
		s.markMessageRead(ctx, w, c.ID, strings.Split(r.URL.Path, "/")[2])
		return
	}
	if inviteReadPath(r.URL.Path) {
		if !s.readInvites(ctx, w, r, c.ID) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
		}
		return
	}
	var a, b, d int64
	var result any
	var err error
	switch r.URL.Path {
	case "/friends/summary":
		err = s.db.QueryRow(ctx, friendsSQL, c.ID).Scan(&a, &b, &d)
		result = map[string]int64{"onlineFriendsCount": a, "incomingRequestsCount": b, "roomInvitesCount": d}
	case "/messages/summary":
		err = s.db.QueryRow(ctx, messagesSQL, c.ID).Scan(&a, &b)
		result = map[string]int64{"totalCount": a, "unreadCount": b}
	case "/messages":
		result, err = s.readMessages(ctx, c.ID)
	case "/friends/search":
		result, err = s.searchFriends(ctx, c.ID, r.URL.Query().Get("q"))
	default:
		result, err = s.readFriends(ctx, c.ID, r.URL.Path)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Internal server error."})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-CZ-Backend", "go")
	json.NewEncoder(w).Encode(result)
}
func isMigratedRead(path string) bool {
	if inviteReadPath(path) || cardReadPath(path) || deckReadPath(path) {
		return true
	}
	switch path {
	case "/friends/summary", "/messages/summary", "/messages", "/friends", "/friends/requests/incoming", "/friends/requests/outgoing", "/friends/search":
		return true
	}
	return false
}
func main() {
	if len(os.Args) > 1 {
		var command func([]string) error
		switch os.Args[1] {
		case "game-lifecycle-sweep":
			command = runActiveLifecycleWorker
		case "runtime-stop-worker":
			command = runRuntimeStopWorker
		case "notification-worker":
			command = runNotificationWorker
		case "scryfall-tags-sync", "scryfall-game-changers-sync":
			command = func(args []string) error { return syncScryfallAnalysis(os.Args[1], args) }
		case "analysis-data-rebuild-local":
			command = rebuildLocalAnalysis
		case "e2e-grant-role":
			command = grantE2ERole
		case "user-daily-visits-debug-client-ip":
			command = debugVisitIP
		case "catalog-reset":
			command = catalogReset
		case "catalog-maintain":
			command = maintainCatalog
		case "semantic-overclassification-audit":
			command = semanticOverclassificationAudit
		case "community-explain-previews":
			command = explainCommunityPreviews
		case "database-migrate":
			command = runDatabaseMigrations
		case "healthcheck":
			command = runWebAPIHealthcheck
		case "seed-load-test":
			command = seedLoadTest
		case "maintenance-status":
			command = runMaintenanceStatus
		case "user-daily-visits-prune":
			command = runDailyVisitPrune
		}
		if command != nil {
			if err := command(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "moderation-evidence-worker" {
		if err := runModerationEvidenceWorker(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "room-lifecycle-sweep" {
		if err := runWaitingRoomSweeper(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && member(os.Args[1], "analysis-rules-seed|oracle-profile-rebuild|card-analysis-profile-rebuild|combo-analysis-profile-rebuild|board-wipe-profile-rebuild|mana-profile-rebuild|semantic-conditions-flags-rebuild|semantic-roles-rebuild|semantic-quality-rebuild|semantic-archetypes-rebuild|semantic-data-rebuild") {
		if err := runAnalysisMaintenance(os.Args[1], os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "spellbook-sync" {
		if err := syncSpellbook(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && member(os.Args[1], "catalog-check|catalog-rebuild|precons-sync|search-options-rebuild|search-entry-rebuild|prices-update|metadata-backfill|rulings-backfill|card-print-backfill|printed-text-backfill|language-coverage-check") {
		if err := catalogMaintenance(os.Args[1], os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "scryfall-sync" {
		if err := syncCatalog(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	visitSecret := os.Getenv("USER_VISIT_HASH_SECRET")
	if visitSecret == "" {
		visitSecret = os.Getenv("APP_SECRET")
	}
	secret := os.Getenv("JWT_SECRET_KEY")
	if secret == "" {
		log.Fatal("JWT_SECRET_KEY required")
	}
	db, err := apiPool(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if loadLoginConfig() == nil {
		log.Fatal("APP_SECRET required")
	}
	apiService := service{google: loadGoogleVerifier(), registrationMail: loadRegistrationMail(), loginConfig: loadLoginConfig(), db: db, secret: []byte(secret), catalog: newCatalogCache(), cardViews: &cardViewCache{}, activity: &activityCache{}, communityCache: &communityReadCache{}, visitSecret: []byte(visitSecret), events: publisher{endpoint: os.Getenv("MERCURE_URL"), secret: []byte(os.Getenv("MERCURE_JWT_SECRET")), client: &http.Client{Timeout: 3 * time.Second}}}
	if os.Getenv("NOTIFICATION_WORKER_EXTERNAL") != "1" && apiService.events.endpoint != "" && len(apiService.events.secret) > 0 {
		go apiService.runAssistantRealtime(context.Background())
		go apiService.runLifecycleNotifications(context.Background())
	}
	server := http.Server{Addr: ":8092", Handler: instrumentAPI(configuredCORS(apiService), db, apiService.communityCache), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 35 * time.Second}
	log.Fatal(server.ListenAndServe())
}
