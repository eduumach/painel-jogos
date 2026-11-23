package manager

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"painel-jogos/internal/curseforge"
	"painel-jogos/internal/model"
	"painel-jogos/internal/modrinth"
	"painel-jogos/internal/store"
)

const (
	envModrinthProjects = "MODRINTH_PROJECTS"
	envModrinthDeps     = "MODRINTH_DOWNLOAD_DEPENDENCIES"
	envModrinthModpack  = "MODRINTH_MODPACK"
	envServerType       = "TYPE"
	envGameVersion      = "VERSION"
)

type Loader struct {
	ID          string `json:"id"`
	ProjectType string `json:"project_type"`
	Label       string `json:"label"`
	ClientNeeds bool   `json:"client_needs"`
}

var loaders = map[string]Loader{
	"FABRIC":   {ID: "fabric", ProjectType: "mod", Label: "Fabric", ClientNeeds: true},
	"FORGE":    {ID: "forge", ProjectType: "mod", Label: "Forge", ClientNeeds: true},
	"NEOFORGE": {ID: "neoforge", ProjectType: "mod", Label: "NeoForge", ClientNeeds: true},
	"QUILT":    {ID: "quilt", ProjectType: "mod", Label: "Quilt", ClientNeeds: true},
	"PAPER":    {ID: "paper", ProjectType: "plugin", Label: "Paper", ClientNeeds: false},
	"SPIGOT":   {ID: "spigot", ProjectType: "plugin", Label: "Spigot", ClientNeeds: false},
	"PURPUR":   {ID: "purpur", ProjectType: "plugin", Label: "Purpur", ClientNeeds: false},
}

type ModSetup struct {
	Loader       Loader `json:"loader"`
	GameVersion  string `json:"game_version"`
	SupportsMods bool   `json:"supports_mods"`
	ServerType   string `json:"server_type"`
	Modpack      string `json:"modpack"`
	AllowBeta    bool   `json:"allow_beta"`
}

func (g *Manager) ModSetup(id string) (ModSetup, bool) {
	cfg, ok := g.Config(id)
	if !ok {
		return ModSetup{}, false
	}
	serverType := strings.ToUpper(strings.TrimSpace(cfg.Env[envServerType]))
	if serverType == "" {
		serverType = "VANILLA"
	}
	setup := ModSetup{
		ServerType:  serverType,
		GameVersion: cfg.Env[envGameVersion],
		Modpack:     cfg.Env[envModrinthModpack],
	}
	setup.AllowBeta = strings.EqualFold(cfg.Env[envAllowedVersion], "beta")
	if l, found := loaders[serverType]; found {
		setup.Loader = l
		setup.SupportsMods = true
	}
	return setup, true
}

func (g *Manager) Mods(id string) ([]store.Mod, error) {
	if g.find(id) == nil {
		return nil, fmt.Errorf("servidor %q não existe", id)
	}
	mods, err := g.st.Mods(id)
	if err != nil {
		return nil, err
	}
	if mods == nil {
		mods = []store.Mod{}
	}
	return mods, nil
}

func (g *Manager) SearchMods(ctx context.Context, id, query string, limit int) ([]modrinth.Project, error) {
	setup, ok := g.ModSetup(id)
	if !ok {
		return nil, fmt.Errorf("servidor %q não existe", id)
	}
	if !setup.SupportsMods {
		return nil, fmt.Errorf("o tipo %q não aceita mod: troque para FABRIC, FORGE, NEOFORGE ou PAPER", setup.ServerType)
	}
	return g.mr.Search(ctx, query, setup.Loader.ProjectType, setup.Loader.ID, setup.GameVersion, limit)
}

func (g *Manager) AddMod(ctx context.Context, id, slug string) (store.Mod, error) {
	setup, ok := g.ModSetup(id)
	if !ok {
		return store.Mod{}, fmt.Errorf("servidor %q não existe", id)
	}
	if !setup.SupportsMods {
		return store.Mod{}, fmt.Errorf("o tipo %q não aceita mod", setup.ServerType)
	}
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return store.Mod{}, fmt.Errorf("informe o mod")
	}

	project, err := g.mr.Project(ctx, slug)
	if err != nil {
		return store.Mod{}, err
	}
	if _, err := g.mr.LatestVersion(ctx, project.Slug, setup.Loader.ID, setup.GameVersion); err != nil {
		return store.Mod{}, fmt.Errorf("%s não tem versão para %s %s — escolha outro mod ou mude a versão do servidor",
			project.Title, setup.Loader.Label, setup.GameVersion)
	}

	mod := store.Mod{
		ServerID: id, Slug: project.Slug, Title: project.Title, Summary: project.Description,
		ProjectType: project.ProjectType, ClientSide: project.ClientSide,
		ServerSide: project.ServerSide, IconURL: project.IconURL,
	}
	if err := g.st.AddMod(mod); err != nil {
		return store.Mod{}, err
	}
	_ = g.st.LogEvent(id, "mod_added", project.Title+" ("+project.Slug+")")
	g.notify()
	return mod, nil
}

