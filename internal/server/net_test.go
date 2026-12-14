package server

import "testing"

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

func TestLANIPsNonEmpty(t *testing.T) {
	ips := LANIPs()
	if len(ips) == 0 {
		t.Fatal("LANIPs returned no address")
	}
	for _, ip := range ips {
		if ip == "" || ip == "0.0.0.0" {
			t.Fatalf("LANIPs returned unusable address %q", ip)
		}
	}
}
