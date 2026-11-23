package web

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"painel-jogos/internal/dockersvc"
	"painel-jogos/internal/manager"
	"painel-jogos/internal/mcp"
	"painel-jogos/internal/model"
	"painel-jogos/internal/store"
	"painel-jogos/internal/templates"
)

//go:embed all:dist
var dist embed.FS

type Server struct {
	g     *manager.Manager
	ses   *sessionStore
	mux   *http.ServeMux
	login *loginGuard

	hostMu   sync.Mutex
	host     dockersvc.HostInfo
	hostAt   time.Time
	hostOnce bool
	refused  map[string]time.Time
}

func New(g *manager.Manager) (*Server, error) {
	s := &Server{
		g:       g,
		ses:     newSessionStore(),
		mux:     http.NewServeMux(),
		login:   newLoginGuard(),
		refused: map[string]time.Time{},
	}
	if err := s.routes(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) Handler() http.Handler {
	return accessLog(secureHeaders(localOnlyGuard(s.localOnly, s.noteRefusal, s.mux)))
}

func (s *Server) routes() error {
	m := s.mux

	m.HandleFunc("GET /api/me", s.getMe)
	m.HandleFunc("POST /api/setup", s.postSetup)
	m.HandleFunc("POST /api/login", s.postLogin)
	m.HandleFunc("POST /api/logout", s.postLogout)
	m.HandleFunc("POST /api/password", s.requireAdmin(s.postPassword))

	m.HandleFunc("GET /api/templates", s.require(store.ScopeRead, s.getTemplates))
	m.HandleFunc("POST /api/servers", s.requireAdmin(s.postCreateServer))

	m.HandleFunc("GET /api/servers", s.require(store.ScopeRead, s.getServers))
	m.HandleFunc("GET /api/servers/{id}", s.require(store.ScopeRead, s.getServer))
	m.HandleFunc("PATCH /api/servers/{id}", s.requireAdmin(s.patchServer))
	m.HandleFunc("DELETE /api/servers/{id}", s.requireAdmin(s.deleteServer))
	m.HandleFunc("POST /api/servers/{id}/start", s.require(store.ScopeOperate, s.postAction("start")))
	m.HandleFunc("POST /api/servers/{id}/stop", s.require(store.ScopeOperate, s.postAction("stop")))
	m.HandleFunc("POST /api/servers/{id}/restart", s.require(store.ScopeOperate, s.postAction("restart")))
	m.HandleFunc("POST /api/servers/{id}/recreate", s.require(store.ScopeOperate, s.postAction("recreate")))
	m.HandleFunc("GET /api/servers/{id}/logs", s.require(store.ScopeRead, s.getLogs))
	m.HandleFunc("GET /api/servers/{id}/sessions", s.require(store.ScopeRead, s.getSessions))
	m.HandleFunc("GET /api/servers/{id}/rcon-password", s.requireAdmin(s.getRconPassword))

	m.HandleFunc("GET /api/servers/{id}/mods", s.require(store.ScopeRead, s.getMods))
	m.HandleFunc("GET /api/servers/{id}/mods/search", s.require(store.ScopeRead, s.getModSearch))
	m.HandleFunc("POST /api/servers/{id}/mods", s.requireAdmin(s.postMod))
	m.HandleFunc("DELETE /api/servers/{id}/mods/{slug}", s.requireAdmin(s.deleteMod))
	m.HandleFunc("POST /api/servers/{id}/mods/apply", s.requireAdmin(s.postApplyMods))
	m.HandleFunc("POST /api/servers/{id}/mods/allow-beta", s.requireAdmin(s.postAllowBeta))
	m.HandleFunc("POST /api/servers/{id}/modpack", s.requireAdmin(s.postModpack))
	m.HandleFunc("GET /api/servers/{id}/mrpack", s.require(store.ScopePack, s.getMrpack))
	m.HandleFunc("POST /api/servers/{id}/pack-link", s.requireAdmin(s.postPackLink))

	m.HandleFunc("GET /api/security", s.require(store.ScopeRead, s.getSecurity))
	m.HandleFunc("POST /api/security", s.requireAdmin(s.postSecurity))

	m.HandleFunc("GET /api/curseforge", s.require(store.ScopeRead, s.getCurseForge))
	m.HandleFunc("POST /api/curseforge", s.requireAdmin(s.postCurseForge))

	m.HandleFunc("GET /api/tokens", s.requireAdmin(s.getTokens))
	m.HandleFunc("POST /api/tokens", s.requireAdmin(s.postToken))
	m.HandleFunc("DELETE /api/tokens/{id}", s.requireAdmin(s.deleteToken))

	m.HandleFunc("GET /api/players", s.require(store.ScopeRead, s.getPlayers))
	m.HandleFunc("GET /api/players/{nick}/avatar", s.require(store.ScopeRead, s.getAvatar))
	m.HandleFunc("GET /api/events", s.require(store.ScopeRead, s.getEvents))
	m.HandleFunc("GET /api/system", s.require(store.ScopeRead, s.getSystem))
	m.HandleFunc("GET /api/stream", s.require(store.ScopeRead, s.getStream))

	m.Handle("/mcp", mcp.New(mcpPanel{s}, s.mcpScope, "painel-jogos", Version))

	assets, err := s.frontendFiles()
	if err != nil {
		return err
	}
	m.Handle("/", spa(assets))
	return nil
}

func (s *Server) frontendFiles() (fs.FS, error) {
	if p := os.Getenv("PAINEL_DIST"); p != "" {
		slog.Info("servindo frontend do disco", "dir", p)
		return os.DirFS(p), nil
	}
	return fs.Sub(dist, "dist")
}

// spa is the catch-all, so anything under /api/ that reached it is a route
// that does not exist. It has to answer JSON: a typo in the frontend must not
// come back as HTML where JSON is expected.
func spa(files fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) {
			writeError(w, http.StatusNotFound,
				"rota de API inexistente: "+r.Method+" "+r.URL.Path)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if f, err := files.Open(path); err == nil {
			info, ierr := f.Stat()
			f.Close()
			if ierr == nil && !info.IsDir() {
				if strings.HasPrefix(path, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		b, err := fs.ReadFile(files, "index.html")
		if err != nil {
			http.Error(w, "frontend não foi embutido neste binário (rode `make build`)", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
}

func isAPIPath(p string) bool {
	return p == "/api" || strings.HasPrefix(p, "/api/")
}

type passwordRequest struct {
	Senha      string `json:"password"`
	SenhaAtual string `json:"current_password"`
}

func (s *Server) getMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"configured":    s.configured(),
		"authenticated": s.configured() && s.authenticated(r),
		"can_setup":     localAddress(r),
		"from_internet": !localAddress(r),
		"local_only":    s.localOnly(),
		"remote_ip":     remoteIP(r),
		"version":       Version,
	})
}

func (s *Server) postSetup(w http.ResponseWriter, r *http.Request) {
	if s.configured() {
		writeError(w, http.StatusConflict, "o painel já tem senha definida")
		return
	}
	if !localAddress(r) {
		slog.Warn("tentativa de configurar o painel de fora da rede local", "remote", r.RemoteAddr)
		writeError(w, http.StatusForbidden,
			"a senha do painel só pode ser definida da rede local ou do Tailscale")
		return
	}
	var p passwordRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if len([]rune(p.Senha)) < minPasswordLen {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("a senha precisa de pelo menos %d caracteres", minPasswordLen))
		return
	}
	hash, err := HashPassword(p.Senha)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.g.Store().SetSetting(store.KeyPasswordHash, hash); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.g.Store().LogEvent("", "panel_configured", "senha definida de "+r.RemoteAddr)
	slog.Info("painel configurado: senha definida", "remote", r.RemoteAddr)
	s.issueCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) postLogin(w http.ResponseWriter, r *http.Request) {
	hash := s.passwordHash()
	if hash == "" {
		writeError(w, http.StatusServiceUnavailable, "o painel ainda não tem senha definida")
		return
	}
	ip := remoteIP(r)
	if left, blocked := s.login.blocked(ip, time.Now()); blocked {
		w.Header().Set("Retry-After", strconv.Itoa(int(left.Seconds())))
		writeError(w, http.StatusTooManyRequests,
			"tentativas demais deste endereço: espere "+humanWait(left)+" e tente de novo")
		return
	}

	var p passwordRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !checkPassword(hash, p.Senha) {
		delay, block := s.login.fail(ip, time.Now())
		if delay > 0 {
			time.Sleep(delay)
		}
		slog.Warn("tentativa de login recusada", "remote", ip, "bloqueio", block)
		if block > 0 {
			_ = s.g.Store().LogEvent("", "login_blocked",
				fmt.Sprintf("%s bloqueado por %s depois de errar a senha várias vezes",
					ip, humanWait(block)))
			w.Header().Set("Retry-After", strconv.Itoa(int(block.Seconds())))
			writeError(w, http.StatusTooManyRequests,
				"tentativas demais deste endereço: espere "+humanWait(block)+" e tente de novo")
			return
		}
		writeError(w, http.StatusUnauthorized, "senha incorreta")
		return
	}
	s.login.succeeded(ip)
	slog.Info("login aceito", "remote", ip)
	s.issueCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func humanWait(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(d.Seconds()+0.5))
	}
	return fmt.Sprintf("%d min", int((d + 30*time.Second).Minutes()))
}

func (s *Server) postLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.ses.forget(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) postPassword(w http.ResponseWriter, r *http.Request) {
	var p passwordRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !checkPassword(s.passwordHash(), p.SenhaAtual) {
		time.Sleep(time.Second)
		writeError(w, http.StatusUnauthorized, "a senha atual está errada")
		return
	}
	if len([]rune(p.Senha)) < minPasswordLen {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("a senha nova precisa de pelo menos %d caracteres", minPasswordLen))
		return
	}
	hash, err := HashPassword(p.Senha)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.g.Store().SetSetting(store.KeyPasswordHash, hash); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.g.Store().LogEvent("", "password_changed", "trocada de "+r.RemoteAddr)
	s.ses.forgetAll()
	s.issueCookie(w, r)
	slog.Info("senha do painel trocada", "remote", r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) getSecurity(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"local_only":    s.localOnly(),
		"from_internet": !localAddress(r),
		"remote_ip":     remoteIP(r),
	})
}

