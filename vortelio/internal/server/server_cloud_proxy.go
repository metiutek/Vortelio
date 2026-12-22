package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/vortelio/vortelio/internal/cloud"
)

// proxyCloudChatCompletion turns /v1/chat/completions into a unified gateway:
// when the requested model isn't a local one, it's treated as "provider/model"
// (e.g. "anthropic/claude-3-5-haiku-20241022") and forwarded — verbatim, tools
// and streaming included — to that cloud provider's OpenAI-compatible endpoint
// using the API key stored in Vortelio. Returns true if it handled the request.
func proxyCloudChatCompletion(ctx context.Context, w http.ResponseWriter, modelID string, rawBody []byte) bool {
	slash := strings.Index(modelID, "/")
	if slash <= 0 || slash >= len(modelID)-1 {
		return false // not a "provider/model" id
	}
	provID := modelID[:slash]
	realModel := modelID[slash+1:]

	p, ok := cloud.FindProvider(provID)
	if !ok {
		return false // unknown provider — let the caller 404
	}
	keys := cloud.KeysFor(provID)
	if len(keys) == 0 {
		jsonError(w, 402, "no API key configured for cloud provider "+provID+" — add one in Vortelio (Cloud Models)")
		return true
	}

	// Rewrite only the model field; keep messages, tools, stream, etc. intact.
	var body map[string]interface{}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		jsonError(w, 400, "invalid JSON: "+err.Error())
		return true
	}
	body["model"] = realModel
	outBody, _ := json.Marshal(body)

	// Several keys can be saved: when one is refused or out of quota, the next
	// is tried, as in the app's own chats.
	var resp *http.Response
	for i, key := range keys {
		preq, err := http.NewRequestWithContext(ctx, http.MethodPost, cloud.ChatCompletionsURL(p), bytes.NewReader(outBody))
		if err != nil {
			jsonError(w, 500, err.Error())
			return true
		}
		preq.Header.Set("Content-Type", "application/json")
		if key != "" {
			preq.Header.Set("Authorization", "Bearer "+key)
		}
		// Anthropic's OpenAI-compatible endpoint still wants an API version header.
		if p.Format == cloud.FormatAnthropic {
			preq.Header.Set("anthropic-version", "2023-06-01")
		}
		if resp, err = http.DefaultClient.Do(preq); err != nil {
			jsonError(w, 502, "cloud request failed: "+err.Error())
			return true
		}
		switch resp.StatusCode {
		case 401, 402, 403, 429:
			if i < len(keys)-1 {
				resp.Body.Close()
				continue
			}
		}
		break
	}
	defer resp.Body.Close()

	// Relay status, content-type and the (possibly streamed) body verbatim.
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(resp.StatusCode)

	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 8192)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			w.Write(buf[:n])
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rerr != nil {
			break
		}
	}
	return true
}
