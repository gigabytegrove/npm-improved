package identity

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

var ErrFactor = errors.New("second factor verification failed")

// FactorVault encrypts TOTP material using a node-local, externally provisioned
// 256-bit key. Identity and immutable factor ID are authenticated as context.
// The caller owns key provisioning, durable storage and rotation.
type FactorVault struct{ aead cipher.AEAD }

func NewFactorVault(key []byte) (*FactorVault, error) {
	if len(key) != 32 {
		return nil, errors.New("factor key must be 256 bits")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &FactorVault{aead: aead}, nil
}

func factorContext(node, account, factor string) ([]byte, error) {
	for _, s := range []string{node, account, factor} {
		if len(s) == 0 || len(s) > 64 || strings.ContainsRune(s, 0) {
			return nil, ErrFactor
		}
	}
	return []byte("npmi-totp-v1\x00" + node + "\x00" + account + "\x00" + factor), nil
}

func NewFactor() (string, []byte, error) {
	var id [16]byte
	secret := make([]byte, 20)
	if _, err := rand.Read(id[:]); err != nil {
		return "", nil, err
	}
	if _, err := rand.Read(secret); err != nil {
		return "", nil, err
	}
	return hex.EncodeToString(id[:]), secret, nil
}

func (v *FactorVault) Seal(node, account, factor string, secret []byte) ([]byte, error) {
	aad, err := factorContext(node, account, factor)
	if err != nil || v == nil || v.aead == nil || len(secret) != 20 {
		return nil, ErrFactor
	}
	nonce := make([]byte, v.aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	return v.aead.Seal(nonce, nonce, secret, aad), nil
}

func (v *FactorVault) Open(node, account, factor string, sealed []byte) ([]byte, error) {
	aad, err := factorContext(node, account, factor)
	if err != nil || v == nil || v.aead == nil {
		return nil, ErrFactor
	}
	n := v.aead.NonceSize()
	if len(sealed) != n+20+v.aead.Overhead() {
		return nil, ErrFactor
	}
	plain, err := v.aead.Open(nil, sealed[:n], sealed[n:], aad)
	if err != nil {
		return nil, ErrFactor
	}
	return plain, nil
}

// EnrollmentURI must be shown only to the authorized enrolling user. It is
// never a log field or an ordinary account readback value.
func EnrollmentURI(issuer, username string, secret []byte) (string, error) {
	if len(secret) != 20 || len(issuer) == 0 || len(issuer) > 128 || len(username) == 0 || len(username) > 128 || strings.ContainsAny(issuer+username, ":\x00\r\n") {
		return "", ErrFactor
	}
	for _, r := range issuer + username {
		if r < 32 || r == 127 {
			return "", ErrFactor
		}
	}
	q := url.Values{"secret": {base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	u := url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + issuer + ":" + username, RawQuery: q.Encode()}
	return u.String(), nil
}

// RFC 4226 dynamic truncation and RFC 6238 30-second steps. SHA-1 is used
// only as HMAC for authenticator interoperability, not for password hashing.
func hotp(secret []byte, step int64) string {
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(message[:])
	sum := mac.Sum(nil)
	offset := int(sum[len(sum)-1] & 15)
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1000000)
}

// MatchTOTP is a proof candidate, not successful authentication. The caller
// MUST atomically consume the returned step in persistent storage before
// issuing a session. No accepted step may be reused after restart or races.
func MatchTOTP(secret []byte, code string, now time.Time, lastStep int64) (int64, error) {
	if len(secret) != 20 || len(code) != 6 || now.Unix() < 30 || lastStep < -1 {
		return 0, ErrFactor
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return 0, ErrFactor
		}
	}
	step := now.Unix() / 30
	match := int64(-1)
	for i := step - 1; i <= step+1; i++ {
		if subtle.ConstantTimeCompare([]byte(hotp(secret, i)), []byte(code)) == 1 && i > lastStep {
			match = i
		}
	}
	if match < 0 {
		return 0, ErrFactor
	}
	return match, nil
}

// Recovery codes are random 128-bit values; only digests are stored. A
// code must be atomically deleted by the database before granting access.
func RecoveryDigest(code string) ([32]byte, error) {
	var zero [32]byte
	if len(code) != 22 {
		return zero, ErrFactor
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(code)
	if err != nil || len(raw) != 16 {
		return zero, ErrFactor
	}
	return sha256.Sum256(raw), nil
}
func NewRecoveryCodes(count int) ([]string, [][32]byte, error) {
	if count < 1 || count > 20 {
		return nil, nil, ErrFactor
	}
	codes := make([]string, 0, count)
	digests := make([][32]byte, 0, count)
	seen := make(map[[32]byte]bool)
	for len(codes) < count {
		var raw [16]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return nil, nil, err
		}
		digest := sha256.Sum256(raw[:])
		if seen[digest] {
			continue
		}
		seen[digest] = true
		codes = append(codes, base64.RawURLEncoding.EncodeToString(raw[:]))
		digests = append(digests, digest)
	}
	return codes, digests, nil
}

// AttemptGate bounds expensive authentication work before password or factor
// verification. Direct peer addresses only; never trust forwarded headers.
// The fixed window is temporary, not an account lockout. Limits are supplied
// by the caller and must be tuned on the approved reference hardware.
type AttemptGate struct {
	mu                                     sync.Mutex
	window                                 time.Duration
	start                                  time.Time
	total, active                          int
	maxTotal, maxPeer, maxActive, maxPeers int
	peers                                  map[netip.Addr]int
}

func NewAttemptGate(window time.Duration, total, peer, active, peers int) (*AttemptGate, error) {
	if window <= 0 || total < 1 || peer < 1 || peer > total || active < 1 || active > total || peers < 1 || peers > 65536 {
		return nil, errors.New("invalid authentication limits")
	}
	return &AttemptGate{window: window, maxTotal: total, maxPeer: peer, maxActive: active, maxPeers: peers, peers: make(map[netip.Addr]int)}, nil
}
func (g *AttemptGate) Acquire(peer netip.Addr, now time.Time) (func(), bool) {
	if g == nil || !peer.IsValid() || now.IsZero() {
		return nil, false
	}
	peer = peer.WithZone("").Unmap()
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.start.IsZero() && now.Before(g.start) {
		return nil, false
	}
	if g.start.IsZero() || now.Sub(g.start) >= g.window {
		g.start = now
		g.total = 0
		clear(g.peers)
	}
	n, exists := g.peers[peer]
	if g.active >= g.maxActive || g.total >= g.maxTotal || n >= g.maxPeer || (!exists && len(g.peers) >= g.maxPeers) {
		return nil, false
	}
	g.total++
	g.active++
	g.peers[peer] = n + 1
	var once sync.Once
	return func() { once.Do(func() { g.mu.Lock(); g.active--; g.mu.Unlock() }) }, true
}