func (s *Server) postSecurity(w http.ResponseWriter, r *http.Request) {
	var p struct {
		LocalOnly bool `json:"local_only"`
	}
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	// Ligar a tranca de fora da rede local tranca quem está ligando.
	if p.LocalOnly && !localAddress(r) {
		writeError(w, http.StatusForbidden,
			"você está acessando de fora da rede local: ligar isto agora deixaria "+
				"você mesmo do lado de fora. Ligue de casa ou pelo Tailscale.")
		return
	}
	value := "0"
	if p.LocalOnly {
		value = "1"
	}
	if err := s.g.Store().SetSetting(store.KeyLocalOnly, value); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail := "o painel voltou a aceitar acesso de qualquer rede"
	if p.LocalOnly {
		detail = "o painel passou a aceitar só a rede local e o Tailscale"
	}
	_ = s.g.Store().LogEvent("", "local_only", detail)
	slog.Info("modo só rede local", "ligado", p.LocalOnly, "remote", remoteIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"local_only": p.LocalOnly})
}

func (s *Server) getTemplates(w http.ResponseWriter, r *http.Request) {
	min, max := s.g.Options().PortRange()
	host := s.hostInfo(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"templates":     adaptTemplates(templates.All(), min, max, host.MemoryTotalMB),
		"game_port_min": min,
		"game_port_max": max,
	})
}

