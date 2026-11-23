package manager

import (
	"strings"
	"testing"
	"time"

	"painel-jogos/internal/games"
	"painel-jogos/internal/store"
)

const realLog = `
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

func TestSessionPipelineFromLog(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/teste.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	drv := games.Minecraft{}
	const id = "mc"
	base := time.Date(2026, 11, 23, 21, 24, 0, 0, time.UTC)

	for i, line := range strings.Split(strings.TrimSpace(realLog), "\n") {
		player, joined, ok := drv.ParseLog(line)
		if !ok {
			continue
		}
		at := base.Add(time.Duration(i) * 30 * time.Second)
		if joined {
			if _, err := st.OpenSession(id, player, at); err != nil {
				t.Fatal(err)
			}
		} else {
			if _, err := st.CloseSession(id, player, at, "saiu do jogo"); err != nil {
				t.Fatal(err)
			}
		}
	}

	opened, err := st.PlayersOnline(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != "Bia" {
		t.Fatalf("dentro agora: %v, queria [Bia]", opened)
	}

	history, err := st.History(id, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 3 {
		t.Fatalf("%d sessões, queria 3 (Edu, Rafa, Bia): %+v", len(history), history)
	}
	byPlayer := map[string]store.Session{}
	for _, s := range history {
		byPlayer[s.Player] = s
	}
	for _, j := range []string{"Edu", "Rafa", "Bia"} {
		if _, tem := byPlayer[j]; !tem {
			t.Fatalf("%s não apareceu nas sessões", j)
		}
	}
	if byPlayer["Edu"].IsOpen() || byPlayer["Rafa"].IsOpen() {
		t.Error("Edu e Rafa deviam estar com sessão fechada")
	}
	if !byPlayer["Bia"].IsOpen() {
		t.Error("Bia devia estar com sessão aberta")
	}
	if d := byPlayer["Rafa"].Duration(); d != 90*time.Second {
		t.Errorf("duração de Rafa: %v, queria 1m30s", d)
	}

	if len(history) != 3 {
		t.Error("alguma linha de chat virou sessão")
	}
}

func TestReconcileClosesDanglingSession(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/teste.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	const id = "mc"
	now := time.Now()
	st.OpenSession(id, "Edu", now.Add(-2*time.Hour))
	st.OpenSession(id, "Rafa", now.Add(-time.Hour))

	g := &Manager{st: st}
	s := &serverState{}
	s.cfg.ID = id
	closed, opened := g.applyPlayerList(s, []string{"Edu", "Bia"}, now, "reconciliação")

	if closed != 1 {
		t.Errorf("fechou %d, queria 1 (Rafa)", closed)
	}
	if opened != 1 {
		t.Errorf("abriu %d, queria 1 (Bia)", opened)
	}
	inside, _ := st.PlayersOnline(id)
	if len(inside) != 2 {
		t.Fatalf("dentro: %v, queria Bia e Edu", inside)
	}
	history, _ := st.History(id, "Edu", 10)
	if len(history) != 1 {
		t.Errorf("Edu tem %d sessões, queria 1 (a mesma de antes)", len(history))
	}
	if !history[0].IsOpen() {
		t.Error("a sessão do Edu devia continuar aberta")
	}
}
