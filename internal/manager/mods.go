package manager

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"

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

// ApplyMods writes the mod list into the container environment and recreates
// the container, which is the only moment environment changes take effect.
func (g *Manager) ApplyMods(ctx context.Context, id string) error {
	mods, err := g.Mods(id)
	if err != nil {
		return err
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
	list := strings.Join(modrinthSlugs, ",")
	curseList := strings.Join(curseSlugs, ",")

	if curseList != "" && g.curseForgeKey() == "" {
		return fmt.Errorf("tem mod do CurseForge na lista, mas falta a chave de API: ponha a sua em Configurações")
	}

	key := g.curseForgeKey()
	_, _, err = g.EditServer(ctx, id, func(s *model.Server) error {
		if list == "" {
			delete(s.Env, envModrinthProjects)
		} else {
			s.Env[envModrinthProjects] = list
		}
		if curseList == "" {
			delete(s.Env, envCurseForgeFiles)
			delete(s.Env, envCurseForgeKey)
		} else {
			s.Env[envCurseForgeFiles] = curseList
			s.Env[envCurseForgeKey] = key
		}
		if list == "" && curseList == "" {
			delete(s.Env, envModrinthDeps)
		} else {
			s.Env[envModrinthDeps] = "required"
		}
		return nil
	})
	if err != nil {
		return err
	}

	total := len(modrinthSlugs) + len(curseSlugs)
	reason := fmt.Sprintf("aplicando %d mod(s)", total)
	if total == 0 {
		reason = "removendo todos os mods"
	}
	slog.Info("aplicando mods", "server", id, "modrinth", modrinthSlugs, "curseforge", curseSlugs)
	_ = g.st.LogEvent(id, "mods_applied", reason+": "+strings.TrimSuffix(list+" "+curseList, " "))
	return g.RecreateServer(ctx, id, reason)
}

const envCurseForgeFiles = "CURSEFORGE_FILES"
const envCurseForgeKey = "CF_API_KEY"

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
