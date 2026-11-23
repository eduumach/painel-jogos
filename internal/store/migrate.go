package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

const schemaVersion = 2

// legacyTables maps the original Portuguese tables to the temporary name they
// are parked under while their rows are copied into the English schema.
var legacyTables = [][2]string{
	{"servidores", "servers_legacy"},
	{"sessoes", "sessions_legacy"},
	{"eventos", "events_legacy"},
	{"ajustes", "settings_legacy"},
	{"tokens", "tokens_legacy"},
}

func migrate(db *sql.DB) error {
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("ler versão do esquema: %w", err)
	}
	if version >= schemaVersion {
		if _, err := db.Exec(schema); err != nil {
			return fmt.Errorf("criar esquema: %w", err)
		}
		return nil
	}

	// A migração 1 traduziu os tipos de evento, mas quatro deles continuaram
	// sendo gravados em português pelo código: a 2 limpa o que entrou depois.
	if version == 1 {
		if _, err := db.Exec(schema); err != nil {
			return fmt.Errorf("criar esquema: %w", err)
		}
		if err := renameLeftoverEventKinds(db); err != nil {
			return err
		}
		if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
			return fmt.Errorf("gravar versão do esquema: %w", err)
		}
		return nil
	}

	legacy, err := tableExists(db, "servidores")
	if err != nil {
		return err
	}
	if legacy {
		if err := parkLegacyTables(db); err != nil {
			return err
		}
	}
	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("criar esquema: %w", err)
	}
	if legacy {
		if err := copyLegacyRows(db); err != nil {
			return fmt.Errorf("migrar dados do esquema antigo: %w", err)
		}
		if err := dropLegacyTables(db); err != nil {
			return err
		}
	}
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return fmt.Errorf("gravar versão do esquema: %w", err)
	}
	return nil
}

func renameLeftoverEventKinds(db *sql.DB) error {
	_, err := db.Exec(`UPDATE events SET kind = CASE kind
		WHEN 'painel_configurado' THEN 'panel_configured'
		WHEN 'senha_trocada'      THEN 'password_changed'
		WHEN 'token_criado'       THEN 'token_created'
		WHEN 'token_revogado'     THEN 'token_revoked'
		ELSE kind END
	WHERE kind IN ('painel_configurado','senha_trocada','token_criado','token_revogado')`)
	if err != nil {
		return fmt.Errorf("traduzir tipos de evento: %w", err)
	}
	return nil
}

func tableExists(db *sql.DB, name string) (bool, error) {
	var n int
	err := db.QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&n)
	return n > 0, err
}

func parkLegacyTables(db *sql.DB) error {
	for _, t := range legacyTables {
		exists, err := tableExists(db, t[0])
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		if _, err := db.Exec(fmt.Sprintf(`ALTER TABLE %s RENAME TO %s`, t[0], t[1])); err != nil {
			return fmt.Errorf("renomear tabela %s: %w", t[0], err)
		}
	}
	return nil
}

func dropLegacyTables(db *sql.DB) error {
	for _, t := range legacyTables {
		if _, err := db.Exec(fmt.Sprintf(`DROP TABLE IF EXISTS %s`, t[1])); err != nil {
			return fmt.Errorf("apagar tabela %s: %w", t[1], err)
		}
	}
	return nil
}

// eventKindCase translates the stored event kinds, so history written by the
// Portuguese version keeps rendering with the right label.
const eventKindCase = `CASE tipo
	WHEN 'ligado'             THEN 'started'
	WHEN 'desligado'          THEN 'stopped'
	WHEN 'reiniciado'         THEN 'restarted'
	WHEN 'recriado'           THEN 'recreated'
	WHEN 'pronto'             THEN 'ready'
	WHEN 'entrou'             THEN 'joined'
	WHEN 'saiu'               THEN 'left'
	WHEN 'criado'             THEN 'created'
	WHEN 'removido'           THEN 'removed'
	WHEN 'editado'            THEN 'edited'
	WHEN 'importado'          THEN 'imported'
	WHEN 'container_criado'   THEN 'container_created'
	WHEN 'login_recusado'     THEN 'login_refused'
	WHEN 'sempre_ligado'      THEN 'always_on'
	WHEN 'sessoes_fechadas'   THEN 'sessions_closed'
	WHEN 'reconciliacao'      THEN 'reconciled'
	WHEN 'painel_configurado' THEN 'panel_configured'
	WHEN 'senha_trocada'      THEN 'password_changed'
	WHEN 'token_criado'       THEN 'token_created'
	WHEN 'token_revogado'     THEN 'token_revoked'
	WHEN 'erro'               THEN 'error'
	WHEN 'aviso'              THEN 'warning'
	ELSE tipo
END`

