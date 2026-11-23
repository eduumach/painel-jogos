package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"painel-jogos/internal/modelo"
)

// A tabela `servidores` é a fonte da verdade: um servidor nasce de um
// template mais as respostas do usuário, não do config.toml.
const esquemaServidores = `
CREATE TABLE IF NOT EXISTS servidores (
  id                  TEXT PRIMARY KEY,
  nome                TEXT NOT NULL,
  template            TEXT NOT NULL,
  imagem              TEXT NOT NULL,
  pasta_dados         TEXT NOT NULL,
  memoria             TEXT NOT NULL,
  minutos_inatividade INTEGER NOT NULL,
  minutos_carencia    INTEGER NOT NULL,
  sempre_ligado       INTEGER NOT NULL DEFAULT 0,
  porta_jogo          INTEGER NOT NULL DEFAULT 0,
  rcon_porta          INTEGER NOT NULL DEFAULT 0,
  rcon_senha          TEXT NOT NULL DEFAULT '',
  wake_on_connect     INTEGER NOT NULL DEFAULT 0,
  motd_dormindo       TEXT NOT NULL DEFAULT '',
  espera_login_seg    INTEGER NOT NULL DEFAULT 25,
  whitelist           TEXT NOT NULL DEFAULT '[]',
  env                 TEXT NOT NULL DEFAULT '{}',
  demo                TEXT NOT NULL DEFAULT '{}',
  criado_em           INTEGER NOT NULL
);
`

const colunasServidor = `id, nome, template, imagem, pasta_dados, memoria,
	minutos_inatividade, minutos_carencia, sempre_ligado, porta_jogo,
	rcon_porta, rcon_senha, wake_on_connect, motd_dormindo, espera_login_seg,
	whitelist, env, demo, criado_em`

// Servidores lista todos os servidores cadastrados, por nome.
func (s *Store) Servidores() ([]modelo.Servidor, error) {
	rows, err := s.db.Query(`SELECT ` + colunasServidor + ` FROM servidores ORDER BY nome`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []modelo.Servidor
	for rows.Next() {
		srv, err := lerServidor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, srv)
	}
	return out, rows.Err()
}

// Servidor devolve um servidor pelo id.
func (s *Store) Servidor(id string) (modelo.Servidor, bool, error) {
	row := s.db.QueryRow(`SELECT `+colunasServidor+` FROM servidores WHERE id = ?`, id)
	srv, err := lerServidor(row)
	if err == sql.ErrNoRows {
		return modelo.Servidor{}, false, nil
	}
	if err != nil {
		return modelo.Servidor{}, false, err
	}
	return srv, true, nil
}

type escaneavel interface {
	Scan(dest ...any) error
}

func lerServidor(sc escaneavel) (modelo.Servidor, error) {
	var (
		s                      modelo.Servidor
		sempre, wake           int
		whitelistJSON, envJSON string
		demoJSON               string
		criado                 int64
	)
	err := sc.Scan(&s.ID, &s.Nome, &s.Template, &s.Imagem, &s.PastaDados, &s.Memoria,
		&s.MinutosInatividade, &s.MinutosCarencia, &sempre, &s.PortaJogo,
		&s.RconPorta, &s.RconSenha, &wake, &s.MotdDormindo, &s.EsperaLoginSeg,
		&whitelistJSON, &envJSON, &demoJSON, &criado)
	if err != nil {
		return s, err
	}
	s.SempreLigado = sempre != 0
	s.WakeOnConnect = wake != 0
	s.CriadoEm = time.Unix(criado, 0)
	if err := json.Unmarshal([]byte(whitelistJSON), &s.Whitelist); err != nil {
		return s, fmt.Errorf("servidor %s: whitelist inválida no banco: %w", s.ID, err)
	}
	if err := json.Unmarshal([]byte(envJSON), &s.Env); err != nil {
		return s, fmt.Errorf("servidor %s: env inválido no banco: %w", s.ID, err)
	}
	if demoJSON != "" && demoJSON != "{}" {
		if err := json.Unmarshal([]byte(demoJSON), &s.Demo); err != nil {
			return s, fmt.Errorf("servidor %s: demo inválido no banco: %w", s.ID, err)
		}
	}
	if s.Whitelist == nil {
		s.Whitelist = []string{}
	}
	if s.Env == nil {
		s.Env = map[string]string{}
	}
	return s, nil
}

