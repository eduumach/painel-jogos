package mrpack

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"painel-jogos/internal/modrinth"
	"painel-jogos/internal/store"
)

func fakeModrinth(t *testing.T) (*modrinth.Client, func()) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug := strings.Split(strings.TrimPrefix(r.URL.Path, "/project/"), "/")[0]
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]map[string]any{{
			"id": "v1", "version_number": "1.0.0", "loaders": []string{"fabric"},
			"game_versions": []string{"1.21.4"},
			"files": []map[string]any{{
				"url":      "https://cdn.modrinth.com/" + slug + ".jar",
				"filename": slug + ".jar",
				"hashes":   map[string]string{"sha1": "aaa" + slug, "sha512": "bbb" + slug},
				"size":     1234, "primary": true,
			}},
		}})
	}))
	c := modrinth.New()
	modrinth.SetBaseForTest(c, srv.URL)
	return c, srv.Close
}

func readIndex(t *testing.T, data []byte) map[string]any {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name != "modrinth.index.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		var idx map[string]any
		if err := json.NewDecoder(rc).Decode(&idx); err != nil {
			t.Fatal(err)
		}
		return idx
	}
	t.Fatal("o zip não tem modrinth.index.json")
	return nil
}

// TestBuildLeavesServerOnlyModsOut is the rule that keeps the pack from
// breaking the player's game: what the client cannot run must not ship.
func TestBuildLeavesServerOnlyModsOut(t *testing.T) {
	mr, stop := fakeModrinth(t)
	defer stop()

	mods := []store.Mod{
		{Slug: "fabric-api", ClientSide: "optional", ServerSide: "optional", ProjectType: "mod"},
		{Slug: "sodium", ClientSide: "required", ServerSide: "unsupported", ProjectType: "mod"},
		{Slug: "ledger", ClientSide: "unsupported", ServerSide: "required", ProjectType: "mod"},
		{Slug: "essentials", ClientSide: "unsupported", ServerSide: "required", ProjectType: "plugin"},
		{Slug: "jei-cf", ClientSide: "required", ServerSide: "optional", ProjectType: "mod",
			Source: store.SourceCurseForge},
	}

	res, err := Build(context.Background(), mr, "Lab", "fabric", "1.21.4", mods)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(res.Included, ","); got != "fabric-api,sodium" {
		t.Fatalf("entraram no pack: %q, queria fabric-api,sodium", got)
	}
	for _, slug := range []string{"ledger", "essentials", "jei-cf"} {
		if _, skipped := res.Skipped[slug]; !skipped {
			t.Errorf("%s devia ter ficado de fora", slug)
		}
	}

	idx := readIndex(t, res.Zip)
	files := idx["files"].([]any)
	if len(files) != 2 {
		t.Fatalf("%d arquivos no índice, queria 2", len(files))
	}
	first := files[0].(map[string]any)
	if first["path"] != "mods/fabric-api.jar" {
		t.Errorf("path: %v", first["path"])
	}
	hashes := first["hashes"].(map[string]any)
	if hashes["sha1"] != "aaafabric-api" || hashes["sha512"] != "bbbfabric-api" {
		t.Errorf("hashes: %v", hashes)
	}
	env := first["env"].(map[string]any)
	if env["client"] != "optional" || env["server"] != "optional" {
		t.Errorf("env: %v", env)
	}
	deps := idx["dependencies"].(map[string]any)
	if deps["minecraft"] != "1.21.4" {
		t.Errorf("dependencies: %v", deps)
	}
	if v, ok := deps["fabric-loader"]; ok && v == "" {
		t.Error("fabric-loader entrou vazio no índice")
	}
}

func TestBuildRefusesPluginLoader(t *testing.T) {
	mr, stop := fakeModrinth(t)
	defer stop()
	_, err := Build(context.Background(), mr, "Lab", "paper", "1.21.4", nil)
	if err == nil {
		t.Fatal("pack de cliente para Paper não faz sentido e devia falhar")
	}
}

func TestBuildNeedsGameVersion(t *testing.T) {
	mr, stop := fakeModrinth(t)
	defer stop()
	if _, err := Build(context.Background(), mr, "Lab", "fabric", "", nil); err == nil {
		t.Fatal("sem versão do jogo devia falhar")
	}
}
