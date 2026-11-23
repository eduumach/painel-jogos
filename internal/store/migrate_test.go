package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const legacySchema = `
CREATE TABLE ajustes (chave TEXT PRIMARY KEY, valor TEXT NOT NULL);

CREATE TABLE tokens (
  id INTEGER PRIMARY KEY AUTOINCREMENT, nome TEXT NOT NULL, prefixo TEXT NOT NULL,
  hash TEXT NOT NULL UNIQUE, escopo TEXT NOT NULL, criado_em INTEGER NOT NULL,
  usado_em INTEGER, revogado_em INTEGER);

CREATE TABLE servidores (
  id TEXT PRIMARY KEY, nome TEXT NOT NULL, template TEXT NOT NULL, imagem TEXT NOT NULL,
  pasta_dados TEXT NOT NULL, memoria TEXT NOT NULL, minutos_inatividade INTEGER NOT NULL,
  minutos_carencia INTEGER NOT NULL, sempre_ligado INTEGER NOT NULL DEFAULT 0,
  porta_jogo INTEGER NOT NULL DEFAULT 0, rcon_porta INTEGER NOT NULL DEFAULT 0,
  rcon_senha TEXT NOT NULL DEFAULT '', wake_on_connect INTEGER NOT NULL DEFAULT 0,
  motd_dormindo TEXT NOT NULL DEFAULT '', espera_login_seg INTEGER NOT NULL DEFAULT 25,
  whitelist TEXT NOT NULL DEFAULT '[]', env TEXT NOT NULL DEFAULT '{}',
  demo TEXT NOT NULL DEFAULT '{}', criado_em INTEGER NOT NULL);

CREATE TABLE sessoes (
  id INTEGER PRIMARY KEY AUTOINCREMENT, servidor_id TEXT NOT NULL, jogador TEXT NOT NULL,
  entrou_em INTEGER NOT NULL, saiu_em INTEGER, duracao_s INTEGER, fim_motivo TEXT);
CREATE INDEX idx_sessoes_abertas ON sessoes(servidor_id, jogador) WHERE saiu_em IS NULL;

CREATE TABLE eventos (
  id INTEGER PRIMARY KEY AUTOINCREMENT, servidor_id TEXT, tipo TEXT NOT NULL,
  detalhe TEXT, criado_em INTEGER NOT NULL);
`

