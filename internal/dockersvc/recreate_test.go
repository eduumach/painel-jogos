package dockersvc

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRecreateKeepsData(t *testing.T) {
	dir := os.Getenv("PANEL_TEST_DIR")
	if dir == "" {
		t.Skip("defina PANEL_TEST_DIR com um caminho visível pelo daemon do Docker (use `make teste`)")
	}

	c, err := New()
	if err != nil {
		t.Skip("sem cliente docker:", err)
	}
	defer c.Close()

	ctx, cancelar := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancelar()
	if _, err := c.Version(ctx); err != nil {
		t.Skip("docker não respondeu:", err)
	}

	const (
		name    = "painel-teste-recriar"
		content = "este mundo precisa sobreviver a uma troca de mods"
	)

	spec := func(mark string, cmd []string) Spec {
		return Spec{
			Name:    name,
			Image:   "alpine:3.21",
			Env:     map[string]string{"MARCA": mark},
			Binds:   []string{dir + ":/data"},
			Command: cmd,
			Labels:  map[string]string{"painel-jogos.teste": "recriar"},
		}
	}

	clean := func() {
		ctx, cancelar := context.WithTimeout(context.Background(), time.Minute)
		defer cancelar()
		_ = c.Remove(ctx, name)
	}
	t.Cleanup(clean)
	clean()

	if _, err := c.Ensure(ctx, spec("antes",
		[]string{"sh", "-c", "echo \"$MARCA:" + content + "\" > /data/mundo.txt"})); err != nil {
		t.Fatal("criar container:", err)
	}
	if err := c.Start(ctx, name); err != nil {
		t.Fatal("ligar container:", err)
	}
	if err := waitExit(ctx, c, name); err != nil {
		t.Fatal("esperar o container escrever:", err)
	}
	before, err := c.Inspect(ctx, name)
	if err != nil || !before.Exists {
		t.Fatalf("container não existe depois de criar: %v", err)
	}

	if err := c.Recreate(ctx, spec("depois", []string{"cat", "/data/mundo.txt"}), 10); err != nil {
		t.Fatal("recriar:", err)
	}

	after, err := c.Inspect(ctx, name)
	if err != nil {
		t.Fatal("inspecionar depois:", err)
	}
	if !after.Exists {
		t.Fatal("container sumiu depois de recriar")
	}
	if after.ID == before.ID {
		t.Fatal("o container não foi recriado de verdade: mesmo ID")
	}

	if err := c.Start(ctx, name); err != nil {
		t.Fatal("ligar container novo:", err)
	}
	if err := waitExit(ctx, c, name); err != nil {
		t.Fatal("esperar o container ler:", err)
	}
	lines, err := c.Logs(ctx, name, 20)
	if err != nil {
		t.Fatal("ler logs do container novo:", err)
	}
	got := strings.Join(lines, "\n")
	if !strings.Contains(got, content) {
		t.Fatalf("o container novo não enxergou o mundo gravado antes.\nlogs: %q", got)
	}
	if !strings.Contains(got, "antes:") {
		t.Fatalf("o arquivo não é o original (marca errada).\nlogs: %q", got)
	}
	t.Logf("mundo preservado através do recriar: %q", strings.TrimSpace(got))
	t.Logf("container antigo %s → novo %s", before.ID[:12], after.ID[:12])
}

func waitExit(ctx context.Context, c *Client, name string) error {
	deadline := time.Now().Add(60 * time.Second)
	for {
		e, err := c.Inspect(ctx, name)
		if err != nil {
			return err
		}
		if e.Exists && !e.Running && e.Status == "exited" {
			return nil
		}
		if time.Now().After(deadline) {
			return context.DeadlineExceeded
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}
