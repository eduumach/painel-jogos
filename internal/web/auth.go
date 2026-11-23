package web

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"painel-jogos/internal/store"
)

const (
	cookieName     = "painel_sessao"
	sessionTTL     = 30 * 24 * time.Hour
	minPasswordLen = 8
)

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func checkPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *Server) passwordHash() string {
	v, ok, err := s.g.Store().Setting(store.KeyPasswordHash)
	if err != nil || !ok {
		return ""
	}
	return v
}

func (s *Server) configured() bool { return s.passwordHash() != "" }

type sessionStore struct {
	mu     sync.Mutex
	tokens map[string]time.Time
}

func newSessionStore() *sessionStore { return &sessionStore{tokens: map[string]time.Time{}} }

func (s *sessionStore) create() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("sem aleatoriedade: não há login seguro possível")
	}
	t := base64.RawURLEncoding.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpired()
	s.tokens[t] = time.Now().Add(sessionTTL)
	return t
}

func (s *sessionStore) valid(t string) bool {
	if t == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.tokens[t]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(s.tokens, t)
		return false
	}
	return true
}

func (s *sessionStore) forget(t string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tokens, t)
}

func (s *sessionStore) forgetAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens = map[string]time.Time{}
}

func (s *sessionStore) dropExpired() {
	agora := time.Now()
	for t, exp := range s.tokens {
		if agora.After(exp) {
			delete(s.tokens, t)
		}
	}
}

func (s *Server) authenticated(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	return s.ses.valid(c.Value)
}

func (s *Server) issueCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    s.ses.create(),
		Path:     "/",
		HttpOnly: true,
		Secure:   overHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

func (s *Server) requireAdmin(h http.HandlerFunc) http.HandlerFunc {
	return s.require(store.ScopeAdmin, h)
}

func (s *Server) require(scope string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.configured() {
			writeError(w, http.StatusServiceUnavailable,
				"o painel ainda não foi configurado: defina a senha")
			return
		}
		if s.authenticated(r) {
			h(w, r)
			return
		}
		if tok, ok := s.tokenFromRequest(r); ok {
			if !store.ScopeCovers(tok.Scope, scope) {
				writeError(w, http.StatusForbidden,
					"este token tem escopo \""+tok.Scope+"\" e a operação pede \""+scope+"\"")
				return
			}
			h(w, r)
			return
		}
		writeError(w, http.StatusUnauthorized, "não autenticado")
	}
}

func (s *Server) tokenFromRequest(r *http.Request) (store.Token, bool) {
	cab := r.Header.Get("Authorization")
	if cab == "" {
		// A download link opened in a browser cannot send a header, so the
		// pack route accepts the token in the query string instead.
		if q := r.URL.Query().Get("token"); q != "" {
			return s.g.Store().CheckToken(q)
		}
		return store.Token{}, false
	}
	partes := strings.SplitN(cab, " ", 2)
	if len(partes) != 2 || !strings.EqualFold(partes[0], "Bearer") {
		return store.Token{}, false
	}
	return s.g.Store().CheckToken(strings.TrimSpace(partes[1]))
}