// TestMigrationKeepsEverything builds a database exactly like the Portuguese
// version left behind and proves that opening it with the English schema
// loses nothing: rows, ids, timestamps, the demo blob and the enum values all
// survive.
func TestMigrationKeepsEverything(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legado.db")

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(legacySchema); err != nil {
		t.Fatal(err)
	}

	joined := time.Now().Add(-3 * time.Hour).Unix()
	left := time.Now().Add(-2 * time.Hour).Unix()
	created := time.Now().Add(-40 * 24 * time.Hour).Unix()

	seed := []struct {
		q    string
		args []any
	}{
		{`INSERT INTO ajustes (chave, valor) VALUES ('senha_hash', '$2a$10$abc')`, nil},
		{`INSERT INTO tokens (id, nome, prefixo, hash, escopo, criado_em)
		  VALUES (7, 'mcp', 'pj_abc', 'deadbeef', 'operar', ?)`, []any{created}},
		{`INSERT INTO servidores (id, nome, template, imagem, pasta_dados, memoria,
			minutos_inatividade, minutos_carencia, sempre_ligado, porta_jogo, rcon_porta,
			rcon_senha, wake_on_connect, motd_dormindo, espera_login_seg, whitelist, env,
			demo, criado_em)
		  VALUES ('mc-teste', 'Minecraft de Teste', 'minecraft', 'itzg/minecraft-server:latest',
			'/hd/jogos/painel/servidores/mc-teste', '2G', 10, 5, 0, 25565, 25575,
			's3gr3d0', 1, '§bDormindo', 25, '["Edu","Rafa"]',
			'{"VERSION":"1.21.4","TYPE":"VANILLA"}', '{}', ?)`, []any{created}},
		{`INSERT INTO servidores (id, nome, template, imagem, pasta_dados, memoria,
			minutos_inatividade, minutos_carencia, sempre_ligado, porta_jogo, rcon_porta,
			rcon_senha, wake_on_connect, motd_dormindo, espera_login_seg, whitelist, env,
			demo, criado_em)
		  VALUES ('demo-mc-galera', 'Minecraft da Galera', 'minecraft', 'itzg/minecraft-server:latest',
			'/demo', '4G', 15, 5, 0, 25567, 25575, 'demonstracao', 1, '§bDormindo', 25,
			'["Edu","Rafa","Bia"]', '{"VERSION":"1.21.4"}',
			'{"ativo":true,"estado":"no_ar","uptime_seg":7140,"mem_mb":3180}', ?)`, []any{created}},
		{`INSERT INTO sessoes (id, servidor_id, jogador, entrou_em, saiu_em, duracao_s, fim_motivo)
		  VALUES (1, 'demo-mc-galera', 'Edu', ?, ?, ?, 'saiu do jogo')`,
			[]any{joined, left, left - joined}},
		{`INSERT INTO sessoes (id, servidor_id, jogador, entrou_em)
		  VALUES (2, 'demo-mc-galera', 'Bia', ?)`, []any{joined}},
		{`INSERT INTO eventos (id, servidor_id, tipo, detalhe, criado_em)
		  VALUES (1, 'mc-teste', 'ligado', 'pedido pelo painel', ?)`, []any{joined}},
		{`INSERT INTO eventos (id, servidor_id, tipo, detalhe, criado_em)
		  VALUES (2, 'mc-teste', 'login_recusado', 'Herobrine de 1.2.3.4 — fora da whitelist', ?)`,
			[]any{joined}},
		{`INSERT INTO eventos (id, servidor_id, tipo, detalhe, criado_em)
		  VALUES (3, NULL, 'painel_configurado', 'senha definida', ?)`, []any{joined}},
	}
	for _, s := range seed {
		if _, err := db.Exec(s.q, s.args...); err != nil {
			t.Fatalf("montar banco legado: %v", err)
		}
	}
	db.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("abrir (e migrar) o banco legado: %v", err)
	}
	defer st.Close()

	hash, ok, err := st.Setting(KeyPasswordHash)
	if err != nil || !ok || hash != "$2a$10$abc" {
		t.Errorf("senha: %q ok=%v err=%v", hash, ok, err)
	}

	servers, err := st.Servers()
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 2 {
		t.Fatalf("%d servidores, queria 2", len(servers))
	}
	mc, found, err := st.Server("mc-teste")
	if err != nil || !found {
		t.Fatalf("mc-teste sumiu: %v", err)
	}
	if mc.Name != "Minecraft de Teste" || mc.Memory != "2G" || mc.GamePort != 25565 ||
		mc.RconPassword != "s3gr3d0" || !mc.WakeOnConnect || mc.IdleMinutes != 10 ||
		mc.GraceMinutes != 5 || mc.LoginWaitSeconds != 25 ||
		mc.DataDir != "/hd/jogos/painel/servidores/mc-teste" {
		t.Errorf("campos do servidor se perderam: %+v", mc)
	}
	if len(mc.Whitelist) != 2 || mc.Whitelist[0] != "Edu" || mc.Whitelist[1] != "Rafa" {
		t.Errorf("whitelist: %v", mc.Whitelist)
	}
	if mc.Env["VERSION"] != "1.21.4" || mc.Env["TYPE"] != "VANILLA" {
		t.Errorf("env: %v", mc.Env)
	}
	if mc.CreatedAt.Unix() != created {
		t.Errorf("criado_em: %v", mc.CreatedAt)
	}

	demo, _, err := st.Server("demo-mc-galera")
	if err != nil {
		t.Fatal(err)
	}
	if !demo.Demo.Active {
		t.Error("o servidor de demonstração perdeu a marca de demonstração")
	}
	if demo.Demo.State != "running" {
		t.Errorf("estado da demonstração: %q, queria running", demo.Demo.State)
	}
	if demo.Demo.UptimeSeconds != 7140 || demo.Demo.MemoryMB != 3180 {
		t.Errorf("números da demonstração: %+v", demo.Demo)
	}
	if ids, _ := st.DemoServers(); len(ids) != 1 || ids[0] != "demo-mc-galera" {
		t.Errorf("DemoServers: %v", ids)
	}

	hist, err := st.History("", "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 2 {
		t.Fatalf("%d sessões, queria 2", len(hist))
	}
	online, _ := st.PlayersOnline("demo-mc-galera")
	if len(online) != 1 || online[0] != "Bia" {
		t.Errorf("a sessão aberta da Bia se perdeu: %v", online)
	}
	for _, s := range hist {
		if s.Player == "Edu" {
			if s.IsOpen() || s.DurationS != left-joined || s.EndReason != "saiu do jogo" {
				t.Errorf("sessão do Edu: %+v", s)
			}
			if s.JoinedAt.Unix() != joined || s.LeftAt.Unix() != left {
				t.Errorf("horários da sessão mudaram: %+v", s)
			}
		}
	}

	events, err := st.Events("", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("%d eventos, queria 3", len(events))
	}
	kinds := map[string]string{}
	for _, e := range events {
		kinds[e.Kind] = e.Detail
	}
	if _, ok := kinds["started"]; !ok {
		t.Errorf("o tipo 'ligado' não virou 'started': %v", kinds)
	}
	if _, ok := kinds["login_refused"]; !ok {
		t.Errorf("o tipo 'login_recusado' não virou 'login_refused': %v", kinds)
	}
	if _, ok := kinds["panel_configured"]; !ok {
		t.Errorf("o tipo 'painel_configurado' não virou 'panel_configured': %v", kinds)
	}
	if kinds["login_refused"] != "Herobrine de 1.2.3.4 — fora da whitelist" {
		t.Errorf("o detalhe em português foi mexido: %q", kinds["login_refused"])
	}

	tokens, err := st.Tokens()
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens) != 1 || tokens[0].ID != 7 || tokens[0].Name != "mcp" {
		t.Fatalf("tokens: %+v", tokens)
	}
	if tokens[0].Scope != ScopeOperate {
		t.Errorf("escopo 'operar' não virou %q: %q", ScopeOperate, tokens[0].Scope)
	}

	for _, old := range []string{"servidores", "sessoes", "eventos", "ajustes",
		"servers_legacy", "sessions_legacy", "events_legacy", "settings_legacy", "tokens_legacy"} {
		if exists, _ := tableExists(stDB(st), old); exists {
			t.Errorf("a tabela antiga %s continua no banco", old)
		}
	}

	st.Close()
	again, err := Open(path)
	if err != nil {
		t.Fatalf("reabrir depois de migrado: %v", err)
	}
	defer again.Close()
	if servers, _ := again.Servers(); len(servers) != 2 {
		t.Errorf("a segunda abertura mexeu nos dados: %d servidores", len(servers))
	}
}

