package templates

import (
	"strings"
	"testing"

	"painel-jogos/internal/model"
)

func TestMinecraftTemplateExists(t *testing.T) {
	tpl, ok := Find("minecraft")
	if !ok {
		t.Fatal("o template do minecraft não foi embutido no binário")
	}
	if tpl.Engine != "minecraft" || tpl.InternalPort != 25565 {
		t.Fatalf("template estranho: motor=%q porta=%d", tpl.Engine, tpl.InternalPort)
	}
	if !tpl.WakeOnConnect {
		t.Error("o minecraft devia suportar wake-on-connect")
	}
}

func TestApplyFillsTheSpec(t *testing.T) {
	tpl, _ := Find("minecraft")
	srv, err := tpl.Apply("mc-teste", map[string]string{
		"name":      "Minecraft de Teste",
		"version":   "1.21.4",
		"type":      "PAPER",
		"memory":    "4G",
		"port":      "25566",
		"whitelist": "Edu, Rafa",
	}, "/data/servidores")
	if err != nil {
		t.Fatal(err)
	}

	if srv.Name != "Minecraft de Teste" {
		t.Errorf("nome: %q", srv.Name)
	}
	if srv.Memory != "4G" {
		t.Errorf("memoria: %q", srv.Memory)
	}
	if srv.GamePort != 25566 {
		t.Errorf("porta: %d", srv.GamePort)
	}
	if len(srv.Whitelist) != 2 {
		t.Errorf("whitelist: %v", srv.Whitelist)
	}
	if srv.Env["VERSION"] != "1.21.4" || srv.Env["TYPE"] != "PAPER" {
		t.Errorf("env: %v", srv.Env)
	}
	if srv.Env["DIFFICULTY"] != "normal" {
		t.Errorf("padrão de dificuldade não entrou: %v", srv.Env)
	}
	if srv.DataDir != "/data/servidores/mc-teste" {
		t.Errorf("pasta: %q", srv.DataDir)
	}

	srv.RconPassword = "segredo"
	srv.RconPort = 25575
	if err := srv.Validate(); err != nil {
		t.Fatal(err)
	}

	spec := tpl.Spec(srv, "painel-jogos")
	if spec.Name != "painel-mc-teste" {
		t.Errorf("container: %q", spec.Name)
	}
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
	if spec.Env["ONLINE_MODE"] != "TRUE" || spec.Env["ENFORCE_WHITELIST"] != "TRUE" {
		t.Errorf("o template tem que forçar online-mode e whitelist: %v", spec.Env)
	}
	if spec.Env["STOP_DURATION"] == "" {
		t.Error("falta STOP_DURATION no template")
	}
	if len(spec.Binds) != 1 || !strings.HasSuffix(spec.Binds[0], "/mc-teste:/data") {
		t.Errorf("binds: %v", spec.Binds)
	}
}

func TestApplyRejectsInvalidAnswer(t *testing.T) {
	tpl, _ := Find("minecraft")
	base := map[string]string{"name": "X", "whitelist": "Edu"}

	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range base {
			m[a] = b
		}
		m[k] = v
		return m
	}

	if _, err := tpl.Apply("x", with("type", "MINETEST"), "/d"); err == nil {
		t.Error("devia recusar um tipo fora das opções")
	}
	if _, err := tpl.Apply("x", with("port", "abc"), "/d"); err == nil {
		t.Error("devia recusar porta não numérica")
	}
	if _, err := tpl.Apply("x", with("idle_minutes", "0"), "/d"); err == nil {
		t.Error("devia recusar inatividade abaixo do mínimo")
	}
	if _, err := tpl.Apply("x", map[string]string{"whitelist": "Edu"}, "/d"); err == nil {
		t.Error("devia exigir o nome, que é campo obrigatório")
	}
}

func TestSpecPublishesNoPort(t *testing.T) {
	tpl, _ := Find("minecraft")
	srv := model.Server{
		ID: "mc", Name: "mc", Template: "minecraft", Image: tpl.Image,
		DataDir: "/d", RconPort: 25575, RconPassword: "s", Whitelist: []string{"Edu"},
	}
	_ = srv.Validate()
	spec := tpl.Spec(srv, "painel-jogos")
	if spec.Network != "painel-jogos" {
		t.Errorf("network: %q", spec.Network)
	}
	if spec.Labels["painel-jogos.servidor"] != "mc" {
		t.Errorf("rótulos: %v", spec.Labels)
	}
}

func TestApplyDoesNotCopyTemplateEnv(t *testing.T) {
	tpl, _ := Find("minecraft")
	srv, err := tpl.Apply("mc", map[string]string{
		"name": "X", "whitelist": "Edu", "version": "1.21.4",
	}, "/d")
	if err != nil {
		t.Fatal(err)
	}
	for _, fixo := range []string{"EULA", "STOP_DURATION", "ONLINE_MODE", "MEMORY", "RCON_PASSWORD"} {
		if _, tem := srv.Env[fixo]; tem {
			t.Errorf("%s não devia estar no env do servidor: %v", fixo, srv.Env)
		}
	}
	if srv.Env["VERSION"] != "1.21.4" {
		t.Errorf("VERSION devia vir da resposta: %v", srv.Env)
	}
	srv.RconPassword, srv.RconPort = "s3nh4", 25575
	_ = srv.Validate()
	spec := tpl.Spec(srv, "network")
	if spec.Env["EULA"] != "TRUE" || spec.Env["RCON_PASSWORD"] != "s3nh4" ||
		spec.Env["VERSION"] != "1.21.4" {
		t.Errorf("spec incompleta: %v", spec.Env)
	}
}

func TestNoMachineSpecificText(t *testing.T) {
	banned := []string{"dragon", "jellyfin", "compose.yml", "/home/", "tailscale", "dudu"}
	for _, tpl := range All() {
		fields := []string{tpl.Name, tpl.Description}
		for _, f := range tpl.Fields {
			fields = append(fields, f.Label, f.Help, f.Default)
		}
		for _, v := range tpl.Env {
			fields = append(fields, v)
		}
		for _, text := range fields {
			low := strings.ToLower(text)
			for _, bad := range banned {
				if strings.Contains(low, bad) {
					t.Errorf("template %s fala da máquina de alguém (%q): %q", tpl.ID, bad, text)
				}
			}
		}
	}
}
