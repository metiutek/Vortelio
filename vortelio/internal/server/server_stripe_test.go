package server

import "testing"

func TestCheckoutReturnURL(t *testing.T) {
	for raw, want := range map[string]bool{"http://localhost:11500/?upgraded=1": true, "http://localhost:11501/": false, "https://other.example": false, "file://localhost:11500/": false, "https://user@localhost:11500": false} {
		if checkoutReturnURL(raw, "localhost:11500") != want {
			t.Errorf("wrong result for %q", raw)
		}
	}
}
