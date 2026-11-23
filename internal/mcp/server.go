package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"painel-jogos/internal/store"
)

const protocolVersion = "2025-06-18"

type Panel interface {
	ListServers(ctx context.Context) (any, error)
	ServerStatus(ctx context.Context, id string) (any, error)
	StartServer(ctx context.Context, id, reason string) error
	StopServer(ctx context.Context, id, reason string) error
	SearchMods(ctx context.Context, id, query string, limit int) (any, error)
	ListMods(ctx context.Context, id string) (any, error)
	AddMod(ctx context.Context, id, slug string) (any, error)
	RemoveMod(ctx context.Context, id, slug string) error
	ApplyMods(ctx context.Context, id string) (any, error)
	SetAllowBeta(ctx context.Context, id string, allow bool) error
	ExportPack(ctx context.Context, id string) (any, error)
	SandboxOf(id string) (Sandbox, error)
	Rcon(ctx context.Context, id, command string) (string, error)
	ReadLogs(ctx context.Context, id string, lines int) ([]string, error)
}

type Authorizer func(r *http.Request) (scope string, ok bool)

type Server struct {
	panel Panel
	auth  Authorizer
	name  string
	ver   string
}

func New(panel Panel, auth Authorizer, name, version string) *Server {
	return &Server{panel: panel, auth: auth, name: name, ver: version}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
			"error": "o MCP deste painel só aceita POST (HTTP streamable sem canal de servidor)",
		})
		return
	}
	scope, ok := s.auth(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Bearer realm="painel-jogos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": "token ausente ou inválido: mande Authorization: Bearer <token>",
		})
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "JSON inválido"},
		})
		return
	}

	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	result, rerr := s.dispatch(r.Context(), scope, req)
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	if rerr != nil {
		resp.Error = rerr
	} else {
		resp.Result = result
	}
	w.Header().Set("MCP-Protocol-Version", protocolVersion)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) dispatch(ctx context.Context, scope string, req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": s.name, "version": s.ver},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolSchemas()}, nil
	case "tools/call":
		return s.callTool(ctx, scope, req.Params)
	default:
		return nil, &rpcError{Code: -32601, Message: "método desconhecido: " + req.Method}
	}
}

type callParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

func (s *Server) callTool(ctx context.Context, scope string, raw json.RawMessage) (any, *rpcError) {
	var p callParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, &rpcError{Code: -32602, Message: "parâmetros inválidos"}
	}
	tool, found := toolByName(p.Name)
	if !found {
		return nil, &rpcError{Code: -32602, Message: "ferramenta desconhecida: " + p.Name}
	}
	if !store.ScopeCovers(scope, tool.Scope) {
		return toolError(fmt.Sprintf(
			"este token tem escopo %q e %q pede %q", scope, tool.Name, tool.Scope)), nil
	}
	out, err := tool.Run(ctx, s.panel, p.Arguments)
	if err != nil {
		return toolError(err.Error()), nil
	}
	return toolText(out), nil
}

func toolText(v any) map[string]any {
	var text string
	switch t := v.(type) {
	case string:
		text = t
	default:
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			text = fmt.Sprint(v)
		} else {
			text = string(b)
		}
	}
	return map[string]any{
		"content": []any{map[string]any{"type": "text", "text": text}},
	}
}

func toolError(msg string) map[string]any {
	return map[string]any{
		"isError": true,
		"content": []any{map[string]any{"type": "text", "text": msg}},
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func argString(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func argInt(args map[string]any, key string, fallback int) int {
	v, ok := args[key]
	if !ok {
		return fallback
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return fallback
}
