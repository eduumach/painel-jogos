package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"painel-jogos/internal/store"
)

type Tool struct {
	Name        string
	Description string
	Scope       string
	Schema      map[string]any
	Run         func(ctx context.Context, p Panel, args map[string]any) (any, error)
}

func obj(props map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": props, "required": required}
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }

const maxFileBytes = 1 << 20

var tools = []Tool{
	{
		Name:        "list_servers",
		Description: "Lista os servidores de jogo do painel, com estado, porta e jogadores online.",
		Scope:       store.ScopeRead,
		Schema:      obj(map[string]any{}),
		Run: func(ctx context.Context, p Panel, _ map[string]any) (any, error) {
			return p.ListServers(ctx)
		},
	},
	{
		Name:        "server_status",
		Description: "Estado detalhado de um servidor: se está no ar, uptime, RAM, jogadores, mods e loader.",
		Scope:       store.ScopeRead,
		Schema:      obj(map[string]any{"server": str("id do servidor")}, "server"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			return p.ServerStatus(ctx, argString(a, "server"))
		},
	},
	{
		Name:        "start_server",
		Description: "Liga um servidor. Leva de 30s a alguns minutos até aceitar jogador.",
		Scope:       store.ScopeOperate,
		Schema:      obj(map[string]any{"server": str("id do servidor")}, "server"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			id := argString(a, "server")
			if err := p.StartServer(ctx, id, "pedido pelo MCP"); err != nil {
				return nil, err
			}
			return "ligando " + id, nil
		},
	},
	{
		Name:        "stop_server",
		Description: "Desliga um servidor, salvando o mundo.",
		Scope:       store.ScopeOperate,
		Schema:      obj(map[string]any{"server": str("id do servidor")}, "server"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			id := argString(a, "server")
			if err := p.StopServer(ctx, id, "pedido pelo MCP"); err != nil {
				return nil, err
			}
			return "desligando " + id, nil
		},
	},
	{
		Name:        "search_mods",
		Description: "Procura mods no Modrinth já filtrados pelo loader e pela versão daquele servidor.",
		Scope:       store.ScopeRead,
		Schema: obj(map[string]any{
			"server": str("id do servidor"),
			"query":  str("o que procurar"),
			"limit":  num("quantos resultados (padrão 10)"),
		}, "server", "query"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			return p.SearchMods(ctx, argString(a, "server"), argString(a, "query"), argInt(a, "limit", 10))
		},
	},
	{
		Name:        "list_mods",
		Description: "Lista os mods já escolhidos para um servidor.",
		Scope:       store.ScopeRead,
		Schema:      obj(map[string]any{"server": str("id do servidor")}, "server"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			return p.ListMods(ctx, argString(a, "server"))
		},
	},
	{
		Name:        "add_mod",
		Description: "Acrescenta um mod à lista do servidor. Não aplica sozinho: use o painel ou recrie o container.",
		Scope:       store.ScopeAdmin,
		Schema: obj(map[string]any{
			"server": str("id do servidor"),
			"slug":   str("slug do projeto no Modrinth, ex.: lithium"),
		}, "server", "slug"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			return p.AddMod(ctx, argString(a, "server"), argString(a, "slug"))
		},
	},
	{
		Name:        "remove_mod",
		Description: "Tira um mod da lista do servidor.",
		Scope:       store.ScopeAdmin,
		Schema: obj(map[string]any{
			"server": str("id do servidor"),
			"slug":   str("slug do mod"),
		}, "server", "slug"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			id, slug := argString(a, "server"), argString(a, "slug")
			if err := p.RemoveMod(ctx, id, slug); err != nil {
				return nil, err
			}
			return slug + " saiu da lista de " + id, nil
		},
	},
	{
		Name: "apply_mods",
		Description: "Aplica a lista de mods: grava no container, recria, religa se estava no ar " +
			"e espera o servidor responder. Devolve o que aconteceu, inclusive o erro se ele morreu.",
		Scope: store.ScopeAdmin,
		Schema: obj(map[string]any{
			"server":     str("id do servidor"),
			"allow_beta": map[string]any{"type": "boolean", "description": "aceitar versões beta de mod antes de aplicar"},
		}, "server"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			id := argString(a, "server")
			if beta, ok := a["allow_beta"].(bool); ok {
				if err := p.SetAllowBeta(ctx, id, beta); err != nil {
					return nil, err
				}
			}
			return p.ApplyMods(ctx, id)
		},
	},
	{
		Name:        "export_mrpack",
		Description: "Monta o pack do cliente (.mrpack) e diz o que entrou e o que ficou de fora.",
		Scope:       store.ScopeRead,
		Schema:      obj(map[string]any{"server": str("id do servidor")}, "server"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			return p.ExportPack(ctx, argString(a, "server"))
		},
	},
	{
		Name: "read_file",
		Description: "Lê um arquivo do servidor. Só enxerga datapacks/ (dentro do mundo) e config/; " +
			"qualquer outro caminho é recusado.",
		Scope: store.ScopeRead,
		Schema: obj(map[string]any{
			"server": str("id do servidor"),
			"path":   str("caminho, ex.: datapacks/historia/pack.mcmeta"),
		}, "server", "path"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			box, err := p.SandboxOf(argString(a, "server"))
			if err != nil {
				return nil, err
			}
			full, err := box.Resolve(argString(a, "path"))
			if err != nil {
				return nil, err
			}
			info, err := os.Stat(full)
			if err != nil {
				return nil, err
			}
			if info.IsDir() {
				entries, err := os.ReadDir(full)
				if err != nil {
					return nil, err
				}
				var names []string
				for _, e := range entries {
					name := e.Name()
					if e.IsDir() {
						name += "/"
					}
					names = append(names, name)
				}
				return strings.Join(names, "\n"), nil
			}
			if info.Size() > maxFileBytes {
				return nil, fmt.Errorf("arquivo grande demais (%d bytes)", info.Size())
			}
			b, err := os.ReadFile(full)
			if err != nil {
				return nil, err
			}
			return string(b), nil
		},
	},
	{
		Name: "write_file",
		Description: "Escreve um arquivo do servidor, criando as pastas do caminho. Só dentro de " +
			"datapacks/ e config/. É o caminho para montar datapack de história pelo chat.",
		Scope: store.ScopeAdmin,
		Schema: obj(map[string]any{
			"server":  str("id do servidor"),
			"path":    str("caminho, ex.: datapacks/historia/pack.mcmeta"),
			"content": str("conteúdo do arquivo"),
		}, "server", "path", "content"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			box, err := p.SandboxOf(argString(a, "server"))
			if err != nil {
				return nil, err
			}
			full, err := box.Resolve(argString(a, "path"))
			if err != nil {
				return nil, err
			}
			content := argString(a, "content")
			if len(content) > maxFileBytes {
				return nil, fmt.Errorf("conteúdo grande demais")
			}
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				return nil, err
			}
			return fmt.Sprintf("gravado: %s (%d bytes)", argString(a, "path"), len(content)), nil
		},
	},
	{
		Name:        "rcon",
		Description: "Roda um comando no servidor por RCON, por exemplo /reload depois de escrever um datapack.",
		Scope:       store.ScopeAdmin,
		Schema: obj(map[string]any{
			"server":  str("id do servidor"),
			"command": str("comando sem a barra, ex.: reload"),
		}, "server", "command"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			out, err := p.Rcon(ctx, argString(a, "server"), argString(a, "command"))
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(out) == "" {
				return "(o servidor não respondeu nada)", nil
			}
			return out, nil
		},
	},
	{
		Name:        "read_logs",
		Description: "Últimas linhas do log do container do servidor.",
		Scope:       store.ScopeRead,
		Schema: obj(map[string]any{
			"server": str("id do servidor"),
			"lines":  num("quantas linhas (padrão 100)"),
		}, "server"),
		Run: func(ctx context.Context, p Panel, a map[string]any) (any, error) {
			lines, err := p.ReadLogs(ctx, argString(a, "server"), argInt(a, "lines", 100))
			if err != nil {
				return nil, err
			}
			return strings.Join(lines, "\n"), nil
		},
	},
}

func toolByName(name string) (Tool, bool) {
	for _, t := range tools {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

func toolSchemas() []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		out = append(out, map[string]any{
			"name":        t.Name,
			"description": t.Description + " (escopo: " + t.Scope + ")",
			"inputSchema": t.Schema,
		})
	}
	return out
}
