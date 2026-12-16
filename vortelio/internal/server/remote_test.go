package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vortelio/vortelio/internal/hub"
)

func TestRemoteHandler(t *testing.T) {
	t.Setenv("VORTELIO_HOME", t.TempDir())
	store := hub.NewModelStore()
	for _, kind := range []string{"llm", "image"} {
		if err := store.Save(&hub.Model{Name: "sample", Type: kind, Tag: "q4", LocalPath: "private-path", SystemOverride: "private-setting"}); err != nil {
			t.Fatal(err)
		}
	}
	api := NewRemoteHandler("test")
	for _, tc := range []struct {
		method, path, key, body string
		status                  int
	}{
		{"GET", "/api/models", "", "", 401},
		{"GET", "/api/models?api_key=test", "", "", 401},
		{"GET", "/api/models", "wrong", "", 401},
		{"GET", "/api/models", "test", "", 200},
		{"GET", "/v1/models", "test", "", 200},
		{"GET", "/api/config", "test", "", 404},
		{"POST", "/api/shutdown", "test", "", 404},
		{"POST", "/api/generate", "test", `{"model":"llm/sample:q4","agentic":{"coding":true}}`, 400},
		{"POST", "/api/generate", "test", `{"model":"llm/sample:q4","input_file":"unavailable"}`, 400},
		{"POST", "/api/generate", "test", `{"model":"image/sample:q4"}`, 404},
		{"POST", "/v1/chat/completions", "test", `{"model":"cloud/sample:q4"}`, 404},
		{"OPTIONS", "/api/models", "", "", 204},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Origin", "http://localhost:11500")
		if tc.key != "" {
			r.Header.Set("Authorization", "Bearer "+tc.key)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s %s: %d want %d", tc.method, tc.path, w.Code, tc.status)
		}
		if w.Header().Get("Access-Control-Allow-Origin") == "" {
			t.Error("missing CORS header")
		}
		if tc.status == 200 {
			body := w.Body.String()
			if strings.Contains(body, "private-") || strings.Contains(body, "image") || !strings.Contains(body, "sample") {
				t.Error(body)
			}
		}
	}
}
