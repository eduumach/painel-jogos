package web

import (
	"strings"
	"testing"

	"painel-jogos/internal/templates"
)

func TestMemoryToMB(t *testing.T) {
	cases := map[string]float64{
		"2G": 2048, "512M": 512, "1g": 1024, "": 0, "bogus": 0,
	}
	for in, want := range cases {
		if got := memoryToMB(in); got != want {
			t.Errorf("memoryToMB(%q) = %v, queria %v", in, got, want)
		}
	}
}

func TestMemoryOptionsFitTheMachine(t *testing.T) {
	all := []string{"1G", "2G", "3G", "4G", "6G", "8G"}

	if got := memoryOptions(all, 0); len(got) != len(all) {
		t.Errorf("sem número do docker as opções têm de ficar inteiras: %v", got)
	}

	got := memoryOptions(all, 4096)
	want := []string{"1G", "2G"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("máquina de 4 GB: %v, queria %v", got, want)
	}

	if got := memoryOptions([]string{"4G", "8G"}, 1024); len(got) != 1 || got[0] != "4G" {
		t.Errorf("a menor opção sempre fica, mesmo acima do teto: %v", got)
	}
}

func TestMemoryHelpNeverNamesAMachine(t *testing.T) {
	generic := memoryHelp(0)
	if strings.Contains(generic, "GB") {
		t.Errorf("sem dado do docker a dica não pode citar número: %q", generic)
	}
	withRAM := memoryHelp(15872)
	if !strings.Contains(withRAM, "15,5 GB") {
		t.Errorf("a dica tem de usar a RAM medida: %q", withRAM)
	}
	for _, bad := range []string{"dragon", "Jellyfin", "compose.yml", "/home/"} {
		if strings.Contains(strings.ToLower(withRAM+generic), strings.ToLower(bad)) {
			t.Errorf("a dica fala da máquina de alguém (%q): %q", bad, withRAM)
		}
	}
}

func TestAdaptTemplatesUsesThisMachine(t *testing.T) {
	in := []templates.Template{{
		ID: "x",
		Fields: []templates.Field{
			{Key: "port", Attribute: "game_port", Default: "25565", Min: 25565, Max: 25570},
			{Key: "memory", Attribute: "memory", Default: "2G",
				Options: []string{"1G", "2G", "4G", "8G"}},
			{Key: "motd", Default: "oi"},
		},
	}}

	out := adaptTemplates(in, 30000, 30002, 4096)
	port, memory, motd := out[0].Fields[0], out[0].Fields[1], out[0].Fields[2]

	if port.Min != 30000 || port.Max != 30002 {
		t.Errorf("a faixa de portas tem de vir das opções: %d-%d", port.Min, port.Max)
	}
	if port.Default != "30000" {
		t.Errorf("porta padrão fora da faixa: %q", port.Default)
	}
	if !strings.Contains(port.Help, "30000 a 30002") {
		t.Errorf("a dica da porta tem de dizer a faixa real: %q", port.Help)
	}
	if strings.Join(memory.Options, ",") != "1G,2G" {
		t.Errorf("opções de RAM não couberam na máquina: %v", memory.Options)
	}
	if !strings.Contains(memory.Help, "4,0 GB") {
		t.Errorf("a dica de RAM tem de usar o número do docker: %q", memory.Help)
	}
	if motd.Default != "oi" || motd.Help != "" {
		t.Errorf("campo sem atributo não devia mudar: %+v", motd)
	}

	if len(in[0].Fields) == 0 || in[0].Fields[0].Min != 25565 {
		t.Error("adaptTemplates não pode alterar o template embutido")
	}
}

func TestAdaptTemplatesKeepsDefaultWhenMemoryUnknown(t *testing.T) {
	in := []templates.Template{{Fields: []templates.Field{
		{Attribute: "memory", Default: "2G", Options: []string{"1G", "2G", "4G"}},
	}}}
	out := adaptTemplates(in, 25565, 25570, 0)
	if out[0].Fields[0].Default != "2G" {
		t.Errorf("sem RAM medida o padrão fica: %q", out[0].Fields[0].Default)
	}
}

func TestGeneratedAvatarIsSafe(t *testing.T) {
	svg := generatedAvatar(`<script>alert(1)</script>`)
	if strings.Contains(svg, "<script") {
		t.Errorf("o avatar desenhado deixou passar marcação: %q", svg)
	}
	if !strings.Contains(svg, "<svg") || !strings.Contains(svg, "</svg>") {
		t.Errorf("não saiu um svg: %q", svg)
	}

	a := generatedAvatar("Edu")
	if a != generatedAvatar("Edu") {
		t.Error("o avatar desenhado tem de ser sempre igual para o mesmo nick")
	}
	if a == generatedAvatar("Rafa") {
		t.Error("nicks diferentes deviam dar cores diferentes")
	}
	if !strings.Contains(generatedAvatar("Zé_Carlos"), ">ZC<") {
		t.Errorf("iniciais erradas: %q", generatedAvatar("Zé_Carlos"))
	}
}
