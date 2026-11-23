package store

import (
	"database/sql"
	"time"
)

type Event struct {
	ID        int64
	ServerID  string
	Kind      string
	Detail    string
	CreatedAt time.Time
}

func (s *Store) LogEvent(serverID, kind, detail string) error {
	return s.LogEventAt(serverID, kind, detail, time.Now())
}

func (s *Store) LogEventAt(serverID, kind, detail string, at time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO events (server_id, kind, detail, created_at) VALUES (?, ?, ?, ?)`,
		nullIfEmpty(serverID), kind, detail, at.Unix())
	return err
}

func (s *Store) Events(serverID string, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 50
	}
	var (
		rows *sql.Rows
		err  error
	)
	const cols = `SELECT id, COALESCE(server_id,''), kind, COALESCE(detail,''), created_at FROM events`
	if serverID == "" {
		rows, err = s.db.Query(cols+` ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	} else {
		rows, err = s.db.Query(cols+` WHERE server_id = ? ORDER BY created_at DESC, id DESC LIMIT ?`,
			serverID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var ts int64
		if err := rows.Scan(&e.ID, &e.ServerID, &e.Kind, &e.Detail, &ts); err != nil {
			return nil, err
		}
		e.CreatedAt = time.Unix(ts, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}