// The form has to describe the machine the panel is running on, never the one
// it was written on: port range from the options, RAM from the daemon.
func adaptTemplates(ts []templates.Template, portMin, portMax int, ramMB float64) []templates.Template {
	out := make([]templates.Template, 0, len(ts))
	for _, t := range ts {
		fields := make([]templates.Field, 0, len(t.Fields))
		for _, f := range t.Fields {
			switch f.Attribute {
			case "game_port":
				f.Min, f.Max = portMin, portMax
				if n, err := strconv.Atoi(f.Default); err != nil || n < portMin || n > portMax {
					f.Default = strconv.Itoa(portMin)
				}
				f.Help = fmt.Sprintf(
					"Precisa estar na faixa publicada nesta máquina: %d a %d.", portMin, portMax)
			case "memory":
				f.Options = memoryOptions(f.Options, ramMB)
				if len(f.Options) > 0 && !slices.Contains(f.Options, f.Default) {
					f.Default = f.Options[len(f.Options)-1]
				}
				f.Help = memoryHelp(ramMB)
			}
			fields = append(fields, f)
		}
		t.Fields = fields
		out = append(out, t)
	}
	return out
}

func memoryOptions(options []string, ramMB float64) []string {
	if ramMB <= 0 {
		return options
	}
	ceiling := ramMB * 0.7
	out := make([]string, 0, len(options))
	for _, o := range options {
		if mb := memoryToMB(o); mb > 0 && mb > ceiling && len(out) > 0 {
			continue
		}
		out = append(out, o)
	}
	return out
}

