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

const (
	ScopePack    = "pack"
	ScopeRead    = "read"
	ScopeOperate = "operate"
	ScopeAdmin   = "admin"
)

var scopeRank = map[string]int{ScopePack: 1, ScopeRead: 2, ScopeOperate: 3, ScopeAdmin: 4}

func ValidScope(s string) bool { _, ok := scopeRank[s]; return ok }

func ScopeCovers(has, needs string) bool { return scopeRank[has] >= scopeRank[needs] }

type Token struct {
	ID        int64
	Name      string
	Prefix    string
	Scope     string
	CreatedAt time.Time
	UsedAt    *time.Time
	Revoked   bool
}

const tokenPrefix = "pj_"

func hashOf(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// CreateToken returns the plaintext token, which exists only at this moment:
// the database keeps nothing but its hash.
func (s *Store) CreateToken(name, scope string) (Token, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Token{}, "", fmt.Errorf("o token precisa de um nome")
	}
	if !ValidScope(scope) {
		return Token{}, "", fmt.Errorf("escopo %q inválido (use %s, %s, %s ou %s)",
			scope, ScopePack, ScopeRead, ScopeOperate, ScopeAdmin)
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return Token{}, "", err
	}
	plain := tokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	prefix := plain[:len(tokenPrefix)+6]
	now := time.Now()

	res, err := s.db.Exec(
		`INSERT INTO tokens (name, prefix, hash, scope, created_at) VALUES (?, ?, ?, ?, ?)`,
		name, prefix, hashOf(plain), scope, now.Unix())
	if err != nil {
		return Token{}, "", err
	}
	id, _ := res.LastInsertId()
	return Token{ID: id, Name: name, Prefix: prefix, Scope: scope, CreatedAt: now}, plain, nil
}

func (s *Store) CheckToken(plain string) (Token, bool) {
	if !strings.HasPrefix(plain, tokenPrefix) {
		return Token{}, false
	}
	var (
		t       Token
		created int64
		used    sql.NullInt64
	)
	err := s.db.QueryRow(
		`SELECT id, name, prefix, scope, created_at, used_at
		   FROM tokens WHERE hash = ? AND revoked_at IS NULL`,
		hashOf(plain)).Scan(&t.ID, &t.Name, &t.Prefix, &t.Scope, &created, &used)
	if err != nil {
		return Token{}, false
	}
	t.CreatedAt = time.Unix(created, 0)
	if used.Valid {
		u := time.Unix(used.Int64, 0)
		t.UsedAt = &u
	}
	_, _ = s.db.Exec(`UPDATE tokens SET used_at = ? WHERE id = ?`, time.Now().Unix(), t.ID)
	return t, true
}

func (s *Store) Tokens() ([]Token, error) {
	rows, err := s.db.Query(
		`SELECT id, name, prefix, scope, created_at, used_at, revoked_at
		   FROM tokens ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Token
	for rows.Next() {
		var (
			t             Token
			created       int64
			used, revoked sql.NullInt64
		)
		if err := rows.Scan(&t.ID, &t.Name, &t.Prefix, &t.Scope, &created, &used, &revoked); err != nil {
			return nil, err
		}
		t.CreatedAt = time.Unix(created, 0)
		if used.Valid {
			u := time.Unix(used.Int64, 0)
			t.UsedAt = &u
		}
		t.Revoked = revoked.Valid
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeToken invalidates without deleting, so the history stays.
func (s *Store) RevokeToken(id int64) error {
	res, err := s.db.Exec(
		`UPDATE tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		time.Now().Unix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("token %d não existe ou já estava revogado", id)
	}
	return nil
}
