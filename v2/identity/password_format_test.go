package identity

import (
	"bytes"
	"strings"
	"testing"
)

func TestPasswordFormatBounds(t *testing.T) {
	salt := bytes.Repeat([]byte{0x37}, 16)
	digest := bytes.Repeat([]byte{0x42}, 32)
	encoded := encodePasswordVerifier(salt, digest)
	a, b, ok := parsePasswordVerifier(encoded)
	if !ok || !bytes.Equal(a[:], salt) || !bytes.Equal(b[:], digest) {
		t.Fatal("canonical verifier failed")
	}
	for _, bad := range [][]byte{nil, {}, encoded[:len(encoded)-1], append(bytes.Clone(encoded), '='), []byte(strings.Replace(string(encoded), "65536", "999999999", 1)), []byte(strings.Replace(string(encoded), "t=3", "t=0", 1)), []byte(strings.Replace(string(encoded), "p=1", "p=9", 1)), []byte(strings.Replace(string(encoded), "v=19", "v=16", 1)), []byte(strings.Replace(string(encoded), "argon2id", "argon2i", 1))} {
		if _, _, ok := parsePasswordVerifier(bad); ok {
			t.Fatal("malformed verifier accepted")
		}
	}
	bad := bytes.Clone(encoded)
	bad[len(bad)-1] = '\n'
	if _, _, ok := parsePasswordVerifier(bad); ok {
		t.Fatal("newline accepted")
	}
	for _, password := range [][]byte{nil, []byte("too short"), bytes.Repeat([]byte{'x'}, 1025), []byte("long enough\x00secret"), []byte("long enough\nsecret"), append(bytes.Repeat([]byte{'a'}, 12), 0xff)} {
		if ValidNewPassword(password) == nil {
			t.Fatal("invalid password accepted")
		}
	}
	for _, password := range [][]byte{[]byte("long enough!"), bytes.Repeat([]byte{'x'}, 1024), []byte("密碼密碼密碼密碼")} {
		if err := ValidNewPassword(password); err != nil {
			t.Fatal(err)
		}
	}
}