func memoryToMB(v string) float64 {
	v = strings.TrimSpace(strings.ToUpper(v))
	if v == "" {
		return 0
	}
	unit := v[len(v)-1]
	n, err := strconv.ParseFloat(strings.TrimRight(v, "GMK"), 64)
	if err != nil {
		return 0
	}
	switch unit {
	case 'G':
		return n * 1024
	case 'M':
		return n
	case 'K':
		return n / 1024
	}
	return n / (1024 * 1024)
}

func memoryHelp(ramMB float64) string {
	tail := "Deixe folga para o sistema e para os outros servidores."
	if ramMB <= 0 {
		return tail
	}
	head := fmt.Sprintf("Esta máquina oferece %s para containers.", gbText(ramMB))
	if runtime.GOOS == "windows" {
		return head + " No Windows esse teto é o da VM do WSL — para mais, ajuste o .wslconfig. " + tail
	}
	return head + " " + tail
}

func gbText(mb float64) string {
	return strings.Replace(fmt.Sprintf("%.1f GB", mb/1024), ".", ",", 1)
}

type createRequest struct {
	Template     string            `json:"template"`
	ID           string            `json:"id"`
	Answers      map[string]string `json:"answers"`
	ReuseDataDir bool              `json:"reuse_data_dir"`
}

func (s *Server) postCreateServer(w http.ResponseWriter, r *http.Request) {
	var p createRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	srv, err := s.g.CreateServer(r.Context(), p.Template, p.ID, p.Answers, p.ReuseDataDir)
	if err != nil {
		writeCreateError(w, err)
		return
	}
	v, _ := s.g.ViewOf(srv.ID)
	writeJSON(w, http.StatusCreated, v)
}

// writeCreateError gives the screen a code it can act on: an existing data
// directory becomes an offer to reuse it, never a silent overwrite.
func writeCreateError(w http.ResponseWriter, err error) {
	var dirErr *manager.DataDirExistsError
	if errors.As(err, &dirErr) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":    err.Error(),
			"code":     "data_dir_exists",
			"data_dir": dirErr.Dir,
			"items":    dirErr.Items,
		})
		return
	}
	var portErr *manager.PortTakenError
	if errors.As(err, &portErr) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":       err.Error(),
			"code":        "port_taken",
			"port":        portErr.Port,
			"server_id":   portErr.ServerID,
			"server_name": portErr.ServerName,
		})
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func (s *Server) getServers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.g.View())
}

func (s *Server) getServer(w http.ResponseWriter, r *http.Request) {
	v, ok := s.g.ViewOf(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "servidor não encontrado")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type editRequest struct {
	Name          *string           `json:"name"`
	Memory        *string           `json:"memory"`
	IdleMinutes   *int              `json:"idle_minutes"`
	GraceMinutes  *int              `json:"grace_minutes"`
	AlwaysOn      *bool             `json:"always_on"`
	GamePort      *int              `json:"game_port"`
	WakeOnConnect *bool             `json:"wake_on_connect"`
	SleepingMOTD  *string           `json:"sleeping_motd"`
	Whitelist     *[]string         `json:"whitelist"`
	Env           map[string]string `json:"env"`
}

func (s *Server) patchServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p editRequest
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	_, precisaRecriar, err := s.g.EditServer(r.Context(), id, p.apply)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	v, _ := s.g.ViewOf(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"server":         v,
		"needs_recreate": precisaRecriar,
	})
}

