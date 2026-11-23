import { useCallback, useEffect, useState } from "react";
import { Download, LinkIcon, Package, Plus, RefreshCw, Search, Trash2 } from "../icons";
import {
  api,
  type Mod,
  type ModHit,
  type ModSetup,
  type Server,
} from "../api";
import {
  Button,
  Card,
  Label,
  Notice,
  Progress,
  Skeleton,
  TextField,
  Toggle,
} from "./base";
import { duration } from "../format";

function sideBadge(clientSide: string, serverSide: string) {
  const client = clientSide !== "unsupported";
  const server = serverSide !== "unsupported";
  if (client && server) return { text: "cliente + servidor", tone: "both" as const };
  if (server) return { text: "só servidor", tone: "server" as const };
  if (client) return { text: "só cliente", tone: "client" as const };
  return { text: "indefinido", tone: "both" as const };
}

function Side({ client, server }: { client: string; server: string }) {
  const b = sideBadge(client, server);
  return (
    <span className="rounded-md border border-borda px-1.5 py-0.5 text-micro font-medium tracking-wide text-tenue uppercase">
      {b.text}
    </span>
  );
}

function formatDownloads(n: number) {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${Math.round(n / 1000)}k`;
  return String(n);
}

export function ModsPanel({ s, onChanged }: { s: Server; onChanged: () => void }) {
  const [setup, setSetup] = useState<ModSetup | null>(null);
  const [mods, setMods] = useState<Mod[]>([]);
  const [query, setQuery] = useState("");
  const [hits, setHits] = useState<ModHit[] | null>(null);
  const [searching, setSearching] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [applyingState, setApplying] = useState(false);
  const [applyStartedAt, setApplyStartedAt] = useState(0);
  const [pack, setPack] = useState("");
  const [shareLink, setShareLink] = useState("");
  const [source, setSource] = useState<"modrinth" | "curseforge">("modrinth");
  const [cfReady, setCfReady] = useState(false);

  const load = useCallback(async () => {
    try {
      const r = await api.mods(s.id);
      setSetup(r.setup);
      setMods(r.mods ?? []);
      setPack(r.setup.modpack ?? "");
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, [s.id]);

  useEffect(() => {
    load();
    api
      .curseForge()
      .then((r) => setCfReady(r.configured))
      .catch(() => setCfReady(false));
  }, [load]);

  async function search(e: React.FormEvent) {
    e.preventDefault();
    setSearching(true);
    setError("");
    try {
      const r = await api.searchMods(s.id, query, source);
      setHits(r.results ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSearching(false);
    }
  }

  async function add(slug: string) {
    setBusy(slug);
    setError("");
    try {
      await api.addMod(s.id, slug, source);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy("");
    }
  }

  async function remove(slug: string) {
    setBusy(slug);
    setError("");
    try {
      await api.removeMod(s.id, slug);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy("");
    }
  }

  async function apply() {
    setApplying(true);
    setApplyStartedAt(Date.now());
    setError("");
    try {
      await api.applyMods(s.id);
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setApplying(false);
    }
  }

  const applying = s.action !== "" || applyingState;

  useEffect(() => {
    if (!applying) setApplyStartedAt(0);
  }, [applying]);

  if (!setup) {
    return (
      <Card className="p-5">
        <div aria-busy="true" aria-label="carregando" className="space-y-3">
          <Skeleton className="h-2.5 w-32" />
          <Skeleton className="h-3 w-3/4" />
          <Skeleton className="h-3 w-1/2" />
        </div>
      </Card>
    );
  }

  if (!setup.supports_mods) {
    return (
      <Card className="p-5">
        <Label as="h2">mods</Label>
        <p className="mt-2 max-w-[68ch] text-sm leading-relaxed text-fraco">
          Este servidor é <strong>{setup.server_type}</strong>, que não aceita
          mod. Para usar mods, mude o tipo do servidor para{" "}
          <strong>FABRIC</strong>, <strong>FORGE</strong> ou{" "}
          <strong>NEOFORGE</strong> (ou <strong>PAPER</strong>, para plugins) nas
          variáveis do jogo, e recrie o servidor.
        </p>
      </Card>
    );
  }

  const stopped = s.state === "stopped";
  const elapsed = applyStartedAt
    ? duration((Date.now() - applyStartedAt) / 1000)
    : "";
  const isPlugin = setup.loader.project_type === "plugin";
  const installed = new Set(mods.map((m) => m.slug));
  const clientMods = mods.filter(
    (m) => m.client_side !== "unsupported" && m.project_type !== "plugin",
  );

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-4">
      {s.error && (
        <Card className="border-alerta/40 p-5">
          <Label as="h2">a última aplicação não deu certo</Label>
          <p className="mt-2 max-w-[68ch] text-sm leading-relaxed text-alerta">
            {s.error}
          </p>
          <p className="mt-2 text-meta text-fraco">
            O servidor está parado. Corrija e aplique de novo — nenhum mod foi
            instalado nesta tentativa.
          </p>
        </Card>
      )}

      <Card className="p-5">
        <Label as="h2">como este servidor carrega mods</Label>
        <p className="mt-2 max-w-[68ch] text-sm leading-relaxed text-fraco">
          Este servidor usa o loader <strong>{setup.loader.label}</strong> —
          o programa que carrega os mods — na versão{" "}
          <strong>{setup.game_version || "não definida"}</strong> do Minecraft.
          A busca já vem filtrada por esses dois.
        </p>
        {isPlugin ? (
          <div className="mt-3">
            <Notice>
              Plugin de {setup.loader.label} roda <strong>só no servidor</strong>
              : quem joga não precisa instalar nada.
            </Notice>
          </div>
        ) : (
          <div className="mt-3">
            <Notice tone="warning">
              Mod de {setup.loader.label} precisa estar{" "}
              <strong>também no cliente de quem joga</strong>, na mesma versão
              do jogo e do loader. Quem entrar sem os mods não conecta — use o
              botão de baixar o pack do cliente para mandar para a galera.
            </Notice>
          </div>
        )}
      </Card>

      <Card className="p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Label as="h2">
            {isPlugin ? "plugins deste servidor" : "mods deste servidor"} (
            {mods.length})
          </Label>
          <div className="flex flex-wrap gap-2">
            {clientMods.length > 0 && (
              <>
                <a href={`/api/servers/${s.id}/mrpack`} download>
                  <Button icon={<Download size={14} strokeWidth={1.9} />}>
                    Baixar pack do cliente (.mrpack)
                  </Button>
                </a>
                <Button
                  icon={<LinkIcon size={14} strokeWidth={1.9} />}
                  onClick={async () => {
                    setError("");
                    try {
                      const r = await api.packLink(s.id);
                      setShareLink(window.location.origin + r.url);
                    } catch (err) {
                      setError(err instanceof Error ? err.message : String(err));
                    }
                  }}
                >
                  Link para a galera
                </Button>
              </>
            )}
            <Button
              variant="primary"
              icon={<RefreshCw size={14} strokeWidth={1.9} />}
              loading={applying}
              disabled={s.demo || s.action !== ""}
              onClick={apply}
            >
              Aplicar e recriar
            </Button>
          </div>
        </div>

        {applying && (
          <div className="mt-4">
            <Progress
              label={[
                elapsed,
                s.action === "starting"
                  ? "subindo e baixando os mods"
                  : "montando o servidor de novo",
              ]
                .filter(Boolean)
                .join(" · ")}
            />
          </div>
        )}

        {shareLink && (
          <div className="mt-4 rounded-lg border border-borda bg-elevada p-3">
            <p className="text-meta font-medium text-tinta">
              Link de download — quem abrir baixa o pack sem conta no painel:
            </p>
            <div className="mt-2 flex items-center gap-2">
              <code className="min-w-0 flex-1 truncate font-mono text-meta text-fraco">
                {shareLink}
              </code>
              <Button
                size="sm"
                onClick={() => navigator.clipboard?.writeText(shareLink)}
              >
                copiar
              </Button>
            </div>
            <p className="mt-2 text-meta text-tenue">
              É um token separado, só serve para baixar este pack, e dá para
              revogar em Configurações.
            </p>
          </div>
        )}

        {mods.length === 0 ? (
          <p className="mt-3 text-sm text-tenue">
            Nenhum mod ainda. Procure abaixo e vá acrescentando.
          </p>
        ) : (
          <ul className="mt-3 divide-y divide-borda">
            {mods.map((m) => (
              <li
                key={m.slug}
                className="flex flex-wrap items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0"
              >
                <div className="min-w-0 flex-1 basis-[14rem]">
                  <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
                    <span className="min-w-0 truncate">{m.title}</span>
                    <Side client={m.client_side} server={m.server_side} />
                  </p>
                  <p className="truncate text-meta text-tenue" title={m.summary}>
                    {m.summary}
                  </p>
                </div>
                <Button
                  size="sm"
                  icon={<Trash2 size={13} strokeWidth={1.9} />}
                  loading={busy === m.slug}
                  onClick={() => remove(m.slug)}
                >
                  tirar
                </Button>
              </li>
            ))}
          </ul>
        )}

        <div className="mt-5 border-t border-borda pt-4">
          <Toggle
            label="Aceitar versões beta de mod"
            description="Alguns mods só têm versão beta para certas versões do jogo. Sem isto, uma dependência beta derruba o download inteiro e o servidor não sobe."
            on={setup.allow_beta}
            disabled={s.demo}
            onChange={async (v) => {
              setError("");
              try {
                await api.setAllowBeta(s.id, v);
                await load();
              } catch (err) {
                setError(err instanceof Error ? err.message : String(err));
              }
            }}
          />
        </div>

        <p className="mt-4 text-meta text-tenue">
          Aplicar reescreve a lista do servidor e{" "}
          <strong>monta o servidor de novo</strong>: o mundo e o histórico continuam
          onde estão.{" "}
          {stopped ? (
            <strong>
              Este servidor está dormindo: os mods só vão ser baixados quando
              ele ligar.
            </strong>
          ) : (
            "O servidor reinicia e o painel espera ele responder antes de dizer que acabou."
          )}
        </p>
      </Card>

      <Card className="p-5">
        <Label as="h2">procurar mod</Label>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          {(["modrinth", "curseforge"] as const).map((src) => (
            <button
              key={src}
              type="button"
              onClick={() => {
                setSource(src);
                setHits(null);
              }}
              className={[
                "rounded-lg border px-2.5 py-1 text-meta transition-colors",
                source === src
                  ? "border-tinta bg-realce font-medium text-tinta"
                  : "border-borda text-fraco hover:bg-realce",
              ].join(" ")}
            >
              {src === "modrinth" ? "Modrinth" : "CurseForge"}
            </button>
          ))}
          {source === "curseforge" && !cfReady && (
            <span className="text-meta text-espera">
              falta a chave de API — ponha a sua em Configurações
            </span>
          )}
        </div>
        <form onSubmit={search} className="mt-3 flex flex-wrap items-end gap-2">
          <div className="min-w-[14rem] flex-1">
            <TextField
              label="nome do mod"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={isPlugin ? "ex.: EssentialsX" : "ex.: lithium"}
            />
          </div>
          <Button
            type="submit"
            icon={<Search size={14} strokeWidth={1.9} />}
            loading={searching}
          >
            Procurar
          </Button>
        </form>

        {error && (
          <div className="mt-3">
            <Notice tone="warning">{error}</Notice>
          </div>
        )}

        {hits && hits.length === 0 && (
          <p className="mt-3 text-sm text-tenue">
            Nada encontrado para {setup.loader.label} {setup.game_version}.
          </p>
        )}

        {hits && hits.length > 0 && (
          <ul className="mt-4 divide-y divide-borda">
            {hits.map((h) => (
              <li
                key={h.slug}
                className="flex flex-wrap items-start justify-between gap-3 py-3 first:pt-0 last:pb-0"
              >
                <div className="min-w-0 flex-1">
                  <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
                    <span className="min-w-0 truncate">{h.title}</span>
                    {source === "modrinth" ? (
                      <Side client={h.client_side} server={h.server_side} />
                    ) : (
                      <span className="rounded-md border border-borda px-1.5 py-0.5 text-micro font-medium tracking-wide text-tenue uppercase">
                        curseforge
                      </span>
                    )}
                    <span className="text-micro font-normal text-tenue">
                      {formatDownloads(h.downloads)} downloads
                    </span>
                  </p>
                  <p className="mt-0.5 line-clamp-2 max-w-[70ch] text-meta leading-relaxed text-fraco">
                    {h.description}
                  </p>
                  {source === "modrinth" && h.server_side === "unsupported" && (
                    <p className="mt-1 text-meta text-espera">
                      Este é só de cliente — não faz nada instalado no servidor.
                    </p>
                  )}
                </div>
                <Button
                  size="sm"
                  icon={<Plus size={14} strokeWidth={2} />}
                  loading={busy === h.slug}
                  disabled={installed.has(h.slug)}
                  onClick={() => add(h.slug)}
                >
                  {installed.has(h.slug) ? "já está" : "juntar"}
                </Button>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Card className="p-5">
        <Label as="h2">ou um modpack inteiro</Label>
        <p className="mt-2 max-w-[68ch] text-meta leading-relaxed text-fraco">
          Em vez de escolher mod por mod, dá para apontar um modpack do
          Modrinth. Isso troca o tipo do servidor para{" "}
          <code className="font-mono">MODRINTH</code> e ignora a lista acima.
        </p>
        <div className="mt-3 flex flex-wrap items-end gap-2">
          <div className="min-w-[16rem] flex-1">
            <TextField
              label="slug ou link do modpack"
              value={pack}
              onChange={(e) => setPack(e.target.value)}
              placeholder="ex.: cobblemon-fabric"
            />
          </div>
          <Button
            icon={<Package size={14} strokeWidth={1.9} />}
            disabled={s.demo || (!pack && !setup.modpack)}
            onClick={async () => {
              setError("");
              try {
                await api.setModpack(s.id, pack);
                await load();
                onChanged();
              } catch (err) {
                setError(err instanceof Error ? err.message : String(err));
              }
            }}
          >
            {pack ? "Usar este modpack" : "Tirar o modpack atual"}
          </Button>
        </div>
        {setup.modpack && (
          <p className="mt-2 text-meta text-fraco">
            Usando o modpack <strong>{setup.modpack}</strong>. Aplique para
            recriar o servidor.
          </p>
        )}
      </Card>
    </div>
  );
}
