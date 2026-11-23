package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLoginGuardBlocksAfterRepeatedFailures(t *testing.T) {
	g := newLoginGuard()
	now := time.Now()
	const ip = "203.0.113.7"

	for i := 1; i < loginBlockAfter; i++ {
		if _, blocked := g.blocked(ip, now); blocked {
			t.Fatalf("bloqueado cedo demais, na tentativa %d", i)
		}
		delay, block := g.fail(ip, now)
		if block != 0 {
			t.Fatalf("bloqueou na tentativa %d, antes das %d", i, loginBlockAfter)
		}
		if i > loginFreeTries && delay == 0 {
			t.Errorf("tentativa %d devia ter espera antes da resposta", i)
		}
		if delay > loginMaxDelay {
			t.Errorf("espera de %s passa do teto de %s", delay, loginMaxDelay)
		}
	}

	_, block := g.fail(ip, now)
	if block != loginFirstBlock {
		t.Fatalf("primeiro bloqueio = %s, queria %s", block, loginFirstBlock)
	}
	left, blocked := g.blocked(ip, now)
	if !blocked || left <= 0 {
		t.Fatalf("devia estar bloqueado, veio %v/%s", blocked, left)
	}

	// Passado o castigo, as tentativas voltam: só o castigo seguinte é que
	// dobra, e isso depois de errar tudo de novo.
	passou := now.Add(loginFirstBlock + time.Second)
	if _, blocked := g.blocked(ip, passou); blocked {
		t.Fatal("o castigo tinha prazo e não acabou")
	}
	for i := 1; i < loginBlockAfter; i++ {
		if _, block := g.fail(ip, passou); block != 0 {
			t.Fatalf("bloqueou na tentativa %d da segunda rodada", i)
		}
	}
	if _, block := g.fail(ip, passou); block != 2*loginFirstBlock {
		t.Errorf("segundo bloqueio = %s, queria o dobro de %s", block, loginFirstBlock)
	}

	ultima := passou
	for rodada := 0; rodada < 10; rodada++ {
		ultima = passou.Add(time.Duration(rodada+1) * loginMaxBlock * 2)
		for i := 0; i < loginBlockAfter; i++ {
			_, block = g.fail(ip, ultima)
		}
	}
	if block != loginMaxBlock {
		t.Errorf("bloqueio chegou a %s, queria parar no teto de %s", block, loginMaxBlock)
	}

	if _, blocked := g.blocked(ip, ultima.Add(loginMaxBlock+time.Second)); blocked {
		t.Error("o bloqueio tinha de ter prazo: continuou depois do teto")
	}
}

func TestLoginGuardSuccessClearsTheCount(t *testing.T) {
	g := newLoginGuard()
	now := time.Now()
	const ip = "192.168.0.10"

	for i := 0; i < loginBlockAfter-1; i++ {
		g.fail(ip, now)
	}
	g.succeeded(ip)

	if _, blocked := g.blocked(ip, now); blocked {
		t.Fatal("o acerto tinha de limpar a contagem")
	}
	if _, block := g.fail(ip, now); block != 0 {
		t.Errorf("depois do acerto a contagem recomeça do zero, veio bloqueio de %s", block)
	}
}

func TestLoginGuardCountsPerAddress(t *testing.T) {
	g := newLoginGuard()
	now := time.Now()
	for i := 0; i < loginBlockAfter+2; i++ {
		g.fail("203.0.113.9", now)
	}
	if _, blocked := g.blocked("203.0.113.9", now); !blocked {
		t.Fatal("o endereço que errou devia estar bloqueado")
	}
	if _, blocked := g.blocked("192.168.0.50", now); blocked {
		t.Error("bloqueou um endereço que não errou nada")
	}
}

func TestLoginGuardForgetsOldAddresses(t *testing.T) {
	g := newLoginGuard()
	now := time.Now()
	g.fail("203.0.113.11", now)
	g.fail("203.0.113.12", now.Add(loginForgetAfter+time.Minute))
	if _, ok := g.byIP["203.0.113.11"]; ok {
		t.Error("endereço antigo continuou na memória do guarda")
	}
}

func TestLocalAddressRanges(t *testing.T) {
	local := []string{
		"127.0.0.1:1", "10.1.2.3:1", "172.16.0.9:1", "172.31.255.254:1",
		"192.168.24.150:1", "100.64.242.108:1", "100.127.0.1:1",
		"[::1]:1", "[fd7a:115c:a1e0::1]:1",
	}
	internet := []string{
		"8.8.8.8:1", "203.0.113.7:1", "172.32.0.1:1", "100.128.0.1:1",
		"100.63.255.255:1", "[2001:db8::1]:1", "191.5.6.7:1",
	}
	for _, addr := range local {
		if !localAddress(&http.Request{RemoteAddr: addr}) {
			t.Errorf("%s devia contar como rede local", addr)
		}
	}
	for _, addr := range internet {
		if localAddress(&http.Request{RemoteAddr: addr}) {
			t.Errorf("%s NÃO devia contar como rede local", addr)
		}
	}
}

func TestLocalOnlyGuardRefusesTheInternet(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("passou"))
	})
	on := localOnlyGuard(func() bool { return true }, nil, ok)
	off := localOnlyGuard(func() bool { return false }, nil, ok)

	for _, addr := range []string{"192.168.0.2:5", "100.64.0.9:5", "127.0.0.1:5"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/servers", nil)
		req.RemoteAddr = addr
		on.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d com o modo ligado, devia passar", addr, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/servers", nil)
	req.RemoteAddr = "203.0.113.7:5"
	on.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("IP público: status %d, queria 403", rec.Code)
	}
	var body struct {
		Err string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("resposta não é JSON: %s", rec.Body.String())
	}
	if !strings.Contains(body.Err, "203.0.113.7") || !strings.Contains(body.Err, "rede local") {
		t.Errorf("mensagem não explica o que houve: %q", body.Err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "203.0.113.7:5"
	on.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "passou") {
		t.Errorf("tela também tinha de ser recusada: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/api/servers", nil)
	req.RemoteAddr = "203.0.113.7:5"
	off.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("com o modo desligado o IP público passa: status %d", rec.Code)
	}
}

func TestSecureHeaders(t *testing.T) {
	h := secureHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/servers", nil))
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("resposta de API sem no-store: %q", rec.Header().Get("Cache-Control"))
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("faltou nosniff")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("faltou X-Frame-Options")
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/assets/app.js", nil))
	if rec.Header().Get("Cache-Control") == "no-store" {
		t.Error("asset estático não precisa de no-store")
	}
}

func TestOverHTTPSOnlyBelievesALocalProxy(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:1"
	req.Header.Set("X-Forwarded-Proto", "https")
	if !overHTTPS(req) {
		t.Error("proxy local dizendo https devia valer")
	}

	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "203.0.113.7:1"
	req.Header.Set("X-Forwarded-Proto", "https")
	if overHTTPS(req) {
		t.Error("cabeçalho de quem veio da internet não vale")
	}

	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.0.2:1"
	if overHTTPS(req) {
		t.Error("sem TLS e sem cabeçalho não é https")
	}
}