func (p editRequest) apply(s *model.Server) error {
	if p.Name != nil {
		s.Name = strings.TrimSpace(*p.Name)
	}
	if p.Memory != nil {
		s.Memory = strings.TrimSpace(*p.Memory)
	}
	if p.IdleMinutes != nil {
		if *p.IdleMinutes < 1 || *p.IdleMinutes > 10080 {
			return errors.New("minutos de inatividade: use algo entre 1 e 10080 (uma semana)")
		}
		s.IdleMinutes = *p.IdleMinutes
	}
	if p.GraceMinutes != nil {
		if *p.GraceMinutes < 1 || *p.GraceMinutes > 120 {
			return errors.New("carência: use algo entre 1 e 120 minutos")
		}
		s.GraceMinutes = *p.GraceMinutes
	}
	if p.AlwaysOn != nil {
		s.AlwaysOn = *p.AlwaysOn
	}
	if p.GamePort != nil {
		if *p.GamePort != 0 && (*p.GamePort < 1024 || *p.GamePort > 65535) {
			return errors.New("porta de jogo fora da faixa válida")
		}
		s.GamePort = *p.GamePort
	}
	if p.WakeOnConnect != nil {
		s.WakeOnConnect = *p.WakeOnConnect
	}
	if p.SleepingMOTD != nil {
		s.SleepingMOTD = *p.SleepingMOTD
	}
	if p.Whitelist != nil {
		s.Whitelist = *p.Whitelist
	}
	for k, v := range p.Env {
		if s.Env == nil {
			s.Env = map[string]string{}
		}
		if v == "" {
			delete(s.Env, k)
			continue
		}
		s.Env[k] = v
	}
	return nil
}

func (s *Server) deleteServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dataDir, err := s.g.RemoveServer(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"data_dir_kept": dataDir,
	})
}

func (s *Server) postAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, ok := s.g.ViewOf(id); !ok {
			writeError(w, http.StatusNotFound, "servidor não encontrado")
			return
		}
		reason := "pedido pelo painel"
		var err error
		switch action {
		case "start":
			err = s.g.StartServer(r.Context(), id, reason)
		case "stop":
			err = s.g.StopServer(r.Context(), id, reason)
		case "restart":
			err = s.g.RestartServer(r.Context(), id, reason)
		case "recreate":
			err = s.g.RecreateServer(r.Context(), id, reason)
		default:
			err = errors.New("ação desconhecida")
		}
		if err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		v, _ := s.g.ViewOf(id)
		writeJSON(w, http.StatusAccepted, v)
	}
}

func (s *Server) getLogs(w http.ResponseWriter, r *http.Request) {
	l, err := s.g.Logs(r.Context(), r.PathValue("id"), intOrDefault(r.URL.Query().Get("lines"), 300))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"lines": []string{}, "warning": err.Error()})
		return
	}
	if l == nil {
		l = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": l})
}

func (s *Server) getRconPassword(w http.ResponseWriter, r *http.Request) {
	password, ok := s.g.RconPassword(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "servidor não encontrado")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rcon_password": password})
}

type sessionJSON struct {
	ID        int64  `json:"id"`
	Server    string `json:"server"`
	Player    string `json:"player"`
	JoinedAt  int64  `json:"joined_at"`
	LeftAt    *int64 `json:"left_at"`
	DurationS int64  `json:"duration_s"`
	IsOpen    bool   `json:"open"`
	EndReason string `json:"end_reason,omitempty"`
}

func sessionsToJSON(ss []store.Session) []sessionJSON {
	out := make([]sessionJSON, 0, len(ss))
	for _, s := range ss {
		j := sessionJSON{
			ID: s.ID, Server: s.ServerID, Player: s.Player,
			JoinedAt: s.JoinedAt.Unix(), IsOpen: s.IsOpen(), EndReason: s.EndReason,
			DurationS: int64(s.Duration().Seconds()),
		}
		if s.LeftAt != nil {
			u := s.LeftAt.Unix()
			j.LeftAt = &u
		}
		out = append(out, j)
	}
	return out
}

func (s *Server) getSessions(w http.ResponseWriter, r *http.Request) {
	h, err := s.g.Store().History(r.PathValue("id"), r.URL.Query().Get("player"),
		intOrDefault(r.URL.Query().Get("limit"), 100))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessionsToJSON(h)})
}

