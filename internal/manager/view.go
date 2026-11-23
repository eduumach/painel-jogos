package manager

import (
	"context"
	"fmt"
	"time"

	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/games"
	"painel-jogos/internal/model"
	"painel-jogos/internal/modrinth"
	"painel-jogos/internal/store"
	"painel-jogos/internal/templates"
)

type ServerView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Template string `json:"template"`
	Game     string `json:"game"`

	State  string      `json:"state"`
	Action string      `json:"action"`
	Phase  string      `json:"phase,omitempty"`
	Phases []PhaseStep `json:"phases,omitempty"`
	Err    string      `json:"error,omitempty"`
	Demo   bool        `json:"demo"`

	Exists           bool     `json:"container_exists"`
	UptimeSeconds    int64    `json:"uptime_seconds"`
	MemoryMB         float64  `json:"memory_mb"`
	Players          []string `json:"players"`
	MaxPlayers       int      `json:"max_players"`
	EmptyForSeconds  int64    `json:"empty_for_seconds"`
	GraceLeftSeconds int64    `json:"grace_left_seconds"`

	AlwaysOn      bool     `json:"always_on"`
	IdleMinutes   int      `json:"idle_minutes"`
	GraceMinutes  int      `json:"grace_minutes"`
	GamePort      int      `json:"game_port"`
	PortPublished bool     `json:"port_published"`
	WakeOnConnect bool     `json:"wake_on_connect"`
	SleepingMOTD  string   `json:"sleeping_motd"`
	Whitelist     []string `json:"whitelist"`

	Image     string            `json:"image"`
	DataDir   string            `json:"data_dir"`
	Memory    string            `json:"memory"`
	Env       map[string]string `json:"env"`
	CreatedAt int64             `json:"created_at"`
}

func (g *Manager) View() []ServerView {
	srvs := g.all()
	out := make([]ServerView, 0, len(srvs))
	for _, s := range srvs {
		out = append(out, g.viewOf(s))
	}
	return out
}

func (g *Manager) ViewOf(id string) (ServerView, bool) {
	s := g.find(id)
	if s == nil {
		return ServerView{}, false
	}
	return g.viewOf(s), true
}

func (g *Manager) viewOf(s *serverState) ServerView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.cfg
	game := c.Template
	if tpl, ok := templates.Find(c.Template); ok {
		game = tpl.Name
	}
	v := ServerView{
		ID: c.ID, Name: c.Name, Template: c.Template, Game: game,
		State: s.state, Action: s.action, Err: firstNonEmpty(s.errMsg, s.crash), Demo: c.Demo.Active,
		Phase: s.phase, Phases: append([]PhaseStep(nil), s.phases...),
		Exists: s.exists, MemoryMB: round1(s.memoryMB),
		Players: s.players, MaxPlayers: s.maxPlayers,
		AlwaysOn:      c.AlwaysOn,
		IdleMinutes:   c.IdleMinutes,
		GraceMinutes:  c.GraceMinutes,
		GamePort:      c.GamePort,
		PortPublished: c.GamePort == 0 || g.op.PortPublished(c.GamePort),
		WakeOnConnect: c.WakeOnConnect,
		SleepingMOTD:  c.SleepingMOTD,
		Whitelist:     c.Whitelist,
		Image:         c.Image,
		DataDir:       c.DataDir,
		Memory:        c.Memory,
		Env:           c.Env,
		CreatedAt:     c.CreatedAt.Unix(),
	}
	if v.Players == nil {
		v.Players = []string{}
	}
	if v.Whitelist == nil {
		v.Whitelist = []string{}
	}
	if (s.state == Running || s.state == Starting) && !s.startedAt.IsZero() {
		v.UptimeSeconds = int64(time.Since(s.startedAt).Seconds())
	}
	if s.emptySince != nil {
		v.EmptyForSeconds = int64(time.Since(*s.emptySince).Seconds())
	}
	if s.state == Running && !c.AlwaysOn && !s.startedAt.IsZero() {
		if remaining := c.GracePeriod() - time.Since(s.startedAt); remaining > 0 {
			v.GraceLeftSeconds = int64(remaining.Seconds())
		}
	}
	return v
}

func (g *Manager) IDs() []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return append([]string(nil), g.order...)
}

