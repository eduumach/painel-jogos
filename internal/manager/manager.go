package manager

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"painel-jogos/internal/curseforge"
	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/games"
	"painel-jogos/internal/model"
	"painel-jogos/internal/modrinth"
	"painel-jogos/internal/options"
	"painel-jogos/internal/store"
	"painel-jogos/internal/templates"
)

const (
	Stopped  = "stopped"
	Starting = "starting"
	Running  = "running"
	Stopping = "stopping"
)

// Has to be larger than the template's STOP_DURATION, otherwise Docker kills
// the JVM mid-save, which is how a world gets corrupted.
const stopTimeoutSeconds = 300

const (
	stateInterval   = 5 * time.Second
	playersInterval = 20 * time.Second
	idleInterval    = 30 * time.Second
	wakeCooldown    = 2 * time.Minute
	// Big modpacks take a while to download before the server even starts.
	modApplyTimeout = 12 * time.Minute
)

type PortKeeper interface {
	Open(ctx context.Context, id string) error
	Close(id string)
}

type serverState struct {
	opMu sync.Mutex

	tpl templates.Template
	drv games.Driver

	cancelLog context.CancelFunc

	mu         sync.RWMutex
	cfg        model.Server
	exists     bool
	state      string
	action     string
	ip         string
	startedAt  time.Time
	memoryMB   float64
	players    []string
	maxPlayers int
	emptySince *time.Time
	lastWake   time.Time
	errMsg     string
	// crash survives the state refresh: a server that died while preparing
	// mods must keep saying so until someone starts it again.
	crash  string
	phase  string
	phases []PhaseStep
}

type Manager struct {
	op       options.Options
	st       *store.Store
	dk       *dockersvc.Client
	mr       *modrinth.Client
	cf       *curseforge.Client
	portaria PortKeeper

	ctx context.Context

	mu      sync.RWMutex
	servers map[string]*serverState
	order   []string

	subsMu      sync.Mutex
	subscribers map[chan struct{}]struct{}
}

func New(op options.Options, st *store.Store, dk *dockersvc.Client) (*Manager, error) {
	g := &Manager{
		op:          op,
		st:          st,
		dk:          dk,
		mr:          modrinth.New(),
		cf:          curseforge.New(),
		servers:     map[string]*serverState{},
		subscribers: map[chan struct{}]struct{}{},
		ctx:         context.Background(),
	}

	list, err := st.Servers()
	if err != nil {
		return nil, err
	}
	for _, servers := range list {
		if err := g.register(servers); err != nil {
			slog.Error("servidor ignorado", "server", servers.ID, "error", err)
		}
	}
	return g, nil
}

func (g *Manager) register(servers model.Server) error {
	s := &serverState{cfg: servers, state: Stopped}

	if servers.Demo.Active {
		s.state = servers.Demo.State
		if s.state == "" {
			s.state = Stopped
		}
		s.memoryMB = servers.Demo.MemoryMB
		s.exists = s.state != Stopped
		if servers.Demo.UptimeSeconds > 0 {
			s.startedAt = time.Now().Add(-time.Duration(servers.Demo.UptimeSeconds) * time.Second)
		}
	} else {
		tpl, ok := templates.Find(servers.Template)
		if !ok {
			return fmt.Errorf("template %q não exists (tem: %v)", servers.Template, templateNames())
		}
		drv := games.Find(tpl.Engine)
		if drv == nil {
			return fmt.Errorf("template %q pede o motor %q, que não exists (tem: %v)",
				tpl.ID, tpl.Engine, games.Engines())
		}
		s.tpl, s.drv = tpl, drv
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	if _, repetido := g.servers[servers.ID]; repetido {
		return fmt.Errorf("servidor %q já está registrado", servers.ID)
	}
	g.servers[servers.ID] = s
	g.order = append(g.order, servers.ID)
	return nil
}

func templateNames() []string {
	var out []string
	for _, t := range templates.All() {
		out = append(out, t.ID)
	}
	return out
}

func (g *Manager) find(id string) *serverState {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.servers[id]
}

func (g *Manager) all() []*serverState {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := make([]*serverState, 0, len(g.order))
	for _, id := range g.order {
		if s := g.servers[id]; s != nil {
			out = append(out, s)
		}
	}
	return out
}

func (g *Manager) Start(ctx context.Context, portaria PortKeeper) {
	g.ctx = ctx
	g.portaria = portaria

	if err := g.dk.EnsureNetwork(ctx, g.op.Network); err != nil {
		slog.Error("não consegui garantir a rede docker", "network", g.op.Network, "error", err)
	}
	g.reconcile(ctx)

	for _, s := range g.all() {
		if s.cfg.Demo.Active {
			continue
		}
		g.openPort(s)
		g.startLogWatcher(g.ctx, s)
	}

	go g.loop(ctx, stateInterval, g.stepState)
	go g.loop(ctx, playersInterval, g.stepPlayers)
	go g.loop(ctx, idleInterval, g.stepIdle)
}

// openPort always uses the manager's own context, never the one from an HTTP
// request: the listener and the player connections have to outlive the POST
// that created the server.
func (g *Manager) openPort(s *serverState) {
	if g.portaria == nil || s.cfg.GamePort == 0 {
		return
	}
	if err := g.portaria.Open(g.ctx, s.cfg.ID); err != nil {
		slog.Error("não consegui escutar a porta do jogo", "server", s.cfg.ID,
			"port", s.cfg.GamePort, "error", err)
		s.mu.Lock()
		s.errMsg = fmt.Sprintf("porta %d: %v", s.cfg.GamePort, err)
		s.mu.Unlock()
	}
}

func (g *Manager) startLogWatcher(ctx context.Context, s *serverState) {
	ctxLog, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancelLog = cancel
	s.mu.Unlock()
	go g.watchLogs(ctxLog, s)
}

func (g *Manager) loop(ctx context.Context, every time.Duration, step func(context.Context)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			step(ctx)
		}
	}
}

