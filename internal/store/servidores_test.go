package store

import (
	"testing"
	"time"

	"painel-jogos/internal/modelo"
)

func servidorFake(id string) modelo.Servidor {
	s := modelo.Servidor{
		ID: id, Nome: id, Template: "minecraft",
		Imagem: "itzg/minecraft-server:latest", PastaDados: "/dados/" + id,
		Memoria: "2G", PortaJogo: 25565, RconPorta: 25575, RconSenha: "s3gr3d0",
		WakeOnConnect: true, Whitelist: []string{"Edu"},
		Env:      map[string]string{"VERSION": "1.21.4"},
		CriadoEm: time.Now(),
	}
	_ = s.Validar()
	return s
}

func TestServidorIdaEVolta(t *testing.T) {
	st := abrirTeste(t)
	original := servidorFake("mc")
	if err := st.CriarServidor(original); err != nil {
		t.Fatal(err)
	}
	if err := st.CriarServidor(original); err == nil {
		t.Error("criar com id repetido devia falhar")
	}

	volta, existe, err := st.Servidor("mc")
	if err != nil || !existe {
		t.Fatalf("existe=%v err=%v", existe, err)
	}
	if volta.Nome != original.Nome || volta.Memoria != original.Memoria ||
		volta.PortaJogo != original.PortaJogo || volta.RconSenha != original.RconSenha ||
		!volta.WakeOnConnect {
		t.Fatalf("voltou diferente: %+v", volta)
	}
	if len(volta.Whitelist) != 1 || volta.Whitelist[0] != "Edu" {
		t.Errorf("whitelist: %v", volta.Whitelist)
	}
	if volta.Env["VERSION"] != "1.21.4" {
		t.Errorf("env: %v", volta.Env)
	}
}

func TestPortaEmUso(t *testing.T) {
	st := abrirTeste(t)
	st.CriarServidor(servidorFake("mc1"))
	segundo := servidorFake("mc2")
	segundo.PortaJogo = 25566
	st.CriarServidor(segundo)

	if quem, _ := st.PortaEmUso(25565, "mc2"); quem != "mc1" {
		t.Errorf("a 25565 é do mc1, veio %q", quem)
	}
	// O próprio servidor não conta como conflito.
	if quem, _ := st.PortaEmUso(25565, "mc1"); quem != "" {
		t.Errorf("não devia conflitar consigo mesmo: %q", quem)
	}
	if quem, _ := st.PortaEmUso(25599, ""); quem != "" {
		t.Errorf("porta livre devia dar vazio: %q", quem)
	}
}

func TestDefinirWhitelistESempreLigado(t *testing.T) {
	st := abrirTeste(t)
	st.CriarServidor(servidorFake("mc"))

	if err := st.DefinirWhitelist("mc", []string{"Edu", "Rafa", "Bia"}); err != nil {
		t.Fatal(err)
	}
	s, _, _ := st.Servidor("mc")
	if len(s.Whitelist) != 3 {
		t.Fatalf("whitelist: %v", s.Whitelist)
	}
	if err := st.DefinirWhitelist("mc", nil); err != nil {
		t.Fatal(err)
	}
	s, _, _ = st.Servidor("mc")
	if len(s.Whitelist) != 0 {
		t.Fatalf("whitelist devia ficar vazia: %v", s.Whitelist)
	}

	if err := st.DefinirSempreLigado("mc", true); err != nil {
		t.Fatal(err)
	}
	s, _, _ = st.Servidor("mc")
	if !s.SempreLigado {
		t.Error("sempre_ligado não persistiu")
	}
}

func TestRemoverServidor(t *testing.T) {
	st := abrirTeste(t)
	st.CriarServidor(servidorFake("mc"))
	if err := st.RemoverServidor("mc"); err != nil {
		t.Fatal(err)
	}
	if _, existe, _ := st.Servidor("mc"); existe {
		t.Error("servidor continua no banco")
	}
}

func TestAjustes(t *testing.T) {
	st := abrirTeste(t)
	if _, ok, _ := st.Ajuste(ChaveSenhaHash); ok {
		t.Error("banco novo não devia ter senha")
	}
	if err := st.DefinirAjuste(ChaveSenhaHash, "hash1"); err != nil {
		t.Fatal(err)
	}
	v, ok, _ := st.Ajuste(ChaveSenhaHash)
	if !ok || v != "hash1" {
		t.Fatalf("ajuste: %q %v", v, ok)
	}
	// Definir de novo sobrescreve.
	st.DefinirAjuste(ChaveSenhaHash, "hash2")
	v, _, _ = st.Ajuste(ChaveSenhaHash)
	if v != "hash2" {
		t.Fatalf("ajuste não sobrescreveu: %q", v)
	}
}
