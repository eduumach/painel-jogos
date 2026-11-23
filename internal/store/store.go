// Package store guarda servidores, sessões de jogador e eventos no SQLite.
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // driver Go puro, sem cgo
)

// Store é o banco do painel.
type Store struct {
	db *sql.DB
}

const esquema = `
CREATE TABLE IF NOT EXISTS sessoes (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  servidor_id TEXT NOT NULL,
  jogador     TEXT NOT NULL,
  entrou_em   INTEGER NOT NULL,
  saiu_em     INTEGER,
  duracao_s   INTEGER,
  fim_motivo  TEXT
);
CREATE INDEX IF NOT EXISTS idx_sessoes_abertas ON sessoes(servidor_id, jogador) WHERE saiu_em IS NULL;
CREATE INDEX IF NOT EXISTS idx_sessoes_entrada ON sessoes(entrou_em DESC);
CREATE INDEX IF NOT EXISTS idx_sessoes_jogador ON sessoes(jogador, entrou_em DESC);

CREATE TABLE IF NOT EXISTS eventos (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  servidor_id TEXT,
  tipo        TEXT NOT NULL,
  detalhe     TEXT,
  criado_em   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_eventos_data ON eventos(criado_em DESC);
`

// Abrir abre (criando se preciso) o banco no caminho dado.
func Abrir(caminho string) (*Store, error) {
	if dir := filepath.Dir(caminho); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("criar pasta do banco: %w", err)
		}
	}
	dsn := caminho + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// modernc.org/sqlite não gosta de escrita concorrente: um conector só
	// evita "database is locked" e é mais do que suficiente para este volume.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(esquemaAjustes + esquemaTokens + esquemaServidores + esquema); err != nil {
		db.Close()
		return nil, fmt.Errorf("criar esquema: %w", err)
	}
	return &Store{db: db}, nil
}

// Fechar fecha o banco.
func (s *Store) Fechar() error { return s.db.Close() }

// ------------------------------------------------------------------ eventos

// Evento registra uma linha no histórico (ligou, desligou, por que desligou...).
func (s *Store) Evento(servidorID, tipo, detalhe string) error {
	_, err := s.db.Exec(
		`INSERT INTO eventos (servidor_id, tipo, detalhe, criado_em) VALUES (?, ?, ?, ?)`,
		nulo(servidorID), tipo, detalhe, time.Now().Unix())
	return err
}

// Evento é uma linha do histórico.
type Evento struct {
	ID         int64
	ServidorID string
	Tipo       string
	Detalhe    string
	CriadoEm   time.Time
}

