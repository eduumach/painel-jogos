package web

import (
	"crypto/rand"
	"encoding/base64"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"painel-jogos/internal/store"
)

const (
	nomeCookie   = "painel_sessao"
	duracaoLogin = 30 * 24 * time.Hour
	senhaMinima  = 8
)

// GerarHash devolve o hash bcrypt de uma senha.
func GerarHash(senha string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.DefaultCost)
	return string(b), err
}

func conferirSenha(hash, senha string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(senha)) == nil
}

// senhaHash lê o hash do banco. Vazio = painel ainda não configurado.
func (s *Servidor) senhaHash() string {
	v, ok, err := s.g.Store().Ajuste(store.ChaveSenhaHash)
	if err != nil || !ok {
		return ""
	}
	return v
}

// configurado diz se já existe senha definida.
func (s *Servidor) configurado() bool { return s.senhaHash() != "" }

type sessoes struct {
	mu   sync.Mutex
	toks map[string]time.Time
}

func novasSessoes() *sessoes { return &sessoes{toks: map[string]time.Time{}} }

func (s *sessoes) criar() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("sem aleatoriedade: não há login seguro possível")
	}
	t := base64.RawURLEncoding.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limparExpiradas()
	s.toks[t] = time.Now().Add(duracaoLogin)
	return t
}

func (s *sessoes) valida(t string) bool {
	if t == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.toks[t]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(s.toks, t)
		return false
	}
	return true
}

func (s *sessoes) apagar(t string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.toks, t)
}

// apagarTodas derruba todas as sessões. Usada quando a senha troca.
func (s *sessoes) apagarTodas() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.toks = map[string]time.Time{}
}

func (s *sessoes) limparExpiradas() {
	agora := time.Now()
	for t, exp := range s.toks {
		if agora.After(exp) {
			delete(s.toks, t)
		}
	}
}

// autenticado diz se a requisição tem cookie de sessão válido.
func (s *Servidor) autenticado(r *http.Request) bool {
	c, err := r.Cookie(nomeCookie)
	if err != nil {
		return false
	}
	return s.ses.valida(c.Value)
}

func (s *Servidor) darCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     nomeCookie,
		Value:    s.ses.criar(),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(duracaoLogin.Seconds()),
	})
}

// exigirLogin embrulha um handler exigindo escopo de administração. É o
// padrão: quem não declara escopo mais fraco está mexendo em configuração.
func (s *Servidor) exigirLogin(h http.HandlerFunc) http.HandlerFunc {
	return s.exigir(store.EscopoAdministrar, h)
}

// exigir embrulha um handler pedindo um escopo mínimo. Aceita duas formas de
// autenticação:
//
//   - cookie de sessão do navegador: vale como administrador;
//   - `Authorization: Bearer pj_...`: vale o escopo do token.
//
// O token é o que o servidor MCP e o cliente do amigo vão usar; o navegador
// continua no cookie.
func (s *Servidor) exigir(escopo string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.configurado() {
			responderErro(w, http.StatusServiceUnavailable,
				"o painel ainda não foi configurado: defina a senha")
			return
		}
		if s.autenticado(r) {
			h(w, r)
			return
		}
		if tok, ok := s.tokenDaRequisicao(r); ok {
			if !store.EscopoCobre(tok.Escopo, escopo) {
				responderErro(w, http.StatusForbidden,
					"este token tem escopo \""+tok.Escopo+"\" e a operação pede \""+escopo+"\"")
				return
			}
			h(w, r)
			return
		}
		responderErro(w, http.StatusUnauthorized, "não autenticado")
	}
}

// tokenDaRequisicao lê e valida o Bearer token do cabeçalho.
func (s *Servidor) tokenDaRequisicao(r *http.Request) (store.Token, bool) {
	cab := r.Header.Get("Authorization")
	if cab == "" {
		return store.Token{}, false
	}
	partes := strings.SplitN(cab, " ", 2)
	if len(partes) != 2 || !strings.EqualFold(partes[0], "Bearer") {
		return store.Token{}, false
	}
	return s.g.Store().ConferirToken(strings.TrimSpace(partes[1]))
}

// enderecoConfiavel diz se a requisição vem de loopback, da LAN ou do
// Tailscale. Enquanto o painel não tem senha, só desses lugares se aceita
// definir uma — senão a primeira máquina da rede a achar a porta vira dona
// do painel (e do Docker da máquina).
func enderecoConfiavel(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return true
	}
	if ip.IsPrivate() {
		return true
	}
	// 100.64.0.0/10: faixa do Tailscale (CGNAT).
	if ip4 := ip.To4(); ip4 != nil {
		return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
	}
	// fd7a:115c:a1e0::/48 é a faixa do Tailscale em IPv6.
	return len(ip) == net.IPv6len && ip[0] == 0xfd
}
