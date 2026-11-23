// Package web serve a API JSON do painel e o frontend (Vite/React) embutido
// no binário.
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
	"strconv"
	"strings"
	"time"

	"painel-jogos/internal/gerente"
	"painel-jogos/internal/modelo"
	"painel-jogos/internal/store"
	"painel-jogos/internal/templates"
)

// dist é o build do frontend. Em dev, PAINEL_DIST aponta para uma pasta no
// disco e o embed é ignorado.
//
//go:embed all:dist
var dist embed.FS

// Servidor é o servidor HTTP do painel.
type Servidor struct {
	g   *gerente.Gerente
	ses *sessoes
	mux *http.ServeMux
}

// Novo monta o servidor HTTP.
func Novo(g *gerente.Gerente) (*Servidor, error) {
	s := &Servidor{g: g, ses: novasSessoes(), mux: http.NewServeMux()}
	if err := s.rotas(); err != nil {
		return nil, err
	}
	return s, nil
}

// Handler devolve o handler HTTP.
func (s *Servidor) Handler() http.Handler { return registrarAcessos(s.mux) }

func (s *Servidor) rotas() error {
	m := s.mux

	// --- primeira execução e sessão
	m.HandleFunc("GET /api/eu", s.getEu)
	m.HandleFunc("POST /api/configurar", s.postConfigurar)
	m.HandleFunc("POST /api/login", s.postLogin)
	m.HandleFunc("POST /api/sair", s.postSair)
	m.HandleFunc("POST /api/senha", s.exigirLogin(s.postSenha))

	// --- templates e criação
	m.HandleFunc("GET /api/templates", s.exigir(store.EscopoLer, s.getTemplates))
	m.HandleFunc("POST /api/servidores", s.exigirLogin(s.postCriarServidor))

	// --- servidores
	m.HandleFunc("GET /api/servidores", s.exigir(store.EscopoLer, s.getServidores))
	m.HandleFunc("GET /api/servidores/{id}", s.exigir(store.EscopoLer, s.getServidor))
	m.HandleFunc("PATCH /api/servidores/{id}", s.exigirLogin(s.patchServidor))
	m.HandleFunc("DELETE /api/servidores/{id}", s.exigirLogin(s.deleteServidor))
	m.HandleFunc("POST /api/servidores/{id}/ligar", s.exigir(store.EscopoOperar, s.postAcao("ligar")))
	m.HandleFunc("POST /api/servidores/{id}/parar", s.exigir(store.EscopoOperar, s.postAcao("parar")))
	m.HandleFunc("POST /api/servidores/{id}/reiniciar", s.exigir(store.EscopoOperar, s.postAcao("reiniciar")))
	m.HandleFunc("POST /api/servidores/{id}/recriar", s.exigir(store.EscopoOperar, s.postAcao("recriar")))
	m.HandleFunc("GET /api/servidores/{id}/logs", s.exigir(store.EscopoLer, s.getLogs))
	m.HandleFunc("GET /api/servidores/{id}/sessoes", s.exigir(store.EscopoLer, s.getSessoes))
	m.HandleFunc("GET /api/servidores/{id}/rcon-senha", s.exigirLogin(s.getRconSenha))

	// --- tokens de API (MCP, cliente do amigo, scripts)
	m.HandleFunc("GET /api/tokens", s.exigirLogin(s.getTokens))
	m.HandleFunc("POST /api/tokens", s.exigirLogin(s.postToken))
	m.HandleFunc("DELETE /api/tokens/{id}", s.exigirLogin(s.deleteToken))

	// --- jogadores, eventos, sistema
	m.HandleFunc("GET /api/jogadores", s.exigir(store.EscopoLer, s.getJogadores))
	m.HandleFunc("GET /api/eventos", s.exigir(store.EscopoLer, s.getEventos))
	m.HandleFunc("GET /api/sistema", s.exigir(store.EscopoLer, s.getSistema))
	m.HandleFunc("GET /api/stream", s.exigir(store.EscopoLer, s.getStream))

	// --- frontend
	estaticos, err := s.arquivosFrontend()
	if err != nil {
		return err
	}
	m.Handle("/", spa(estaticos))
	return nil
}

func (s *Servidor) arquivosFrontend() (fs.FS, error) {
	if p := os.Getenv("PAINEL_DIST"); p != "" {
		slog.Info("servindo frontend do disco", "pasta", p)
		return os.DirFS(p), nil
	}
	return fs.Sub(dist, "dist")
}

