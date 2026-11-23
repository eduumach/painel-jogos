package manager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/options"
	"painel-jogos/internal/store"
)

func testManager(t *testing.T) (*Manager, options.Options) {
	t.Helper()
	base := os.Getenv("PANEL_TEST_DIR")
	if base == "" {
		t.Skip("defina PANEL_TEST_DIR com um caminho visível pelo daemon do Docker (use `make test`)")
	}
	dk, err := dockersvc.New()
	if err != nil {
		t.Skip("sem cliente docker:", err)
	}
	t.Cleanup(func() { dk.Close() })

	opts := options.Defaults()
	opts.Data = filepath.Join(base, "manager-"+t.Name())
	opts.Network = "painel-jogos-test"
	if err := os.RemoveAll(opts.Data); err != nil {
		t.Fatal(err)
	}
	if err := opts.Prepare(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(opts.Data) })

	st, err := store.Open(opts.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	g, err := New(opts, st, dk)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.ctx = ctx
	t.Cleanup(cancel)
	return g, opts
}

func answers(name, port string) map[string]string {
	return map[string]string{"name": name, "port": port, "whitelist": "Edu"}
}

// TestCreateRemoveCreateSamePort is the bug Edu hit: he removed a server and
// the panel refused to create another one on the same port.
func TestCreateRemoveCreateSamePort(t *testing.T) {
	g, _ := testManager(t)
	ctx := context.Background()

	first, err := g.CreateServer(ctx, "minecraft", "", answers("Servidor Um", "25566"), false)
	if err != nil {
		t.Fatalf("criar o primeiro: %v", err)
	}
	if first.ID != "servidor-um" || first.GamePort != 25566 {
		t.Fatalf("primeiro servidor: id=%q porta=%d", first.ID, first.GamePort)
	}
	if _, err := os.Stat(first.DataDir); err != nil {
		t.Fatalf("a pasta de dados não foi criada: %v", err)
	}

	keptDir, err := g.RemoveServer(ctx, first.ID)
	if err != nil {
		t.Fatalf("remover: %v", err)
	}
	if keptDir != first.DataDir {
		t.Errorf("a remoção devia devolver a pasta mantida: %q", keptDir)
	}
	if _, err := os.Stat(keptDir); err != nil {
		t.Errorf("o painel apagou a pasta de dados, e não devia: %v", err)
	}

	// Mesma porta, logo depois de remover.
	second, err := g.CreateServer(ctx, "minecraft", "", answers("Servidor Dois", "25566"), false)
	if err != nil {
		t.Fatalf("criar na mesma porta depois de remover: %v", err)
	}
	if second.GamePort != 25566 {
		t.Errorf("porta do segundo: %d", second.GamePort)
	}
	if len(g.View()) != 1 {
		t.Errorf("devia haver só um servidor cadastrado: %d", len(g.View()))
	}
}

// TestCreateRefusesPortOfAnotherServerByName checks the refusal is legitimate
// and says WHICH server holds the port.
func TestCreateRefusesPortOfAnotherServerByName(t *testing.T) {
	g, _ := testManager(t)
	ctx := context.Background()

	if _, err := g.CreateServer(ctx, "minecraft", "", answers("Servidor da Galera", "25566"), false); err != nil {
		t.Fatal(err)
	}
	_, err := g.CreateServer(ctx, "minecraft", "", answers("Outro Servidor", "25566"), false)
	if err == nil {
		t.Fatal("criar dois servidores na mesma porta devia falhar")
	}
	var taken *PortTakenError
	if !errors.As(err, &taken) {
		t.Fatalf("erro devia ser PortTakenError, veio %T: %v", err, err)
	}
	if taken.ServerName != "Servidor da Galera" {
		t.Errorf("a mensagem tem que nomear o servidor dono da porta, veio %q", taken.ServerName)
	}
	if taken.ServerID != "servidor-da-galera" || taken.Port != 25566 {
		t.Errorf("detalhes do conflito: %+v", taken)
	}
}

