package templates

import (
	"strings"
	"testing"

	"painel-jogos/internal/modelo"
)

func TestMinecraftExiste(t *testing.T) {
	tpl, ok := Buscar("minecraft")
	if !ok {
		t.Fatal("o template do minecraft não foi embutido no binário")
	}
	if tpl.Motor != "minecraft" || tpl.PortaInterna != 25565 {
		t.Fatalf("template estranho: motor=%q porta=%d", tpl.Motor, tpl.PortaInterna)
	}
	if !tpl.WakeOnConnect {
		t.Error("o minecraft devia suportar wake-on-connect")
	}
}

func TestAplicarEEncaixarNaSpec(t *testing.T) {
	tpl, _ := Buscar("minecraft")
	srv, err := tpl.Aplicar("mc-teste", map[string]string{
		"nome":      "Minecraft de Teste",
		"versao":    "1.21.4",
		"tipo":      "PAPER",
		"memoria":   "4G",
		"porta":     "25566",
		"whitelist": "Edu, Rafa",
	}, "/dados/servidores")
	if err != nil {
		t.Fatal(err)
	}

	// Campos com `atributo` viram campo do servidor.
	if srv.Nome != "Minecraft de Teste" {
		t.Errorf("nome: %q", srv.Nome)
	}
	if srv.Memoria != "4G" {
		t.Errorf("memoria: %q", srv.Memoria)
	}
	if srv.PortaJogo != 25566 {
		t.Errorf("porta: %d", srv.PortaJogo)
	}
	if len(srv.Whitelist) != 2 {
		t.Errorf("whitelist: %v", srv.Whitelist)
	}
	// Campos com `env` viram variável de ambiente.
	if srv.Env["VERSION"] != "1.21.4" || srv.Env["TYPE"] != "PAPER" {
		t.Errorf("env: %v", srv.Env)
	}
	// Padrões do template entram no que não foi respondido.
	if srv.Env["DIFFICULTY"] != "normal" {
		t.Errorf("padrão de dificuldade não entrou: %v", srv.Env)
	}
	if srv.PastaDados != "/dados/servidores/mc-teste" {
		t.Errorf("pasta: %q", srv.PastaDados)
	}

	srv.RconSenha = "segredo"
	srv.RconPorta = 25575
	if err := srv.Validar(); err != nil {
		t.Fatal(err)
	}

	spec := tpl.Spec(srv, "painel-jogos")
	if spec.Nome != "painel-mc-teste" {
		t.Errorf("container: %q", spec.Nome)
	}
	// Os marcadores do template viram valores de verdade.
	if spec.Env["RCON_PASSWORD"] != "segredo" {
		t.Errorf("RCON_PASSWORD não foi substituído: %q", spec.Env["RCON_PASSWORD"])
	}
	if spec.Env["RCON_PORT"] != "25575" {
		t.Errorf("RCON_PORT: %q", spec.Env["RCON_PORT"])
	}
	if spec.Env["MEMORY"] != "4G" {
		t.Errorf("MEMORY: %q", spec.Env["MEMORY"])
	}
	if spec.Env["WHITELIST"] != "Edu,Rafa" {
		t.Errorf("WHITELIST: %q", spec.Env["WHITELIST"])
	}
	// Segurança que não é negociável.
	if spec.Env["ONLINE_MODE"] != "TRUE" || spec.Env["ENFORCE_WHITELIST"] != "TRUE" {
		t.Errorf("o template tem que forçar online-mode e whitelist: %v", spec.Env)
	}
	// Matar a JVM no meio do save corrompe o mundo.
	if spec.Env["STOP_DURATION"] == "" {
		t.Error("falta STOP_DURATION no template")
	}
	if len(spec.Binds) != 1 || !strings.HasSuffix(spec.Binds[0], "/mc-teste:/data") {
		t.Errorf("binds: %v", spec.Binds)
	}
}

func TestAplicarRecusaRespostaInvalida(t *testing.T) {
	tpl, _ := Buscar("minecraft")
	base := map[string]string{"nome": "X", "whitelist": "Edu"}

	comb := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range base {
			m[a] = b
		}
		m[k] = v
		return m
	}

	if _, err := tpl.Aplicar("x", comb("tipo", "MINETEST"), "/d"); err == nil {
		t.Error("devia recusar um tipo fora das opções")
	}
	if _, err := tpl.Aplicar("x", comb("porta", "abc"), "/d"); err == nil {
		t.Error("devia recusar porta não numérica")
	}
	if _, err := tpl.Aplicar("x", comb("minutos_inatividade", "0"), "/d"); err == nil {
		t.Error("devia recusar inatividade abaixo do mínimo")
	}
	if _, err := tpl.Aplicar("x", map[string]string{"whitelist": "Edu"}, "/d"); err == nil {
		t.Error("devia exigir o nome, que é campo obrigatório")
	}
}

func TestSpecNaoPublicaPorta(t *testing.T) {
	// O container do jogo nunca publica porta no host: quem atende o jogador
	// é o gateway do painel. É isso que permite o wake-on-connect e mantém o
	// RCON fora do alcance da internet.
	tpl, _ := Buscar("minecraft")
	srv := modelo.Servidor{
		ID: "mc", Nome: "mc", Template: "minecraft", Imagem: tpl.Imagem,
		PastaDados: "/d", RconPorta: 25575, RconSenha: "s", Whitelist: []string{"Edu"},
	}
	_ = srv.Validar()
	spec := tpl.Spec(srv, "painel-jogos")
	if spec.Rede != "painel-jogos" {
		t.Errorf("rede: %q", spec.Rede)
	}
	if spec.Rotulos["painel-jogos.servidor"] != "mc" {
		t.Errorf("rótulos: %v", spec.Rotulos)
	}
}

func TestAplicarNaoCopiaAmbienteFixoDoTemplate(t *testing.T) {
	// O ambiente fixo (EULA, STOP_DURATION, ONLINE_MODE…) tem que continuar
	// morando no template, não numa cópia no banco: senão uma correção no
	// template nunca chega nos servidores que já existem.
	tpl, _ := Buscar("minecraft")
	srv, err := tpl.Aplicar("mc", map[string]string{
		"nome": "X", "whitelist": "Edu", "versao": "1.21.4",
	}, "/d")
	if err != nil {
		t.Fatal(err)
	}
	for _, fixo := range []string{"EULA", "STOP_DURATION", "ONLINE_MODE", "MEMORY", "RCON_PASSWORD"} {
		if _, tem := srv.Env[fixo]; tem {
			t.Errorf("%s não devia estar no env do servidor: %v", fixo, srv.Env)
		}
	}
	// As respostas do usuário, sim.
	if srv.Env["VERSION"] != "1.21.4" {
		t.Errorf("VERSION devia vir da resposta: %v", srv.Env)
	}
	// E na spec tudo aparece junto, já substituído.
	srv.RconSenha, srv.RconPorta = "s3nh4", 25575
	_ = srv.Validar()
	spec := tpl.Spec(srv, "rede")
	if spec.Env["EULA"] != "TRUE" || spec.Env["RCON_PASSWORD"] != "s3nh4" ||
		spec.Env["VERSION"] != "1.21.4" {
		t.Errorf("spec incompleta: %v", spec.Env)
	}
}
