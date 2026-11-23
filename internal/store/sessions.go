package store

import (
	"database/sql"
	"time"
)

type Session struct {
	ID        int64
	ServerID  string
	Player    string
	JoinedAt  time.Time
	LeftAt    *time.Time
	DurationS int64
	EndReason string
}

func (s Session) Duration() time.Duration {
	if s.LeftAt == nil {
		return time.Since(s.JoinedAt)
	}
	return time.Duration(s.DurationS) * time.Second
}

func (s Session) IsOpen() bool { return s.LeftAt == nil }

func (s *Store) OpenSession(serverID, player string, at time.Time) (bool, error) {
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM sessions WHERE server_id = ? AND player = ? AND left_at IS NULL`,
		serverID, player).Scan(&n)
	if err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	_, err = s.db.Exec(
		`INSERT INTO sessions (server_id, player, joined_at) VALUES (?, ?, ?)`,
		serverID, player, at.Unix())
	return err == nil, err
}

func (s *Store) CloseSession(serverID, player string, at time.Time, reason string) (bool, error) {
	res, err := s.db.Exec(
		`UPDATE sessions
		    SET left_at = ?, duration_s = MAX(0, ? - joined_at), end_reason = ?
		  WHERE server_id = ? AND player = ? AND left_at IS NULL`,
		at.Unix(), at.Unix(), reason, serverID, player)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) CloseAllSessions(serverID string, at time.Time, reason string) (int64, error) {
	res, err := s.db.Exec(
		`UPDATE sessions
		    SET left_at = ?, duration_s = MAX(0, ? - joined_at), end_reason = ?
		  WHERE server_id = ? AND left_at IS NULL`,
		at.Unix(), at.Unix(), reason, serverID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) PlayersOnline(serverID string) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT player FROM sessions WHERE server_id = ? AND left_at IS NULL ORDER BY player`,
		serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

const sessionCols = `SELECT id, server_id, player, joined_at, left_at,
	COALESCE(duration_s,0), COALESCE(end_reason,'') FROM sessions`

func (s *Store) OnlineNow() ([]Session, error) {
	return s.querySessions(sessionCols + ` WHERE left_at IS NULL ORDER BY joined_at`)
}

func (s *Store) History(serverID, player string, limit int) ([]Session, error) {
	if limit <= 0 {
		limit = 50
	}
	q := sessionCols + ` WHERE 1=1`
	var args []any
	if serverID != "" {
		q += ` AND server_id = ?`
		args = append(args, serverID)
	}
	if player != "" {
		q += ` AND player = ?`
		args = append(args, player)
	}
	q += ` ORDER BY joined_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	return s.querySessions(q, args...)
}

func (s *Store) querySessions(q string, args ...any) ([]Session, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var (
			item   Session
			joined int64
			left   sql.NullInt64
		)
		if err := rows.Scan(&item.ID, &item.ServerID, &item.Player, &joined, &left,
			&item.DurationS, &item.EndReason); err != nil {
			return nil, err
		}
		item.JoinedAt = time.Unix(joined, 0)
		if left.Valid {
			t := time.Unix(left.Int64, 0)
			item.LeftAt = &t
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

type Total struct {
	Player   string `json:"player"`
	Sessions int    `json:"sessions"`
	Seconds  int64  `json:"seconds"`
}

func (s *Store) TotalsByPlayer(days int) ([]Total, error) {
	cutoff := time.Now().AddDate(0, 0, -days).Unix()
	now := time.Now().Unix()
	rows, err := s.db.Query(
		`SELECT player, COUNT(*),
		        SUM(MAX(0, COALESCE(left_at, ?) - MAX(joined_at, ?)))
		   FROM sessions
		  WHERE COALESCE(left_at, ?) >= ?
		  GROUP BY player
		  ORDER BY 3 DESC`,
		now, cutoff, now, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Total
	for rows.Next() {
		var t Total
		var seconds sql.NullInt64
		if err := rows.Scan(&t.Player, &t.Sessions, &seconds); err != nil {
			return nil, err
		}
		t.Seconds = seconds.Int64
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) LastDeparture(serverID string) (time.Time, bool, error) {
	var t sql.NullInt64
	err := s.db.QueryRow(
		`SELECT MAX(left_at) FROM sessions WHERE server_id = ? AND left_at IS NOT NULL`,
		serverID).Scan(&t)
	if err != nil || !t.Valid {
		if err == sql.ErrNoRows {
			err = nil
		}
		return time.Time{}, false, err
	}
	return time.Unix(t.Int64, 0), true, nil
}

func (s *Store) DeleteDemo(prefix string) (int64, error) {
	like := prefix + "%"
	var total int64
	for _, q := range []string{
		`DELETE FROM sessions WHERE server_id LIKE ?`,
		`DELETE FROM mods     WHERE server_id LIKE ?`,
		`DELETE FROM events   WHERE server_id LIKE ?`,
		`DELETE FROM servers  WHERE id        LIKE ?`,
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
