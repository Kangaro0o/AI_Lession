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
	"sort"
	"strings"
	"time"
)

// ListenHTTP binds the first free port in [low, high].
func ListenHTTP(low, high int) (net.Listener, int, error) {
	var lastErr error
	for p := low; p <= high; p++ {
		ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", p))
		if err == nil {
			if p == 0 {
				// Ask the OS for a free port (used by tests).
				p = ln.Addr().(*net.TCPAddr).Port
			}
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

// virtualIfaceMarkers match adapter names created by VMs, containers and
// VPNs.  Their addresses look like normal LAN addresses but a tablet on the
// classroom Wi-Fi or phone hotspot cannot reach them.
var virtualIfaceMarkers = []string{
	"vmnet", "vmware", "vbox", "virtualbox", "vethernet", "hyper-v", "wsl",
	"docker", "br-", "veth", "utun", "tailscale", "zerotier", "tap", "tun",
	"awdl", "llw", "vnic", "parallels", "wireguard", "hamachi", "ppp", "ipsec",
}

func isVirtualIface(name string) bool {
	n := strings.ToLower(name)
	for _, marker := range virtualIfaceMarkers {
		if strings.Contains(n, marker) {
			return true
		}
	}
	return false
}

// lanIface is the subset of net.Interface used by LANIPs, kept as a plain
// struct so the selection rules can be unit tested with synthetic interfaces.
type lanIface struct {
	name     string
	up       bool
	loopback bool
	ips      []net.IP
}

// LANIPs returns IPv4 addresses that other classroom devices can reach.  The
// default-route address comes first; virtual adapters are used only when no
// physical address exists.
func LANIPs() []string {
	return lanIPsFrom(collectLANInterfaces(), defaultRouteIP())
}

func collectLANInterfaces() []lanIface {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	out := make([]lanIface, 0, len(ifaces))
	for _, iface := range ifaces {
		li := lanIface{
			name:     iface.Name,
			up:       iface.Flags&net.FlagUp != 0,
			loopback: iface.Flags&net.FlagLoopback != 0,
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok {
				if ip := ipnet.IP.To4(); ip != nil {
					li.ips = append(li.ips, ip)
				}
			}
		}
		out = append(out, li)
	}
	return out
}

// defaultRouteIP asks the kernel which local address it would use to reach
// the internet.  Dialing UDP only assigns a route and sends no packets, so
// this also works when the hotspot has no internet access.
func defaultRouteIP() string {
	conn, err := net.Dial("udp4", "223.5.5.5:53")
	if err != nil {
		return ""
	}
	defer conn.Close()
	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || addr.IP == nil {
		return ""
	}
	ip := addr.IP.To4()
	if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return ""
	}
	return ip.String()
}

func lanIPsFrom(ifaces []lanIface, primary string) []string {
	type entry struct {
		ip      string
		score   int
		virtual bool
	}
	var found []entry
	for _, iface := range ifaces {
		if !iface.up || iface.loopback {
			continue
		}
		virtual := isVirtualIface(iface.name)
		for _, raw := range iface.ips {
			ip := raw.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			s := ip.String()
			score := 3
			switch {
			case s == primary:
				score = 0 // the address the OS uses to reach the hotspot
			case !virtual && ip.IsPrivate():
				score = 1
			case !virtual:
				score = 2
			}
			found = append(found, entry{ip: s, score: score, virtual: virtual})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].virtual != found[j].virtual {
			return !found[i].virtual
		}
		return found[i].score < found[j].score
	})
	seen := map[string]bool{}
	out := make([]string, 0, len(found))
	hasPhysical := false
	for _, e := range found {
		if !e.virtual {
			hasPhysical = true
			break
		}
	}
	for _, e := range found {
		if e.virtual && hasPhysical {
			continue
		}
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
	if cert, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		if certCoversIPs(cert, ips) {
			return certPath, keyPath, nil
		}
		// The LAN address changed (DHCP/new network); regenerate so the SAN
		// matches the address students will actually use.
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

// certCoversIPs reports whether an existing certificate's SAN already covers
// localhost and every requested address.
func certCoversIPs(cert tls.Certificate, ips []string) bool {
	if len(cert.Certificate) == 0 {
		return false
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return false
	}
	want := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	for _, s := range ips {
		if ip := net.ParseIP(s); ip != nil {
			want = append(want, ip)
		}
	}
	for _, w := range want {
		found := false
		for _, have := range leaf.IPAddresses {
			if have.Equal(w) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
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
		allowed := p == "/cast" || p == "/cast.html" || p == "/cast.apk" || p == "/scan.apk" ||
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
