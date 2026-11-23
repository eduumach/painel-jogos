package web

import (
	"context"
	"fmt"
	"net/http"

	"painel-jogos/internal/mcp"
	"painel-jogos/internal/mrpack"
	"painel-jogos/internal/store"
)

type mcpPanel struct{ s *Server }

func (p mcpPanel) ListServers(ctx context.Context) (any, error) {
	return p.s.g.View(), nil
}

func (p mcpPanel) ServerStatus(ctx context.Context, id string) (any, error) {
	v, ok := p.s.g.ViewOf(id)
	if !ok {
		return nil, fmt.Errorf("servidor %q não existe", id)
	}
	setup, _ := p.s.g.ModSetup(id)
	mods, _ := p.s.g.Mods(id)
	return map[string]any{"server": v, "mods_setup": setup, "mods": mods}, nil
}

func (p mcpPanel) StartServer(ctx context.Context, id, reason string) error {
	return p.s.g.StartServer(ctx, id, reason)
}

func (p mcpPanel) StopServer(ctx context.Context, id, reason string) error {
	return p.s.g.StopServer(ctx, id, reason)
}

func (p mcpPanel) SearchMods(ctx context.Context, id, query string, limit int) (any, error) {
	return p.s.g.SearchMods(ctx, id, query, limit)
}

func (p mcpPanel) ListMods(ctx context.Context, id string) (any, error) {
	return p.s.g.Mods(id)
}

func (p mcpPanel) AddMod(ctx context.Context, id, slug string) (any, error) {
	return p.s.g.AddMod(ctx, id, slug)
}

func (p mcpPanel) RemoveMod(ctx context.Context, id, slug string) error {
	return p.s.g.RemoveMod(ctx, id, slug)
}

func (p mcpPanel) ApplyMods(ctx context.Context, id string) (any, error) {
	return p.s.g.ApplyModsAndWait(ctx, id)
}

func (p mcpPanel) SetAllowBeta(ctx context.Context, id string, allow bool) error {
	return p.s.g.SetAllowBeta(ctx, id, allow)
}

func (p mcpPanel) ExportPack(ctx context.Context, id string) (any, error) {
	cfg, ok := p.s.g.Config(id)
	if !ok {
		return nil, fmt.Errorf("servidor %q não existe", id)
	}
	setup, _ := p.s.g.ModSetup(id)
	mods, err := p.s.g.Mods(id)
	if err != nil {
		return nil, err
	}
	res, err := mrpack.Build(ctx, p.s.g.Modrinth(), cfg.Name, setup.Loader.ID, setup.GameVersion, mods)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"filename":   res.Filename,
		"size_bytes": len(res.Zip),
		"included":   res.Included,
		"skipped":    res.Skipped,
		"warning":    res.Warning,
		"download":   fmt.Sprintf("/api/servers/%s/mrpack", id),
	}, nil
}

func (p mcpPanel) SandboxOf(id string) (mcp.Sandbox, error) {
	cfg, ok := p.s.g.Config(id)
	if !ok {
		return mcp.Sandbox{}, fmt.Errorf("servidor %q não existe", id)
	}
	return mcp.Sandbox{DataDir: cfg.DataDir, LevelName: cfg.Env["LEVEL"]}, nil
}

func (p mcpPanel) Rcon(ctx context.Context, id, command string) (string, error) {
	return p.s.g.Rcon(ctx, id, command)
}

func (p mcpPanel) ReadLogs(ctx context.Context, id string, lines int) ([]string, error) {
	return p.s.g.Logs(ctx, id, lines)
}

// mcpScope maps the request to the scope its token carries. A browser cookie
// is a full admin session; anything else has to present a token.
func (s *Server) mcpScope(r *http.Request) (string, bool) {
	if !s.configured() {
		return "", false
	}
	if s.authenticated(r) {
		return store.ScopeAdmin, true
	}
	if tok, ok := s.tokenFromRequest(r); ok {
		return tok.Scope, true
	}
	return "", false
}