// Eventos devolve os últimos eventos; servidorID vazio traz de todos.
func (s *Store) Eventos(servidorID string, limite int) ([]Evento, error) {
	if limite <= 0 {
		limite = 50
	}
	var (
		rows *sql.Rows
		err  error
	)
	if servidorID == "" {
		rows, err = s.db.Query(
			`SELECT id, COALESCE(servidor_id,''), tipo, COALESCE(detalhe,''), criado_em
			 FROM eventos ORDER BY criado_em DESC, id DESC LIMIT ?`, limite)
	} else {
		rows, err = s.db.Query(
			`SELECT id, COALESCE(servidor_id,''), tipo, COALESCE(detalhe,''), criado_em
			 FROM eventos WHERE servidor_id = ? ORDER BY criado_em DESC, id DESC LIMIT ?`,
			servidorID, limite)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Evento
	for rows.Next() {
		var e Evento
		var ts int64
		if err := rows.Scan(&e.ID, &e.ServidorID, &e.Tipo, &e.Detalhe, &ts); err != nil {
			return nil, err
		}
		e.CriadoEm = time.Unix(ts, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------------ sessões

// Sessao é uma passagem de um jogador por um servidor.
type Sessao struct {
	ID         int64
	ServidorID string
	Jogador    string
	EntrouEm   time.Time
	SaiuEm     *time.Time
	DuracaoS   int64
	FimMotivo  string
}

// Duracao devolve a duração já fechada ou, se a sessão está aberta, o tempo
// decorrido até agora.
func (s Sessao) Duracao() time.Duration {
	if s.SaiuEm == nil {
		return time.Since(s.EntrouEm)
	}
	return time.Duration(s.DuracaoS) * time.Second
}

// Aberta diz se o jogador ainda está dentro.
func (s Sessao) Aberta() bool { return s.SaiuEm == nil }

// AbrirSessao marca a entrada do jogador. É idempotente: se já existe sessão
// aberta desse jogador nesse servidor, não faz nada e devolve false.
func (s *Store) AbrirSessao(servidorID, jogador string, em time.Time) (bool, error) {
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM sessoes WHERE servidor_id = ? AND jogador = ? AND saiu_em IS NULL`,
		servidorID, jogador).Scan(&n)
	if err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	_, err = s.db.Exec(
		`INSERT INTO sessoes (servidor_id, jogador, entrou_em) VALUES (?, ?, ?)`,
		servidorID, jogador, em.Unix())
	return err == nil, err
}

// FecharSessao fecha a sessão aberta do jogador. Devolve false se não havia
// nenhuma aberta (ex.: "left the game" de um jogador que o painel nunca viu
// entrar, o que acontece se o controlador subiu depois do servidor).
func (s *Store) FecharSessao(servidorID, jogador string, em time.Time, motivo string) (bool, error) {
	res, err := s.db.Exec(
		`UPDATE sessoes
		    SET saiu_em = ?, duracao_s = MAX(0, ? - entrou_em), fim_motivo = ?
		  WHERE servidor_id = ? AND jogador = ? AND saiu_em IS NULL`,
		em.Unix(), em.Unix(), motivo, servidorID, jogador)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// FecharTodasSessoes fecha tudo que estiver aberto num servidor. Usado quando
// o servidor é desligado (com gente dentro ou não) e na reconciliação da
// subida do controlador.
func (s *Store) FecharTodasSessoes(servidorID string, em time.Time, motivo string) (int64, error) {
	res, err := s.db.Exec(
		`UPDATE sessoes
		    SET saiu_em = ?, duracao_s = MAX(0, ? - entrou_em), fim_motivo = ?
		  WHERE servidor_id = ? AND saiu_em IS NULL`,
		em.Unix(), em.Unix(), motivo, servidorID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// JogadoresAbertos lista os jogadores com sessão aberta num servidor.
func (s *Store) JogadoresAbertos(servidorID string) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT jogador FROM sessoes WHERE servidor_id = ? AND saiu_em IS NULL ORDER BY jogador`,
		servidorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var j string
		if err := rows.Scan(&j); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// OnlineAgora traz todas as sessões abertas, de todos os servidores.
func (s *Store) OnlineAgora() ([]Sessao, error) {
	return s.consultarSessoes(
		`SELECT id, servidor_id, jogador, entrou_em, saiu_em, COALESCE(duracao_s,0), COALESCE(fim_motivo,'')
		   FROM sessoes WHERE saiu_em IS NULL ORDER BY entrou_em`)
}

// Historico traz as sessões mais recentes; filtros vazios valem "tudo".
func (s *Store) Historico(servidorID, jogador string, limite int) ([]Sessao, error) {
	if limite <= 0 {
		limite = 50
	}
	q := `SELECT id, servidor_id, jogador, entrou_em, saiu_em, COALESCE(duracao_s,0), COALESCE(fim_motivo,'')
	        FROM sessoes WHERE 1=1`
	var args []any
	if servidorID != "" {
		q += ` AND servidor_id = ?`
		args = append(args, servidorID)
	}
	if jogador != "" {
		q += ` AND jogador = ?`
		args = append(args, jogador)
	}
	q += ` ORDER BY entrou_em DESC, id DESC LIMIT ?`
	args = append(args, limite)
	return s.consultarSessoes(q, args...)
}

func (s *Store) consultarSessoes(q string, args ...any) ([]Sessao, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sessao
	for rows.Next() {
		var (
			ss     Sessao
			entrou int64
			saiu   sql.NullInt64
		)
		if err := rows.Scan(&ss.ID, &ss.ServidorID, &ss.Jogador, &entrou, &saiu, &ss.DuracaoS, &ss.FimMotivo); err != nil {
			return nil, err
		}
		ss.EntrouEm = time.Unix(entrou, 0)
		if saiu.Valid {
			t := time.Unix(saiu.Int64, 0)
			ss.SaiuEm = &t
		}
		out = append(out, ss)
	}
	return out, rows.Err()
}

// Total é o tempo somado de um jogador numa janela.
type Total struct {
	Jogador  string
	Sessoes  int
	Segundos int64
}

// TotaisPorJogador soma o tempo de jogo por jogador nos últimos N dias.
// Sessões ainda abertas entram com o tempo decorrido até agora.
func (s *Store) TotaisPorJogador(dias int) ([]Total, error) {
	corte := time.Now().AddDate(0, 0, -dias).Unix()
	agora := time.Now().Unix()
	rows, err := s.db.Query(
		`SELECT jogador, COUNT(*),
		        SUM(MAX(0, COALESCE(saiu_em, ?) - MAX(entrou_em, ?)))
		   FROM sessoes
		  WHERE COALESCE(saiu_em, ?) >= ?
		  GROUP BY jogador
		  ORDER BY 3 DESC`,
		agora, corte, agora, corte)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Total
	for rows.Next() {
		var t Total
		var seg sql.NullInt64
		if err := rows.Scan(&t.Jogador, &t.Sessoes, &seg); err != nil {
			return nil, err
		}
		t.Segundos = seg.Int64
		out = append(out, t)
	}
	return out, rows.Err()
}

func booli(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nulo(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// UltimaSaida devolve quando o último jogador saiu desse servidor. Serve para
// o auto-desligar não "zerar o cronômetro" quando o controlador reinicia: se o
// servidor já estava vazio antes, a contagem continua de onde parou.
func (s *Store) UltimaSaida(servidorID string) (time.Time, bool, error) {
	var t sql.NullInt64
	err := s.db.QueryRow(
		`SELECT MAX(saiu_em) FROM sessoes WHERE servidor_id = ? AND saiu_em IS NOT NULL`,
		servidorID).Scan(&t)
	if err != nil || !t.Valid {
		if err == sql.ErrNoRows {
			err = nil
		}
		return time.Time{}, false, err
	}
	return time.Unix(t.Int64, 0), true, nil
}

// EventoEm registra um evento com data escolhida. Serve para os dados de
// demonstração parecerem ter sido gerados ao longo das semanas.
func (s *Store) EventoEm(servidorID, tipo, detalhe string, em time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO eventos (servidor_id, tipo, detalhe, criado_em) VALUES (?, ?, ?, ?)`,
		nulo(servidorID), tipo, detalhe, em.Unix())
	return err
}

// ApagarDemo apaga tudo que tem o prefixo de demonstração: servidores,
// sessões e eventos. Não encosta em dado de verdade, porque o filtro é o
// prefixo do id do servidor.
func (s *Store) ApagarDemo(prefixo string) (int64, error) {
	like := prefixo + "%"
	var total int64
	for _, q := range []string{
		`DELETE FROM sessoes   WHERE servidor_id LIKE ?`,
		`DELETE FROM eventos   WHERE servidor_id LIKE ?`,
		`DELETE FROM servidores WHERE id         LIKE ?`,
	} {
		res, err := s.db.Exec(q, like)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}
