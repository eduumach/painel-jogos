package store

import (
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "teste.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestOpenSessionIsIdempotent(t *testing.T) {
	st := openTest(t)
	now := time.Now()

	if fresh, err := st.OpenSession("mc", "Edu", now); err != nil || !fresh {
		t.Fatalf("primeira abertura: fresh=%v err=%v", fresh, err)
	}
	if fresh, err := st.OpenSession("mc", "Edu", now.Add(time.Second)); err != nil || fresh {
		t.Fatalf("segunda abertura devia ser no-op: fresh=%v err=%v", fresh, err)
	}
	online, err := st.PlayersOnline("mc")
	if err != nil || len(online) != 1 {
		t.Fatalf("online: %v (%v)", online, err)
	}
}

func TestCloseSessionComputesDuration(t *testing.T) {
	st := openTest(t)
	joined := time.Now().Add(-90 * time.Minute)
	if _, err := st.OpenSession("mc", "Edu", joined); err != nil {
		t.Fatal(err)
	}
	left := joined.Add(90 * time.Minute)
	if closed, err := st.CloseSession("mc", "Edu", left, "saiu do jogo"); err != nil || !closed {
		t.Fatalf("fechar: %v %v", closed, err)
	}
	if closed, _ := st.CloseSession("mc", "Edu", left, "de novo"); closed {
		t.Error("não devia fechar duas vezes")
	}
	h, err := st.History("mc", "", 10)
	if err != nil || len(h) != 1 {
		t.Fatalf("histórico: %v (%v)", h, err)
	}
	if h[0].DurationS != int64((90 * time.Minute).Seconds()) {
		t.Errorf("duração: %ds", h[0].DurationS)
	}
	if h[0].IsOpen() {
		t.Error("a sessão devia estar fechada")
	}
	if h[0].EndReason != "saiu do jogo" {
		t.Errorf("motivo: %q", h[0].EndReason)
	}
}

