
export type ServerState = "stopped" | "starting" | "running" | "stopping";
export type Action = "start" | "stop" | "restart" | "recreate";

export interface PhaseStep {
  phase: string;
  at: number;
  percent?: number;
}

export interface Server {
  id: string;
  name: string;
  template: string;
  game: string;
  state: ServerState;
  action: string;
  phase?: string;
  phases?: PhaseStep[];
  error?: string;
  demo: boolean;
  container_exists: boolean;
  uptime_seconds: number;
  memory_mb: number;
  players: string[];
  max_players: number;
  empty_for_seconds: number;
  grace_left_seconds: number;
  always_on: boolean;
  idle_minutes: number;
  grace_minutes: number;
  game_port: number;
  port_published: boolean;
  wake_on_connect: boolean;
  sleeping_motd: string;
  whitelist: string[];
  image: string;
  data_dir: string;
  memory: string;
  env: Record<string, string>;
  created_at: number;
}

export interface SystemInfo {
  containers_ram_total_mb: number;
  containers_ram_used_mb: number;
  containers_cpus: number;
  servers_total: number;
  servers_running: number;
  players_online: number;
  controller_rss_mb: number;
  controller_goroutines: number;
  docker_version: string;
  panel_port: number;
  data_dir: string;
  docker_network: string;
  game_port_min: number;
  game_port_max: number;
  system: string;
  version: string;
}

export interface Session {
  id: number;
  server: string;
  player: string;
  joined_at: number;
  left_at: number | null;
  duration_s: number;
  open: boolean;
  end_reason?: string;
}

export interface Total {
  player: string;
  sessions: number;
  seconds: number;
}

export interface Event {
  id: number;
  server: string;
  kind: string;
  detail: string;
  created_at: number;
}

export interface AppState {
  servers: Server[];
  system: SystemInfo;
  at: number;
}

export interface TemplateField {
  key: string;
  label: string;
  type: "text" | "number" | "choice" | "bool";
  help?: string;
  default?: string;
  options?: string[];
  required: boolean;
  min?: number;
  max?: number;
  env?: string;
  attribute?: string;
}

export interface Template {
  id: string;
  name: string;
  description: string;
  engine: string;
  image: string;
  internal_port: number;
  suggested_port: number;
  player_discovery: string[];
  wake_on_connect: boolean;
  memory_presets: string[];
  default_idle_minutes: number;
  fields: TemplateField[];
}

export interface Loader {
  id: string;
  project_type: string;
  label: string;
  client_needs: boolean;
}

export interface ModSetup {
  loader: Loader;
  game_version: string;
  supports_mods: boolean;
  server_type: string;
  modpack: string;
  allow_beta: boolean;
}

export interface Mod {
  slug: string;
  title: string;
  summary: string;
  project_type: string;
  client_side: string;
  server_side: string;
  icon_url: string;
  source: string;
}

export interface ModHit {
  slug: string;
  title: string;
  description: string;
  downloads: number;
  client_side: string;
  server_side: string;
  project_type: string;
  icon_url: string;
}

export interface Me {
  configured: boolean;
  authenticated: boolean;
  can_setup: boolean;
  from_internet?: boolean;
  local_only?: boolean;
  remote_ip?: string;
  version: string;
}

export interface Security {
  local_only: boolean;
  from_internet: boolean;
  remote_ip: string;
}

