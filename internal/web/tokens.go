package web

import (
	"net/http"
	"strconv"
	"time"

	"painel-jogos/internal/store"
)

type tokenJSON struct {
	ID       int64  `json:"id"`
	Nome     string `json:"nome"`
	Prefixo  string `json:"prefixo"`
	Escopo   string `json:"escopo"`
	CriadoEm int64  `json:"criado_em"`
	UsadoEm  *int64 `json:"usado_em"`
	Revogado bool   `json:"revogado"`
}

func paraTokenJSON(t store.Token) tokenJSON {
	j := tokenJSON{
		ID: t.ID, Nome: t.Nome, Prefixo: t.Prefixo, Escopo: t.Escopo,
		CriadoEm: t.CriadoEm.Unix(), Revogado: t.Revogado,
	}
	if t.UsadoEm != nil {
		u := t.UsadoEm.Unix()
		j.UsadoEm = &u
	}
	return j
}

func (s *Servidor) getTokens(w http.ResponseWriter, r *http.Request) {
	ts, err := s.g.Store().Tokens()
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]tokenJSON, 0, len(ts))
	for _, t := range ts {
		out = append(out, paraTokenJSON(t))
	}
	responderJSON(w, http.StatusOK, map[string]any{
		"tokens":  out,
		"escopos": []string{store.EscopoLer, store.EscopoOperar, store.EscopoAdministrar},
	})
}

type pedidoToken struct {
	Nome   string `json:"nome"`
	Escopo string `json:"escopo"`
}

// postToken cria um token. O valor em claro volta UMA vez: depois disso só
// existe o hash no banco.
func (s *Servidor) postToken(w http.ResponseWriter, r *http.Request) {
	var p pedidoToken
	if err := lerCorpo(w, r, &p); err != nil {
		responderErro(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if p.Escopo == "" {
		p.Escopo = store.EscopoLer
	}
	t, claro, err := s.g.Store().CriarToken(p.Nome, p.Escopo)
	if err != nil {
		responderErro(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.g.Store().Evento("", "token_criado", t.Nome+" (escopo "+t.Escopo+")")
	responderJSON(w, http.StatusCreated, map[string]any{
		"token": paraTokenJSON(t),
		// Única vez que isso aparece.
		"valor": claro,
		"aviso": "guarde este valor agora: ele não aparece de novo",
	})
}

func (s *Servidor) deleteToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		responderErro(w, http.StatusBadRequest, "id inválido")
		return
	}
	if err := s.g.Store().RevogarToken(id); err != nil {
		responderErro(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.g.Store().Evento("", "token_revogado", "token "+strconv.FormatInt(id, 10))
	responderJSON(w, http.StatusOK, map[string]any{"ok": true, "em": time.Now().Unix()})
}
