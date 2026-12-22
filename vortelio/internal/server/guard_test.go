package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vortelio/vortelio/internal/runtime"
)

func TestGuardLocal(t *testing.T) {
	h := guardLocal(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	cases := []struct {
		name, path, host, origin, site string
		want                           int
	}{
		{"cli", "/api/run-code", "127.0.0.1:11500", "", "", 200},
		{"gui", "/api/run-code", "localhost:11500", "http://localhost:11500", "same-origin", 200},
		{"gui on the LAN", "/api/chat", "192.168.1.5:11500", "http://192.168.1.5:11500", "same-origin", 200},
		{"docker", "/api/chat", "host.docker.internal:11500", "", "", 200},
		{"editor extension", "/v1/models", "localhost:11500", "vscode-webview://abc", "", 200},
		{"foreign page", "/api/run-code", "127.0.0.1:11500", "https://evil.example", "cross-site", 403},
		{"lookalike origin", "/api/run-code", "127.0.0.1:11500", "http://localhost.evil.example", "", 403},
		{"sandboxed frame", "/api/run-code", "127.0.0.1:11500", "null", "", 403},
		{"cross-site GET", "/api/config", "127.0.0.1:11500", "", "cross-site", 403},
		{"link to the GUI", "/", "127.0.0.1:11500", "", "cross-site", 200},
		{"DNS rebinding", "/api/config", "evil.example:11500", "http://evil.example:11500", "same-origin", 403},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", c.path, nil)
		r.Host = c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.site != "" {
			r.Header.Set("Sec-Fetch-Site", c.site)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, w.Code, c.want)
		}
	}
}

func TestUICompressedAndCached(t *testing.T) {
	get := func(hdr map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/", nil)
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		handleUI(w, r)
		return w
	}
	plain, gz := get(nil), get(map[string]string{"Accept-Encoding": "gzip, br"})
	if gz.Header().Get("Content-Encoding") != "gzip" || gz.Body.Len()*2 > plain.Body.Len() {
		t.Fatalf("gzip %d bytes, plain %d", gz.Body.Len(), plain.Body.Len())
	}
	if w := get(map[string]string{"If-None-Match": plain.Header().Get("ETag")}); w.Code != 304 || w.Body.Len() != 0 {
		t.Fatalf("revalidation: %d", w.Code)
	}
}

func TestUnknownAPIPathIsJSON404(t *testing.T) {
	w := httptest.NewRecorder()
	handleUI(w, httptest.NewRequest("GET", "/v1/nope", nil))
	if w.Code != 404 || !strings.Contains(w.Body.String(), "error") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestAuditNegativeLimit(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2; i++ { // the second one used to wait for a lost lock
			handleAudit(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/audit?limit=-5", nil))
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("audit log deadlocked")
	}
}

func TestParseModelfile(t *testing.T) {
	from, sys, tmpl, _, params, msgs := parseModelfile(`FROM llm/qwen:4b
SYSTEM """
You are "Bob".
FROM here on, be brief.
"""
TEMPLATE "{{ .Prompt }}"
PARAMETER temperature 0
PARAMETER stop "<|end|>"
PARAMETER stop User:
MESSAGE user say "hi"
`)
	if from != "llm/qwen:4b" || sys != "You are \"Bob\".\nFROM here on, be brief." || tmpl != "{{ .Prompt }}" {
		t.Fatalf("from=%q sys=%q tmpl=%q", from, sys, tmpl)
	}
	if params["temperature"] != "0" || params["stop"] != "<|end|>\nUser:" {
		t.Fatalf("params %v", params)
	}
	if len(msgs) != 1 || msgs[0]["content"] != `say "hi"` {
		t.Fatalf("messages %v", msgs)
	}
}

func TestParseKeepAlive(t *testing.T) {
	for in, want := range map[string]time.Duration{
		``: 0, `null`: 0, `"5m"`: 5 * time.Minute, `300`: 5 * time.Minute, `-1`: -1, `"-1"`: -1, `"-1m"`: -1,
		`0`: unloadSoon, `"0"`: unloadSoon, `"0s"`: unloadSoon, `"junk"`: 0,
	} {
		if got := parseKeepAlive([]byte(in)); got != want {
			t.Errorf("%s = %v, want %v", in, got, want)
		}
	}
}

func TestFlexThink(t *testing.T) {
	for in, want := range map[string]bool{`true`: true, `false`: false, `null`: false, `"high"`: true, `"none"`: false} {
		var v flexThink
		if err := v.UnmarshalJSON([]byte(in)); err != nil || bool(v) != want {
			t.Errorf("%s = %v", in, v)
		}
	}
}

func TestSkillIDAndBlobNamesStayInside(t *testing.T) {
	for _, id := range []string{"", "..", "../x", `..\x`, "C:x", "a/b"} {
		if validSkillID(id) {
			t.Errorf("accepted skill %q", id)
		}
	}
	bad := "sha256:" + strings.Repeat("../", 21) + "x"
	if _, err := blobPath(bad); err == nil {
		t.Error("accepted a blob digest that is not hex")
	}
	good, err := blobPath("sha256:" + strings.Repeat("ab", 32))
	if err != nil || filepath.Dir(good) != filepath.Clean(blobDir()) {
		t.Errorf("%q %v", good, err)
	}
}

func TestDoneReason(t *testing.T) {
	if doneReason(&runtime.GenStats{FinishReason: "length"}) != "length" || doneReason(&runtime.GenStats{}) != "stop" {
		t.Fatal("done_reason")
	}
}
