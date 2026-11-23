package modelo

import "testing"

func TestNaWhitelist(t *testing.T) {
	s := Servidor{Whitelist: []string{"Edu", "Rafa ", "BIA"}}
	dentro := []string{"Edu", "edu", "EDU", "Rafa", "rafa", "bia", "Bia"}
	fora := []string{"", "Herobrine", "Edu2", "Ed"}
	for _, n := range dentro {
		if !s.NaWhitelist(n) {
			t.Errorf("%q devia estar na whitelist", n)
		}
	}
	for _, n := range fora {
		if s.NaWhitelist(n) {
			t.Errorf("%q NÃO devia estar na whitelist", n)
		}
	}
}

func TestValidarLimpaWhitelist(t *testing.T) {
	s := Servidor{
		ID: "mc", Template: "minecraft", Imagem: "x", PastaDados: "/d",
		Whitelist: []string{" Edu ", "edu", "", "Rafa", "RAFA"},
	}
	if err := s.Validar(); err != nil {
		t.Fatal(err)
	}
	if len(s.Whitelist) != 2 || s.Whitelist[0] != "Edu" || s.Whitelist[1] != "Rafa" {
		t.Fatalf("whitelist não foi limpa: %v", s.Whitelist)
	}
}

func TestValidarPadroes(t *testing.T) {
	s := Servidor{ID: "mc", Template: "minecraft", Imagem: "x", PastaDados: "/d"}
	if err := s.Validar(); err != nil {
		t.Fatal(err)
	}
	if s.MinutosInatividade != 10 {
		t.Errorf("inatividade padrão: %d, queria 10", s.MinutosInatividade)
	}
	if s.MinutosCarencia != 5 {
		t.Errorf("carência padrão: %d, queria 5", s.MinutosCarencia)
	}
	// Acima de 25s o cliente do Minecraft desiste sozinho.
	s.EsperaLoginSeg = 90
	_ = s.Validar()
	if s.EsperaLoginSeg != 25 {
		t.Errorf("espera_login não foi limitada: %d", s.EsperaLoginSeg)
	}
}

func TestIDValido(t *testing.T) {
	bons := []string{"mc", "mc-teste", "a", "demo-mc-galera", "mc2"}
	ruins := []string{"", "MC", "mc_teste", "-mc", "mc teste", "../etc", "a" + string(make([]byte, 40))}
	for _, id := range bons {
		if !IDValido(id) {
			t.Errorf("%q devia ser válido", id)
		}
	}
	for _, id := range ruins {
		if IDValido(id) {
			t.Errorf("%q NÃO devia ser válido", id)
		}
	}
}
