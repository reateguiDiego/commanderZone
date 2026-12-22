package persistence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"commanderzone/game-runtime/internal/state"
)

var (
	ErrSnapshotChecksumMismatch = errors.New("compact snapshot checksum mismatch")
	ErrSnapshotInvalid          = errors.New("invalid compact snapshot")
	ErrSnapshotContainsStatic   = errors.New("compact snapshot contains static card payload")
)

var forbiddenStaticKeys = map[string]struct{}{
	"imageUris":      {},
	"oracleText":     {},
	"cardFaces":      {},
	"typeLine":       {},
	"manaCost":       {},
	"layoutMetadata": {},
}

func NewCompactSnapshot(game state.GameState) (CompactSnapshot, error) {
	if err := AssertNoStaticPayload(game); err != nil {
		return CompactSnapshot{}, err
	}
	compactState := game.Clone()
	checksum, err := ChecksumState(compactState)
	if err != nil {
		return CompactSnapshot{}, err
	}
	return CompactSnapshot{
		GameID:   game.GameID,
		Version:  game.Version,
		State:    compactState,
		Checksum: checksum,
	}, nil
}

func VerifySnapshot(snapshot CompactSnapshot) error {
	if snapshot.GameID == "" || snapshot.Version < 1 || snapshot.State.GameID != snapshot.GameID || snapshot.State.Version != snapshot.Version {
		return ErrSnapshotInvalid
	}
	if err := AssertNoStaticPayload(snapshot.State); err != nil {
		return err
	}
	checksum, err := ChecksumState(snapshot.State)
	if err != nil {
		return err
	}
	if !strings.EqualFold(checksum, snapshot.Checksum) {
		return fmt.Errorf("%w: %s/%d", ErrSnapshotChecksumMismatch, snapshot.GameID, snapshot.Version)
	}
	return nil
}

func ChecksumState(game state.GameState) (string, error) {
	payload, err := json.Marshal(game)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func AssertNoStaticPayload(game state.GameState) error {
	payload, err := json.Marshal(game)
	if err != nil {
		return err
	}
	var decoded any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return err
	}
	return rejectStaticKeys(decoded)
}

func rejectStaticKeys(value any) error {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if _, forbidden := forbiddenStaticKeys[key]; forbidden {
				return fmt.Errorf("%w: %s", ErrSnapshotContainsStatic, key)
			}
			if err := rejectStaticKeys(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range typed {
			if err := rejectStaticKeys(child); err != nil {
				return err
			}
		}
	}
	return nil
}

// DecodeStoredSnapshot accepts the canonical Go checksum and historical raw JSON
// checksums, while verifying the original document before unknown fields disappear.
func DecodeStoredSnapshot(gameID string, version int64, payload []byte, checksum string) (CompactSnapshot, error) {
	var raw map[string]any
	if err := json.Unmarshal(payload, &raw); err != nil {
		return CompactSnapshot{}, fmt.Errorf("%w: %v", ErrSnapshotInvalid, err)
	}
	if err := rejectStaticKeys(raw); err != nil {
		return CompactSnapshot{}, err
	}
	if _, exists := raw["cardCatalog"]; exists {
		return CompactSnapshot{}, ErrSnapshotContainsStatic
	}
	var snapshot CompactSnapshot
	snapshot.GameID, snapshot.Version, snapshot.Checksum = gameID, version, checksum
	if err := json.Unmarshal(payload, &snapshot.State); err != nil {
		return CompactSnapshot{}, fmt.Errorf("%w: %v", ErrSnapshotInvalid, err)
	}
	if snapshot.State.GameID != gameID || snapshot.State.Version != version || version < 1 {
		return CompactSnapshot{}, ErrSnapshotInvalid
	}
	if err := VerifySnapshot(snapshot); err != nil {
		if !errors.Is(err, ErrSnapshotChecksumMismatch) {
			return CompactSnapshot{}, err
		}
		sum := sha256.Sum256(payload)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), checksum) {
			return CompactSnapshot{}, err
		}
	}
	return snapshot, nil
}
