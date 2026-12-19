package personal

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/ZeiZel/self-hosted/cli/internal/mcpbroker"
)

// serveMCP adapts the scoped, read-only operations to JSON-RPC MCP calls.
func (s *Server) serveMCP(w http.ResponseWriter, r *http.Request, id mcpbroker.Identity, token string) {
	var message struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	if d.Decode(&message) != nil || message.JSONRPC != "2.0" {
		http.Error(w, "invalid JSON-RPC", 400)
		return
	}
	if message.Method == "notifications/initialized" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if len(message.ID) == 0 {
		http.Error(w, "request ID required", 400)
		return
	}
	send := func(result any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": message.ID, "result": result})
	}
	fail := func() {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": message.ID, "error": map[string]any{"code": -32603, "message": "Tool unavailable or access denied"}})
	}
	if message.Method == "initialize" {
		if _, err := s.broker.Authorize(r.Context(), token, id, s.config.Audience, "mcp:connect"); err != nil {
			fail()
			return
		}
		send(map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "selfhost-personal-tools", "version": "0.1.0"}})
		return
	}
	endpoint := ""
	payload := []byte(`{}`)
	switch message.Method {
	case "tools/list":
		endpoint = "/tools/list"
	case "tools/call":
		var params struct {
			Name      string `json:"name"`
			Arguments struct {
				Resource string          `json:"resource"`
				Item     string          `json:"item"`
				Payload  json.RawMessage `json:"payload"`
			} `json:"arguments"`
		}
		if json.Unmarshal(message.Params, &params) != nil {
			fail()
			return
		}
		payload, _ = json.Marshal(map[string]any{"tool": params.Name, "resource": params.Arguments.Resource, "item": params.Arguments.Item, "payload": params.Arguments.Payload})
		endpoint = "/tools/call"
	default:
		fail()
		return
	}
	req := r.Clone(r.Context())
	req.URL.Path = endpoint
	req.Body = io.NopCloser(bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 {
		fail()
		return
	}
	if message.Method == "tools/list" {
		var entries []struct {
			Name    string `json:"name"`
			Service string `json:"service"`
		}
		if json.Unmarshal(rec.Body.Bytes(), &entries) != nil {
			fail()
			return
		}
		tools := make([]any, 0, len(entries))
		for _, entry := range entries {
			description := "Read an explicitly authorized " + entry.Service + " resource"
			required := []string{"resource"}
			if entry.Name == "plane.work_item" || entry.Name == "gitlab.merge_request" || entry.Name == "affine.document" {
				required = append(required, "item")
			}
			if entry.Name == "n8n.run" {
				description = "Run an approved n8n workflow; exact arguments require separate one-use human confirmation and may change external systems"
				required = append(required, "payload")
			}
			tools = append(tools, map[string]any{"name": entry.Name, "description": description, "annotations": map[string]any{"readOnlyHint": entry.Name != "n8n.run", "destructiveHint": entry.Name == "n8n.run"}, "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"resource": map[string]string{"type": "string"}, "item": map[string]string{"type": "string"}, "payload": map[string]string{"type": "object"}}, "required": required, "additionalProperties": false}})
		}
		send(map[string]any{"tools": tools})
		return
	}
	send(map[string]any{"content": []map[string]string{{"type": "text", "text": rec.Body.String()}}})
}