func (g *Manager) reconcile(ctx context.Context) {
	for _, s := range g.all() {
		if s.cfg.Demo.Active {
			continue
		}
		id := s.cfg.ID
		est, err := g.dk.Inspect(ctx, s.cfg.ContainerName())
		if err != nil {
			slog.Error("reconciliação: inspecionar falhou", "server", id, "error", err)
			continue
		}
		ready := false
		if est.Running && est.IP != "" {
			ready = s.drv.Ready(ctx, est.IP, s.cfg) == nil
		}

		switch {
		case ready:
			list, max, err := s.drv.Players(ctx, est.IP, s.cfg)
			if err != nil {
				slog.Error("reconciliação: `list` falhou", "server", id, "error", err)
				continue
			}
			closed, _ := g.applyPlayerList(s, list, time.Now(), "reconciliação: não estava mais no servidor")
			s.mu.Lock()
			s.state, s.ip, s.startedAt, s.exists = Running, est.IP, est.StartedAt, true
			s.players, s.maxPlayers = list, max
			s.mu.Unlock()
			slog.Info("reconciliado: servidor no ar", "server", id,
				"players", list, "sessions_closed", closed)

		default:
			n, err := g.st.CloseAllSessions(id, time.Now(), "reconciliação: controlador reiniciou")
			if err != nil {
				slog.Error("reconciliação: fechar sessões", "server", id, "error", err)
			}
			if n > 0 {
				_ = g.st.LogEvent(id, "reconciled",
					fmt.Sprintf("%d sessão(ões) aberta(s) fechada(s) na subida do controlador", n))
				slog.Info("reconciliado: sessões penduradas fechadas", "server", id, "n", n)
			}
			s.mu.Lock()
			s.exists = est.Exists
			s.ip, s.startedAt = est.IP, est.StartedAt
			if est.Running {
				s.state = Starting
			} else {
				s.state = Stopped
			}
			s.mu.Unlock()
		}

		s.mu.RLock()
		mustStart := s.cfg.AlwaysOn && s.state == Stopped
		s.mu.RUnlock()
		if mustStart {
			g.StartServer(ctx, id, "marcado como sempre ligado")
		}
	}
	g.notify()
}

func (g *Manager) applyPlayerList(s *serverState, list []string, em time.Time, motivoFim string) (closed, opened int) {
	id := s.cfg.ID
	inside := map[string]bool{}
	for _, p := range list {
		inside[p] = true
	}
	already, err := g.st.PlayersOnline(id)
	if err != nil {
		slog.Error("applyPlayerList: ler sessões abertas", "server", id, "error", err)
		return
	}
	hasSession := map[string]bool{}
	for _, p := range already {
		hasSession[p] = true
		if !inside[p] {
			if ok, err := g.st.CloseSession(id, p, em, motivoFim); err == nil && ok {
				closed++
				_ = g.st.LogEvent(id, "left", p+" (via RCON)")
			}
		}
	}
	for _, p := range list {
		if !hasSession[p] {
			if ok, err := g.st.OpenSession(id, p, em); err == nil && ok {
				opened++
				_ = g.st.LogEvent(id, "joined", p+" (via RCON)")
			}
		}
	}
	return
}

