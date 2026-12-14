package server

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"testing"
)

func ip(s string) net.IP { return net.ParseIP(s).To4() }

func TestIsVirtualIface(t *testing.T) {
	cases := map[string]bool{
		// Real adapters teachers use: Wi-Fi, Ethernet, macOS en* and Mac
		// internet-sharing bridges must stay preferred.
		"en0":       false,
		"en5":       false,
		"WLAN":      false,
		"以太网":       false,
		"Wi-Fi":     false,
		"Bridge100": false,
		// Virtual adapters that look like LAN but tablets cannot reach.
		"vEthernet (WSL)":               true,
		"VMware Network Adapter VMnet8": true,
		"VirtualBox Host-Only Network":  true,
		"utun3":                         true,
		"docker0":                       true,
		"awdl0":                         true,
	}
	for name, want := range cases {
		if got := isVirtualIface(name); got != want {
			t.Errorf("isVirtualIface(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestLANIPsPrefersDefaultRouteAndExcludesVirtual(t *testing.T) {
	ifaces := []lanIface{
		{name: "utun3", up: true, ips: []net.IP{ip("10.8.0.2")}},
		{name: "lo0", up: true, loopback: true, ips: []net.IP{ip("127.0.0.1")}},
		{name: "en0", up: true, ips: []net.IP{ip("192.168.1.10"), ip("169.254.10.1")}},
		{name: "vEthernet (WSL)", up: true, ips: []net.IP{ip("172.28.0.1")}},
		{name: "vmnet8", up: true, ips: []net.IP{ip("172.16.20.1")}},
	}
	got := lanIPsFrom(ifaces, "192.168.1.10")
	if len(got) != 1 || got[0] != "192.168.1.10" {
		t.Fatalf("lanIPsFrom = %v, want only the default-route physical IP", got)
	}
}

func TestLANIPsWindowsNamesWithoutDefaultRoute(t *testing.T) {
	ifaces := []lanIface{
		{name: "vEthernet (Default Switch)", up: true, ips: []net.IP{ip("172.20.0.1")}},
		{name: "Ethernet", up: true, ips: []net.IP{ip("192.168.0.20")}},
		{name: "Wi-Fi", up: true, ips: []net.IP{ip("192.168.0.21")}},
		{name: "WireGuard", up: true, ips: []net.IP{ip("10.9.0.1")}},
	}
	got := lanIPsFrom(ifaces, "")
	if len(got) != 2 {
		t.Fatalf("lanIPsFrom = %v, want the two physical Windows adapters", got)
	}
	for _, virtual := range []string{"172.20.0.1", "10.9.0.1"} {
		for _, g := range got {
			if g == virtual {
				t.Fatalf("virtual adapter %s leaked into %v", virtual, got)
			}
		}
	}
}

func TestLANIPsFallsBackToVirtualWhenNoPhysical(t *testing.T) {
	ifaces := []lanIface{{name: "utun0", up: true, ips: []net.IP{ip("10.0.0.9")}}}
	if got := lanIPsFrom(ifaces, ""); len(got) != 1 || got[0] != "10.0.0.9" {
		t.Fatalf("virtual-only fallback = %v", got)
	}
}

func TestLANIPsNonEmpty(t *testing.T) {
	ips := LANIPs()
	if len(ips) == 0 {
		t.Fatal("LANIPs returned no address")
	}
	for _, addr := range ips {
		if addr == "" || addr == "0.0.0.0" {
			t.Fatalf("LANIPs returned unusable address %q", addr)
		}
	}
}

func TestEnsureCertRegeneratesWhenIPChanges(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath, err := EnsureCert(dir, []string{"10.1.2.3"})
	if err != nil {
		t.Fatal(err)
	}
	first := loadLeaf(t, certPath, keyPath)
	if !containsIP(first, net.ParseIP("10.1.2.3")) {
		t.Fatalf("first cert SAN does not cover 10.1.2.3: %v", first.IPAddresses)
	}
	// Same IP: reuse the existing certificate.
	_, _, err = EnsureCert(dir, []string{"10.1.2.3"})
	if err != nil {
		t.Fatal(err)
	}
	again := loadLeaf(t, certPath, keyPath)
	if again.SerialNumber.Cmp(first.SerialNumber) != 0 {
		t.Fatalf("certificate regenerated although SAN still matched")
	}
	// New IP: regenerate with the new SAN.
	_, _, err = EnsureCert(dir, []string{"10.9.9.9"})
	if err != nil {
		t.Fatal(err)
	}
	second := loadLeaf(t, certPath, keyPath)
	if second.SerialNumber.Cmp(first.SerialNumber) == 0 {
		t.Fatalf("certificate was not regenerated for a new IP")
	}
	if !containsIP(second, net.ParseIP("10.9.9.9")) || !containsIP(second, net.ParseIP("127.0.0.1")) {
		t.Fatalf("new cert SAN = %v", second.IPAddresses)
	}
}

func loadLeaf(t *testing.T, certPath, keyPath string) *x509.Certificate {
	t.Helper()
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	return leaf
}

func containsIP(cert *x509.Certificate, want net.IP) bool {
	for _, have := range cert.IPAddresses {
		if have.Equal(want) {
			return true
		}
	}
	return false
}