func TestCloseAllSessionsOnShutdown(t *testing.T) {
	st := openTest(t)
	now := time.Now()
	for _, p := range []string{"Edu", "Rafa", "Bia"} {
		if _, err := st.OpenSession("mc", p, now.Add(-30*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.OpenSession("ck", "Nina", now.Add(-10*time.Minute)); err != nil {
		t.Fatal(err)
	}

	n, err := st.CloseAllSessions("mc", now, "servidor desligado: inatividade")
	if err != nil || n != 3 {
		t.Fatalf("fechou %d (err %v), queria 3", n, err)
	}
	if online, _ := st.PlayersOnline("mc"); len(online) != 0 {
		t.Errorf("sobrou sessão aberta em mc: %v", online)
	}
	if online, _ := st.PlayersOnline("ck"); len(online) != 1 {
		t.Errorf("a sessão do outro servidor foi mexida: %v", online)
	}
}

func TestTotalsByPlayerCountsOpenSession(t *testing.T) {
	st := openTest(t)
	now := time.Now()

	st.OpenSession("mc", "Edu", now.Add(-25*time.Hour))
	st.CloseSession("mc", "Edu", now.Add(-24*time.Hour), "saiu")
	st.OpenSession("mc", "Edu", now.Add(-30*time.Minute))
	st.OpenSession("mc", "Antigo", now.AddDate(0, 0, -20))
	st.CloseSession("mc", "Antigo", now.AddDate(0, 0, -20).Add(time.Hour), "saiu")

	week, err := st.TotalsByPlayer(7)
	if err != nil {
		t.Fatal(err)
	}
	var edu *Total
	for i := range week {
		if week[i].Player == "Edu" {
			edu = &week[i]
		}
		if week[i].Player == "Antigo" {
			t.Error("sessão de 20 dias atrás não devia entrar nos 7 dias")
		}
	}
	if edu == nil {
		t.Fatal("Edu não apareceu nos totais de 7 dias")
	}
	if edu.Sessions != 2 {
		t.Errorf("sessões: %d, queria 2", edu.Sessions)
	}
	if edu.Seconds < 5300 || edu.Seconds > 5500 {
		t.Errorf("segundos: %d, queria perto de 5400", edu.Seconds)
	}

	month, err := st.TotalsByPlayer(30)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range month {
		if x.Player == "Antigo" {
			found = true
		}
	}
	if !found {
		t.Error("em 30 dias a sessão antiga tem que aparecer")
	}
}

func TestLastDeparture(t *testing.T) {
	st := openTest(t)
	if _, ok, err := st.LastDeparture("mc"); err != nil || ok {
		t.Fatalf("sem sessões não devia haver última saída: ok=%v err=%v", ok, err)
	}
	joined := time.Now().Add(-2 * time.Hour)
	left := joined.Add(time.Hour)
	st.OpenSession("mc", "Edu", joined)
	st.CloseSession("mc", "Edu", left, "saiu")

	got, ok, err := st.LastDeparture("mc")
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if got.Unix() != left.Unix() {
		t.Errorf("última saída: %v, queria %v", got, left)
	}
}

func TestDeleteDemoLeavesRealData(t *testing.T) {
	st := openTest(t)
	now := time.Now()

	st.SaveServer(fakeServer("mc-real"))
	st.OpenSession("mc-real", "Edu", now.Add(-time.Hour))
	st.CloseSession("mc-real", "Edu", now, "saiu")
	st.LogEvent("mc-real", "started", "pedido pelo painel")

	st.SaveServer(fakeServer("demo-mc"))
	st.OpenSession("demo-mc", "Rafa", now.Add(-time.Hour))
	st.CloseSession("demo-mc", "Rafa", now, "saiu")
	st.LogEvent("demo-mc", "started", "fingido")

	if _, err := st.DeleteDemo("demo-"); err != nil {
		t.Fatal(err)
	}

	servers, err := st.Servers()
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].ID != "mc-real" {
		t.Fatalf("servidores depois de limpar: %v", servers)
	}
	if h, _ := st.History("", "", 50); len(h) != 1 || h[0].ServerID != "mc-real" {
		t.Fatalf("sessões depois de limpar: %v", h)
	}
	if ev, _ := st.Events("", 50); len(ev) != 1 || ev[0].ServerID != "mc-real" {
		t.Fatalf("eventos depois de limpar: %v", ev)
	}
}

func TestTokens(t *testing.T) {
	st := openTest(t)

	tok, plain, err := st.CreateToken("mcp", ScopeOperate)
	if err != nil {
		t.Fatal(err)
	}
	if plain == "" || len(plain) < 20 {
		t.Fatalf("token em claro suspeito: %q", plain)
	}
	if tok.Prefix == "" || len(tok.Prefix) >= len(plain) {
		t.Errorf("prefixo: %q", tok.Prefix)
	}

	got, ok := st.CheckToken(plain)
	if !ok || got.Scope != ScopeOperate {
		t.Fatalf("conferir: ok=%v escopo=%q", ok, got.Scope)
	}
	if _, ok := st.CheckToken("pj_naoexiste"); ok {
		t.Error("token inventado não devia passar")
	}
	if _, ok := st.CheckToken(""); ok {
		t.Error("token vazio não devia passar")
	}

	if !ScopeCovers(ScopeOperate, ScopeRead) {
		t.Error("operate devia cobrir read")
	}
	if ScopeCovers(ScopeOperate, ScopeAdmin) {
		t.Error("operate NÃO devia cobrir admin")
	}

	if err := st.RevokeToken(tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.CheckToken(plain); ok {
		t.Error("token revogado continua valendo")
	}
	if err := st.RevokeToken(tok.ID); err == nil {
		t.Error("revogar duas vezes devia dar erro")
	}
	if ts, _ := st.Tokens(); len(ts) != 1 || !ts[0].Revoked {
		t.Errorf("histórico de tokens: %v", ts)
	}
}