func (g *Manager) RemoveMod(ctx context.Context, id, slug string) error {
	if g.find(id) == nil {
		return fmt.Errorf("servidor %q não existe", id)
	}
	removed, err := g.st.RemoveMod(id, slug)
	if err != nil {
		return err
	}
	if !removed {
		return fmt.Errorf("o mod %q não está na lista deste servidor", slug)
	}
	_ = g.st.LogEvent(id, "mod_removed", slug)
	g.notify()
	return nil
}

func (g *Manager) SetModpack(ctx context.Context, id, pack string) error {
	pack = strings.TrimSpace(pack)
	_, _, err := g.EditServer(ctx, id, func(s *model.Server) error {
		if pack == "" {
			delete(s.Env, envModrinthModpack)
			if strings.EqualFold(s.Env[envServerType], "MODRINTH") {
				s.Env[envServerType] = "VANILLA"
			}
			return nil
		}
		s.Env[envServerType] = "MODRINTH"
		s.Env[envModrinthModpack] = pack
		return nil
	})
	if err != nil {
		return err
	}
	_ = g.st.LogEvent(id, "modpack_set", pack)
	return nil
}

type ApplyOutcome struct {
	ServerID    string   `json:"server_id"`
	Mods        []string `json:"mods"`
	Restarted   bool     `json:"restarted"`
	Running     bool     `json:"running"`
	LeftStopped bool     `json:"left_stopped"`
	Failed      bool     `json:"failed"`
	ExitCode    int      `json:"exit_code,omitempty"`
	Failure     *Failure `json:"failure,omitempty"`
	Message     string   `json:"message"`
}

// SetAllowBeta is the way out of a dependency that only ships beta builds,
// which otherwise aborts the whole download and leaves the server dead.
func (g *Manager) SetAllowBeta(ctx context.Context, id string, allow bool) error {
	_, _, err := g.EditServer(ctx, id, func(s *model.Server) error {
		if allow {
			s.Env[envAllowedVersion] = "beta"
		} else {
			delete(s.Env, envAllowedVersion)
		}
		return nil
	})
	if err != nil {
		return err
	}
	what := "passou a aceitar versões beta de mod"
	if !allow {
		what = "voltou a aceitar só versões release de mod"
	}
	_ = g.st.LogEvent(id, "mods_version_type", what)
	return nil
}

func (g *Manager) modEnv(id string) (map[string]string, []string, error) {
	mods, err := g.Mods(id)
	if err != nil {
		return nil, nil, err
	}
	var modrinthSlugs, curseSlugs []string
	for _, m := range mods {
		if m.Source == store.SourceCurseForge {
			curseSlugs = append(curseSlugs, m.Slug)
			continue
		}
		modrinthSlugs = append(modrinthSlugs, m.Slug)
	}
	sort.Strings(modrinthSlugs)
	sort.Strings(curseSlugs)
	if len(curseSlugs) > 0 && g.curseForgeKey() == "" {
		return nil, nil, fmt.Errorf("tem mod do CurseForge na lista, mas falta a chave de API: ponha a sua em Configurações")
	}

	all := append(append([]string{}, modrinthSlugs...), curseSlugs...)
	env := map[string]string{
		envModrinthProjects: strings.Join(modrinthSlugs, ","),
		envCurseForgeFiles:  strings.Join(curseSlugs, ","),
		envModrinthDeps:     "required",
		// Without this a failed download leaves half-written jars behind, and
		// the next apply stacks a second copy of the same mod on top.
		envRemoveOldMods:    "TRUE",
		envRemoveOldInclude: "*.jar",
	}
	if len(curseSlugs) > 0 {
		env[envCurseForgeKey] = g.curseForgeKey()
	}
	if len(all) == 0 {
		env[envModrinthDeps] = ""
		env[envRemoveOldMods] = ""
		env[envRemoveOldInclude] = ""
	}
	return env, all, nil
}