func (s *Server) getPlayers(w http.ResponseWriter, r *http.Request) {
	st := s.g.Store()
	online, err := st.OnlineNow()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	hist, err := st.History("", r.URL.Query().Get("player"), intOrDefault(r.URL.Query().Get("limit"), 120))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	t7, err := st.TotalsByPlayer(7)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	t30, err := st.TotalsByPlayer(30)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"online":    sessionsToJSON(online),
		"history":   sessionsToJSON(hist),
		"totals_7":  t7,
		"totals_30": t30,
	})
}

func (s *Server) getEvents(w http.ResponseWriter, r *http.Request) {
	ev, err := s.g.Store().Events(r.URL.Query().Get("server"), intOrDefault(r.URL.Query().Get("limit"), 120))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(ev))
	for _, e := range ev {
		out = append(out, map[string]any{
			"id": e.ID, "server": e.ServerID, "kind": e.Kind,
			"detail": e.Detail, "created_at": e.CreatedAt.Unix(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out})
}

func (s *Server) getSystem(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.systemInfo(r.Context()))
}

func (s *Server) systemInfo(ctx context.Context) map[string]any {
	host := s.hostInfo(ctx)
	up, players := 0, 0
	usedMB := 0.0
	for _, v := range s.g.View() {
		if v.State == manager.Running {
			up++
		}
		players += len(v.Players)
		usedMB += v.MemoryMB
	}
	dockerVersion, _ := s.g.Docker().Version(ctx)
	opts := s.g.Options()
	min, max := opts.PortRange()
	return map[string]any{
		"containers_ram_total_mb": host.MemoryTotalMB,
		"containers_ram_used_mb":  usedMB,
		"containers_cpus":         host.CPUs,
		"servers_total":           len(s.g.IDs()),
		"servers_running":         up,
		"players_online":          players,
		"controller_rss_mb":       selfRSSMB(),
		"controller_goroutines":   runtime.NumGoroutine(),
		"docker_version":          dockerVersion,
		"panel_port":              opts.Port(),
		"data_dir":                opts.Data(),
		"docker_network":          opts.Network(),
		"game_port_min":           min,
		"game_port_max":           max,
		"system":                  runtime.GOOS + "/" + runtime.GOARCH,
		"version":                 Version,
	}
}

// The daemon answers the same on Linux and on Windows, where it reports the
// WSL VM's memory: the real ceiling for a game container there.
func (s *Server) hostInfo(ctx context.Context) dockersvc.HostInfo {
	s.hostMu.Lock()
	defer s.hostMu.Unlock()
	if s.hostOnce && time.Since(s.hostAt) < 5*time.Minute {
		return s.host
	}
	info, err := s.g.Docker().Info(ctx)
	if err != nil {
		return s.host
	}
	s.host, s.hostAt, s.hostOnce = info, time.Now(), true
	return s.host
}

func selfRSSMB() float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return float64(m.Sys) / (1024 * 1024)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if v, err := strconv.ParseFloat(fields[1], 64); err == nil {
					return v / 1024
				}
			}
		}
	}
	return 0
}

func (s *Server) getStream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming não suportado")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	updates, cancel := s.g.Subscribe()
	defer cancel()

	send := func() bool {
		b, err := json.Marshal(map[string]any{
			"servers": s.g.View(),
			"system":  s.systemInfo(r.Context()),
			"at":      time.Now().Unix(),
		})
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", b); err != nil {
			return false
		}
		fl.Flush()
		return true
	}

	if !send() {
		return
	}
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-updates:
			if !send() {
				return
			}
		case <-heartbeat.C:
			if !send() {
				return
			}
		}
	}
}

var Version = "dev"

func readBody(w http.ResponseWriter, r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("falha ao escrever resposta", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func intOrDefault(s string, padrao int) int {
	if s == "" {
		return padrao
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return padrao
	}
	return v
}

func accessLog(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/stream" {
			slog.Debug("http", "method", r.Method, "path", r.URL.Path, "remote", r.RemoteAddr)
		}
		h.ServeHTTP(w, r)
	})
}
