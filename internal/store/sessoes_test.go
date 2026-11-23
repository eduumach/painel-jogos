package store

import (
	"path/filepath"
	"testing"
	"time"
)

func abrirTeste(t *testing.T) *Store {
	t.Helper()
	st, err := Abrir(filepath.Join(t.TempDir(), "teste.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Fechar() })
	return st
}

func TestAbrirSessaoEIdempotente(t *testing.T) {
	st := abrirTeste(t)
	agora := time.Now()

	// O log e o RCON podem relatar a mesma entrada: a segunda não cria
	// sessão duplicada.
	if novo, err := st.AbrirSessao("mc", "Edu", agora); err != nil || !novo {
		t.Fatalf("primeira abertura: novo=%v err=%v", novo, err)
	}
	if novo, err := st.AbrirSessao("mc", "Edu", agora.Add(time.Second)); err != nil || novo {
		t.Fatalf("segunda abertura devia ser no-op: novo=%v err=%v", novo, err)
	}
	abertas, err := st.JogadoresAbertos("mc")
	if err != nil || len(abertas) != 1 {
		t.Fatalf("abertas: %v (%v)", abertas, err)
	}
}

func TestFecharSessaoCalculaDuracao(t *testing.T) {
	st := abrirTeste(t)
	entrou := time.Now().Add(-90 * time.Minute)
	if _, err := st.AbrirSessao("mc", "Edu", entrou); err != nil {
		t.Fatal(err)
	}
	saiu := entrou.Add(90 * time.Minute)
	if fechou, err := st.FecharSessao("mc", "Edu", saiu, "saiu do jogo"); err != nil || !fechou {
		t.Fatalf("fechar: %v %v", fechou, err)
	}
	// Fechar de novo não acha nada aberto.
	if fechou, _ := st.FecharSessao("mc", "Edu", saiu, "de novo"); fechou {
		t.Error("não devia fechar duas vezes")
	}
	h, err := st.Historico("mc", "", 10)
	if err != nil || len(h) != 1 {
		t.Fatalf("histórico: %v (%v)", h, err)
	}
	if h[0].DuracaoS != int64((90 * time.Minute).Seconds()) {
		t.Errorf("duração: %ds, queria %ds", h[0].DuracaoS, int64((90 * time.Minute).Seconds()))
	}
	if h[0].Aberta() {
		t.Error("a sessão devia estar fechada")
	}
	if h[0].FimMotivo != "saiu do jogo" {
		t.Errorf("motivo: %q", h[0].FimMotivo)
	}
}

func TestFecharTodasSessoesNoShutdown(t *testing.T) {
	// É o caso do servidor cair com gente dentro: ninguém pode ficar com
	// sessão aberta para sempre.
	st := abrirTeste(t)
	agora := time.Now()
	for _, j := range []string{"Edu", "Rafa", "Bia"} {
		if _, err := st.AbrirSessao("mc", j, agora.Add(-30*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// Outro servidor não pode ser afetado.
	if _, err := st.AbrirSessao("ck", "Nina", agora.Add(-10*time.Minute)); err != nil {
		t.Fatal(err)
	}

	n, err := st.FecharTodasSessoes("mc", agora, "servidor desligado: inatividade")
	if err != nil || n != 3 {
		t.Fatalf("fechou %d (err %v), queria 3", n, err)
	}
	if abertas, _ := st.JogadoresAbertos("mc"); len(abertas) != 0 {
		t.Errorf("sobrou sessão aberta em mc: %v", abertas)
	}
	if abertas, _ := st.JogadoresAbertos("ck"); len(abertas) != 1 {
		t.Errorf("a sessão do outro servidor foi mexida: %v", abertas)
	}
}

func TestTotaisPorJogadorContaSessaoAberta(t *testing.T) {
	st := abrirTeste(t)
	agora := time.Now()

	// Fechada, 1h, ontem.
	st.AbrirSessao("mc", "Edu", agora.Add(-25*time.Hour))
	st.FecharSessao("mc", "Edu", agora.Add(-24*time.Hour), "saiu")
	// Aberta agora, 30 min — tem que contar o tempo decorrido.
	st.AbrirSessao("mc", "Edu", agora.Add(-30*time.Minute))
	// Fora da janela de 7 dias.
	st.AbrirSessao("mc", "Antigo", agora.AddDate(0, 0, -20))
	st.FecharSessao("mc", "Antigo", agora.AddDate(0, 0, -20).Add(time.Hour), "saiu")

	t7, err := st.TotaisPorJogador(7)
	if err != nil {
		t.Fatal(err)
	}
	var edu *Total
	for i := range t7 {
		if t7[i].Jogador == "Edu" {
			edu = &t7[i]
		}
		if t7[i].Jogador == "Antigo" {
			t.Error("sessão de 20 dias atrás não devia entrar nos 7 dias")
		}
	}
	if edu == nil {
		t.Fatal("Edu não apareceu nos totais de 7 dias")
	}
	if edu.Sessoes != 2 {
		t.Errorf("sessões: %d, queria 2", edu.Sessoes)
	}
	// 1h fechada + ~30min aberta, com folga para o relógio andar.
	if edu.Segundos < 5300 || edu.Segundos > 5500 {
		t.Errorf("segundos: %d, queria perto de 5400", edu.Segundos)
	}

	t30, err := st.TotaisPorJogador(30)
	if err != nil {
		t.Fatal(err)
	}
	achouAntigo := false
	for _, x := range t30 {
		if x.Jogador == "Antigo" {
			achouAntigo = true
		}
	}
	if !achouAntigo {
		t.Error("em 30 dias a sessão antiga tem que aparecer")
	}
}

func TestUltimaSaida(t *testing.T) {
	// É isso que faz o cronômetro de inatividade continuar de onde parou
	// quando o controlador reinicia.
	st := abrirTeste(t)
	if _, ok, err := st.UltimaSaida("mc"); err != nil || ok {
		t.Fatalf("sem sessões não devia haver última saída: ok=%v err=%v", ok, err)
	}
	entrou := time.Now().Add(-2 * time.Hour)
	saiu := entrou.Add(time.Hour)
	st.AbrirSessao("mc", "Edu", entrou)
	st.FecharSessao("mc", "Edu", saiu, "saiu")

	tt, ok, err := st.UltimaSaida("mc")
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if tt.Unix() != saiu.Unix() {
		t.Errorf("última saída: %v, queria %v", tt, saiu)
	}
}

func TestApagarDemoNaoEncostaEmDadoReal(t *testing.T) {
	st := abrirTeste(t)
	agora := time.Now()

	// Real.
	st.SalvarServidor(servidorFake("mc-real"))
	st.AbrirSessao("mc-real", "Edu", agora.Add(-time.Hour))
	st.FecharSessao("mc-real", "Edu", agora, "saiu")
	st.Evento("mc-real", "ligado", "pedido pelo painel")
	// Demonstração.
	st.SalvarServidor(servidorFake("demo-mc"))
	st.AbrirSessao("demo-mc", "Rafa", agora.Add(-time.Hour))
	st.FecharSessao("demo-mc", "Rafa", agora, "saiu")
	st.Evento("demo-mc", "ligado", "fingido")

	if _, err := st.ApagarDemo("demo-"); err != nil {
		t.Fatal(err)
	}

	srvs, err := st.Servidores()
	if err != nil {
		t.Fatal(err)
	}
	if len(srvs) != 1 || srvs[0].ID != "mc-real" {
		t.Fatalf("servidores depois de limpar: %v", srvs)
	}
	if h, _ := st.Historico("", "", 50); len(h) != 1 || h[0].ServidorID != "mc-real" {
		t.Fatalf("sessões depois de limpar: %v", h)
	}
	if ev, _ := st.Eventos("", 50); len(ev) != 1 || ev[0].ServidorID != "mc-real" {
		t.Fatalf("eventos depois de limpar: %v", ev)
	}
}

func TestTokens(t *testing.T) {
	st := abrirTeste(t)

	tok, claro, err := st.CriarToken("mcp", EscopoOperar)
	if err != nil {
		t.Fatal(err)
	}
	if claro == "" || len(claro) < 20 {
		t.Fatalf("token em claro suspeito: %q", claro)
	}
	if tok.Prefixo == "" || len(tok.Prefixo) >= len(claro) {
		t.Errorf("prefixo: %q", tok.Prefixo)
	}

	v, ok := st.ConferirToken(claro)
	if !ok || v.Escopo != EscopoOperar {
		t.Fatalf("conferir: ok=%v escopo=%q", ok, v.Escopo)
	}
	if _, ok := st.ConferirToken("pj_naoexiste"); ok {
		t.Error("token inventado não devia passar")
	}
	if _, ok := st.ConferirToken(""); ok {
		t.Error("token vazio não devia passar")
	}

	// Escopo: operar cobre ler, mas não administrar.
	if !EscopoCobre(EscopoOperar, EscopoLer) {
		t.Error("operar devia cobrir ler")
	}
	if EscopoCobre(EscopoOperar, EscopoAdministrar) {
		t.Error("operar NÃO devia cobrir administrar")
	}

	if err := st.RevogarToken(tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.ConferirToken(claro); ok {
		t.Error("token revogado continua valendo")
	}
	if err := st.RevogarToken(tok.ID); err == nil {
		t.Error("revogar duas vezes devia dar erro")
	}
	if ts, _ := st.Tokens(); len(ts) != 1 || !ts[0].Revogado {
		t.Errorf("histórico de tokens: %v", ts)
	}
}
