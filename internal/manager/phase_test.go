package manager

import "testing"

func TestPhaseOfRealLogLines(t *testing.T) {
	cases := []struct {
		line  string
		phase string
		pct   int
	}{
		{"[init] Starting the Minecraft server...", PhasePreparing, 0},
		{"[init] Checking type information", PhasePreparing, 0},
		{"[mc-image-helper] Downloading fabric-api", PhaseDownloading, 0},
		{"[init] Downloading mods/plugins from Modrinth", PhaseDownloading, 0},
		{"[14:02:01] [Server thread/INFO]: Loading properties", PhaseWorld, 0},
		{`[14:02:03] [Server thread/INFO]: Preparing level "world"`, PhaseWorld, 0},
		{"[14:02:08] [Worker-Main-1/INFO]: Preparing spawn area: 45%", PhaseWorld, 45},
		{`[14:02:31] [Server thread/INFO]: Done (31.456s)! For help, type "help"`, PhaseReady, 0},
		{"[14:03:00] [Server thread/INFO]: Edu joined the game", "", 0},
	}
	for _, c := range cases {
		phase, pct := phaseOf(c.line)
		if phase != c.phase || pct != c.pct {
			t.Errorf("phaseOf(%q) = %q/%d, queria %q/%d", c.line, phase, pct, c.phase, c.pct)
		}
	}
}

func TestPercentIn(t *testing.T) {
	cases := map[string]int{
		"preparing spawn area: 0%":   0,
		"preparing spawn area: 7%":   7,
		"preparing spawn area: 100%": 100,
		"preparing spawn area: 120%": 0,
		"sem numero %":               0,
		"sem porcento":               0,
	}
	for in, want := range cases {
		if got := percentIn(in); got != want {
			t.Errorf("percentIn(%q) = %d, queria %d", in, got, want)
		}
	}
}

func TestNotePhaseOnlyWhileStarting(t *testing.T) {
	g := &Manager{}
	s := &serverState{state: Running}
	g.notePhase(s, "[init] Starting the Minecraft server...")
	if s.phase != "" {
		t.Errorf("servidor no ar não devia voltar para fase de start: %q", s.phase)
	}

	s = &serverState{state: Starting}
	g.notePhase(s, "[init] Starting the Minecraft server...")
	g.notePhase(s, "[mc-image-helper] Downloading fabric-api")
	g.notePhase(s, "Preparing spawn area: 60%")
	g.notePhase(s, `Done (31.456s)! For help, type "help"`)
	g.notePhase(s, "[init] Downloading algo depois de pronto")

	if s.phase != PhaseReady {
		t.Errorf("fase final = %q, queria %q", s.phase, PhaseReady)
	}
	if len(s.phases) != 4 {
		t.Fatalf("queria 4 fases, veio %d: %+v", len(s.phases), s.phases)
	}
	if s.phases[2].Percent != 60 {
		t.Errorf("a porcentagem do mundo não foi guardada: %+v", s.phases[2])
	}
}

func TestPhaseNeverGoesBackwards(t *testing.T) {
	g := &Manager{}
	s := &serverState{state: Starting}
	g.notePhase(s, "[init] Starting the Minecraft server...")
	g.notePhase(s, "[mc-image-helper] Downloading fabric-api")
	g.notePhase(s, "[init] Setting initial memory to 2G")
	g.notePhase(s, "Preparing level \"world\"")
	g.notePhase(s, "[init] mais uma linha de init atrasada")

	if s.phase != PhaseWorld {
		t.Errorf("fase = %q, queria %q", s.phase, PhaseWorld)
	}
	if len(s.phases) != 3 {
		t.Errorf("queria 3 fases sem repetição, veio %d: %+v", len(s.phases), s.phases)
	}
}
