package main

import (
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// PHP stores Argon2 hashes using the PHC string format. Bound resource
// parameters before invoking the KDF, even for persisted hashes.
func verifyArgonPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[2] != "v=19" {
		return false
	}
	var memory, iterations uint32
	var parallel uint8
	if n, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallel); err != nil || n != 3 ||
		memory > 256*1024 || iterations > 10 || parallel > 16 || parallel == 0 || iterations == 0 || memory < 8*uint32(parallel) {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 64 {
		return false
	}
	var got []byte
	switch parts[1] {
	case "argon2i":
		got = argon2.Key([]byte(password), salt, iterations, memory, parallel, uint32(len(want)))
	case "argon2id":
		got = argon2.IDKey([]byte(password), salt, iterations, memory, parallel, uint32(len(want)))
	default:
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}