func stDB(s *Store) *sql.DB { return s.db }

func TestMigrationOnFreshDatabase(t *testing.T) {
	st := openTest(t)
	var v int
	if err := stDB(st).QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v != schemaVersion {
		t.Errorf("user_version = %d, queria %d", v, schemaVersion)
	}
	if servers, err := st.Servers(); err != nil || len(servers) != 0 {
		t.Errorf("banco novo não devia ter servidor: %v (%v)", servers, err)
	}
}

func TestMigrationTranslatesLeftoverEventKinds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "painel.db")

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"painel_configurado", "senha_trocada", "token_criado", "token_revogado"} {
		if _, err := db.Exec(
			`INSERT INTO events (server_id, kind, detail, created_at) VALUES (NULL, ?, 'x', 0)`,
			kind); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`PRAGMA user_version = 1`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	rows, err := st.Events("", 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rows {
		if strings.ContainsAny(e.Kind, "ãç") || strings.HasPrefix(e.Kind, "token_c") && e.Kind != "token_created" {
			t.Errorf("tipo não traduzido: %q", e.Kind)
		}
	}
	want := map[string]bool{
		"panel_configured": false, "password_changed": false,
		"token_created": false, "token_revoked": false,
	}
	for _, e := range rows {
		if _, ok := want[e.Kind]; ok {
			want[e.Kind] = true
		}
	}
	for k, found := range want {
		if !found {
			t.Errorf("evento %q não apareceu traduzido: %+v", k, rows)
		}
	}
}
