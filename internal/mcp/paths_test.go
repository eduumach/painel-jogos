package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sandbox(t *testing.T) Sandbox {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"world/datapacks", "config", "world/region"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return Sandbox{DataDir: dir, LevelName: "world"}
}

func TestResolveAllowsTheTwoRoots(t *testing.T) {
	s := sandbox(t)
	got, err := s.Resolve("datapacks/historia/pack.mcmeta")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(s.DataDir, "world", "datapacks", "historia", "pack.mcmeta")
	if got != want {
		t.Errorf("datapacks caiu em %q, queria %q", got, want)
	}
	if got, err = s.Resolve("config/lithium.properties"); err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(s.DataDir, "config", "lithium.properties") {
		t.Errorf("config caiu em %q", got)
	}
}

func TestResolveRefusesEverythingElse(t *testing.T) {
	s := sandbox(t)
	bad := []string{
		"../../etc/passwd",
		"datapacks/../../etc/passwd",
		"datapacks/../world/level.dat",
		"/etc/passwd",
		"~/secrets",
		"world/level.dat",
		"world/region/r.0.0.mca",
		"server.properties",
		"",
		".",
		"..",
		"config/../../..",
	}
	for _, p := range bad {
		if got, err := s.Resolve(p); err == nil {
			t.Errorf("%q devia ser recusado, virou %q", p, got)
		}
	}
}

func TestResolveRefusesSymlinkEscape(t *testing.T) {
	s := sandbox(t)
	link := filepath.Join(s.DataDir, "world", "datapacks", "fuga")
	if err := os.Symlink("/etc", link); err != nil {
		t.Skip("sem symlink neste sistema:", err)
	}
	if _, err := s.Resolve("datapacks/fuga/passwd"); err == nil {
		t.Error("symlink para fora devia ser recusado")
	}
	if _, err := s.Resolve("datapacks/fuga"); err == nil {
		t.Error("o próprio symlink para fora devia ser recusado")
	}
}

func TestResolveKeepsLevelName(t *testing.T) {
	s := sandbox(t)
	s.LevelName = "mundo_novo"
	got, err := s.Resolve("datapacks/x.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, filepath.Join("mundo_novo", "datapacks")) {
		t.Errorf("não respeitou o nome do mundo: %q", got)
	}
}
