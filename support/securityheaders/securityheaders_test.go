package securityheaders

import (
	"net/http"
	"strings"
	"testing"
)

func TestApplyViteDevExtendsOnlyViteDirectives(t *testing.T) {
	h := http.Header{}
	ApplyViteDev(h, "testnonce", "http://localhost:5173")
	csp := h.Get("Content-Security-Policy")

	for _, directive := range []string{
		"script-src 'self' 'nonce-testnonce' http://localhost:5173",
		"connect-src 'self' http://localhost:5173 ws://localhost:5173",
		"style-src 'self' http://localhost:5173",
		"object-src 'none'",
		"base-uri 'none'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(csp, directive) {
			t.Errorf("development CSP missing %q, got %q", directive, csp)
		}
	}
}

func TestApplyViteDevWithoutHotURLKeepsProductionPolicy(t *testing.T) {
	dev := http.Header{}
	prod := http.Header{}
	ApplyViteDev(dev, "testnonce", "")
	Apply(prod)

	if got, want := dev.Get("Content-Security-Policy"), prod.Get("Content-Security-Policy"); got != want {
		t.Errorf("empty hotURL CSP = %q, want production policy %q", got, want)
	}
}

func TestWebsocketURL(t *testing.T) {
	if got := websocketURL("https://localhost:5173"); got != "wss://localhost:5173" {
		t.Errorf("websocketURL(https) = %q", got)
	}
	if got := websocketURL("file:///tmp/hot"); got != "" {
		t.Errorf("websocketURL(non-HTTP) = %q", got)
	}
}
