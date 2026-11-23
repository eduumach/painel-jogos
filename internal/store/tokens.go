package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Tokens de API, para o que não é navegador: o servidor MCP, o cliente do
// amigo, scripts. Guardamos só o hash — igual senha. O valor em claro
// aparece uma vez, na criação, e nunca mais.
const esquemaTokens = `
CREATE TABLE IF NOT EXISTS tokens (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  nome       TEXT NOT NULL,
  prefixo    TEXT NOT NULL,
  hash       TEXT NOT NULL UNIQUE,
  escopo     TEXT NOT NULL,
  criado_em  INTEGER NOT NULL,
  usado_em   INTEGER,
  revogado_em INTEGER
);
CREATE INDEX IF NOT EXISTS idx_tokens_hash ON tokens(hash) WHERE revogado_em IS NULL;
`

// Escopos, do mais fraco para o mais forte.
const (
	EscopoLer         = "ler"
	EscopoOperar      = "operar"
	EscopoAdministrar = "administrar"
)

var forca = map[string]int{EscopoLer: 1, EscopoOperar: 2, EscopoAdministrar: 3}

// EscopoValido diz se o escopo existe.
func EscopoValido(e string) bool { _, ok := forca[e]; return ok }

// EscopoCobre diz se `tem` é suficiente para `precisa`.
func EscopoCobre(tem, precisa string) bool { return forca[tem] >= forca[precisa] }

// Token é um token de API (sem o valor em claro).
type Token struct {
	ID       int64      `json:"id"`
	Nome     string     `json:"nome"`
	Prefixo  string     `json:"prefixo"`
	Escopo   string     `json:"escopo"`
	CriadoEm time.Time  `json:"-"`
	UsadoEm  *time.Time `json:"-"`
	Revogado bool       `json:"revogado"`
}

const prefixoToken = "pj_"

func hashToken(t string) string {
	soma := sha256.Sum256([]byte(t))
	return hex.EncodeToString(soma[:])
}

// CriarToken gera um token novo e devolve o valor em claro — que só existe
// nesse instante.
func (s *Store) CriarToken(nome, escopo string) (Token, string, error) {
	nome = strings.TrimSpace(nome)
	if nome == "" {
		return Token{}, "", fmt.Errorf("o token precisa de um nome")
	}
	if !EscopoValido(escopo) {
		return Token{}, "", fmt.Errorf("escopo %q inválido (use %s, %s ou %s)",
			escopo, EscopoLer, EscopoOperar, EscopoAdministrar)
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return Token{}, "", err
	}
	claro := prefixoToken + base64.RawURLEncoding.EncodeToString(b)
	prefixo := claro[:len(prefixoToken)+6]
	agora := time.Now()

	res, err := s.db.Exec(
		`INSERT INTO tokens (nome, prefixo, hash, escopo, criado_em) VALUES (?, ?, ?, ?, ?)`,
		nome, prefixo, hashToken(claro), escopo, agora.Unix())
	if err != nil {
		return Token{}, "", err
	}
	id, _ := res.LastInsertId()
	return Token{ID: id, Nome: nome, Prefixo: prefixo, Escopo: escopo, CriadoEm: agora}, claro, nil
}

// ConferirToken valida um token em claro e devolve o escopo dele.
func (s *Store) ConferirToken(claro string) (Token, bool) {
	if !strings.HasPrefix(claro, prefixoToken) {
		return Token{}, false
	}
	var (
		t      Token
		criado int64
		usado  sql.NullInt64
	)
	err := s.db.QueryRow(
		`SELECT id, nome, prefixo, escopo, criado_em, usado_em
		   FROM tokens WHERE hash = ? AND revogado_em IS NULL`,
		hashToken(claro)).Scan(&t.ID, &t.Nome, &t.Prefixo, &t.Escopo, &criado, &usado)
	if err != nil {
		return Token{}, false
	}
	t.CriadoEm = time.Unix(criado, 0)
	if usado.Valid {
		u := time.Unix(usado.Int64, 0)
		t.UsadoEm = &u
	}
	// Registra o uso sem travar a requisição se falhar.
	_, _ = s.db.Exec(`UPDATE tokens SET usado_em = ? WHERE id = ?`, time.Now().Unix(), t.ID)
	return t, true
}

// Tokens lista os tokens (sem valor em claro), mais recentes primeiro.
func (s *Store) Tokens() ([]Token, error) {
	rows, err := s.db.Query(
		`SELECT id, nome, prefixo, escopo, criado_em, usado_em, revogado_em
		   FROM tokens ORDER BY criado_em DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Token
	for rows.Next() {
		var (
			t               Token
			criado          int64
			usado, revogado sql.NullInt64
		)
		if err := rows.Scan(&t.ID, &t.Nome, &t.Prefixo, &t.Escopo, &criado, &usado, &revogado); err != nil {
			return nil, err
		}
		t.CriadoEm = time.Unix(criado, 0)
		if usado.Valid {
			u := time.Unix(usado.Int64, 0)
			t.UsadoEm = &u
		}
		t.Revogado = revogado.Valid
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevogarToken invalida um token sem apagar o registro (o histórico fica).
func (s *Store) RevogarToken(id int64) error {
	res, err := s.db.Exec(
		`UPDATE tokens SET revogado_em = ? WHERE id = ? AND revogado_em IS NULL`,
		time.Now().Unix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("token %d não existe ou já estava revogado", id)
	}
	return nil
}