func (g *Manager) stepState(ctx context.Context) {
	for _, s := range g.all() {
		if s.cfg.Demo.Active {
			g.refreshDemo(s)
			continue
		}
		g.refreshState(ctx, s)
	}
	g.notify()
}

func (g *Manager) refreshDemo(s *serverState) {
	inside, err := g.st.PlayersOnline(s.cfg.ID)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == Running {
		s.players = inside
	} else {
		s.players = nil
	}
	if s.maxPlayers == 0 {
		if v := s.cfg.Env["MAX_PLAYERS"]; v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				s.maxPlayers = n
			}
		}
	}
}

func (g *Manager) refreshState(ctx context.Context, s *serverState) {
	est, err := g.dk.Inspect(ctx, s.cfg.ContainerName())
	if err != nil {
		s.mu.Lock()
		s.errMsg = "docker: " + err.Error()
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	previous := s.state
	action := s.action
	cfg := s.cfg
	s.exists = est.Exists
	s.errMsg = ""

	switch {
	case !est.Running:
		s.state = Stopped
		if action == "starting" || action == "preparing" {
			s.state = Starting
		}
		if s.state == Stopped {
			s.phase, s.phases = "", nil
		}
		s.ip = ""
		s.players = nil
		s.memoryMB = 0
	case action == "stopping":
		s.state = Stopping
		s.ip = est.IP
	default:
		s.ip = est.IP
		s.startedAt = est.StartedAt
		if previous == Running {
			s.state = Running
		} else {
			s.state = Starting
		}
	}
	estadoAgora := s.state
	ip := s.ip
	s.mu.Unlock()

	if estadoAgora == Starting && est.Running && ip != "" && action != "stopping" {
		if err := s.drv.Ready(ctx, ip, cfg); err == nil {
			s.mu.Lock()
			s.state = Running
			s.crash = ""
			if s.phase != "" && s.phase != PhaseReady {
				s.phase = PhaseReady
				s.phases = append(s.phases, PhaseStep{Phase: PhaseReady, At: time.Now().Unix()})
			}
			s.mu.Unlock()
			_ = g.st.LogEvent(cfg.ID, "ready", "servidor aceitando jogadores")
			slog.Info("servidor pronto", "server", cfg.ID)
			g.refreshPlayers(ctx, s)
		}
	}

	if estadoAgora == Stopped && action == "" && est.Exists && est.ExitCode != 0 {
		g.noteCrash(ctx, s, est.ExitCode)
	}

	if (previous == Running || previous == Stopping) && estadoAgora == Stopped {
		reason := "servidor desligado"
		if action == "" {
			reason = "servidor caiu ou foi desligado por fora do painel"
		}
		if n, err := g.st.CloseAllSessions(cfg.ID, time.Now(), reason); err == nil && n > 0 {
			_ = g.st.LogEvent(cfg.ID, "sessions_closed",
				fmt.Sprintf("%d jogador(es) estava(m) dentro: %s", n, reason))
		}
		s.mu.Lock()
		s.emptySince = nil
		s.mu.Unlock()
	}
}

func (g *Manager) stepPlayers(ctx context.Context) {
	for _, s := range g.all() {
		if s.cfg.Demo.Active {
			continue
		}
		s.mu.RLock()
		state := s.state
		s.mu.RUnlock()
		if state == Running {
			g.refreshPlayers(ctx, s)
		}
		if state == Running || state == Starting || state == Stopping {
			if mb, err := g.dk.MemoryMB(ctx, s.cfg.ContainerName()); err == nil {
				s.mu.Lock()
				s.memoryMB = mb
				s.mu.Unlock()
			}
		}
	}
	g.notify()
}

func (g *Manager) refreshPlayers(ctx context.Context, s *serverState) {
	s.mu.RLock()
	ip, cfg := s.ip, s.cfg
	s.mu.RUnlock()
	if ip == "" {
		return
	}
	list, max, err := s.drv.Players(ctx, ip, cfg)
	if err != nil {
		slog.Debug("`list` falhou", "server", cfg.ID, "error", err)
		return
	}
	g.applyPlayerList(s, list, time.Now(), "saída detectada pelo RCON")
	s.mu.Lock()
	s.players, s.maxPlayers = list, max
	s.mu.Unlock()
}

func (g *Manager) stepIdle(ctx context.Context) {
	now := time.Now()
	for _, s := range g.all() {
		if s.cfg.Demo.Active {
			continue
		}
		id := s.cfg.ID

		s.mu.RLock()
		state, action, cfg := s.state, s.action, s.cfg
		nJog := len(s.players)
		iniciado, emptySince := s.startedAt, s.emptySince
		s.mu.RUnlock()

		if cfg.AlwaysOn {
			if state == Stopped && action == "" {
				g.StartServer(ctx, id, "marcado como sempre ligado")
			}
			g.clearEmpty(s)
			continue
		}
		if action != "" || state != Running {
			if state != Running {
				g.clearEmpty(s)
			}
			continue
		}
		if nJog > 0 {
			g.clearEmpty(s)
			continue
		}
		if now.Sub(iniciado) < cfg.GracePeriod() {
			continue
		}
		if emptySince == nil {
			start := now
			if t, ok, _ := g.st.LastDeparture(id); ok && t.After(iniciado) && t.Before(now) {
				start = t
			}
			s.mu.Lock()
			s.emptySince = &start
			s.mu.Unlock()
			emptySince = &start
		}
		emptyFor := now.Sub(*emptySince)
		if emptyFor >= cfg.IdleTimeout() {
			detail := fmt.Sprintf("vazio há %s (limite de %d min)",
				emptyFor.Round(time.Second), cfg.IdleMinutes)
			slog.Info("desligando por inatividade", "server", id, "empty_for", emptyFor.Round(time.Second))
			go g.StopServer(context.WithoutCancel(ctx), id, "inatividade: "+detail)
		}
	}
}

func (g *Manager) clearEmpty(s *serverState) {
	s.mu.Lock()
	s.emptySince = nil
	s.mu.Unlock()
}

func (g *Manager) watchLogs(ctx context.Context, s *serverState) {
	for ctx.Err() == nil {
		s.mu.RLock()
		running := s.state == Starting || s.state == Running || s.state == Stopping
		s.mu.RUnlock()
		if !running {
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}
		if err := g.followOnce(ctx, s); err != nil && ctx.Err() == nil {
			slog.Debug("log do container terminou", "server", s.cfg.ID, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (g *Manager) followOnce(ctx context.Context, s *serverState) error {
	r, err := g.dk.FollowLogs(ctx, s.cfg.ContainerName(), time.Now())
	if err != nil {
		return err
	}
	defer r.Close()

	id := s.cfg.ID
	sc := newScanner(r)
	for sc.Scan() {
		g.notePhase(s, sc.Text())
		player, joined, ok := s.drv.ParseLog(sc.Text())
		if !ok {
			continue
		}
		now := time.Now()
		if joined {
			if isNew, err := g.st.OpenSession(id, player, now); err == nil && isNew {
				_ = g.st.LogEvent(id, "joined", player)
				slog.Info("jogador entrou", "server", id, "player", player)
			}
			g.clearEmpty(s)
		} else {
			if fechou, err := g.st.CloseSession(id, player, now, "saiu do jogo"); err == nil && fechou {
				_ = g.st.LogEvent(id, "left", player)
				slog.Info("jogador saiu", "server", id, "player", player)
			}
		}
		g.refreshPlayers(ctx, s)
		g.notify()
	}
	return sc.Err()
}

// noteCrash records a container that died on its own. Without it a server
// that failed to download its mods just looks asleep on the screen.
func (g *Manager) noteCrash(ctx context.Context, s *serverState, exitCode int) {
	s.mu.RLock()
	already, name, id := s.crash, s.cfg.ContainerName(), s.cfg.ID
	s.mu.RUnlock()
	if already != "" {
		return
	}

	lines, _ := g.dk.Logs(ctx, name, 200)
	failure, found := ExplainFailure(lines)
	if !found {
		failure = Failure{Summary: fmt.Sprintf("o servidor parou sozinho com código de saída %d", exitCode)}
	}

	s.mu.Lock()
	s.crash = failure.Summary
	s.mu.Unlock()

	detail := failure.Summary
	if failure.Hint != "" {
		detail += " — " + failure.Hint
	}
	_ = g.st.LogEvent(id, "crashed", detail)
	slog.Error("servidor morreu sozinho", "server", id, "exit", exitCode, "why", failure.Summary)
	g.notify()
}