export class ApiError extends Error {
  status: number;
  code: string;
  body: Record<string, unknown>;
  constructor(
    status: number,
    message: string,
    body: Record<string, unknown> = {},
  ) {
    super(message);
    this.status = status;
    this.code = typeof body.code === "string" ? body.code : "";
    this.body = body;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  if (import.meta.env.DEV) {
    const { devData } = await import("./dev/worst");
    const fake = devData(path);
    if (fake !== undefined) return fake as T;
  }
  const r = await fetch(path, {
    ...init,
    headers: { "Content-Type": "application/json", ...(init?.headers ?? {}) },
  });
  const text = await r.text();
  let bodyOf: unknown = {};
  try {
    bodyOf = text ? JSON.parse(text) : {};
  } catch {
    bodyOf = { error: text.slice(0, 200) };
  }
  if (!r.ok) {
    const body = (bodyOf ?? {}) as Record<string, unknown>;
    const error = (body.error as string) ?? `HTTP ${r.status}`;
    throw new ApiError(r.status, error, body);
  }
  return bodyOf as T;
}

const bodyOf = (v: unknown) => ({ body: JSON.stringify(v) });

export const api = {
  me: () => request<Me>("/api/me"),

  setup: (password: string) =>
    request<{ ok: boolean }>("/api/setup", { method: "POST", ...bodyOf({ password }) }),

  signIn: (password: string) =>
    request<{ ok: boolean }>("/api/login", { method: "POST", ...bodyOf({ password }) }),

  signOut: () => request<{ ok: boolean }>("/api/logout", { method: "POST" }),

  changePassword: (current_password: string, password: string) =>
    request<{ ok: boolean }>("/api/password", {
      method: "POST",
      ...bodyOf({ current_password, password }),
    }),

  templates: () =>
    request<{ templates: Template[]; game_port_min: number; game_port_max: number }>(
      "/api/templates",
    ),

  createServer: (
    template: string,
    id: string,
    answers: Record<string, string>,
    reuseDataDir = false,
  ) =>
    request<Server>("/api/servers", {
      method: "POST",
      ...bodyOf({ template, id, answers, reuse_data_dir: reuseDataDir }),
    }),

  servers: () => request<Server[]>("/api/servers"),

  server: (id: string) => request<Server>(`/api/servers/${id}`),

  updateServer: (id: string, change: Partial<Server> & { env?: Record<string, string> }) =>
    request<{ server: Server; needs_recreate: boolean }>(`/api/servers/${id}`, {
      method: "PATCH",
      ...bodyOf(change),
    }),

  deleteServer: (id: string) =>
    request<{ ok: boolean; data_dir_kept: string }>(`/api/servers/${id}`, {
      method: "DELETE",
    }),

  action: (id: string, action: Action) =>
    request<Server>(`/api/servers/${id}/${action}`, { method: "POST" }),

  mods: (id: string) =>
    request<{ setup: ModSetup; mods: Mod[] | null }>(`/api/servers/${id}/mods`),

  searchMods: (id: string, q: string, source = "modrinth") =>
    request<{ results: ModHit[] | null; source: string }>(
      `/api/servers/${id}/mods/search?q=${encodeURIComponent(q)}&source=${source}`,
    ),

  addMod: (id: string, slug: string, source = "modrinth") =>
    request<Mod>(`/api/servers/${id}/mods`, {
      method: "POST",
      ...bodyOf({ slug, source }),
    }),

  security: () => request<Security>("/api/security"),

  setLocalOnly: (local_only: boolean) =>
    request<{ local_only: boolean }>("/api/security", {
      method: "POST",
      ...bodyOf({ local_only }),
    }),

  curseForge: () => request<{ configured: boolean }>("/api/curseforge"),

  setCurseForgeKey: (api_key: string) =>
    request<{ configured: boolean }>("/api/curseforge", {
      method: "POST",
      ...bodyOf({ api_key }),
    }),

  removeMod: (id: string, slug: string) =>
    request<{ ok: boolean }>(`/api/servers/${id}/mods/${encodeURIComponent(slug)}`, {
      method: "DELETE",
    }),

  applyMods: (id: string) =>
    request<Server>(`/api/servers/${id}/mods/apply`, { method: "POST" }),

  setAllowBeta: (id: string, allow: boolean) =>
    request<{ setup: ModSetup }>(`/api/servers/${id}/mods/allow-beta`, {
      method: "POST",
      ...bodyOf({ allow }),
    }),

  setModpack: (id: string, modpack: string) =>
    request<{ setup: ModSetup }>(`/api/servers/${id}/modpack`, {
      method: "POST",
      ...bodyOf({ modpack }),
    }),

  packLink: (id: string) =>
    request<{ url: string; warning: string }>(`/api/servers/${id}/pack-link`, {
      method: "POST",
    }),

  rconPassword: (id: string) =>
    request<{ rcon_password: string }>(`/api/servers/${id}/rcon-password`),

  logs: (id: string, lines = 300) =>
    request<{ lines: string[]; warning?: string }>(
      `/api/servers/${id}/logs?lines=${lines}`,
    ),

  serverSessions: (id: string, limit = 100) =>
    request<{ sessions: Session[] }>(`/api/servers/${id}/sessions?limit=${limit}`),

  players: () =>
    request<{
      online: Session[] | null;
      history: Session[] | null;
      totals_7: Total[] | null;
      totals_30: Total[] | null;
    }>("/api/players"),

  events: (server?: string, limit = 120) =>
    request<{ events: Event[] | null }>(
      `/api/events?limit=${limit}${server ? `&server=${server}` : ""}`,
    ),

  system: () => request<SystemInfo>("/api/system"),
};
