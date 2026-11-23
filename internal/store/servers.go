package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"painel-jogos/internal/model"
)

const serverCols = `id, name, template, image, data_dir, memory,
	idle_minutes, grace_minutes, always_on, game_port,
	rcon_port, rcon_password, wake_on_connect, sleeping_motd, login_wait_seconds,
	whitelist, env, demo, created_at`

func (s *Store) Servers() ([]model.Server, error) {
	rows, err := s.db.Query(`SELECT ` + serverCols + ` FROM servers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Server
	for rows.Next() {
		srv, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, srv)
	}
	return out, rows.Err()
}

func (s *Store) Server(id string) (model.Server, bool, error) {
	row := s.db.QueryRow(`SELECT `+serverCols+` FROM servers WHERE id = ?`, id)
	srv, err := scanServer(row)
	if err == sql.ErrNoRows {
		return model.Server{}, false, nil
	}
	if err != nil {
		return model.Server{}, false, err
	}
	return srv, true, nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanServer(sc scannable) (model.Server, error) {
	var (
		s                 model.Server
		alwaysOn, wake    int
		whitelistJSON     string
		envJSON, demoJSON string
		created           int64
	)
	err := sc.Scan(&s.ID, &s.Name, &s.Template, &s.Image, &s.DataDir, &s.Memory,
		&s.IdleMinutes, &s.GraceMinutes, &alwaysOn, &s.GamePort,
		&s.RconPort, &s.RconPassword, &wake, &s.SleepingMOTD, &s.LoginWaitSeconds,
		&whitelistJSON, &envJSON, &demoJSON, &created)
	if err != nil {
		return s, err
	}
	s.AlwaysOn = alwaysOn != 0
	s.WakeOnConnect = wake != 0
	s.CreatedAt = time.Unix(created, 0)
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

func (s *Store) SaveServer(srv model.Server) error {
	if err := srv.Validate(); err != nil {
		return err
	}
	whitelist, err := json.Marshal(srv.Whitelist)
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
	if srv.CreatedAt.IsZero() {
		srv.CreatedAt = time.Now()
	}
	_, err = s.db.Exec(`
		INSERT INTO servers (`+serverCols+`)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
		  name = excluded.name,
		  template = excluded.template,
		  image = excluded.image,
		  data_dir = excluded.data_dir,
		  memory = excluded.memory,
		  idle_minutes = excluded.idle_minutes,
		  grace_minutes = excluded.grace_minutes,
		  always_on = excluded.always_on,
		  game_port = excluded.game_port,
		  rcon_port = excluded.rcon_port,
		  rcon_password = excluded.rcon_password,
		  wake_on_connect = excluded.wake_on_connect,
		  sleeping_motd = excluded.sleeping_motd,
		  login_wait_seconds = excluded.login_wait_seconds,
		  whitelist = excluded.whitelist,
		  env = excluded.env,
		  demo = excluded.demo`,
		srv.ID, srv.Name, srv.Template, srv.Image, srv.DataDir, srv.Memory,
		srv.IdleMinutes, srv.GraceMinutes, boolToInt(srv.AlwaysOn), srv.GamePort,
		srv.RconPort, srv.RconPassword, boolToInt(srv.WakeOnConnect), srv.SleepingMOTD,
		srv.LoginWaitSeconds, string(whitelist), string(env), string(demo), srv.CreatedAt.Unix())
	return err
}

func (s *Store) CreateServer(srv model.Server) error {
	if _, exists, err := s.Server(srv.ID); err != nil {
		return err
	} else if exists {
		return fmt.Errorf("já existe um servidor com o id %q", srv.ID)
	}
	return s.SaveServer(srv)
}

// DeleteServer drops the record only. The data directory is never touched:
// a game world must not disappear by accident.
func (s *Store) DeleteServer(id string) error {
	_, err := s.db.Exec(`DELETE FROM servers WHERE id = ?`, id)
	return err
}

func (s *Store) PortInUse(port int, except string) (string, error) {
	var id string
	err := s.db.QueryRow(
		`SELECT id FROM servers WHERE game_port = ? AND id <> ? LIMIT 1`, port, except).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

func (s *Store) SetAlwaysOn(id string, v bool) error {
	_, err := s.db.Exec(`UPDATE servers SET always_on = ? WHERE id = ?`, boolToInt(v), id)
	return err
}

func (s *Store) SetWhitelist(id string, names []string) error {
	if names == nil {
		names = []string{}
	}
	b, err := json.Marshal(names)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE servers SET whitelist = ? WHERE id = ?`, string(b), id)
	return err
}

func (s *Store) DemoServers() ([]string, error) {
	rows, err := s.db.Query(`SELECT id FROM servers WHERE json_extract(demo, '$.active') = 1`)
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