func (g *Manager) Config(id string) (model.Server, bool) {
	s := g.find(id)
	if s == nil {
		return model.Server{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg, true
}

func (g *Manager) Protocol(id string) games.Protocol {
	s := g.find(id)
	if s == nil || s.drv == nil {
		return nil
	}
	return s.drv.Protocol()
}

func (g *Manager) Options() optionsView { return optionsView{g} }

type optionsView struct{ g *Manager }

func (o optionsView) Port() int       { return o.g.op.Port }
func (o optionsView) Data() string    { return o.g.op.Data }
func (o optionsView) Network() string { return o.g.op.Network }
func (o optionsView) PortRange() (int, int) {
	return o.g.op.GamePortMin, o.g.op.GamePortMax
}

type target struct {
	g *Manager
	s *serverState
}

func (g *Manager) Target(id string) games.Target {
	s := g.find(id)
	if s == nil {
		return nil
	}
	return target{g: g, s: s}
}

func (a target) State() string {
	a.s.mu.RLock()
	defer a.s.mu.RUnlock()
	return a.s.state
}

func (a target) Ready() bool { return a.State() == Running }

func (a target) Backend() string {
	a.s.mu.RLock()
	ip, tpl := a.s.ip, a.s.tpl
	a.s.mu.RUnlock()
	if ip == "" {
		return ""
	}
	return fmt.Sprintf("%s:%d", ip, tpl.InternalPort)
}

// MayWake is the authorization to start a server from the outside. The game
// port is exposed to the internet, so this is where it is decided who holds
// that power: only whitelisted names, and with a cooldown between wakes.
func (a target) MayWake(player string) (bool, string) {
	a.s.mu.RLock()
	cfg, state, action, last := a.s.cfg, a.s.state, a.s.action, a.s.lastWake
	a.s.mu.RUnlock()

	if len(cfg.Whitelist) == 0 {
		return false, games.ReasonEmptyWhitelist
	}
	if !cfg.InWhitelist(player) {
		return false, games.ReasonNotWhitelisted
	}
	if state != Stopped || action != "" {
		return true, ""
	}
	if !last.IsZero() && time.Since(last) < wakeCooldown {
		return false, games.ReasonWakeCooldown
	}
	return true, ""
}

func (a target) Wake(player, reason string) {
	a.s.mu.Lock()
	state, action := a.s.state, a.s.action
	if state == Stopped && action == "" {
		a.s.lastWake = time.Now()
	}
	id := a.s.cfg.ID
	a.s.mu.Unlock()

	if state != Stopped || action != "" {
		return
	}
	_ = a.g.st.LogEvent(id, "wake_on_connect", reason)
	_ = a.g.StartServer(context.Background(), id, reason)
}

var refusalReasonPT = map[string]string{
	games.ReasonNotWhitelisted: "não está na lista de quem pode jogar",
	games.ReasonEmptyWhitelist: "a lista de quem pode jogar está vazia",
	games.ReasonWakeCooldown:   "o servidor acabou de ser acordado",
}

func (a target) Refused(player, remoteIP, reason string) {
	a.s.mu.RLock()
	id := a.s.cfg.ID
	a.s.mu.RUnlock()
	_ = a.g.st.LogEvent(id, "login_refused",
		fmt.Sprintf("%s de %s — %s", player, remoteIP, refusalText(reason)))
}

func (g *Manager) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	g.subsMu.Lock()
	g.subscribers[ch] = struct{}{}
	g.subsMu.Unlock()
	return ch, func() {
		g.subsMu.Lock()
		delete(g.subscribers, ch)
		g.subsMu.Unlock()
	}
}

func (g *Manager) notify() {
	g.subsMu.Lock()
	defer g.subsMu.Unlock()
	for ch := range g.subscribers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (g *Manager) Store() *store.Store { return g.st }

func (g *Manager) Docker() *dockersvc.Client { return g.dk }

func (g *Manager) Modrinth() *modrinth.Client { return g.mr }

func round1(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

func demoLogLines(c model.Server) []string {
	base := time.Now().Add(-8 * time.Minute)
	t := func(d time.Duration) string { return base.Add(d).Format("15:04:05") }
	l := []string{
		fmt.Sprintf("[%s] [main/INFO]: (demonstração) iniciando %s", t(0), c.Name),
		fmt.Sprintf("[%s] [Server thread/INFO]: Preparing level \"world\"", t(12*time.Second)),
		fmt.Sprintf("[%s] [Server thread/INFO]: RCON running on 0.0.0.0:%d", t(38*time.Second), c.RconPort),
		fmt.Sprintf("[%s] [Server thread/INFO]: Done (41.2s)! For help, type \"help\"", t(41*time.Second)),
	}
	for i, j := range c.Whitelist {
		if i >= 3 {
			break
		}
		l = append(l, fmt.Sprintf("[%s] [Server thread/INFO]: %s joined the game",
			t(time.Duration(70+i*95)*time.Second), j))
	}
	l = append(l, "", "— este é um servidor de demonstração: o log acima é fictício —")
	return l
}

func refusalText(reason string) string {
	if t, ok := refusalReasonPT[reason]; ok {
		return t
	}
	return reason
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
