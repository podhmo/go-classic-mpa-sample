// Package securityheaders owns the production application's defense-in-depth
// response header policy.
package securityheaders

import (
	"net/http"
	"net/url"
	"strings"
)

// contentSecurityPolicy is the enforced CSP for every response. The app
// serves every byte itself — one stylesheet plus a data: favicon — so the
// policy can be near-default-deny. script-src is 'self' rather than 'none':
// JavaScript is allowed once its behavior is verifiable via the storybook,
// but only from same-origin files under /static/ — inline <script> stays
// blocked.
//
// The one deliberate hole is style-src-attr 'unsafe-inline': label badges
// carry their DB-driven color in a style="--label-color: ..." attribute, and
// CSP offers no nonce/hash mechanism for style attribute values. The hole is
// narrow — <style> elements stay blocked under style-src 'self', and CSS
// url() loads can't exfiltrate because img-src allows no remote origin.
// Browsers too old for style-src-attr fall back to style-src for the
// attribute and simply render badges in the muted fallback color instead of
// breaking layout.
//
// prefetch-src is deliberately absent: Chromium does not implement that
// draft directive, and same-origin document prefetches triggered by the
// Speculation-Rules header are not blocked by default-src 'none'.
//
// img-src is 'self' data: on purpose: remote images in user content are a
// tracking-pixel channel. data: is needed only for our own favicon.
//
// connect-src 'self' covers the fetch() calls partial-submit.js makes for
// comment posting; without it the request is blocked before reaching the
// network (fetch obeys connect-src, not script-src).
const contentSecurityPolicy = "default-src 'none'; " +
	"script-src 'self'; " +
	"connect-src 'self'; " +
	"style-src 'self'; " +
	// style-src-elem 'unsafe-inline' allows inline <style> elements: layout.html
	// carries the @view-transition navigation:auto opt-in there because Chrome
	// may check the opt-in before the external stylesheet finishes loading,
	// and Chrome also materializes a transition's capture styles as <style>
	// at runtime. Attribute styles stay governed by style-src-attr below.
	"style-src-elem 'self' 'unsafe-inline'; " +
	"style-src-attr 'unsafe-inline'; " +
	"img-src 'self' data:; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

// ApplyViteDev writes the standard policy with the narrow allowances needed by
// Vite's development server. The nonce authorizes framework-generated inline
// bootstrap scripts; the loopback dev-server origin is still listed because
// module graph imports and HMR websocket connections are separate resource
// loads. Call this only when public/hot says that the dev server is running;
// production responses keep Apply unchanged.
func ApplyViteDev(h http.Header, nonce, hotURL string) {
	Apply(h)
	if hotURL == "" {
		return
	}

	policy := contentSecurityPolicy
	scriptSrc := "script-src 'self'"
	if nonce != "" {
		scriptSrc += " 'nonce-" + nonce + "'"
	}
	scriptSrc += " " + hotURL
	policy = strings.Replace(policy, "script-src 'self'", scriptSrc, 1)

	connectSrc := "connect-src 'self' " + hotURL
	if wsURL := websocketURL(hotURL); wsURL != "" {
		connectSrc += " " + wsURL
	}
	policy = strings.Replace(policy, "connect-src 'self'", connectSrc, 1)
	policy = strings.Replace(policy, "style-src 'self'", "style-src 'self' "+hotURL, 1)

	h.Set("Content-Security-Policy", policy)
}

func websocketURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return ""
	}
	return u.String()
}

// permissionsPolicy denies powerful features the app never uses; CSP has no
// directive covering them.
const permissionsPolicy = "accelerometer=(), camera=(), geolocation=(), " +
	"gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=()"

// Apply writes the application's defense-in-depth response headers. Vary is
// left to the caller: the standard net/http middleware adds it, while Laravel
// fallback responses already receive it from the legacy handler itself.
func Apply(h http.Header) {
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin-allow-popups")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", permissionsPolicy)
}
