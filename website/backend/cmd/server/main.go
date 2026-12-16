package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	neturl "net/url"
	"os"
	"strings"
	"time"

	"github.com/vortelio/website/internal/config"
	fb "github.com/vortelio/website/internal/firebase"
	stripeutil "github.com/vortelio/website/internal/stripe"
)

func main() {
	cfgPath := "config.json"
	if len(os.Args) > 1 {
		cfgPath = os.Args[1]
	}
	cfg := config.Load(cfgPath)

	if err := fb.Init(); err != nil {
		slog.Warn("firebase disabled", "err", err)
	}

	mux := http.NewServeMux()

	// Static frontend files
	mux.Handle("/", http.FileServer(http.Dir(cfg.FrontendDir)))

	// API
	mux.HandleFunc("/api/checkout", handleCheckout)
	mux.HandleFunc("/api/stripe/webhook", stripeutil.HandleWebhook)

	addr := fmt.Sprintf(":%d", cfg.Port)
	slog.Info("vortelio website server", "addr", addr)
	server := http.Server{Addr: addr, Handler: withCORS(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	if err := server.ListenAndServe(); err != nil {
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
}

// POST /api/checkout
// Body: {"plan":"pro","success_url":"...","cancel_url":"..."}
func handleCheckout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "method not allowed")
		return
	}
	var req struct {
		Plan       string `json:"plan"`
		SuccessURL string `json:"success_url"`
		CancelURL  string `json:"cancel_url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request")
		return
	}
	if req.Plan == "" || !validReturnURL(req.SuccessURL) || !validReturnURL(req.CancelURL) {
		jsonErr(w, 400, "plan, success_url and cancel_url required")
		return
	}

	// Verify the caller's Firebase ID token and derive uid/email from it so a
	// client cannot bind a checkout to someone else's account. The client-sent
	// uid/email fields are ignored.
	idToken, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !bearer || idToken == "" {
		jsonErr(w, 401, "authentication required")
		return
	}
	tok, err := fb.VerifyToken(r.Context(), idToken)
	if err != nil {
		slog.Warn("checkout: invalid id token", "err", err)
		jsonErr(w, 401, "invalid or expired session")
		return
	}
	email, _ := tok.Claims["email"].(string)

	url, err := stripeutil.CreateCheckoutURL(r.Context(), req.Plan, email, tok.UID, req.SuccessURL, req.CancelURL)
	if err != nil {
		slog.Error("checkout error", "err", err)
		jsonErr(w, 502, "checkout error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"url": url})
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// allowedOrigin returns true for the vortelio.app site (incl. subdomains) and
// localhost dev origins. It parses the host instead of substring-matching so
// that lookalike domains such as "vortelio.app.attacker.com" are rejected.
func validReturnURL(raw string) bool {
	u, err := neturl.Parse(raw)
	return err == nil && u.User == nil && allowedOrigin(u.Scheme+"://"+u.Host)
}

func allowedOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	u, err := neturl.Parse(origin)
	if err != nil {
		return false
	}
	if u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return false
	}
	host := u.Hostname()
	return host == "localhost" || host == "127.0.0.1" || (u.Scheme == "https" && (host == "vortelio.app" || strings.HasSuffix(host, ".vortelio.app")))
}

func withCORS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		w.Header().Add("Vary", "Origin")
		if allowedOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)

		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		h.ServeHTTP(w, r)
	})
}