// spa serve os arquivos do build e cai no index.html para qualquer rota que
// não seja arquivo — é o roteador do React que decide.
func spa(arqs fs.FS) http.Handler {
	servidorArq := http.FileServer(http.FS(arqs))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caminho := strings.TrimPrefix(r.URL.Path, "/")
		if caminho == "" {
			caminho = "index.html"
		}
		if f, err := arqs.Open(caminho); err == nil {
			info, ierr := f.Stat()
			f.Close()
			if ierr == nil && !info.IsDir() {
				// Os assets do Vite têm hash no nome: pode cachear forte.
				if strings.HasPrefix(caminho, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				servidorArq.ServeHTTP(w, r)
				return
			}
		}
		b, err := fs.ReadFile(arqs, "index.html")
		if err != nil {
			http.Error(w, "frontend não foi embutido neste binário (rode `make build`)", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
}

// --------------------------------------------- primeira execução e sessão

type pedidoSenha struct {
	Senha      string `json:"senha"`
	SenhaAtual string `json:"senha_atual"`
}

// getEu é a única rota pública além do login: diz à tela se o painel já tem
// senha e se esta sessão está autenticada.
func (s *Servidor) getEu(w http.ResponseWriter, r *http.Request) {
	responderJSON(w, http.StatusOK, map[string]any{
		"configurado":     s.configurado(),
		"autenticado":     s.configurado() && s.autenticado(r),
		"pode_configurar": enderecoConfiavel(r),
		"versao":          Versao,
	})
}

// postConfigurar é a primeira execução: define a senha do painel.
func (s *Servidor) postConfigurar(w http.ResponseWriter, r *http.Request) {
	if s.configurado() {
		responderErro(w, http.StatusConflict, "o painel já tem senha definida")
		return
	}
	if !enderecoConfiavel(r) {
		slog.Warn("tentativa de configurar o painel de fora da rede local", "remoto", r.RemoteAddr)
		responderErro(w, http.StatusForbidden,
			"a senha do painel só pode ser definida da rede local ou do Tailscale")
		return
	}
	var p pedidoSenha
	if err := lerCorpo(w, r, &p); err != nil {
		responderErro(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if len([]rune(p.Senha)) < senhaMinima {
		responderErro(w, http.StatusBadRequest,
			fmt.Sprintf("a senha precisa de pelo menos %d caracteres", senhaMinima))
		return
	}
	hash, err := GerarHash(p.Senha)
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.g.Store().DefinirAjuste(store.ChaveSenhaHash, hash); err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.g.Store().Evento("", "painel_configurado", "senha definida de "+r.RemoteAddr)
	slog.Info("painel configurado: senha definida", "remoto", r.RemoteAddr)
	s.darCookie(w)
	responderJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Servidor) postLogin(w http.ResponseWriter, r *http.Request) {
	hash := s.senhaHash()
	if hash == "" {
		responderErro(w, http.StatusServiceUnavailable, "o painel ainda não tem senha definida")
		return
	}
	var p pedidoSenha
	if err := lerCorpo(w, r, &p); err != nil {
		responderErro(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !conferirSenha(hash, p.Senha) {
		// Atrasa a resposta para brute force não ficar barato.
		time.Sleep(time.Second)
		slog.Warn("tentativa de login recusada", "remoto", r.RemoteAddr)
		responderErro(w, http.StatusUnauthorized, "senha incorreta")
		return
	}
	slog.Info("login aceito", "remoto", r.RemoteAddr)
	s.darCookie(w)
	responderJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Servidor) postSair(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(nomeCookie); err == nil {
		s.ses.apagar(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: nomeCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	responderJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// postSenha troca a senha do painel e derruba as outras sessões.
func (s *Servidor) postSenha(w http.ResponseWriter, r *http.Request) {
	var p pedidoSenha
	if err := lerCorpo(w, r, &p); err != nil {
		responderErro(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !conferirSenha(s.senhaHash(), p.SenhaAtual) {
		time.Sleep(time.Second)
		responderErro(w, http.StatusUnauthorized, "a senha atual está errada")
		return
	}
	if len([]rune(p.Senha)) < senhaMinima {
		responderErro(w, http.StatusBadRequest,
			fmt.Sprintf("a senha nova precisa de pelo menos %d caracteres", senhaMinima))
		return
	}
	hash, err := GerarHash(p.Senha)
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.g.Store().DefinirAjuste(store.ChaveSenhaHash, hash); err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.g.Store().Evento("", "senha_trocada", "trocada de "+r.RemoteAddr)
	s.ses.apagarTodas()
	s.darCookie(w) // quem trocou continua logado
	slog.Info("senha do painel trocada", "remoto", r.RemoteAddr)
	responderJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------------------------------------------------------- templates

func (s *Servidor) getTemplates(w http.ResponseWriter, r *http.Request) {
	min, max := s.g.Opcoes().FaixaPortas()
	responderJSON(w, http.StatusOK, map[string]any{
		"templates":      templates.Todos(),
		"porta_jogo_min": min,
		"porta_jogo_max": max,
	})
}

type pedidoCriar struct {
	Template  string            `json:"template"`
	ID        string            `json:"id"`
	Respostas map[string]string `json:"respostas"`
}

func (s *Servidor) postCriarServidor(w http.ResponseWriter, r *http.Request) {
	var p pedidoCriar
	if err := lerCorpo(w, r, &p); err != nil {
		responderErro(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	srv, err := s.g.Criar(r.Context(), p.Template, p.ID, p.Respostas)
	if err != nil {
		responderErro(w, http.StatusBadRequest, err.Error())
		return
	}
	v, _ := s.g.VisaoDe(srv.ID)
	responderJSON(w, http.StatusCreated, v)
}

// -------------------------------------------------------------- servidores

func (s *Servidor) getServidores(w http.ResponseWriter, r *http.Request) {
	responderJSON(w, http.StatusOK, s.g.Visao())
}

func (s *Servidor) getServidor(w http.ResponseWriter, r *http.Request) {
	v, ok := s.g.VisaoDe(r.PathValue("id"))
	if !ok {
		responderErro(w, http.StatusNotFound, "servidor não encontrado")
		return
	}
	responderJSON(w, http.StatusOK, v)
}

// pedidoEditar: só os campos presentes mudam (ponteiros = "veio no JSON?").
type pedidoEditar struct {
	Nome               *string           `json:"nome"`
	Memoria            *string           `json:"memoria"`
	MinutosInatividade *int              `json:"minutos_inatividade"`
	MinutosCarencia    *int              `json:"minutos_carencia"`
	SempreLigado       *bool             `json:"sempre_ligado"`
	PortaJogo          *int              `json:"porta_jogo"`
	WakeOnConnect      *bool             `json:"wake_on_connect"`
	MotdDormindo       *string           `json:"motd_dormindo"`
	Whitelist          *[]string         `json:"whitelist"`
	Env                map[string]string `json:"env"`
}

func (s *Servidor) patchServidor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p pedidoEditar
	if err := lerCorpo(w, r, &p); err != nil {
		responderErro(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	_, precisaRecriar, err := s.g.Editar(r.Context(), id, p.aplicar)
	if err != nil {
		responderErro(w, http.StatusBadRequest, err.Error())
		return
	}
	v, _ := s.g.VisaoDe(id)
	responderJSON(w, http.StatusOK, map[string]any{
		"servidor": v,
		// A tela avisa com todas as letras em vez de fingir que aplicou.
		"precisa_recriar": precisaRecriar,
	})
}

func (p pedidoEditar) aplicar(s *modelo.Servidor) error {
	if p.Nome != nil {
		s.Nome = strings.TrimSpace(*p.Nome)
	}
	if p.Memoria != nil {
		s.Memoria = strings.TrimSpace(*p.Memoria)
	}
	if p.MinutosInatividade != nil {
		if *p.MinutosInatividade < 1 || *p.MinutosInatividade > 10080 {
			return errors.New("minutos de inatividade: use algo entre 1 e 10080 (uma semana)")
		}
		s.MinutosInatividade = *p.MinutosInatividade
	}
	if p.MinutosCarencia != nil {
		if *p.MinutosCarencia < 1 || *p.MinutosCarencia > 120 {
			return errors.New("carência: use algo entre 1 e 120 minutos")
		}
		s.MinutosCarencia = *p.MinutosCarencia
	}
	if p.SempreLigado != nil {
		s.SempreLigado = *p.SempreLigado
	}
	if p.PortaJogo != nil {
		if *p.PortaJogo != 0 && (*p.PortaJogo < 1024 || *p.PortaJogo > 65535) {
			return errors.New("porta de jogo fora da faixa válida")
		}
		s.PortaJogo = *p.PortaJogo
	}
	if p.WakeOnConnect != nil {
		s.WakeOnConnect = *p.WakeOnConnect
	}
	if p.MotdDormindo != nil {
		s.MotdDormindo = *p.MotdDormindo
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

func (s *Servidor) deleteServidor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	pasta, err := s.g.Remover(r.Context(), id)
	if err != nil {
		responderErro(w, http.StatusBadRequest, err.Error())
		return
	}
	responderJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		// A pasta de dados NUNCA é apagada pelo painel: mundo de jogo não se
		// apaga por acidente. Quem quiser apagar, apaga na mão.
		"pasta_dados_mantida": pasta,
	})
}

func (s *Servidor) postAcao(acao string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, ok := s.g.VisaoDe(id); !ok {
			responderErro(w, http.StatusNotFound, "servidor não encontrado")
			return
		}
		motivo := "pedido pelo painel"
		var err error
		switch acao {
		case "ligar":
			err = s.g.Ligar(r.Context(), id, motivo)
		case "parar":
			err = s.g.Parar(r.Context(), id, motivo)
		case "reiniciar":
			err = s.g.Reiniciar(r.Context(), id, motivo)
		case "recriar":
			err = s.g.Recriar(r.Context(), id, motivo)
		default:
			err = errors.New("ação desconhecida")
		}
		if err != nil {
			responderErro(w, http.StatusConflict, err.Error())
			return
		}
		v, _ := s.g.VisaoDe(id)
		responderJSON(w, http.StatusAccepted, v)
	}
}

func (s *Servidor) getLogs(w http.ResponseWriter, r *http.Request) {
	l, err := s.g.Logs(r.Context(), r.PathValue("id"), inteiro(r.URL.Query().Get("linhas"), 300))
	if err != nil {
		// Container que ainda não existe não é erro de verdade: a tela só
		// mostra "sem logs ainda".
		responderJSON(w, http.StatusOK, map[string]any{"linhas": []string{}, "aviso": err.Error()})
		return
	}
	if l == nil {
		l = []string{}
	}
	responderJSON(w, http.StatusOK, map[string]any{"linhas": l})
}

// getRconSenha devolve a senha de RCON. Ela é gerada pelo painel e nunca
// aparece na tela por padrão: só quando o usuário clica em "ver".
func (s *Servidor) getRconSenha(w http.ResponseWriter, r *http.Request) {
	senha, ok := s.g.RconSenha(r.PathValue("id"))
	if !ok {
		responderErro(w, http.StatusNotFound, "servidor não encontrado")
		return
	}
	responderJSON(w, http.StatusOK, map[string]any{"rcon_senha": senha})
}

// ----------------------------------------------------------------- sessões

type sessaoJSON struct {
	ID        int64  `json:"id"`
	Servidor  string `json:"servidor"`
	Jogador   string `json:"jogador"`
	EntrouEm  int64  `json:"entrou_em"`
	SaiuEm    *int64 `json:"saiu_em"`
	DuracaoS  int64  `json:"duracao_s"`
	Aberta    bool   `json:"aberta"`
	FimMotivo string `json:"fim_motivo,omitempty"`
}

func paraJSON(ss []store.Sessao) []sessaoJSON {
	out := make([]sessaoJSON, 0, len(ss))
	for _, s := range ss {
		j := sessaoJSON{
			ID: s.ID, Servidor: s.ServidorID, Jogador: s.Jogador,
			EntrouEm: s.EntrouEm.Unix(), Aberta: s.Aberta(), FimMotivo: s.FimMotivo,
			DuracaoS: int64(s.Duracao().Seconds()),
		}
		if s.SaiuEm != nil {
			u := s.SaiuEm.Unix()
			j.SaiuEm = &u
		}
		out = append(out, j)
	}
	return out
}

func (s *Servidor) getSessoes(w http.ResponseWriter, r *http.Request) {
	h, err := s.g.Store().Historico(r.PathValue("id"), r.URL.Query().Get("jogador"),
		inteiro(r.URL.Query().Get("limite"), 100))
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	responderJSON(w, http.StatusOK, map[string]any{"sessoes": paraJSON(h)})
}

func (s *Servidor) getJogadores(w http.ResponseWriter, r *http.Request) {
	st := s.g.Store()
	online, err := st.OnlineAgora()
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	hist, err := st.Historico("", r.URL.Query().Get("jogador"), inteiro(r.URL.Query().Get("limite"), 120))
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	t7, err := st.TotaisPorJogador(7)
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	t30, err := st.TotaisPorJogador(30)
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	responderJSON(w, http.StatusOK, map[string]any{
		"online":    paraJSON(online),
		"historico": paraJSON(hist),
		"totais_7":  t7,
		"totais_30": t30,
	})
}

func (s *Servidor) getEventos(w http.ResponseWriter, r *http.Request) {
	ev, err := s.g.Store().Eventos(r.URL.Query().Get("servidor"), inteiro(r.URL.Query().Get("limite"), 120))
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(ev))
	for _, e := range ev {
		out = append(out, map[string]any{
			"id": e.ID, "servidor": e.ServidorID, "tipo": e.Tipo,
			"detalhe": e.Detalhe, "criado_em": e.CriadoEm.Unix(),
		})
	}
	responderJSON(w, http.StatusOK, map[string]any{"eventos": out})
}

// ---------------------------------------------------------------- sistema

func (s *Servidor) getSistema(w http.ResponseWriter, r *http.Request) {
	responderJSON(w, http.StatusOK, s.sistema(r.Context()))
}

func (s *Servidor) sistema(ctx context.Context) map[string]any {
	totMB, dispMB := memoriaHost()
	noAr, jogadores := 0, 0
	for _, v := range s.g.Visao() {
		if v.Estado == gerente.NoAr {
			noAr++
		}
		jogadores += len(v.Jogadores)
	}
	versaoDocker, _ := s.g.Docker().Versao(ctx)
	op := s.g.Opcoes()
	min, max := op.FaixaPortas()
	return map[string]any{
		"host_ram_total_mb":      totMB,
		"host_ram_livre_mb":      dispMB,
		"servidores_total":       len(s.g.IDs()),
		"servidores_no_ar":       noAr,
		"jogadores_online":       jogadores,
		"controlador_rss_mb":     rssProprioMB(),
		"controlador_goroutines": runtime.NumGoroutine(),
		"docker_versao":          versaoDocker,
		"porta_painel":           op.Porta(),
		"pasta_dados":            op.Dados(),
		"rede_docker":            op.Rede(),
		"porta_jogo_min":         min,
		"porta_jogo_max":         max,
		"sistema":                runtime.GOOS + "/" + runtime.GOARCH,
		"versao":                 Versao,
	}
}

// memoriaHost lê /proc/meminfo. Dentro do container isso mostra a RAM da
// máquina, que é o que interessa. No Windows não existe, e aí vem zero — a
// tela trata.
func memoriaHost() (totalMB, dispMB float64) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	for _, linha := range strings.Split(string(b), "\n") {
		campos := strings.Fields(linha)
		if len(campos) < 2 {
			continue
		}
		v, err := strconv.ParseFloat(campos[1], 64)
		if err != nil {
			continue
		}
		switch campos[0] {
		case "MemTotal:":
			totalMB = v / 1024
		case "MemAvailable:":
			dispMB = v / 1024
		}
	}
	return
}

// rssProprioMB é a RAM residente do próprio controlador, em MiB. É o número
// que justifica não usarmos Pterodactyl.
func rssProprioMB() float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		// Fora do Linux: usa o que o runtime do Go sabe.
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return float64(m.Sys) / (1024 * 1024)
	}
	for _, linha := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(linha, "VmRSS:") {
			campos := strings.Fields(linha)
			if len(campos) >= 2 {
				if v, err := strconv.ParseFloat(campos[1], 64); err == nil {
					return v / 1024
				}
			}
		}
	}
	return 0
}

// --------------------------------------------------------------------- SSE

// getStream manda o estado inteiro por Server-Sent Events a cada mudança,
// para a tela nunca mentir sobre o estado do servidor.
func (s *Servidor) getStream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		responderErro(w, http.StatusInternalServerError, "streaming não suportado")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	avisos, cancelar := s.g.Assinar()
	defer cancelar()

	mandar := func() bool {
		b, err := json.Marshal(map[string]any{
			"servidores": s.g.Visao(),
			"sistema":    s.sistema(r.Context()),
			"em":         time.Now().Unix(),
		})
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: estado\ndata: %s\n\n", b); err != nil {
			return false
		}
		fl.Flush()
		return true
	}

	if !mandar() {
		return
	}
	// Batimento: mantém a conexão viva atrás de proxy e garante que o uptime
	// na tela ande mesmo sem evento nenhum.
	batida := time.NewTicker(10 * time.Second)
	defer batida.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-avisos:
			if !mandar() {
				return
			}
		case <-batida.C:
			if !mandar() {
				return
			}
		}
	}
}

// ------------------------------------------------------------------ ajuda

// Versao é preenchida pelo main.
var Versao = "dev"

func lerCorpo(w http.ResponseWriter, r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(v)
}

func responderJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("falha ao escrever resposta", "erro", err)
	}
}

func responderErro(w http.ResponseWriter, status int, msg string) {
	responderJSON(w, status, map[string]any{"erro": msg})
}

func inteiro(s string, padrao int) int {
	if s == "" {
		return padrao
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return padrao
	}
	return v
}

func registrarAcessos(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/stream" {
			slog.Debug("http", "metodo", r.Method, "caminho", r.URL.Path, "remoto", r.RemoteAddr)
		}
		h.ServeHTTP(w, r)
	})
}