// SalvarServidor insere ou atualiza o servidor inteiro.
func (s *Store) SalvarServidor(srv modelo.Servidor) error {
	if err := srv.Validar(); err != nil {
		return err
	}
	wl, err := json.Marshal(srv.Whitelist)
	if err != nil {
		return err
	}
	env, err := json.Marshal(srv.Env)
	if err != nil {
		return err
	}
	demo, err := json.Marshal(srv.Demo)
	if err != nil {
		return err
	}
	if srv.CriadoEm.IsZero() {
		srv.CriadoEm = time.Now()
	}
	_, err = s.db.Exec(`
		INSERT INTO servidores (`+colunasServidor+`)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
		  nome = excluded.nome,
		  template = excluded.template,
		  imagem = excluded.imagem,
		  pasta_dados = excluded.pasta_dados,
		  memoria = excluded.memoria,
		  minutos_inatividade = excluded.minutos_inatividade,
		  minutos_carencia = excluded.minutos_carencia,
		  sempre_ligado = excluded.sempre_ligado,
		  porta_jogo = excluded.porta_jogo,
		  rcon_porta = excluded.rcon_porta,
		  rcon_senha = excluded.rcon_senha,
		  wake_on_connect = excluded.wake_on_connect,
		  motd_dormindo = excluded.motd_dormindo,
		  espera_login_seg = excluded.espera_login_seg,
		  whitelist = excluded.whitelist,
		  env = excluded.env,
		  demo = excluded.demo`,
		srv.ID, srv.Nome, srv.Template, srv.Imagem, srv.PastaDados, srv.Memoria,
		srv.MinutosInatividade, srv.MinutosCarencia, booli(srv.SempreLigado), srv.PortaJogo,
		srv.RconPorta, srv.RconSenha, booli(srv.WakeOnConnect), srv.MotdDormindo,
		srv.EsperaLoginSeg, string(wl), string(env), string(demo), srv.CriadoEm.Unix())
	return err
}

// CriarServidor insere, falhando se o id já existir.
func (s *Store) CriarServidor(srv modelo.Servidor) error {
	if _, existe, err := s.Servidor(srv.ID); err != nil {
		return err
	} else if existe {
		return fmt.Errorf("já existe um servidor com o id %q", srv.ID)
	}
	return s.SalvarServidor(srv)
}

// RemoverServidor apaga o cadastro do servidor. NÃO toca na pasta de dados:
// mundo de jogo não se apaga por acidente.
func (s *Store) RemoverServidor(id string) error {
	_, err := s.db.Exec(`DELETE FROM servidores WHERE id = ?`, id)
	return err
}

// PortaEmUso diz se outro servidor já usa essa porta de jogo.
func (s *Store) PortaEmUso(porta int, exceto string) (string, error) {
	var id string
	err := s.db.QueryRow(
		`SELECT id FROM servidores WHERE porta_jogo = ? AND id <> ? LIMIT 1`,
		porta, exceto).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

// DefinirSempreLigado liga/desliga a marca de "sempre ligado".
func (s *Store) DefinirSempreLigado(id string, v bool) error {
	_, err := s.db.Exec(`UPDATE servidores SET sempre_ligado = ? WHERE id = ?`, booli(v), id)
	return err
}

// DefinirWhitelist troca a lista de quem pode jogar.
func (s *Store) DefinirWhitelist(id string, nomes []string) error {
	if nomes == nil {
		nomes = []string{}
	}
	b, err := json.Marshal(nomes)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE servidores SET whitelist = ? WHERE id = ?`, string(b), id)
	return err
}

// ServidoresDemo lista os ids dos servidores de demonstração.
func (s *Store) ServidoresDemo() ([]string, error) {
	rows, err := s.db.Query(
		`SELECT id FROM servidores WHERE json_extract(demo, '$.ativo') = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
