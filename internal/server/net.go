package server

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

func onWindows() bool { return runtime.GOOS == "windows" }

// ListenHTTP binds the first free port in [low, high].
func ListenHTTP(low, high int) (net.Listener, int, error) {
	var lastErr error
	for p := low; p <= high; p++ {
		ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", p))
		if err == nil {
			return ln, p, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no free port")
	}
	return nil, 0, lastErr
}

// FindRunning probes the usual ports for an already-running classroom.
func FindRunning(low, high int) (string, int) {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	for p := low; p <= high; p++ {
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/state", p))
		if err != nil {
			continue
		}
		var m map[string]any
		err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&m)
		resp.Body.Close()
		if err != nil {
			continue
		}
		_, hasSubs := m["submissions"]
		_, hasURL := m["studentUrl"]
		if !hasSubs || !hasURL {
			continue
		}
		if asString(m["site"]) == "bulb" {
			return "self", p
		}
		return "other", p
	}
	return "", 0
}

// LANIPs returns IPv4 addresses that other classroom devices can reach.
func LANIPs() []string {
	type entry struct {
		ip    string
		score int
	}
	var found []entry
	ifaces, err := net.Interfaces()
	if err != nil {
		return []string{"127.0.0.1"}
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			score := 2
			if ip.IsPrivate() {
				score = 1
			}
			if strings.HasPrefix(iface.Name, "en") && ip.IsPrivate() {
				score = 0
			}
			found = append(found, entry{ip: ip.String(), score: score})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].score < found[j].score })
	seen := map[string]bool{}
	out := make([]string, 0, len(found))
	for _, e := range found {
		if !seen[e.ip] {
			seen[e.ip] = true
			out = append(out, e.ip)
		}
	}
	if len(out) == 0 {
		return []string{"127.0.0.1"}
	}
	return out
}

// EnsureCert loads data/cast-cert.pem + data/cast-key.pem or generates a
// self-signed pair covering localhost and the given LAN addresses.
func EnsureCert(dataDir string, ips []string) (certPath, keyPath string, err error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", "", err
	}
	certPath = filepath.Join(dataDir, "cast-cert.pem")
	keyPath = filepath.Join(dataDir, "cast-key.pem")
	if _, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		return certPath, keyPath, nil
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", err
	}
	ipAddrs := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	for _, s := range ips {
		if ip := net.ParseIP(s); ip != nil {
			ipAddrs = append(ipAddrs, ip)
		}
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "InteractiveClass"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"localhost"},
		IPAddresses:           ipAddrs,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return "", "", err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", "", err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return "", "", err
	}
	return certPath, keyPath, nil
}

// StartHTTPS serves only the phone-casting surface on the first free port in
// [low, high].  A zero range asks the OS for any port (used by tests).
func StartHTTPS(handler http.Handler, low, high int, certPath, keyPath string) (int, *http.Server, error) {
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return 0, nil, err
	}
	var lastErr error
	for p := low; p <= high; p++ {
		addr := fmt.Sprintf("0.0.0.0:%d", p)
		if low == 0 && high == 0 {
			addr = "127.0.0.1:0"
		}
		ln, err := net.Listen("tcp4", addr)
		if err != nil {
			lastErr = err
			continue
		}
		actual := ln.Addr().(*net.TCPAddr).Port
		tlsLn := tls.NewListener(ln, &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		})
		srv := &http.Server{
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		go func() { _ = srv.Serve(tlsLn) }()
		return actual, srv, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no free https port")
	}
	return 0, nil, lastErr
}

// HTTPSHandler restricts the TLS listener to /cast and the camera endpoints.
func (s *Server) HTTPSHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/" {
			http.Redirect(w, r, "/cast", http.StatusFound)
			return
		}
		allowed := p == "/cast" || p == "/cast.html" || p == "/cast.apk" ||
			p == "/qr.svg" || p == "/favicon.ico" ||
			p == "/api/castInfo" || p == "/api/castAsk" || p == "/api/castFrame" ||
			p == "/api/cast" || p == "/api/cast/clear" ||
			p == "/cast/latest" || p == "/cast/stream" ||
			strings.HasPrefix(p, "/assets/")
		if !allowed {
			http.NotFound(w, r)
			return
		}
		s.ServeHTTP(w, r)
	})
}
