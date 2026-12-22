package main

import (
	"encoding/base64"
	"fmt"
	"testing"

	"golang.org/x/crypto/argon2"
)

func TestLegacyArgonPassword(t *testing.T) {
	salt := []byte("legacy-test-salt")
	for _, variant := range []string{"argon2i", "argon2id"} {
		key := argon2.Key([]byte("CorrectPassword!"), salt, 2, 1024, 1, 32)
		if variant == "argon2id" {
			key = argon2.IDKey([]byte("CorrectPassword!"), salt, 2, 1024, 1, 32)
		}
		hash := fmt.Sprintf("$%s$v=19$m=1024,t=2,p=1$%s$%s", variant, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
		if !loginPasswordOrDummy(hash, "CorrectPassword!") || loginPassword(hash, "wrong") {
			t.Fatalf("incorrect %s verification", variant)
		}
	}
	if verifyArgonPassword("$argon2id$v=19$m=999999999,t=2,p=1$AA$AA", "password") {
		t.Fatal("accepted excessive resource parameters")
	}
}
