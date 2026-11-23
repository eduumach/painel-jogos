package web

import (
	"fmt"
	"net/http"
	"strings"

	"painel-jogos/internal/mrpack"
	"painel-jogos/internal/store"
)

// getMrpack hands the player a modpack they can import. It is the one route
// that also accepts the token in the query string: a download link a friend
// opens in the browser cannot carry an Authorization header. Only a token
// scoped to "pack" is worth sharing that way, and it is revocable.
func (s *Server) getMrpack(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cfg, ok := s.g.Config(id)
	if !ok {
		writeError(w, http.StatusNotFound, "servidor não encontrado")
		return
	}
	setup, _ := s.g.ModSetup(id)
	mods, err := s.g.Mods(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	res, err := mrpack.Build(r.Context(), s.g.Modrinth(), cfg.Name,
		setup.Loader.ID, setup.GameVersion, mods)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(res.Included) == 0 {
		writeError(w, http.StatusBadRequest,
			"nenhum mod deste servidor entra no pack do cliente (os que estão na lista rodam só no servidor)")
		return
	}

	w.Header().Set("Content-Type", "application/x-modrinth-modpack+zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+res.Filename+`"`)
	w.Header().Set("Content-Length", fmt.Sprint(len(res.Zip)))
	w.Header().Set("X-Pack-Included", strings.Join(res.Included, ","))
	w.Write(res.Zip)
}

// packShareLink mints a pack-scoped token and returns the URL a friend can
// open without an account on the panel.
func (s *Server) postPackLink(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cfg, ok := s.g.Config(id)
	if !ok {
		writeError(w, http.StatusNotFound, "servidor não encontrado")
		return
	}
	token, plain, err := s.g.Store().CreateToken("pack de "+cfg.Name, store.ScopePack)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.g.Store().LogEvent(id, "pack_link", "link de download criado ("+token.Prefix+"…)")
	writeJSON(w, http.StatusCreated, map[string]any{
		"url":     fmt.Sprintf("/api/servers/%s/mrpack?token=%s", id, plain),
		"token":   tokenToJSON(token),
		"warning": "qualquer um com este link baixa o pack; é revogável em Configurações",
	})
}
