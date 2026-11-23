package web

import (
	"net/http"

	"painel-jogos/internal/store"
)

func (s *Server) getMods(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	setup, ok := s.g.ModSetup(id)
	if !ok {
		writeError(w, http.StatusNotFound, "servidor não encontrado")
		return
	}
	mods, err := s.g.Mods(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"setup": setup, "mods": mods})
}

func (s *Server) getModSearch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	query := r.URL.Query().Get("q")
	limit := intOrDefault(r.URL.Query().Get("limit"), 20)

	if r.URL.Query().Get("source") == store.SourceCurseForge {
		hits, err := s.g.SearchCurseForge(r.Context(), id, query, limit)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"results": hits, "source": store.SourceCurseForge})
		return
	}

	hits, err := s.g.SearchMods(r.Context(), id, query, limit)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": hits, "source": store.SourceModrinth})
}

type modRequest struct {
	Slug   string `json:"slug"`
	Source string `json:"source"`
}

func (s *Server) postMod(w http.ResponseWriter, r *http.Request) {
	var p modRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	add := s.g.AddMod
	if p.Source == store.SourceCurseForge {
		add = s.g.AddCurseForgeMod
	}
	mod, err := add(r.Context(), r.PathValue("id"), p.Slug)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, mod)
}

func (s *Server) deleteMod(w http.ResponseWriter, r *http.Request) {
	if err := s.g.RemoveMod(r.Context(), r.PathValue("id"), r.PathValue("slug")); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) postApplyMods(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.g.ApplyMods(r.Context(), id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	v, _ := s.g.ViewOf(id)
	writeJSON(w, http.StatusAccepted, v)
}

type allowBetaRequest struct {
	Allow bool `json:"allow"`
}

func (s *Server) postAllowBeta(w http.ResponseWriter, r *http.Request) {
	var p allowBetaRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	id := r.PathValue("id")
	if err := s.g.SetAllowBeta(r.Context(), id, p.Allow); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	setup, _ := s.g.ModSetup(id)
	writeJSON(w, http.StatusOK, map[string]any{"setup": setup})
}

type modpackRequest struct {
	Modpack string `json:"modpack"`
}

func (s *Server) postModpack(w http.ResponseWriter, r *http.Request) {
	var p modpackRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	id := r.PathValue("id")
	if err := s.g.SetModpack(r.Context(), id, p.Modpack); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	setup, _ := s.g.ModSetup(id)
	writeJSON(w, http.StatusOK, map[string]any{"setup": setup})
}

type curseForgeKeyRequest struct {
	APIKey string `json:"api_key"`
}

func (s *Server) getCurseForge(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"configured": s.g.CurseForgeConfigured()})
}

// postCurseForge stores the key. It is never read back: the screen only ever
// learns whether one is set.
func (s *Server) postCurseForge(w http.ResponseWriter, r *http.Request) {
	var p curseForgeKeyRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if err := s.g.SetCurseForgeKey(p.APIKey); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": s.g.CurseForgeConfigured()})
}
