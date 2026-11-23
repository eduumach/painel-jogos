package store

import (
	"database/sql"
	"strconv"
)

// A tabela `ajustes` guarda o que o painel configura por tela: hoje a senha.
const esquemaAjustes = `
CREATE TABLE IF NOT EXISTS ajustes (
  chave TEXT PRIMARY KEY,
  valor TEXT NOT NULL
);
`

// Chaves conhecidas da tabela de ajustes.
const (
	ChaveSenhaHash = "senha_hash"
)

// Ajuste lê um ajuste; ok=false se nunca foi definido.
func (s *Store) Ajuste(chave string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT valor FROM ajustes WHERE chave = ?`, chave).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// DefinirAjuste grava um ajuste.
func (s *Store) DefinirAjuste(chave, valor string) error {
	_, err := s.db.Exec(
		`INSERT INTO ajustes (chave, valor) VALUES (?, ?)
		 ON CONFLICT(chave) DO UPDATE SET valor = excluded.valor`, chave, valor)
	return err
}

// AjusteInt lê um ajuste numérico, com padrão.
func (s *Store) AjusteInt(chave string, padrao int) int {
	v, ok, err := s.Ajuste(chave)
	if err != nil || !ok {
		return padrao
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return padrao
	}
	return n
}
