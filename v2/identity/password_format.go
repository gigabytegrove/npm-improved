package identity

import (
	"bytes"
	"encoding/base64"
	"errors"
	"unicode/utf8"
)

// Development KDF policy. Fixed parameters prevent an attacker-controlled
// verifier from selecting arbitrary memory, CPU or output lengths.
const passwordPrefix = "$argon2id$v=19$m=65536,t=3,p=1$"
const passwordMemory uint32 = 65536
const passwordIterations uint32 = 3
const passwordParallelism uint8 = 1
const passwordSaltSize = 16
const passwordDigestSize = 32
const MaxPasswordBytes = 1024

var ErrPasswordPolicy = errors.New("password must contain 12–1024 UTF-8 bytes without NUL or line breaks")

func validPasswordInput(password []byte) bool {
	return len(password) > 0 && len(password) <= MaxPasswordBytes && utf8.Valid(password) && !bytes.ContainsAny(password, "\x00\r\n")
}

func ValidNewPassword(password []byte) error {
	if !validPasswordInput(password) || len(password) < 12 {
		return ErrPasswordPolicy
	}
	return nil
}

func encodePasswordVerifier(salt, digest []byte) []byte {
	return []byte(passwordPrefix + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(digest))
}

func parsePasswordVerifier(verifier []byte) (salt [passwordSaltSize]byte, digest [passwordDigestSize]byte, ok bool) {
	const size = len(passwordPrefix) + 22 + 1 + 43
	if len(verifier) != size || !bytes.HasPrefix(verifier, []byte(passwordPrefix)) {
		return salt, digest, false
	}
	rest := verifier[len(passwordPrefix):]
	if rest[22] != '$' {
		return salt, digest, false
	}
	n, err := base64.RawStdEncoding.Strict().Decode(salt[:], rest[:22])
	if err != nil || n != len(salt) {
		return salt, digest, false
	}
	n, err = base64.RawStdEncoding.Strict().Decode(digest[:], rest[23:])
	return salt, digest, err == nil && n == len(digest)
}
