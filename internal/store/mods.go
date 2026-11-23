package store

import "time"

const (
	SourceModrinth   = "modrinth"
	SourceCurseForge = "curseforge"
)

type Mod struct {
	ServerID    string    `json:"-"`
	Slug        string    `json:"slug"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	ProjectType string    `json:"project_type"`
	ClientSide  string    `json:"client_side"`
	ServerSide  string    `json:"server_side"`
	IconURL     string    `json:"icon_url"`
	Source      string    `json:"source"`
	AddedAt     time.Time `json:"-"`
}

// NeededOnClient is what decides whether a mod goes into the .mrpack the
// players install. A mod the client does not support would break their game.
func (m Mod) NeededOnClient() bool {
	return m.ClientSide != "unsupported" && m.ProjectType != "plugin"
}

// InClientPack is narrower: a .mrpack carries download URLs, and CurseForge
// does not allow redistributing its files that way.
func (m Mod) InClientPack() bool {
	return m.NeededOnClient() && m.Source != SourceCurseForge
}

func (s *Store) Mods(serverID string) ([]Mod, error) {
	rows, err := s.db.Query(
		`SELECT server_id, slug, title, summary, project_type, client_side, server_side,
		        icon_url, source, added_at
		   FROM mods WHERE server_id = ? ORDER BY title`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Mod
	for rows.Next() {
		var m Mod
		var added int64
		if err := rows.Scan(&m.ServerID, &m.Slug, &m.Title, &m.Summary, &m.ProjectType,
			&m.ClientSide, &m.ServerSide, &m.IconURL, &m.Source, &added); err != nil {
			return nil, err
		}
		m.AddedAt = time.Unix(added, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) AddMod(m Mod) error {
	if m.AddedAt.IsZero() {
		m.AddedAt = time.Now()
	}
	if m.Source == "" {
		m.Source = SourceModrinth
	}
	_, err := s.db.Exec(`
		INSERT INTO mods (server_id, slug, title, summary, project_type, client_side, server_side,
		                  icon_url, source, added_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(server_id, slug) DO UPDATE SET
		  title = excluded.title,
		  summary = excluded.summary,
		  project_type = excluded.project_type,
		  client_side = excluded.client_side,
		  server_side = excluded.server_side,
		  icon_url = excluded.icon_url,
		  source = excluded.source`,
		m.ServerID, m.Slug, m.Title, m.Summary, m.ProjectType,
		m.ClientSide, m.ServerSide, m.IconURL, m.Source, m.AddedAt.Unix())
	return err
}

func (s *Store) RemoveMod(serverID, slug string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM mods WHERE server_id = ? AND slug = ?`, serverID, slug)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) RemoveAllMods(serverID string) error {
	_, err := s.db.Exec(`DELETE FROM mods WHERE server_id = ?`, serverID)
	return err
}
