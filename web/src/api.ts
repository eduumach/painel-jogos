// Tipos e chamadas da API do controlador. Os nomes dos campos são os mesmos
// do JSON que o Go manda, em português, para não ter tradução no meio.

export type EstadoServidor = "parado" | "subindo" | "no_ar" | "parando";
export type Acao = "ligar" | "parar" | "reiniciar" | "recriar";

export interface Servidor {
  id: string;
  nome: string;
  template: string;
  jogo: string;
  estado: EstadoServidor;
  acao: string;
  erro?: string;
  demo: boolean;
  container_existe: boolean;
  uptime_seg: number;
  mem_mb: number;
  jogadores: string[];
  max_jogadores: number;
  vazio_ha_seg: number;
  carencia_restante_seg: number;
  sempre_ligado: boolean;
  minutos_inatividade: number;
  minutos_carencia: number;
  porta_jogo: number;
  porta_publicada: boolean;
  wake_on_connect: boolean;
  motd_dormindo: string;
  whitelist: string[];
  imagem: string;
  pasta_dados: string;
  memoria: string;
  env: Record<string, string>;
  criado_em: number;
}

export interface Sistema {
  host_ram_total_mb: number;
  host_ram_livre_mb: number;
  servidores_total: number;
  servidores_no_ar: number;
  jogadores_online: number;
  controlador_rss_mb: number;
  controlador_goroutines: number;
  docker_versao: string;
  porta_painel: number;
  pasta_dados: string;
  rede_docker: string;
  porta_jogo_min: number;
  porta_jogo_max: number;
  sistema: string;
  versao: string;
}

export interface Sessao {
  id: number;
  servidor: string;
  jogador: string;
  entrou_em: number;
  saiu_em: number | null;
  duracao_s: number;
  aberta: boolean;
  fim_motivo?: string;
}

export interface Total {
  Jogador: string;
  Sessoes: number;
  Segundos: number;
}

export interface Evento {
  id: number;
  servidor: string;
  tipo: string;
  detalhe: string;
  criado_em: number;
}

export interface Estado {
  servidores: Servidor[];
  sistema: Sistema;
  em: number;
}

export interface Campo {
  chave: string;
  rotulo: string;
  tipo: "texto" | "numero" | "opcao" | "booleano";
  ajuda?: string;
  padrao?: string;
  opcoes?: string[];
  obrigatorio: boolean;
  min?: number;
  max?: number;
  env?: string;
  atributo?: string;
}

export interface Template {
  id: string;
  nome: string;
  descricao: string;
  motor: string;
  imagem: string;
  porta_interna: number;
  porta_sugerida: number;
  descoberta_jogadores: string[];
  wake_on_connect: boolean;
  presets_memoria: string[];
  minutos_inatividade_padrao: number;
  campos: Campo[];
}

export interface Eu {
  configurado: boolean;
  autenticado: boolean;
  pode_configurar: boolean;
  versao: string;
}

/** ErroAPI carrega o status HTTP para a tela saber o que aconteceu. */
export class ErroAPI extends Error {
  status: number;
  constructor(status: number, mensagem: string) {
    super(mensagem);
    this.status = status;
  }
}

async function pedir<T>(caminho: string, init?: RequestInit): Promise<T> {
  const r = await fetch(caminho, {
    ...init,
    headers: { "Content-Type": "application/json", ...(init?.headers ?? {}) },
  });
  const texto = await r.text();
  let corpo: unknown = {};
  try {
    corpo = texto ? JSON.parse(texto) : {};
  } catch {
    corpo = { erro: texto.slice(0, 200) };
  }
  if (!r.ok) {
    const erro = (corpo as { erro?: string })?.erro ?? `HTTP ${r.status}`;
    throw new ErroAPI(r.status, erro);
  }
  return corpo as T;
}

const corpo = (v: unknown) => ({ body: JSON.stringify(v) });

export const api = {
  eu: () => pedir<Eu>("/api/eu"),

  configurar: (senha: string) =>
    pedir<{ ok: boolean }>("/api/configurar", { method: "POST", ...corpo({ senha }) }),

  entrar: (senha: string) =>
    pedir<{ ok: boolean }>("/api/login", { method: "POST", ...corpo({ senha }) }),

  sair: () => pedir<{ ok: boolean }>("/api/sair", { method: "POST" }),

  trocarSenha: (senha_atual: string, senha: string) =>
    pedir<{ ok: boolean }>("/api/senha", {
      method: "POST",
      ...corpo({ senha_atual, senha }),
    }),

  templates: () =>
    pedir<{ templates: Template[]; porta_jogo_min: number; porta_jogo_max: number }>(
      "/api/templates",
    ),

  criarServidor: (template: string, id: string, respostas: Record<string, string>) =>
    pedir<Servidor>("/api/servidores", {
      method: "POST",
      ...corpo({ template, id, respostas }),
    }),

  servidores: () => pedir<Servidor[]>("/api/servidores"),

  servidor: (id: string) => pedir<Servidor>(`/api/servidores/${id}`),

  editarServidor: (id: string, mudanca: Partial<Servidor> & { env?: Record<string, string> }) =>
    pedir<{ servidor: Servidor; precisa_recriar: boolean }>(`/api/servidores/${id}`, {
      method: "PATCH",
      ...corpo(mudanca),
    }),

  removerServidor: (id: string) =>
    pedir<{ ok: boolean; pasta_dados_mantida: string }>(`/api/servidores/${id}`, {
      method: "DELETE",
    }),

  acao: (id: string, acao: Acao) =>
    pedir<Servidor>(`/api/servidores/${id}/${acao}`, { method: "POST" }),

  rconSenha: (id: string) =>
    pedir<{ rcon_senha: string }>(`/api/servidores/${id}/rcon-senha`),

  logs: (id: string, linhas = 300) =>
    pedir<{ linhas: string[]; aviso?: string }>(
      `/api/servidores/${id}/logs?linhas=${linhas}`,
    ),

  sessoesDoServidor: (id: string, limite = 100) =>
    pedir<{ sessoes: Sessao[] }>(`/api/servidores/${id}/sessoes?limite=${limite}`),

  jogadores: () =>
    pedir<{
      online: Sessao[] | null;
      historico: Sessao[] | null;
      totais_7: Total[] | null;
      totais_30: Total[] | null;
    }>("/api/jogadores"),

  eventos: (servidor?: string, limite = 120) =>
    pedir<{ eventos: Evento[] | null }>(
      `/api/eventos?limite=${limite}${servidor ? `&servidor=${servidor}` : ""}`,
    ),

  sistema: () => pedir<Sistema>("/api/sistema"),
};
