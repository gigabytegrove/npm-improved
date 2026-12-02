package identity

import (
	"bytes"
	"testing"
)

func TestPasswordArgon2idReference(t *testing.T) {
	// Independently generated with libargon2 through Python argon2.low_level.
	vector := []byte("$argon2id$v=19$m=65536,t=3,p=1$AAECAwQFBgcICQoLDA0ODw$r5olEH2wl3x/8hHFiT0tgrfzXDR3F5abuGWjRkRQZkE")
	if !VerifyPassword([]byte("npmi-test-password"), vector) {
		t.Fatal("Argon2id reference vector mismatch")
	}
	if VerifyPassword([]byte("wrong-password"), vector) || VerifyPassword([]byte("npmi-test-password"), nil) {
		t.Fatal("invalid credentials accepted")
	}
	password := []byte("a different test password")
	a, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	b, err := HashPassword(password)
	if err != nil || bytes.Equal(a, b) || !VerifyPassword(password, a) || !VerifyPassword(password, b) {
		t.Fatal("salt or verification failure", err)
	}
}
