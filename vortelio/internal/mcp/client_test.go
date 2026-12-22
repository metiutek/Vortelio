package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// A stateful streamable-HTTP server: it hands out a session, refuses requests
// without it, answers in SSE after a notification and keeps the stream open.
func TestHTTPSessionAndSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "initialize" {
			w.Header().Set("Mcp-Session-Id", "s1")
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2025-06-18"}}`, req.ID)
			return
		}
		if r.Header.Get("Mcp-Session-Id") != "s1" || r.Header.Get("MCP-Protocol-Version") == "" {
			http.Error(w, "missing session", 400)
			return
		}
		if len(req.ID) == 0 {
			w.WriteHeader(202)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\n")
		fmt.Fprintf(w, "data: {\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":{\"tools\":[{\"name\":\"echo\"}]}}\n\n", req.ID)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer srv.Close()
	c, err := DialHTTP(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	tools, err := c.ListTools()
	if err != nil || len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("%v %v", tools, err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("waited for the end of the stream")
	}
}

// A server that exits must fail the call at once, not after the timeout.
func TestStdioServerExit(t *testing.T) {
	if os.Getenv("MCP_TEST_EXIT") == "1" {
		os.Exit(0)
	}
	start := time.Now()
	if _, err := DialStdio(os.Args[0], []string{"-test.run=TestStdioServerExit"}, []string{"MCP_TEST_EXIT=1"}); err == nil {
		t.Fatal("no error")
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("waited for the timeout")
	}
}
