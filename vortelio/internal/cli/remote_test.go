package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRemoteChat(t *testing.T) {
	turns := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" || r.Header.Get("Authorization") != "Bearer test" {
			t.Error("wrong request")
		}
		var body struct {
			Model, Prompt string
			Messages      []remoteMessage
			Incognito     bool
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if !body.Incognito || body.Model != "llm/demo:q4" || len(body.Messages) != []int{0, 2, 0}[turns] {
			t.Errorf("turn %d: %+v", turns, body)
		}
		turns++
		fmt.Fprintln(w, `{"response":"hi"}`)
		w.(http.Flusher).Flush()
		fmt.Fprintln(w, `{"response":"!","done":true}`)
	}))
	defer srv.Close()
	var out bytes.Buffer
	c := remoteClient{base: srv.URL, key: "test"}
	if err := c.chat("llm/demo:q4", "", strings.NewReader("a\nb\n/clear\nc\n/exit\n"), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "hi!") != 3 {
		t.Fatal(out.String())
	}
}

func TestRemoteErrors(t *testing.T) {
	for _, raw := range []string{"ftp://abc", "https://user@example.com", "https://example.org/a", "http://host?key=value", ""} {
		if _, err := serverURL(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	if base, err := serverURL("192.168.1.12:11500/"); err != nil || base != "http://192.168.1.12:11500" {
		t.Fatal(base, err)
	}
	for _, status := range []int{200, 302, 401} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/redirect" {
					t.Error("followed redirect")
				}
				w.Header().Set("Location", "/redirect")
				w.WriteHeader(status)
				fmt.Fprintln(w, `{"response":"incomplete"}`)
			}))
			defer s.Close()
			c := remoteClient{base: s.URL, key: "test"}
			if _, err := c.generate("m", "q", nil, &bytes.Buffer{}); err == nil {
				t.Error("accepted failed or incomplete stream")
			}
		})
	}
}

func TestMenuWindow(t *testing.T) {
	for _, count := range []int{1, 5, 50, 100} {
		for sel := 0; sel < count; sel++ {
			start, end := menuWindow(count, sel, 14)
			if start < 0 || start > sel || end <= sel || end > count || end-start > 8 {
				t.Fatal(count, sel, start, end)
			}
		}
	}
}
