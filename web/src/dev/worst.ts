import type { AppState, Event, Mod, Server, Session, SystemInfo, Total } from "../api";

export type DevSet = "worst" | "empty" | "one";

export function devSet(): DevSet | null {
  const v = new URLSearchParams(window.location.search).get("data");
  return v === "worst" || v === "empty" || v === "one" ? v : null;
}

const longName =
  "Servidor de Minecraft da Galera do Trabalho — Temporada 3 (Hardcore)";

const nicks = [
  "Edu", "A", "Aleksandra_Wisn", "xX_DragonSlay_X", "bartholomew_fitz",
  "Zé", "MariaEduardaSil", "jo", "Nguyễn_Thị_Hồng", "ОлегПетров",
  "Müller_Schäfer1", "ThePickaxeKing9", "minecraft_fan_1", "TTVstreamerBRxx",
  "notch", "jeb_", "Dinnerbone", "Grumm", "Rafa", "Bia",
  "Léo", "Pedro_Henrique12", "AnaClaraOliveir", "LucasGabrielSan",
  "GuilhermeAlves9", "FernandaCostaBR", "RodrigoMendes77", "CamilaRibeiro01",
  "MateusAraujo555", "JuliaFernandes88", "BrunoCardoso123", "LaraMartinsXYZ",
  "DiegoNascimento", "IsabelaRochaa1", "ThiagoPereira22", "LuanaAlmeida99",
  "VitorHugoLima44", "SofiaBarbosa777", "CaioMoreiraSilv", "HelenaDuarte11",
];

const modrinthProjects = [
  "fabric-api", "lithium", "sodium", "ferrite-core", "lazydfu", "ledger",
  "spark", "memoryleakfix", "krypton", "c2me-fabric", "servercore",
  "chunky", "no-chat-reports", "fastload", "alternate-current",
  "dynamic-view-distance", "very-many-players", "threadtweak", "noisium",
  "scalablelux", "immediatelyfast", "modernfix", "debugify", "carpet",
  "worldedit", "luckperms", "vanish", "simple-voice-chat", "create-fabric",
  "jei",
].join(",");

const logLine =
  "[14:32:07] [Server thread/WARN] (net.minecraft.server.MinecraftServer) " +
  "Can't keep up! Is the server overloaded? Running 6184ms or 123 ticks behind " +
  "— saving chunk region r.-1.0.mca took longer than expected while 40 players " +
  "were loading terrain near spawn, and the autosave thread had to wait for the " +
  "region file lock held by the chunk serializer, which is a known issue when " +
  "the world folder lives on a spinning disk shared with other containers " +
  "(/home/usuario/dados-muito-longos/servidores/servidor-de-minecraft-da-galera-do-trabalho-temporada-3-hardcore/world/region/r.-1.0.mca)";

function server(over: Partial<Server>): Server {
  return {
    id: "worst",
    name: longName,
    template: "minecraft",
    game: "Minecraft (Java)",
    state: "running",
    action: "",
    demo: false,
    container_exists: true,
    uptime_seconds: 8 * 86400 + 3 * 3600 + 17 * 60,
    memory_mb: 12345.6,
    players: nicks,
    max_players: 40,
    empty_for_seconds: 0,
    grace_left_seconds: 0,
    always_on: false,
    idle_minutes: 10,
    grace_minutes: 5,
    game_port: 25600,
    port_published: false,
    wake_on_connect: true,
    sleeping_motd: "§b§lDormindo§r §7— entre para ligar o servidor",
    whitelist: [],
    image: "itzg/minecraft-server:java21-graalvm",
    data_dir:
      "C:\\Users\\usuario.muito.longo\\AppData\\Local\\painel-jogos\\servidores\\servidor-de-minecraft-da-galera-do-trabalho-temporada-3-hardcore",
    memory: "16G",
    env: {
      TYPE: "FABRIC",
      VERSION: "1.21.4",
      MODRINTH_PROJECTS: modrinthProjects,
      MODRINTH_DOWNLOAD_DEPENDENCIES: "required",
      MOTD: longName,
    },
    created_at: Math.floor(Date.now() / 1000) - 400 * 86400,
    ...over,
  };
}

function allServers(): Server[] {
  return [
  server({}),
  server({
    id: "a",
    name: "A",
    state: "stopped",
    players: [],
    uptime_seconds: 0,
    memory_mb: 0,
    whitelist: ["Edu"],
    game_port: 25566,
    port_published: true,
    wake_on_connect: false,
    data_dir: "/dados/a",
    env: { TYPE: "VANILLA" },
  }),
  server({
    id: "falhou",
    name: "Lab de Mods (NeoForge 1.21.1)",
    state: "stopped",
    action: "applying",
    players: [],
    uptime_seconds: 0,
    memory_mb: 0,
    whitelist: nicks.slice(0, 30),
    error:
      'o mod "MezzConfig" só tem versão beta para NeoForge 1.21.1, e este ' +
      "servidor está aceitando só release — por isso o download parou e nenhum " +
      'mod foi instalado. Ligue "aceitar versões beta" nesta aba e aplique de novo',
  }),
    server({
      id: "subindo",
      name: "Servidor Subindo",
      state: "starting",
      action: "starting",
      players: [],
      uptime_seconds: 0,
      memory_mb: 0,
      whitelist: ["Edu"],
      grace_left_seconds: 290,
      phase: "world",
      phases: [
        { phase: "preparing", at: Math.floor(Date.now() / 1000) - 96 },
        { phase: "downloading", at: Math.floor(Date.now() / 1000) - 88 },
        { phase: "world", at: Math.floor(Date.now() / 1000) - 23, percent: 60 },
      ],
    }),
  ];
}

