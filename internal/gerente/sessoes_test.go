package gerente

import (
	"strings"
	"testing"
	"time"

	"painel-jogos/internal/jogos"
	"painel-jogos/internal/store"
)

// logReal é um trecho de verdade do que o itzg/minecraft-server cospe, com as
// linhas de entrada e saída de jogador no meio do barulho normal — inclusive
// uma mensagem de chat que CONTÉM "joined the game" e não pode virar sessão.
const logReal = `
[21:24:44] [Server thread/INFO]: Starting minecraft server version 1.21.4
[21:24:44] [Server thread/INFO]: RCON running on 0.0.0.0:25575
[21:24:46] [Server thread/INFO]: Done (28.412s)! For help, type "help"
[21:25:10] [User Authenticator #1/INFO]: UUID of player Edu is 06435b91-aed1-407a-b9af-b16523bd18c0
[21:25:11] [Server thread/INFO]: Edu joined the game
[21:25:40] [Server thread/INFO]: Rafa joined the game
[21:26:02] [Server thread/INFO]: <Edu> Rafa joined the game mesmo?
[21:26:30] [Server thread/INFO]: Rafa lost connection: Disconnected
[21:26:30] [Server thread/INFO]: Rafa left the game
[21:27:00] [Server thread/INFO]: Bia joined the game
[21:28:15] [Server thread/INFO]: Edu left the game
`

// TestPipelineDeSessoesPeloLog roda o mesmo caminho que o vigia de log usa em
// produção — driver.ParseLog + store — linha por linha, sobre log de verdade.
//
// Não substitui entrar no servidor com um cliente de Minecraft (isso ainda
// precisa ser feito à mão), mas prova a parte que é nossa: quem entrou, quem
// saiu, quem ficou dentro, e que chat não vira sessão.
func TestPipelineDeSessoesPeloLog(t *testing.T) {
	st, err := store.Abrir(t.TempDir() + "/teste.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Fechar()

	drv := jogos.Minecraft{}
	const id = "mc"
	base := time.Date(2026, 11, 23, 21, 24, 0, 0, time.UTC)

	// Cada linha chega num instante diferente, como no stream do Docker.
	for i, linha := range strings.Split(strings.TrimSpace(logReal), "\n") {
		jog, entrou, ok := drv.ParseLog(linha)
		if !ok {
			continue
		}
		em := base.Add(time.Duration(i) * 30 * time.Second)
		if entrou {
			if _, err := st.AbrirSessao(id, jog, em); err != nil {
				t.Fatal(err)
			}
		} else {
			if _, err := st.FecharSessao(id, jog, em, "saiu do jogo"); err != nil {
				t.Fatal(err)
			}
		}
	}

	// Bia entrou e não saiu: tem que estar dentro.
	abertas, err := st.JogadoresAbertos(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(abertas) != 1 || abertas[0] != "Bia" {
		t.Fatalf("dentro agora: %v, queria [Bia]", abertas)
	}

	// Edu e Rafa entraram e saíram: uma sessão fechada cada.
	hist, err := st.Historico(id, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 3 {
		t.Fatalf("%d sessões, queria 3 (Edu, Rafa, Bia): %+v", len(hist), hist)
	}
	porJogador := map[string]store.Sessao{}
	for _, s := range hist {
		porJogador[s.Jogador] = s
	}
	for _, j := range []string{"Edu", "Rafa", "Bia"} {
		if _, tem := porJogador[j]; !tem {
			t.Fatalf("%s não apareceu nas sessões", j)
		}
	}
	if porJogador["Edu"].Aberta() || porJogador["Rafa"].Aberta() {
		t.Error("Edu e Rafa deviam estar com sessão fechada")
	}
	if !porJogador["Bia"].Aberta() {
		t.Error("Bia devia estar com sessão aberta")
	}
	// Rafa: entrou na linha 5 (índice 5) e saiu na 8 → 3 passos de 30s.
	if d := porJogador["Rafa"].Duracao(); d != 90*time.Second {
		t.Errorf("duração de Rafa: %v, queria 1m30s", d)
	}

	// E o chat não virou sessão de ninguém chamado "mesmo".
	if len(hist) != 3 {
		t.Error("alguma linha de chat virou sessão")
	}
}

// TestReconciliacaoFechaSessaoPendurada reproduz o caso chato: o controlador
// reiniciou e o jogador já tinha saído. A lista do RCON é a verdade.
func TestReconciliacaoFechaSessaoPendurada(t *testing.T) {
	st, err := store.Abrir(t.TempDir() + "/teste.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Fechar()

	const id = "mc"
	agora := time.Now()
	// Dois jogadores ficaram com sessão aberta.
	st.AbrirSessao(id, "Edu", agora.Add(-2*time.Hour))
	st.AbrirSessao(id, "Rafa", agora.Add(-time.Hour))

	// O RCON diz que só o Edu está dentro, e que a Bia entrou enquanto
	// estávamos fora.
	g := &Gerente{st: st}
	s := &servidor{}
	s.cfg.ID = id
	fechadas, abertas := g.aplicarLista(s, []string{"Edu", "Bia"}, agora, "reconciliação")

	if fechadas != 1 {
		t.Errorf("fechou %d, queria 1 (Rafa)", fechadas)
	}
	if abertas != 1 {
		t.Errorf("abriu %d, queria 1 (Bia)", abertas)
	}
	dentro, _ := st.JogadoresAbertos(id)
	if len(dentro) != 2 {
		t.Fatalf("dentro: %v, queria Bia e Edu", dentro)
	}
	// A sessão do Edu não pode ter sido reaberta: ele nunca saiu.
	hist, _ := st.Historico(id, "Edu", 10)
	if len(hist) != 1 {
		t.Errorf("Edu tem %d sessões, queria 1 (a mesma de antes)", len(hist))
	}
	if !hist[0].Aberta() {
		t.Error("a sessão do Edu devia continuar aberta")
	}
}
