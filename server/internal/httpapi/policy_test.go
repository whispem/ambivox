package httpapi

import (
	"strings"
	"testing"
)

func TestPolicyNamesOnlyAPlainHost(t *testing.T) {
	for host, want := range map[string]string{
		"192.168.1.20:8443":   "connect-src 'self' ws://192.168.1.20:8443 wss://192.168.1.20:8443;",
		"ambivox.example.lan": "connect-src 'self' ws://ambivox.example.lan wss://ambivox.example.lan;",
		"[fe80::1]:8443":      "connect-src 'self' ws://[fe80::1]:8443 wss://[fe80::1]:8443;",
		"evil; script-src *":  "connect-src 'self';",
		"":                    "connect-src 'self';",
	} {
		if got := policy(host); !strings.Contains(got, want) || strings.Contains(got, "evil") {
			t.Errorf("policy(%q) = %q, want %q in it", host, got, want)
		}
	}
}
