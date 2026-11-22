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

	"painel-jogos/internal/config"
	"painel-jogos/internal/gerente"
	"painel-jogos/internal/store"
)

// dist é o build do frontend. Em dev, PAINEL_DIST aponta para uma pasta no
// disco e o embed é ignorado.
//
//go:embed all:dist
var dist embed.FS

// Servidor é o servidor HTTP do painel.
type Servidor struct {
	cfg *config.Config
	g   *gerente.Gerente
	ses *sessoes
	mux *http.ServeMux
}

// Novo monta o servidor HTTP.
func Novo(cfg *config.Config, g *gerente.Gerente) (*Servidor, error) {
	s := &Servidor{cfg: cfg, g: g, ses: novasSessoes(), mux: http.NewServeMux()}
	if err := s.rotas(); err != nil {
		return nil, err
	}
	return s, nil
}

// Handler devolve o handler HTTP.
func (s *Servidor) Handler() http.Handler { return registrarAcessos(s.mux) }

func (s *Servidor) rotas() error {
	m := s.mux

	// --- sessão
	m.HandleFunc("POST /api/login", s.postLogin)
	m.HandleFunc("POST /api/sair", s.postSair)
	m.HandleFunc("GET /api/eu", s.getEu)

	// --- servidores
	m.HandleFunc("GET /api/servidores", s.exigirLogin(s.getServidores))
	m.HandleFunc("GET /api/servidores/{id}", s.exigirLogin(s.getServidor))
	m.HandleFunc("POST /api/servidores/{id}/ligar", s.exigirLogin(s.postAcao("ligar")))
	m.HandleFunc("POST /api/servidores/{id}/parar", s.exigirLogin(s.postAcao("parar")))
	m.HandleFunc("POST /api/servidores/{id}/reiniciar", s.exigirLogin(s.postAcao("reiniciar")))
	m.HandleFunc("POST /api/servidores/{id}/sempre-ligado", s.exigirLogin(s.postSempreLigado))
	m.HandleFunc("GET /api/servidores/{id}/logs", s.exigirLogin(s.getLogs))
	m.HandleFunc("GET /api/servidores/{id}/sessoes", s.exigirLogin(s.getSessoes))

	// --- jogadores, eventos, sistema
	m.HandleFunc("GET /api/jogadores", s.exigirLogin(s.getJogadores))
	m.HandleFunc("GET /api/eventos", s.exigirLogin(s.getEventos))
	m.HandleFunc("GET /api/sistema", s.exigirLogin(s.getSistema))
	m.HandleFunc("GET /api/stream", s.exigirLogin(s.getStream))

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
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}
	return sub, nil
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
			http.Error(w, "frontend não foi embutido neste binário (rode `make web`)", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
}

// ------------------------------------------------------------------ sessão

type pedidoLogin struct {
	Senha string `json:"senha"`
}

func (s *Servidor) postLogin(w http.ResponseWriter, r *http.Request) {
	var p pedidoLogin
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p); err != nil {
		responderErro(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !conferirSenha(s.cfg.Painel.SenhaHash, p.Senha) {
		// Atrasa a resposta para brute force não ficar barato.
		time.Sleep(time.Second)
		slog.Warn("tentativa de login recusada", "remoto", r.RemoteAddr)
		responderErro(w, http.StatusUnauthorized, "senha incorreta")
		return
	}
	tok := s.ses.criar()
	http.SetCookie(w, &http.Cookie{
		Name:     nomeCookie,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(duracaoLogin.Seconds()),
	})
	slog.Info("login aceito", "remoto", r.RemoteAddr)
	responderJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Servidor) postSair(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(nomeCookie); err == nil {
		s.ses.apagar(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: nomeCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	responderJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Servidor) getEu(w http.ResponseWriter, r *http.Request) {
	responderJSON(w, http.StatusOK, map[string]any{"autenticado": s.autenticado(r)})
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

type pedidoSempreLigado struct {
	Valor bool `json:"valor"`
}

func (s *Servidor) postSempreLigado(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p pedidoSempreLigado
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&p); err != nil {
		responderErro(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if err := s.g.DefinirSempreLigado(r.Context(), id, p.Valor); err != nil {
		responderErro(w, http.StatusBadRequest, err.Error())
		return
	}
	v, _ := s.g.VisaoDe(id)
	responderJSON(w, http.StatusOK, v)
}

func (s *Servidor) getLogs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	linhas := inteiro(r.URL.Query().Get("linhas"), 200)
	l, err := s.g.Logs(r.Context(), id, linhas)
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
	id := r.PathValue("id")
	limite := inteiro(r.URL.Query().Get("limite"), 100)
	h, err := s.g.Store().Historico(id, r.URL.Query().Get("jogador"), limite)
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
	hist, err := st.Historico("", r.URL.Query().Get("jogador"), inteiro(r.URL.Query().Get("limite"), 100))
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
	ev, err := s.g.Store().Eventos(r.URL.Query().Get("servidor"), inteiro(r.URL.Query().Get("limite"), 80))
	if err != nil {
		responderErro(w, http.StatusInternalServerError, err.Error())
		return
	}
	tipo := make([]map[string]any, 0, len(ev))
	for _, e := range ev {
		tipo = append(tipo, map[string]any{
			"id": e.ID, "servidor": e.ServidorID, "tipo": e.Tipo,
			"detalhe": e.Detalhe, "criado_em": e.CriadoEm.Unix(),
		})
	}
	responderJSON(w, http.StatusOK, map[string]any{"eventos": tipo})
}

// ---------------------------------------------------------------- sistema

func (s *Servidor) getSistema(w http.ResponseWriter, r *http.Request) {
	responderJSON(w, http.StatusOK, s.sistema(r.Context()))
}

func (s *Servidor) sistema(ctx context.Context) map[string]any {
	totMB, dispMB := memoriaHost()
	noAr := 0
	jogadores := 0
	for _, v := range s.g.Visao() {
		if v.Estado == gerente.NoAr {
			noAr++
		}
		jogadores += len(v.Jogadores)
	}
	versaoDocker, _ := s.g.Docker().Versao(ctx)
	return map[string]any{
		"host_ram_total_mb":      totMB,
		"host_ram_livre_mb":      dispMB,
		"servidores_total":       len(s.g.IDs()),
		"servidores_no_ar":       noAr,
		"jogadores_online":       jogadores,
		"controlador_rss_mb":     rssProprioMB(),
		"controlador_goroutines": runtime.NumGoroutine(),
		"docker_versao":          versaoDocker,
		"porta_painel":           s.cfg.Painel.Porta,
	}
}

// memoriaHost lê /proc/meminfo. Dentro do container isso mostra a RAM do
// dragon, que é o que o Edu quer ver.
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
		return 0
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

// getStream manda o estado inteiro por Server-Sent Events a cada mudança, para
// a tela nunca mentir sobre o estado do servidor.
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
		payload := map[string]any{
			"servidores": s.g.Visao(),
			"sistema":    s.sistema(r.Context()),
			"em":         time.Now().Unix(),
		}
		b, err := json.Marshal(payload)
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
