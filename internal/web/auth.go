package web

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	nomeCookie   = "painel_sessao"
	duracaoLogin = 30 * 24 * time.Hour
)

// GerarHash devolve o hash bcrypt de uma senha (usado pelo `painel hash`).
func GerarHash(senha string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.DefaultCost)
	return string(b), err
}

type sessoes struct {
	mu   sync.Mutex
	toks map[string]time.Time
}

func novasSessoes() *sessoes { return &sessoes{toks: map[string]time.Time{}} }

func (s *sessoes) criar() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // sem aleatoriedade não há login seguro possível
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

// exigirLogin embrulha um handler, devolvendo 401 sem sessão.
func (s *Servidor) exigirLogin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.autenticado(r) {
			responderErro(w, http.StatusUnauthorized, "não autenticado")
			return
		}
		h(w, r)
	}
}

func conferirSenha(hash, senha string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(senha)) == nil
}
