package mrpack

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"painel-jogos/internal/modrinth"
	"painel-jogos/internal/store"
)

type fileEnv struct {
	Client string `json:"client"`
	Server string `json:"server"`
}

type indexFile struct {
	Path      string            `json:"path"`
	Hashes    map[string]string `json:"hashes"`
	Env       *fileEnv          `json:"env,omitempty"`
	Downloads []string          `json:"downloads"`
	FileSize  int64             `json:"fileSize"`
}

type index struct {
	FormatVersion int               `json:"formatVersion"`
	Game          string            `json:"game"`
	VersionID     string            `json:"versionId"`
	Name          string            `json:"name"`
	Summary       string            `json:"summary,omitempty"`
	Files         []indexFile       `json:"files"`
	Dependencies  map[string]string `json:"dependencies"`
}

type Result struct {
	Zip      []byte
	Filename string
	Included []string
	Skipped  map[string]string
	Warning  string
}

// loaderDependency is the key the .mrpack format uses for each loader.
var loaderDependency = map[string]string{
	"fabric":   "fabric-loader",
	"quilt":    "quilt-loader",
	"forge":    "forge",
	"neoforge": "neoforge",
}

func side(value string) string {
	switch value {
	case "required", "optional", "unsupported":
		return value
	default:
		return "optional"
	}
}

// Build turns the server's mod list into a modpack the players can import.
// Mods the client does not run are left out on purpose: a server-only mod
// inside the pack breaks the import for whoever installs it.
func Build(ctx context.Context, mr *modrinth.Client, name, loader, gameVersion string, mods []store.Mod) (Result, error) {
	var res Result
	res.Skipped = map[string]string{}

	if gameVersion == "" {
		return res, fmt.Errorf("o servidor não tem a versão do Minecraft definida")
	}
	if loaderDependency[loader] == "" {
		return res, fmt.Errorf("o loader %q não gera pack de cliente (plugin roda só no servidor)", loader)
	}

	sort.Slice(mods, func(i, j int) bool { return mods[i].Slug < mods[j].Slug })

	var files []indexFile
	for _, m := range mods {
		if m.Source == store.SourceCurseForge {
			res.Skipped[m.Slug] = "do CurseForge: a licença deles não deixa redistribuir por link"
			continue
		}
		if !m.NeededOnClient() {
			res.Skipped[m.Slug] = "só servidor"
			continue
		}
		version, err := mr.LatestVersion(ctx, m.Slug, loader, gameVersion)
		if err != nil {
			res.Skipped[m.Slug] = "sem versão para " + loader + " " + gameVersion
			continue
		}
		file, ok := version.PrimaryFile()
		if !ok {
			res.Skipped[m.Slug] = "versão sem arquivo"
			continue
		}
		files = append(files, indexFile{
			Path:      "mods/" + file.Filename,
			Hashes:    map[string]string{"sha1": file.Hashes.SHA1, "sha512": file.Hashes.SHA512},
			Env:       &fileEnv{Client: side(m.ClientSide), Server: side(m.ServerSide)},
			Downloads: []string{file.URL},
			FileSize:  file.Size,
		})
		res.Included = append(res.Included, m.Slug)
	}

	deps := map[string]string{"minecraft": gameVersion}
	if loader == "fabric" {
		if v, err := latestFabricLoader(ctx); err == nil && v != "" {
			deps["fabric-loader"] = v
		} else {
			res.Warning = "não consegui descobrir a versão do Fabric Loader; o launcher vai pedir para escolher"
		}
	} else {
		res.Warning = "o pack não fixa a versão do " + loader +
			"; o launcher vai pedir para escolher na hora de importar"
	}

	idx := index{
		FormatVersion: 1,
		Game:          "minecraft",
		VersionID:     time.Now().Format("2006-01-02"),
		Name:          name,
		Summary:       "Mods do servidor " + name + " — gerado pelo painel-jogos",
		Files:         files,
		Dependencies:  deps,
	}

	body, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return res, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("modrinth.index.json")
	if err != nil {
		return res, err
	}
	if _, err := w.Write(body); err != nil {
		return res, err
	}
	if _, err := zw.Create("overrides/"); err != nil {
		return res, err
	}
	if err := zw.Close(); err != nil {
		return res, err
	}

	res.Zip = buf.Bytes()
	res.Filename = safeName(name) + "-" + gameVersion + ".mrpack"
	return res, nil
}

func safeName(name string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			sb.WriteRune('-')
		}
	}
	out := strings.Trim(sb.String(), "-")
	if out == "" {
		out = "modpack"
	}
	return out
}

type fabricLoaderEntry struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
}

func latestFabricLoader(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://meta.fabricmc.net/v2/versions/loader", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "painel-jogos/1.0")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fabric meta respondeu %d", resp.StatusCode)
	}
	var entries []fabricLoaderEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.Stable && e.Version != "" {
			return e.Version, nil
		}
	}
	if len(entries) > 0 && entries[0].Version != "" {
		return entries[0].Version, nil
	}
	return "", fmt.Errorf("fabric meta não devolveu versão")
}
