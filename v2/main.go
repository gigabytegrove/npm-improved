package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/persistence"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

type config struct {
	Data, Addr, Transport, Nginx, Conf string
	Trusted                            []netip.Prefix
	DatabaseNode                       string
	database                           *databaseRuntime
	redirectAPI                        http.Handler
	authAPI                            http.Handler
}

func env(k, d string) string {
	if v, ok := os.LookupEnv(k); ok {
		return v
	}
	return d
}
func load() (config, error) {
	c := config{Data: os.Getenv("NPMI_DATA_ROOT"), Addr: env("NPMI_ADMIN_ADDR", ":81"), Transport: env("NPMI_ADMIN_TRANSPORT", "https"), Nginx: env("NPMI_NGINX_BIN", "/usr/sbin/nginx"), Conf: os.Getenv("NPMI_NGINX_CONFIG"), DatabaseNode: os.Getenv("NPMI_DATABASE_NODE")}
	if !filepath.IsAbs(c.Data) || !filepath.IsAbs(c.Nginx) || !filepath.IsAbs(c.Conf) {
		return c, errors.New("absolute data root, NGINX binary and config required")
	}
	st, e := os.Stat(c.Data)
	if e != nil {
		return c, e
	}
	if !st.IsDir() {
		return c, errors.New("data root must exist as a directory")
	}
	h, p, e := net.SplitHostPort(c.Addr)
	if e != nil {
		return c, e
	}
	n, e := strconv.Atoi(p)
	if e != nil || n < 1 || n > 65535 {
		return c, errors.New("invalid Admin port")
	}
	if h != "" {
		if _, e = netip.ParseAddr(h); e != nil {
			return c, errors.New("Admin binding must be an IP address")
		}
	}
	if c.Transport != "https" && c.Transport != "http" {
		return c, errors.New("invalid Admin transport")
	}
	for _, v := range strings.Split(os.Getenv("NPMI_TRUSTED_NETWORKS"), ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		p, e := netip.ParsePrefix(v)
		if e != nil {
			a, e := netip.ParseAddr(v)
			if e != nil || a.Zone() != "" {
				return c, fmt.Errorf("invalid trusted network %q", v)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		if p.Addr().Is4In6() {
			return c, errors.New("use native IPv4 CIDR instead of mapped IPv6")
		}
		c.Trusted = append(c.Trusted, p.Masked())
	}
	return c, nil
}
func allowed(remote string, trusted []netip.Prefix) bool {
	h, _, e := net.SplitHostPort(remote)
	if e != nil {
		return false
	}
	a, e := netip.ParseAddr(h)
	if e != nil {
		return false
	}
	a = a.WithZone("").Unmap()
	if len(trusted) == 0 {
		return a.IsLoopback()
	}
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// The certificate and key are created together; invalid existing material is not overwritten.
func bootstrap(c config) (tls.Certificate, error) {
	path := filepath.Join(c.Data, "admin-bootstrap.pem")
	read := func() (tls.Certificate, error) {
		st, e := os.Lstat(path)
		if e != nil {
			return tls.Certificate{}, e
		}
		if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
			return tls.Certificate{}, errors.New("bootstrap PEM must be a private regular file")
		}
		return tls.LoadX509KeyPair(path, path)
	}
	cert, e := read()
	if e == nil {
		return cert, nil
	}
	if !os.IsNotExist(e) {
		return cert, e
	}
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return cert, e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return cert, e
	}
	if serial.Sign() == 0 {
		serial.SetInt64(1)
	}
	now := time.Now()
	t := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "NPMi local bootstrap"}, NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}}
	h, _, _ := net.SplitHostPort(c.Addr)
	if ip := net.ParseIP(h); ip != nil && !ip.IsUnspecified() {
		t.IPAddresses = append(t.IPAddresses, ip)
	}
	der, e := x509.CreateCertificate(rand.Reader, &t, &t, &key.PublicKey, key)
	if e != nil {
		return cert, e
	}
	priv, e := x509.MarshalECPrivateKey(key)
	if e != nil {
		return cert, e
	}
	f, e := os.CreateTemp(c.Data, ".bootstrap-")
	if e != nil {
		return cert, e
	}
	defer os.Remove(f.Name())
	e = pem.Encode(f, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	if e == nil {
		e = pem.Encode(f, &pem.Block{Type: "EC PRIVATE KEY", Bytes: priv})
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return cert, e
	}
	if e = os.Link(f.Name(), path); e != nil && !os.IsExist(e) {
		return cert, e
	}
	d, e := os.Open(c.Data)
	if e != nil {
		return cert, e
	}
	e = d.Sync()
	d.Close()
	if e != nil {
		return cert, e
	}
	return read()
}
func handler(c config, path string, tlsState ...*routing.AdminTLS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !allowed(r.RemoteAddr, c.Trusted) {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.URL.Path != "/healthz" {
			if c.authAPI != nil && strings.HasPrefix(r.URL.Path, authAPIPath+"/") {
				c.authAPI.ServeHTTP(w, r)
				return
			}
			if c.redirectAPI != nil && (r.URL.Path == redirectAPIPath || strings.HasPrefix(r.URL.Path, redirectAPIPath+"/")) {
				c.redirectAPI.ServeHTTP(w, r)
				return
			}
			http.NotFound(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", 405)
			return
		}
		state := readStatus(path, time.Now())
		configuration := "unverified"
		ready := state.State == "running"
		if ready && filepath.Base(c.Conf) == "active.conf" {
			ready = routing.ProbeActive(r.Context(), c.Conf, state.Identity.PID) == nil
			if ready {
				configuration = "verified"
			}
		}
		database := c.database.snapshot()
		ready = ready && database.healthyForDiagnostic()
		w.Header().Set("Content-Type", "application/json")
		if !ready {
			w.WriteHeader(503)
		}
		response := map[string]any{"admin": "responding", "nginx_process": map[string]any{"state": state.State, "starts": state.Starts}, "configuration": configuration, "traffic_health": "unverified", "database": database.Database, "activation_recovery": database.Recovery}
		if len(tlsState) == 1 && tlsState[0] != nil {
			response["admin_tls"] = tlsState[0].Info(time.Now())
		} else if c.Transport == "http" {
			response["admin_tls"] = map[string]string{"mode": "http", "state": "explicit_plaintext"}
		}
		_ = json.NewEncoder(w).Encode(response)
	})
}
func admin(c config, path string) error {
	s := &http.Server{Addr: c.Addr, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	var manager *routing.AdminTLS
	if c.Transport == "https" {
		var e error
		manager, e = routing.OpenAdminTLS(c.Data, filepath.Dir(c.Conf), func() (tls.Certificate, error) {
			return bootstrap(c)
		}, time.Now())
		if e != nil {
			return e
		}
		s.TLSConfig.GetCertificate = manager.GetCertificate
		info := manager.Info(time.Now())
		log.Printf("Admin %s certificate SHA256: %s", info.Mode, info.Fingerprint)
	} else {
		log.Print("WARNING: explicitly selected plaintext Admin HTTP")
	}
	l, e := net.Listen("tcp", c.Addr)
	if e != nil {
		return e
	}
	defer l.Close()
	if c.Transport == "https" {
		l = tls.NewListener(l, s.TLSConfig)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	c.database = startDatabaseRuntime(ctx, c.Data, c.Conf, c.Nginx, c.DatabaseNode, persistence.OpenSQLiteExistingPool)
	defer func() {
		if !c.database.stop(4 * time.Second) {
			log.Print("database recovery shutdown exceeded budget; durable intent retained")
		}
	}()
	api, apiErr := configureRedirectRuntime(c)
	if apiErr != nil {
		log.Print("redirection management unavailable: invalid development configuration")
	}
	c.redirectAPI = api
	auth, authErr := configureAuthRuntime(c)
	if authErr != nil {
		log.Print("authentication unavailable: invalid development configuration")
	}
	c.authAPI = auth
	s.Handler = handler(c, path, manager)
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if s.Shutdown(deadline) != nil {
			_ = s.Close()
		}
	}()
	e = s.Serve(l)
	stop()
	<-done
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
func main() {
	c, e := load()
	if e != nil {
		log.Fatal(e)
	}
	if len(os.Args) == 2 && os.Args[1] == "setup-test-node" {
		if e = setupTestNode(c, os.Stdin); e != nil {
			log.Fatal(e)
		}
		log.Print("test-node storage initialized; start the independent supervisor with the same settings")
		return
	}
	if _, e = os.Lstat(filepath.Join(c.Data, setupMarker)); !os.IsNotExist(e) {
		log.Fatal("incomplete test-node provisioning; preserve data and resolve before startup")
	}
	switch {
	case len(os.Args) == 1:
		e = runSupervisor(c.Nginx, c.Conf)
	case len(os.Args) == 3 && os.Args[1] == "admin":
		e = admin(c, os.Args[2])
	default:
		e = errors.New("invalid arguments")
	}
	if e != nil {
		log.Fatal(e)
	}
}
