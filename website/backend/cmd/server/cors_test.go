package main

import "testing"

func TestAllowedOrigin(t *testing.T) {
	cases := []struct {
		origin string
		want   bool
	}{
		{"", false},
		{"https://vortelio.app", true},
		{"https://www.vortelio.app", true},
		{"https://api.vortelio.app", true},
		{"http://localhost:3000", true},
		{"http://127.0.0.1:8080", true},
		// Lookalike domains must be rejected.
		{"https://vortelio.app.attacker.com", false},
		{"https://evilvortelio.app", false},
		{"https://notlocalhost.com", false},
		{"not a url", false},
	}
	for _, c := range cases {
		if got := allowedOrigin(c.origin); got != c.want {
			t.Errorf("allowedOrigin(%q) = %v, want %v", c.origin, got, c.want)
		}
	}
}

func TestCheckoutRedirects(t *testing.T) {
	if !validReturnURL("https://vortelio.app/success.html?plan=pro") || !validReturnURL("http://localhost:11501/index.html#pricing") {
		t.Fatal("valid redirect rejected")
	}
	for _, raw := range []string{"http://vortelio.app", "https://vortelio.app.example.org", "ftp://localhost", "https://user@vortelio.app", "/relative"} {
		if validReturnURL(raw) {
			t.Errorf("accepted %q", raw)
		}
	}
}
