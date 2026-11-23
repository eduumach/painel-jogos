package web

import (
	"net/http"
	"strconv"
	"time"

	"painel-jogos/internal/store"
)

type tokenJSON struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Prefix    string `json:"prefix"`
	Scope     string `json:"scope"`
	CreatedAt int64  `json:"created_at"`
	UsedAt    *int64 `json:"used_at"`
	Revoked   bool   `json:"revoked"`
}

func tokenToJSON(t store.Token) tokenJSON {
	j := tokenJSON{
		ID: t.ID, Name: t.Name, Prefix: t.Prefix, Scope: t.Scope,
		CreatedAt: t.CreatedAt.Unix(), Revoked: t.Revoked,
	}
	if t.UsedAt != nil {
		u := t.UsedAt.Unix()
		j.UsedAt = &u
	}
	return j
}

func (s *Server) getTokens(w http.ResponseWriter, r *http.Request) {
	ts, err := s.g.Store().Tokens()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]tokenJSON, 0, len(ts))
	for _, t := range ts {
		out = append(out, tokenToJSON(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tokens": out,
		"scopes": []string{store.ScopeRead, store.ScopeOperate, store.ScopeAdmin},
	})
}

type tokenRequest struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

func (s *Server) postToken(w http.ResponseWriter, r *http.Request) {
	var p tokenRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if p.Scope == "" {
		p.Scope = store.ScopeRead
	}
	t, claro, err := s.g.Store().CreateToken(p.Name, p.Scope)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.g.Store().LogEvent("", "token_criado", t.Name+" (escopo "+t.Scope+")")
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":   tokenToJSON(t),
		"value":   claro,
		"warning": "guarde este valor agora: ele não aparece de novo",
	})
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id inválido")
		return
	}
	if err := s.g.Store().RevokeToken(id); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.g.Store().LogEvent("", "token_revogado", "token "+strconv.FormatInt(id, 10))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "at": time.Now().Unix()})
}