func copyLegacyRows(db *sql.DB) error {
	copies := []struct{ name, query string }{
		{"servidores", `
			INSERT INTO servers (id, name, template, image, data_dir, memory,
				idle_minutes, grace_minutes, always_on, game_port, rcon_port,
				rcon_password, wake_on_connect, sleeping_motd, login_wait_seconds,
				whitelist, env, demo, created_at)
			SELECT id, nome, template, imagem, pasta_dados, memoria,
				minutos_inatividade, minutos_carencia, sempre_ligado, porta_jogo, rcon_porta,
				rcon_senha, wake_on_connect, motd_dormindo, espera_login_seg,
				whitelist, env, demo, criado_em
			FROM servers_legacy`},
		{"sessoes", `
			INSERT INTO sessions (id, server_id, player, joined_at, left_at, duration_s, end_reason)
			SELECT id, servidor_id, jogador, entrou_em, saiu_em, duracao_s, fim_motivo
			FROM sessions_legacy`},
		{"eventos", `
			INSERT INTO events (id, server_id, kind, detail, created_at)
			SELECT id, servidor_id, ` + eventKindCase + `, detalhe, criado_em
			FROM events_legacy`},
		{"ajustes", `
			INSERT INTO settings (key, value)
			SELECT CASE chave WHEN 'senha_hash' THEN 'password_hash' ELSE chave END, valor
			FROM settings_legacy`},
		{"tokens", `
			INSERT INTO tokens (id, name, prefix, hash, scope, created_at, used_at, revoked_at)
			SELECT id, nome, prefixo, hash,
				CASE escopo
					WHEN 'ler'         THEN 'read'
					WHEN 'operar'      THEN 'operate'
					WHEN 'administrar' THEN 'admin'
					ELSE escopo
				END,
				criado_em, usado_em, revogado_em
			FROM tokens_legacy`},
	}
	for _, c := range copies {
		exists, err := tableExists(db, legacyNameOf(c.name))
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		if _, err := db.Exec(c.query); err != nil {
			return fmt.Errorf("copiar %s: %w", c.name, err)
		}
	}
	return migrateDemoColumn(db)
}

func legacyNameOf(original string) string {
	for _, t := range legacyTables {
		if t[0] == original {
			return t[1]
		}
	}
	return original
}

type legacyDemo struct {
	Ativo     bool    `json:"ativo"`
	Estado    string  `json:"estado"`
	UptimeSeg int     `json:"uptime_seg"`
	MemMB     float64 `json:"mem_mb"`
}

var legacyStates = map[string]string{
	"parado":  "stopped",
	"subindo": "starting",
	"no_ar":   "running",
	"parando": "stopping",
}

// migrateDemoColumn rewrites the JSON blob of the demo servers: its keys and
// its state value were Portuguese and would no longer decode.
func migrateDemoColumn(db *sql.DB) error {
	rows, err := db.Query(`SELECT id, demo FROM servers WHERE demo <> '' AND demo <> '{}'`)
	if err != nil {
		return err
	}
	type pending struct{ id, demo string }
	var todo []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.demo); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, p := range todo {
		var old legacyDemo
		if err := json.Unmarshal([]byte(p.demo), &old); err != nil {
			continue
		}
		state := legacyStates[old.Estado]
		if state == "" {
			state = old.Estado
		}
		updated, err := json.Marshal(map[string]any{
			"active":         old.Ativo,
			"state":          state,
			"uptime_seconds": old.UptimeSeg,
			"memory_mb":      old.MemMB,
		})
		if err != nil {
			return err
		}
		if _, err := db.Exec(`UPDATE servers SET demo = ? WHERE id = ?`, string(updated), p.id); err != nil {
			return err
		}
	}
	return nil
}
