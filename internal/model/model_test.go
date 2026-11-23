package model

import "testing"

func TestInWhitelist(t *testing.T) {
	s := Server{Whitelist: []string{"Edu", "Rafa ", "BIA"}}
	for _, n := range []string{"Edu", "edu", "EDU", "Rafa", "rafa", "bia", "Bia"} {
		if !s.InWhitelist(n) {
			t.Errorf("%q devia estar na whitelist", n)
		}
	}
	for _, n := range []string{"", "Herobrine", "Edu2", "Ed"} {
		if s.InWhitelist(n) {
			t.Errorf("%q NÃO devia estar na whitelist", n)
		}
	}
}

func TestValidateCleansWhitelist(t *testing.T) {
	s := Server{
		ID: "mc", Template: "minecraft", Image: "x", DataDir: "/d",
		Whitelist: []string{" Edu ", "edu", "", "Rafa", "RAFA"},
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(s.Whitelist) != 2 || s.Whitelist[0] != "Edu" || s.Whitelist[1] != "Rafa" {
		t.Fatalf("whitelist não foi limpa: %v", s.Whitelist)
	}
}

func TestValidateDefaults(t *testing.T) {
	s := Server{ID: "mc", Template: "minecraft", Image: "x", DataDir: "/d"}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if s.IdleMinutes != 10 {
		t.Errorf("idle padrão: %d, queria 10", s.IdleMinutes)
	}
	if s.GraceMinutes != 5 {
		t.Errorf("grace padrão: %d, queria 5", s.GraceMinutes)
	}
	s.LoginWaitSeconds = 90
	_ = s.Validate()
	if s.LoginWaitSeconds != MaxLoginWaitSeconds {
		t.Errorf("login wait não foi limitado: %d", s.LoginWaitSeconds)
	}
}

func TestValidID(t *testing.T) {
	for _, id := range []string{"mc", "mc-teste", "a", "demo-mc-galera", "mc2"} {
		if !ValidID(id) {
			t.Errorf("%q devia ser válido", id)
		}
	}
	bad := []string{"", "MC", "mc_teste", "-mc", "mc teste", "../etc", "a" + string(make([]byte, 40))}
	for _, id := range bad {
		if ValidID(id) {
			t.Errorf("%q NÃO devia ser válido", id)
		}
	}
}
