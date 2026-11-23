package manager

import (
	"strconv"
	"strings"
	"time"
)

const (
	PhasePreparing   = "preparing"
	PhaseDownloading = "downloading"
	PhaseWorld       = "world"
	PhaseReady       = "ready"
)

type PhaseStep struct {
	Phase   string `json:"phase"`
	At      int64  `json:"at"`
	Percent int    `json:"percent,omitempty"`
}

// Ligar um Minecraft tem fases conhecidas e o container as escreve no log:
// lê-las é mais honesto do que girar um spinner por dois minutos.
func phaseOf(line string) (string, int) {
	l := strings.ToLower(line)
	switch {
	case strings.Contains(l, "done (") && strings.Contains(l, "help"):
		return PhaseReady, 0
	case strings.Contains(l, "preparing spawn area"):
		return PhaseWorld, percentIn(l)
	case strings.Contains(l, "preparing level"),
		strings.Contains(l, "starting minecraft server"),
		strings.Contains(l, "loading properties"),
		strings.Contains(l, "preparing start region"):
		return PhaseWorld, 0
	case strings.Contains(l, "downloading"),
		strings.Contains(l, "mc-image-helper"),
		strings.Contains(l, "modrinth"),
		strings.Contains(l, "curseforge"):
		return PhaseDownloading, 0
	case strings.Contains(l, "[init]"),
		strings.Contains(l, "autopause"),
		strings.Contains(l, "checking type information"):
		return PhasePreparing, 0
	}
	return "", 0
}

func percentIn(line string) int {
	i := strings.LastIndex(line, "%")
	if i <= 0 {
		return 0
	}
	start := i
	for start > 0 && line[start-1] >= '0' && line[start-1] <= '9' {
		start--
	}
	n, err := strconv.Atoi(line[start:i])
	if err != nil || n < 0 || n > 100 {
		return 0
	}
	return n
}

var phaseOrder = map[string]int{
	PhasePreparing: 0, PhaseDownloading: 1, PhaseWorld: 2, PhaseReady: 3,
}

func (g *Manager) notePhase(s *serverState, line string) {
	phase, percent := phaseOf(line)
	if phase == "" {
		return
	}

	s.mu.Lock()
	// O itzg volta a escrever linhas de [init] depois de baixar os mods: a
	// fase só anda para a frente, senão a tela fica pulando para trás.
	if s.state != Starting || s.phase == PhaseReady ||
		(s.phase != "" && phaseOrder[phase] < phaseOrder[s.phase]) {
		s.mu.Unlock()
		return
	}
	changed := s.phase != phase
	if changed {
		s.phase = phase
		s.phases = append(s.phases, PhaseStep{Phase: phase, At: time.Now().Unix()})
	}
	if percent > 0 && len(s.phases) > 0 {
		s.phases[len(s.phases)-1].Percent = percent
		changed = changed || percent%10 == 0
	}
	s.mu.Unlock()

	if changed {
		g.notify()
	}
}

func (g *Manager) beginPhases(s *serverState) {
	s.mu.Lock()
	s.phase = PhasePreparing
	s.phases = []PhaseStep{{Phase: PhasePreparing, At: time.Now().Unix()}}
	s.mu.Unlock()
}

func (g *Manager) clearPhases(s *serverState) {
	s.mu.Lock()
	s.phase, s.phases = "", nil
	s.mu.Unlock()
}