// TestCreateOverExistingWorldNeedsConsent proves the panel never writes over
// a leftover world silently, and that reusing it is a deliberate choice.
func TestCreateOverExistingWorldNeedsConsent(t *testing.T) {
	g, opts := testManager(t)
	ctx := context.Background()

	world := filepath.Join(opts.ServersDir(), "mundo-antigo")
	if err := os.MkdirAll(world, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(world, "level.dat")
	if err := os.WriteFile(marker, []byte("mundo precioso"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := g.CreateServer(ctx, "minecraft", "", answers("Mundo Antigo", "25566"), false)
	if err == nil {
		t.Fatal("criar sobre uma pasta com conteúdo devia pedir confirmação")
	}
	var exists *DataDirExistsError
	if !errors.As(err, &exists) {
		t.Fatalf("erro devia ser DataDirExistsError, veio %T: %v", err, err)
	}
	if exists.Dir != world || exists.Items != 1 {
		t.Errorf("detalhes: %+v", exists)
	}
	if b, rerr := os.ReadFile(marker); rerr != nil || string(b) != "mundo precioso" {
		t.Fatalf("o painel encostou no mundo: %v %q", rerr, b)
	}

	srv, err := g.CreateServer(ctx, "minecraft", "", answers("Mundo Antigo", "25566"), true)
	if err != nil {
		t.Fatalf("reaproveitar a pasta: %v", err)
	}
	if srv.DataDir != world {
		t.Errorf("pasta: %q", srv.DataDir)
	}
	if b, rerr := os.ReadFile(marker); rerr != nil || string(b) != "mundo precioso" {
		t.Fatalf("o mundo não sobreviveu à criação: %v %q", rerr, b)
	}
}

// TestCreateWithEmptyDirNeedsNoConsent: a folder that exists but is empty is
// the normal case and must not get in the way.
func TestCreateWithEmptyDirNeedsNoConsent(t *testing.T) {
	g, opts := testManager(t)
	ctx := context.Background()

	if err := os.MkdirAll(filepath.Join(opts.ServersDir(), "pasta-vazia"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := g.CreateServer(ctx, "minecraft", "", answers("Pasta Vazia", "25566"), false); err != nil {
		t.Fatalf("pasta vazia não devia atrapalhar: %v", err)
	}
}

func TestCreateRequiresNameAndWhitelist(t *testing.T) {
	g, _ := testManager(t)
	ctx := context.Background()

	if _, err := g.CreateServer(ctx, "minecraft", "", map[string]string{"whitelist": "Edu"}, false); err == nil {
		t.Error("sem nome devia falhar")
	}
	if _, err := g.CreateServer(ctx, "minecraft", "", map[string]string{"name": "Sem Lista"}, false); err == nil {
		t.Error("sem whitelist devia falhar")
	}
}

// TestModEnvCleansOldJars covers the duplicate-jar bug: a failed download
// left a truncated jar behind and the next apply stacked a second copy of
// the same mod next to it.
func TestModEnvCleansOldJars(t *testing.T) {
	g, _ := testManager(t)
	ctx := context.Background()

	srv, err := g.CreateServer(ctx, "minecraft", "", answers("Servidor Mods", "25566"), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Store().AddMod(store.Mod{ServerID: srv.ID, Slug: "lithium", Title: "Lithium"}); err != nil {
		t.Fatal(err)
	}

	env, slugs, err := g.modEnv(srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(slugs) != 1 || slugs[0] != "lithium" {
		t.Fatalf("slugs: %v", slugs)
	}
	if env["REMOVE_OLD_MODS"] != "TRUE" {
		t.Error("sem REMOVE_OLD_MODS a pasta mods/ acumula jar de aplicação antiga")
	}
	if env["REMOVE_OLD_MODS_INCLUDE"] != "*.jar" {
		t.Errorf("REMOVE_OLD_MODS_INCLUDE: %q", env["REMOVE_OLD_MODS_INCLUDE"])
	}
	if env["MODRINTH_PROJECTS"] != "lithium" {
		t.Errorf("MODRINTH_PROJECTS: %q", env["MODRINTH_PROJECTS"])
	}
	if env["MODRINTH_DOWNLOAD_DEPENDENCIES"] != "required" {
		t.Errorf("dependências: %q", env["MODRINTH_DOWNLOAD_DEPENDENCIES"])
	}

	// Tirar o último mod tem que limpar as variáveis, não deixar resto.
	if _, err := g.Store().RemoveMod(srv.ID, "lithium"); err != nil {
		t.Fatal(err)
	}
	env, slugs, err = g.modEnv(srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(slugs) != 0 {
		t.Fatalf("slugs: %v", slugs)
	}
	for _, k := range []string{"MODRINTH_PROJECTS", "CURSEFORGE_FILES", "MODRINTH_DOWNLOAD_DEPENDENCIES", "REMOVE_OLD_MODS"} {
		if env[k] != "" {
			t.Errorf("%s devia ficar vazio para ser apagado do container, veio %q", k, env[k])
		}
	}
}

func TestSetAllowBetaTogglesTheEnv(t *testing.T) {
	g, _ := testManager(t)
	ctx := context.Background()
	srv, err := g.CreateServer(ctx, "minecraft", "", answers("Beta", "25566"), false)
	if err != nil {
		t.Fatal(err)
	}
	if setup, _ := g.ModSetup(srv.ID); setup.AllowBeta {
		t.Error("por padrão o servidor não aceita beta")
	}
	if err := g.SetAllowBeta(ctx, srv.ID, true); err != nil {
		t.Fatal(err)
	}
	cfg, _ := g.Config(srv.ID)
	if cfg.Env["MODRINTH_ALLOWED_VERSION_TYPE"] != "beta" {
		t.Errorf("env: %v", cfg.Env)
	}
	if setup, _ := g.ModSetup(srv.ID); !setup.AllowBeta {
		t.Error("a tela não enxergou que o beta ficou ligado")
	}
	if err := g.SetAllowBeta(ctx, srv.ID, false); err != nil {
		t.Fatal(err)
	}
	cfg, _ = g.Config(srv.ID)
	if _, still := cfg.Env["MODRINTH_ALLOWED_VERSION_TYPE"]; still {
		t.Error("desligar tem que apagar a variável")
	}
}
