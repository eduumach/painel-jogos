package store

import (
	"testing"
	"time"

	"painel-jogos/internal/model"
)

func fakeServer(id string) model.Server {
	s := model.Server{
		ID: id, Name: id, Template: "minecraft",
		Image: "itzg/minecraft-server:latest", DataDir: "/dados/" + id,
		Memory: "2G", GamePort: 25565, RconPort: 25575, RconPassword: "s3gr3d0",
		WakeOnConnect: true, Whitelist: []string{"Edu"},
		Env:       map[string]string{"VERSION": "1.21.4"},
		CreatedAt: time.Now(),
	}
	_ = s.Validate()
	return s
}

func TestServerRoundTrip(t *testing.T) {
	st := openTest(t)
	original := fakeServer("mc")
	if err := st.CreateServer(original); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateServer(original); err == nil {
		t.Error("criar com id repetido devia falhar")
	}

	got, exists, err := st.Server("mc")
	if err != nil || !exists {
		t.Fatalf("exists=%v err=%v", exists, err)
	}
	if got.Name != original.Name || got.Memory != original.Memory ||
		got.GamePort != original.GamePort || got.RconPassword != original.RconPassword ||
		!got.WakeOnConnect {
		t.Fatalf("voltou diferente: %+v", got)
	}
	if len(got.Whitelist) != 1 || got.Whitelist[0] != "Edu" {
		t.Errorf("whitelist: %v", got.Whitelist)
	}
	if got.Env["VERSION"] != "1.21.4" {
		t.Errorf("env: %v", got.Env)
	}
}

func TestPortInUse(t *testing.T) {
	st := openTest(t)
	st.CreateServer(fakeServer("mc1"))
	second := fakeServer("mc2")
	second.GamePort = 25566
	st.CreateServer(second)

	if who, _ := st.PortInUse(25565, "mc2"); who != "mc1" {
		t.Errorf("a 25565 é do mc1, veio %q", who)
	}
	if who, _ := st.PortInUse(25565, "mc1"); who != "" {
		t.Errorf("não devia conflitar consigo mesmo: %q", who)
	}
	if who, _ := st.PortInUse(25599, ""); who != "" {
		t.Errorf("porta livre devia dar vazio: %q", who)
	}
}

func TestSetWhitelistAndAlwaysOn(t *testing.T) {
	st := openTest(t)
	st.CreateServer(fakeServer("mc"))

	if err := st.SetWhitelist("mc", []string{"Edu", "Rafa", "Bia"}); err != nil {
		t.Fatal(err)
	}
	s, _, _ := st.Server("mc")
	if len(s.Whitelist) != 3 {
		t.Fatalf("whitelist: %v", s.Whitelist)
	}
	if err := st.SetWhitelist("mc", nil); err != nil {
		t.Fatal(err)
	}
	s, _, _ = st.Server("mc")
	if len(s.Whitelist) != 0 {
		t.Fatalf("whitelist devia ficar vazia: %v", s.Whitelist)
	}

	if err := st.SetAlwaysOn("mc", true); err != nil {
		t.Fatal(err)
	}
	s, _, _ = st.Server("mc")
	if !s.AlwaysOn {
		t.Error("always_on não persistiu")
	}
}

func TestDeleteServer(t *testing.T) {
	st := openTest(t)
	st.CreateServer(fakeServer("mc"))
	if err := st.DeleteServer("mc"); err != nil {
		t.Fatal(err)
	}
	if _, exists, _ := st.Server("mc"); exists {
		t.Error("servidor continua no banco")
	}
}

func TestSettings(t *testing.T) {
	st := openTest(t)
	if _, ok, _ := st.Setting(KeyPasswordHash); ok {
		t.Error("banco novo não devia ter senha")
	}
	if err := st.SetSetting(KeyPasswordHash, "hash1"); err != nil {
		t.Fatal(err)
	}
	v, ok, _ := st.Setting(KeyPasswordHash)
	if !ok || v != "hash1" {
		t.Fatalf("ajuste: %q %v", v, ok)
	}
	st.SetSetting(KeyPasswordHash, "hash2")
	v, _, _ = st.Setting(KeyPasswordHash)
	if v != "hash2" {
		t.Fatalf("ajuste não sobrescreveu: %q", v)
	}
}

// TestCreateRemoveCreateSamePort is the cycle the panel has to survive:
// a removed server must free its port for the next one, right away.
func TestCreateRemoveCreateSamePort(t *testing.T) {
	st := openTest(t)

	first := fakeServer("mc-um")
	first.GamePort = 25566
	if err := st.CreateServer(first); err != nil {
		t.Fatal(err)
	}
	if who, _ := st.PortInUse(25566, ""); who != "mc-um" {
		t.Fatalf("a porta devia estar com mc-um, veio %q", who)
	}

	if err := st.DeleteServer("mc-um"); err != nil {
		t.Fatal(err)
	}
	if who, err := st.PortInUse(25566, ""); err != nil || who != "" {
		t.Fatalf("depois de remover, a porta tem que estar livre: %q (%v)", who, err)
	}

	second := fakeServer("mc-dois")
	second.GamePort = 25566
	if err := st.CreateServer(second); err != nil {
		t.Fatalf("criar na mesma porta depois de remover: %v", err)
	}
	got, exists, err := st.Server("mc-dois")
	if err != nil || !exists {
		t.Fatalf("exists=%v err=%v", exists, err)
	}
	if got.GamePort != 25566 {
		t.Errorf("porta: %d", got.GamePort)
	}

	// E o id antigo volta a estar livre também.
	again := fakeServer("mc-um")
	again.GamePort = 25567
	if err := st.CreateServer(again); err != nil {
		t.Fatalf("recriar o id removido: %v", err)
	}
}
