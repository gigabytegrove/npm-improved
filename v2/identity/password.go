package identity

import (
	"crypto/rand"
	"crypto/subtle"

	"golang.org/x/crypto/argon2"
)

// HashPassword is the sole password creation primitive. Callers must bound
// concurrent invocations; the Admin login gate bounds verification.
func HashPassword(password []byte) ([]byte, error) {
	if err := ValidNewPassword(password); err != nil {
		return nil, err
	}
	var salt [passwordSaltSize]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return nil, err
	}
	digest := argon2.IDKey(password, salt[:], passwordIterations, passwordMemory, passwordParallelism, passwordDigestSize)
	defer clear(digest)
	return encodePasswordVerifier(salt[:], digest), nil
}

// VerifyPassword executes the same bounded Argon2id work for unknown accounts
// and malformed stored verifiers. A malformed verifier can never authenticate.
func VerifyPassword(password, verifier []byte) bool {
	if !validPasswordInput(password) {
		return false
	}
	salt, expected, valid := parsePasswordVerifier(verifier)
	computed := argon2.IDKey(password, salt[:], passwordIterations, passwordMemory, passwordParallelism, passwordDigestSize)
	defer clear(computed)
	defer clear(expected[:])
	match := subtle.ConstantTimeCompare(computed, expected[:])
	return valid && match == 1
}