function systemInfo(servers: Server[]): SystemInfo {
  return {
  containers_ram_total_mb: 0,
  containers_ram_used_mb: 12345.6,
  containers_cpus: 24,
    servers_total: servers.length,
    servers_running: 1,
    players_online: nicks.length,
    controller_rss_mb: 18.7,
    controller_goroutines: 1234,
    docker_version: "28.5.2",
    panel_port: 8099,
    data_dir:
      "C:\\Users\\usuario.muito.longo\\AppData\\Local\\painel-jogos\\servidores",
    docker_network: "painel-jogos",
    game_port_min: 25565,
    game_port_max: 25570,
    system: "windows/amd64",
    version: "0.0.0-worst",
  };
}

function sessions(n: number): Session[] {
  const now = Math.floor(Date.now() / 1000);
  return Array.from({ length: n }, (_, i) => ({
    id: i + 1,
    server: i % 3 === 0 ? longName : "A",
    player: nicks[i % nicks.length],
    joined_at: now - i * 3600 - 7200,
    left_at: i === 0 ? null : now - i * 3600,
    duration_s: i === 0 ? 7200 : (i % 7) * 1800 + 59,
    open: i === 0,
    end_reason: i % 4 === 0 ? "servidor desligado por inatividade" : undefined,
  }));
}

function totals(n: number): Total[] {
  return Array.from({ length: n }, (_, i) => ({
    player: nicks[i % nicks.length],
    sessions: i === 0 ? 1 : i * 3,
    seconds: i === 0 ? 59 : i * 9000,
  }));
}

function events(n: number): Event[] {
  const kinds = [
    "started", "stopped", "joined", "left", "mods_failed", "crashed",
    "wake_on_connect", "login_refused", "recreated", "token_created",
  ];
  const now = Math.floor(Date.now() / 1000);
  return Array.from({ length: n }, (_, i) => {
    const kind = kinds[i % kinds.length];
    const player = kind === "joined" || kind === "left";
    return {
      id: n - i,
      server: i % 2 === 0 ? longName : "a",
      kind,
      detail: player
        ? nicks[i % nicks.length]
        : i % 3 === 0
          ? "aplicando 30 mod(s): " + modrinthProjects
          : "desligou sozinho: 10 min vazio",
      created_at: now - i * 900,
    };
  });
}

function mods(n: number): Mod[] {
  return Array.from({ length: n }, (_, i) => ({
    slug: modrinthProjects.split(",")[i % 30],
    title:
      i % 4 === 0
        ? "Create: Steam 'n' Rails & Copycats+ (fork mantido pela comunidade)"
        : modrinthProjects.split(",")[i % 30],
    summary:
      "Um mod com uma descrição bem comprida para ver o que acontece quando ela " +
      "não cabe na linha reservada para ela dentro do card, porque a descrição " +
      "do Modrinth não tem limite de tamanho nenhum.",
    project_type: "mod",
    client_side: i % 3 === 0 ? "unsupported" : "required",
    server_side: i % 5 === 0 ? "unsupported" : "required",
    icon_url: "",
    source: i % 6 === 0 ? "curseforge" : "modrinth",
  }));
}

function pick(set: DevSet) {
  const servers = allServers();
  const system = systemInfo(servers);
  if (set === "empty") {
    return {
      state: { servers: [], system: { ...system, servers_total: 0, players_online: 0 } },
      sessions: [] as Session[],
      totals: [] as Total[],
      events: [] as Event[],
      mods: [] as Mod[],
      lines: [] as string[],
    };
  }
  if (set === "one") {
    return {
      state: {
        servers: [servers[1]],
        system: { ...system, servers_total: 1, servers_running: 0, players_online: 1 },
      },
      sessions: sessions(1),
      totals: totals(1),
      events: events(1),
      mods: mods(1),
      lines: [logLine],
    };
  }
  return {
    state: { servers, system },
    sessions: sessions(60),
    totals: totals(12),
    events: events(120),
    mods: mods(30),
    lines: Array.from({ length: 300 }, () => logLine),
  };
}

export function devAppState(set: DevSet): AppState {
  const d = pick(set);
  return { ...d.state, at: Math.floor(Date.now() / 1000) } as AppState;
}

export function devData(path: string): unknown {
  const set = devSet();
  if (!set) return undefined;
  const d = pick(set);
  const p = path.split("?")[0];
  if (p === "/api/me") {
    return {
      configured: true,
      authenticated: true,
      can_setup: false,
      from_internet: true,
      local_only: false,
      remote_ip: "198.51.100.23",
      version: "worst",
    };
  }
  if (p === "/api/security") {
    return { local_only: false, from_internet: true, remote_ip: "198.51.100.23" };
  }
  if (p === "/api/servers") return d.state.servers;
  if (p === "/api/system") return d.state.system;
  if (p === "/api/players") {
    return {
      online: d.sessions.filter((s) => s.open),
      history: d.sessions,
      totals_7: d.totals,
      totals_30: d.totals,
    };
  }
  if (p === "/api/events") return { events: d.events };
  if (p.endsWith("/sessions")) return { sessions: d.sessions };
  if (p.endsWith("/logs")) {
    return { lines: d.lines, warning: "o container não existe mais; isto é o que sobrou" };
  }
  if (p.endsWith("/mods")) {
    return {
      setup: {
        loader: { id: "fabric", project_type: "mod", label: "Fabric", client_needs: true },
        game_version: "1.21.4",
        supports_mods: true,
        server_type: "FABRIC",
        modpack: "",
        allow_beta: false,
      },
      mods: d.mods,
    };
  }
  if (p === "/api/templates") return undefined;
  return undefined;
}
