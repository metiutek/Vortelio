package server

import (
	"crypto/subtle"
	"encoding/json"
	"github.com/vortelio/vortelio/internal/hub"
	"github.com/vortelio/vortelio/internal/runtime"
	"net"
	"net/http"
	"strings"
)

// NewRemoteHandler deliberately has no fallback to the desktop/admin mux.
func NewRemoteHandler(key string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", handleStatus)
	mux.HandleFunc("GET /api/models", remoteCatalog)
	mux.HandleFunc("GET /v1/models", remoteCatalog)
	mux.HandleFunc("GET /api/models/loaded", handleModelsLoaded)
	mux.HandleFunc("POST /api/generate", withRateLimit(generateLimiter, remoteGenerate))
	mux.HandleFunc("POST /api/models/load", withRateLimit(generateLimiter, remoteGenerate))
	mux.HandleFunc("POST /v1/chat/completions", withRateLimit(generateLimiter, remoteOpenAI))
	mux.HandleFunc("POST /api/shutdown", func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !net.ParseIP(host).IsLoopback() {
			http.NotFound(w, r)
			return
		}
		handleShutdown(w, r)
	})
	return withCORS(func(w http.ResponseWriter, r *http.Request) {
		if key == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			jsonError(w, 401, "invalid server key")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		mux.ServeHTTP(w, r)
	})
}

func remoteCatalog(w http.ResponseWriter, r *http.Request) {
	models, err := hub.NewModelStore().List()
	if err != nil {
		jsonError(w, 500, "cannot list models")
		return
	}
	out := []map[string]any{}
	openAI := r.URL.Path == "/v1/models"
	for _, m := range models {
		if m.Type != "llm" {
			continue
		}
		if openAI {
			out = append(out, map[string]any{"id": ollamaModelID(m), "object": "model", "owned_by": "vortelio", "created": m.DownloadedAt.Unix()})
		} else {
			out = append(out, map[string]any{"name": m.Name, "tag": m.Tag, "type": m.Type, "display_name": m.DisplayName, "size_human": m.SizeHuman(), "size_bytes": m.SizeBytes, "format": m.Format})
		}
	}
	if openAI {
		respond(w, 200, map[string]any{"object": "list", "data": out})
		return
	}
	respond(w, 200, map[string]any{"models": out})
}

func remoteModel(name string) *hub.Model {
	name = strings.TrimPrefix(name, "llm/")
	models, _ := hub.NewModelStore().List()
	for _, m := range models {
		if m.Type == "llm" && ollamaModelID(m) == name {
			return m
		}
	}
	return nil
}

func remoteGenerate(w http.ResponseWriter, r *http.Request) {
	var req GenerateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, 400, "invalid request")
		return
	}
	if req.Agentic != nil || req.ToolsEnabled || req.InputFile != "" || req.OutputFile != "" || len(req.Context) > 0 {
		jsonError(w, 400, "remote chat does not support tools, server files or saved contexts")
		return
	}
	m := remoteModel(req.Model)
	if m == nil {
		jsonError(w, 404, "select an installed LLM including its tag")
		return
	}
	if req.ContextSize < 0 || req.ContextSize > 131072 {
		jsonError(w, 400, "invalid context size")
		return
	}
	req.Incognito = true
	hw := getHardware()
	if req.ForceCPU {
		hw = cpuOnly(hw)
	}
	if r.URL.Path == "/api/models/load" {
		loadChatModel(w, m, hw, req.KeepAlive, req.ContextSize)
		return
	}
	handleGenerateLLM(w, r, m, hw, &runtime.RunOptions{Prompt: req.Prompt, ContextSize: req.ContextSize}, req)
}

func remoteOpenAI(w http.ResponseWriter, r *http.Request) {
	var req openAIChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, 400, "invalid request")
		return
	}
	model := remoteModel(req.Model)
	if model == nil {
		jsonError(w, 404, "select an installed LLM including its tag")
		return
	}
	serveLocalChat(w, r, req, model)
}