// ApplyMods runs the whole apply in the background: the HTTP call should not
// hang for the minutes a modpack takes. Progress shows up as the action on
// the server, and a failure as its error.
func (g *Manager) ApplyMods(ctx context.Context, id string) error {
	if _, err := g.Mods(id); err != nil {
		return err
	}
	if s := g.find(id); s == nil || s.cfg.Demo.Active {
		return fmt.Errorf("servidor %q não aceita aplicar mods", id)
	}
	go func() {
		if _, err := g.ApplyModsAndWait(context.WithoutCancel(ctx), id); err != nil {
			slog.Error("aplicar mods falhou", "server", id, "error", err)
		}
	}()
	return nil
}

// ApplyModsAndWait does the same thing but waits for the end, which is what
// the MCP needs: writing the list is useless if nobody says whether the
// server came back.
func (g *Manager) ApplyModsAndWait(ctx context.Context, id string) (ApplyOutcome, error) {
	out := ApplyOutcome{ServerID: id}

	env, slugs, err := g.modEnv(id)
	if err != nil {
		return out, err
	}
	out.Mods = slugs

	if _, _, err := g.EditServer(ctx, id, func(s *model.Server) error {
		for k, v := range env {
			if v == "" {
				delete(s.Env, k)
				continue
			}
			s.Env[k] = v
		}
		return nil
	}); err != nil {
		return out, err
	}

	s, err := g.beginAction(id)
	if err != nil {
		return out, err
	}
	defer s.opMu.Unlock()
	defer g.setAction(s, "")

	s.mu.RLock()
	cfg, tpl := s.cfg, s.tpl
	wasUp := s.state == Running || s.state == Starting
	s.mu.RUnlock()

	reason := fmt.Sprintf("aplicando %d mod(s)", len(slugs))
	if len(slugs) == 0 {
		reason = "removendo todos os mods"
	}
	slog.Info("aplicando mods", "server", id, "mods", slugs, "was_up", wasUp)
	_ = g.st.LogEvent(id, "mods_applied", reason+": "+strings.Join(slugs, ","))

	g.setAction(s, "applying")
	g.beginPhases(s)
	closed, _ := g.st.CloseAllSessions(id, time.Now(), "container recriado: "+reason)
	if err := g.dk.Recreate(ctx, tpl.Spec(cfg, g.op.Network), stopTimeoutSeconds); err != nil {
		g.failed(s, "aplicar mods", err)
		return out, err
	}
	detail := reason + " — a pasta de dados foi preservada: " + cfg.DataDir
	if closed > 0 {
		detail = fmt.Sprintf("%s (%d sessão(ões) fechada(s))", detail, closed)
	}
	_ = g.st.LogEvent(id, "recreated", detail)

	s.mu.Lock()
	s.state = Stopped
	s.ip, s.players, s.memoryMB, s.emptySince, s.crash = "", nil, 0, nil, ""
	s.mu.Unlock()

	if !wasUp {
		out.LeftStopped = true
		out.Message = "mods gravados. O servidor estava dormindo e continua dormindo: " +
			"os mods são baixados na primeira vez que ele ligar."
		g.notify()
		return out, nil
	}

	out.Restarted = true
	g.setAction(s, "starting")
	if err := g.dk.Start(ctx, cfg.ContainerName()); err != nil {
		g.failed(s, "aplicar mods", err)
		return out, err
	}
	s.mu.Lock()
	s.state = Starting
	s.mu.Unlock()
	_ = g.st.LogEvent(id, "started", "voltando depois de aplicar mods")
	g.notify()

	return g.waitAfterApply(ctx, s, out)
}

