package manager

import (
	"context"
	"strings"
	"testing"
	"time"

	"painel-jogos/internal/dockersvc"
)

// TestCrashIsReportedNotSwallowed is the bug Edu hit: the mod download died,
// the container exited 1, and the panel kept showing the server as merely
// asleep. A dead server has to say so.
func TestCrashIsReportedNotSwallowed(t *testing.T) {
	g, _ := testManager(t)
	ctx := context.Background()

	srv, err := g.CreateServer(ctx, "minecraft", "", answers("Servidor Quebrado", "25566"), false)
	if err != nil {
		t.Fatal(err)
	}
	s := g.find(srv.ID)

	// A stand-in for itzg failing the same way, so the test costs seconds
	// instead of a real mod download.
	failLog := `NoApplicableVersionsException(project=Project(slug=null, id=7tEfOcA7, ` +
		`title=7tEfOcA7), versions=[Version(id=V6oWFnxW, name=MezzConfig 0.7.1 for ` +
		`NeoForge 1.21.1, versionType=beta)], versionType=VersionTypePref(versionType=release))`
	spec := dockersvc.Spec{
		Name:    srv.ContainerName(),
		Image:   "alpine:3.21",
		Command: []string{"sh", "-c", "echo '" + failLog + "' >&2; exit 1"},
		Labels:  map[string]string{"painel-jogos.test": "crash"},
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_ = g.dk.Remove(ctx, srv.ContainerName())
	})
	if err := g.dk.Recreate(ctx, spec, 5); err != nil {
		t.Fatal(err)
	}
	if err := g.dk.Start(ctx, srv.ContainerName()); err != nil {
		t.Fatal(err)
	}
	waitExited(t, g.dk, srv.ContainerName())

	g.refreshState(ctx, s)

	view, ok := g.ViewOf(srv.ID)
	if !ok {
		t.Fatal("servidor sumiu da visão")
	}
	if view.State != Stopped {
		t.Errorf("estado: %q", view.State)
	}
	if view.Err == "" {
		t.Fatal("o painel ficou calado sobre um servidor que morreu — é exatamente o bug")
	}
	for _, want := range []string{"MezzConfig", "beta"} {
		if !strings.Contains(view.Err, want) {
			t.Errorf("a mensagem não explica a causa (%q): %s", want, view.Err)
		}
	}

	events, err := g.Store().Events(srv.ID, 20)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range events {
		if e.Kind == "crashed" {
			found = true
			if !strings.Contains(e.Detail, "MezzConfig") {
				t.Errorf("evento sem a causa: %s", e.Detail)
			}
		}
	}
	if !found {
		t.Error("a morte do servidor não entrou no histórico")
	}

	// The message has to survive the refresh loop, or the screen loses it a
	// few seconds later.
	g.refreshState(ctx, s)
	if v, _ := g.ViewOf(srv.ID); v.Err == "" {
		t.Error("o erro sumiu no refresh seguinte")
	}

	// And it has to clear once somebody starts the server again.
	s.mu.Lock()
	s.crash = ""
	s.mu.Unlock()
	if v, _ := g.ViewOf(srv.ID); v.Err != "" {
		t.Errorf("erro deveria ter sido limpo: %q", v.Err)
	}
}

func waitExited(t *testing.T, dk *dockersvc.Client, name string) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < 100; i++ {
		st, err := dk.Inspect(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if st.Exists && !st.Running && st.Status == "exited" {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("o container de teste não terminou")
}
