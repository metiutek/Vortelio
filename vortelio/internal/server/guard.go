package server

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/vortelio/vortelio/internal/config"
)

// The desktop server can run code, read files and manage API keys, and by
// default it asks for no key because it only listens on this computer. A web
// page open in the user's browser is on this computer too, so "local" is not
// enough: guardLocal refuses requests a foreign site makes the browser send.
//
//   - Host must be a name an attacker cannot point at 127.0.0.1 (DNS rebinding).
//   - Origin, when sent, must be this server, localhost or an allowed origin.
//     CORS headers alone only hide the response; the request would still run.
//   - Browsers omit Origin on cross-site GETs (images, links), but mark them
//     with Sec-Fetch-Site.
//
// Command-line tools and SDKs send neither header and are not affected.
func guardLocal(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := config.Get()
		// With an API key set the key protects the server, and it may sit
		// behind a reverse proxy with a public name.
		if cfg.APIKey == "" && !hostAllowed(r.Host, cfg.AllowOrigins) {
			jsonError(w, http.StatusForbidden, "host not allowed: open Vortelio at http://localhost, or add this address to allow_origins")
			return
		}
		if isAPIPath(r.URL.Path) {
			origin := r.Header.Get("Origin")
			if origin != "" && !originAllowed(origin, r.Host, cfg.AllowOrigins) {
				jsonError(w, http.StatusForbidden, "origin not allowed: add it to allow_origins in the Vortelio settings")
				return
			}
			if origin == "" && r.Header.Get("Sec-Fetch-Site") == "cross-site" && !allowsAnyOrigin(cfg.AllowOrigins) {
				jsonError(w, http.StatusForbidden, "cross-site request blocked")
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

func isAPIPath(p string) bool {
	return strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/v1/") || p == "/metrics" || p == "/openapi.json"
}

func allowsAnyOrigin(allow []string) bool {
	for _, o := range allow {
		if o == "*" {
			return true
		}
	}
	return false
}

// hostAllowed reports whether a Host header names this machine. IP addresses
// are fine (they cannot be rebound), as are names public DNS does not serve.
func hostAllowed(hostport string, allow []string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	if host == "" || host == "localhost" || net.ParseIP(host) != nil {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".internal"} { // host.docker.internal
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	if name, err := os.Hostname(); err == nil && strings.EqualFold(name, host) {
		return true
	}
	for _, o := range allow {
		if o == "*" {
			return true
		}
		if u, err := url.Parse(o); err == nil && u.Hostname() != "" && strings.EqualFold(u.Hostname(), host) {
			return true
		}
	}
	return false
}

// originAllowed decides whether pages of origin may call the API.
func originAllowed(origin, host string, allow []string) bool {
	for _, o := range allow {
		if o == "*" || strings.EqualFold(strings.TrimSuffix(o, "/"), origin) {
			return true
		}
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" { // includes "null": sandboxed frames, file://
		return false
	}
	switch u.Scheme {
	case "app", "tauri", "vscode-webview", "vscode-file": // desktop apps, not web pages
		return true
	case "http", "https":
	default:
		return false
	}
	// Match the parsed hostname exactly, so "http://localhost.example.com"
	// cannot slip through.
	switch strings.ToLower(u.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return host != "" && strings.EqualFold(u.Host, host) // the GUI itself
}