// waitAfterApply is the part that was missing: a server that dies while
// downloading mods used to just look asleep.
func (g *Manager) waitAfterApply(ctx context.Context, s *serverState, out ApplyOutcome) (ApplyOutcome, error) {
	id := out.ServerID
	deadline := time.Now().Add(modApplyTimeout)
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()

	for {
		state, err := g.dk.Inspect(ctx, s.cfg.ContainerName())
		if err != nil {
			return out, err
		}
		switch {
		case !state.Running && state.Exists && state.ExitCode != 0:
			return g.reportApplyFailure(ctx, s, out, state.ExitCode)
		case state.Running:
			s.mu.RLock()
			cfg, drv := s.cfg, s.drv
			s.mu.RUnlock()
			if drv.Ready(ctx, state.IP, cfg) == nil {
				s.mu.Lock()
				s.state = Running
				s.ip = state.IP
				s.mu.Unlock()
				out.Running = true
				out.Message = fmt.Sprintf("%d mod(s) aplicados e o servidor voltou ao ar", len(out.Mods))
				_ = g.st.LogEvent(id, "ready", "servidor aceitando jogadores")
				g.notify()
				return out, nil
			}
		}
		if time.Now().After(deadline) {
			out.Message = "os mods foram gravados, mas o servidor não respondeu no tempo esperado — veja os logs"
			g.notify()
			return out, nil
		}
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case <-tick.C:
		}
	}
}

func (g *Manager) reportApplyFailure(ctx context.Context, s *serverState, out ApplyOutcome, exitCode int) (ApplyOutcome, error) {
	id := out.ServerID
	lines, _ := g.dk.Logs(ctx, s.cfg.ContainerName(), 200)
	failure, found := ExplainFailure(lines)
	if !found {
		failure = Failure{Summary: fmt.Sprintf("o container saiu com código %d ao preparar os mods", exitCode)}
	}

	out.Failed = true
	out.ExitCode = exitCode
	out.Failure = &failure
	out.Message = failure.Summary

	s.mu.Lock()
	s.state = Stopped
	s.crash = failure.Summary
	s.mu.Unlock()

	detail := failure.Summary
	if failure.Hint != "" {
		detail += " — " + failure.Hint
	}
	_ = g.st.LogEvent(id, "mods_failed", detail)
	slog.Error("aplicar mods: o servidor morreu", "server", id, "exit", exitCode, "why", failure.Summary)
	g.notify()
	return out, nil
}

const (
	envCurseForgeFiles  = "CURSEFORGE_FILES"
	envCurseForgeKey    = "CF_API_KEY"
	envRemoveOldMods    = "REMOVE_OLD_MODS"
	envRemoveOldInclude = "REMOVE_OLD_MODS_INCLUDE"
	envAllowedVersion   = "MODRINTH_ALLOWED_VERSION_TYPE"
)

func (g *Manager) curseForgeKey() string {
	v, _, err := g.st.Setting(store.KeyCurseForgeAPIKey)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

func (g *Manager) CurseForgeConfigured() bool { return g.curseForgeKey() != "" }

func (g *Manager) SetCurseForgeKey(key string) error {
	key = strings.TrimSpace(key)
	if err := g.st.SetSetting(store.KeyCurseForgeAPIKey, key); err != nil {
		return err
	}
	what := "chave do CurseForge definida"
	if key == "" {
		what = "chave do CurseForge removida"
	}
	_ = g.st.LogEvent("", "curseforge_key", what)
	return nil
}

func (g *Manager) SearchCurseForge(ctx context.Context, id, query string, limit int) ([]curseforge.Project, error) {
	setup, ok := g.ModSetup(id)
	if !ok {
		return nil, fmt.Errorf("servidor %q não existe", id)
	}
	if !setup.SupportsMods {
		return nil, fmt.Errorf("o tipo %q não aceita mod", setup.ServerType)
	}
	return g.cf.Search(ctx, g.curseForgeKey(), query,
		setup.Loader.ProjectType, setup.Loader.ID, setup.GameVersion, limit)
}

func (g *Manager) AddCurseForgeMod(ctx context.Context, id, slug string) (store.Mod, error) {
	setup, ok := g.ModSetup(id)
	if !ok {
		return store.Mod{}, fmt.Errorf("servidor %q não existe", id)
	}
	if !setup.SupportsMods {
		return store.Mod{}, fmt.Errorf("o tipo %q não aceita mod", setup.ServerType)
	}
	project, err := g.cf.Project(ctx, g.curseForgeKey(), strings.TrimSpace(slug))
	if err != nil {
		return store.Mod{}, err
	}
	mod := store.Mod{
		ServerID: id, Slug: project.Slug, Title: project.Title, Summary: project.Description,
		ProjectType: project.ProjectType, IconURL: project.IconURL,
		Source: store.SourceCurseForge,
	}
	if err := g.st.AddMod(mod); err != nil {
		return store.Mod{}, err
	}
	_ = g.st.LogEvent(id, "mod_added", project.Title+" ("+project.Slug+", CurseForge)")
	g.notify()
	return mod, nil
}
