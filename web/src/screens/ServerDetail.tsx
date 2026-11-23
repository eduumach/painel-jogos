import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ArrowLeft, Eye, RefreshCw, Trash2 } from "../icons";
import { api, type Event, type Server } from "../api";
import {
  Notice,
  Button,
  TemplateField,
  Card,
  TextField,
  AppState,
  Label,
  Toggle,
  Badge,
  PageTitle,
  Empty,
  ErrorText,
  CardsSkeleton,
  ListSkeleton,
} from "../components/base";
import { ServerActions } from "../components/ServerActions";
import { Timeline } from "../components/Timeline";
import { Phases } from "../components/Phases";
import { Avatar } from "../components/Avatar";
import { ModsPanel } from "../components/ModsPanel";
import { duration } from "../format";
import type { AppState as PanelState } from "../api";

const tabs = [
  ["overview", "Visão geral"],
  ["mods", "Mods"],
] as const;

type Tab = (typeof tabs)[number][0];

export function ServerDetail({
  state,
  reload,
}: {
  state: PanelState | null;
  reload: () => void;
}) {
  const { id = "" } = useParams();
  const [tab, setTab] = useState<Tab>("overview");
  const s = state?.servers.find((x) => x.id === id);
  const [events, setEvents] = useState<Event[] | null>(null);

  const loadEvents = useCallback(() => {
    api
      .events(id, 80)
      .then((r) => setEvents(r.events ?? []))
      .catch(() => setEvents([]));
  }, [id]);

  useEffect(() => {
    loadEvents();
    const t = setInterval(loadEvents, 10000);
    return () => clearInterval(t);
  }, [loadEvents]);

  if (!state) return <CardsSkeleton rows={2} />;
  if (!s) {
    return (
      <Empty hint="Ele pode ter sido removido do painel. A pasta com o mundo, se existia, continua no disco.">
        Nenhum servidor com o identificador “{id}”.
      </Empty>
    );
  }

  const running = s.state === "running";
  const starting = s.state === "starting";

  return (
    <>
      <Link
        to="/"
        className="mb-5 inline-flex h-8 items-center gap-1.5 text-meta text-fraco hover:text-tinta"
      >
        <ArrowLeft size={14} strokeWidth={1.75} />
        servidores
      </Link>

      <PageTitle
        title={s.name}
        subtitle={`${s.game}${s.game_port ? ` · porta ${s.game_port}` : ""}`}
        actions={
          <div className="flex items-center gap-2.5">
            {s.demo && <Badge>demonstração</Badge>}
            <AppState state={s.state} action={s.action} size="large" announce />
          </div>
        }
      />

      <nav
        role="tablist"
        aria-label="seções do servidor"
        className="mb-5 flex gap-1 border-b border-borda"
        onKeyDown={(e) => {
          if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
          const i = tabs.findIndex(([k]) => k === tab);
          const next =
            (i + (e.key === "ArrowRight" ? 1 : -1) + tabs.length) % tabs.length;
          setTab(tabs[next][0]);
        }}
      >
        {tabs.map(([key, label]) => (
          <button
            key={key}
            role="tab"
            id={`aba-${key}`}
            aria-selected={tab === key}
            aria-controls={`painel-${key}`}
            tabIndex={tab === key ? 0 : -1}
            onClick={() => setTab(key)}
            className={[
              "-mb-px border-b-2 px-3 pb-2.5 text-sm transition-colors",
              tab === key
                ? "border-tinta font-medium text-tinta"
                : "border-transparent text-fraco hover:text-tinta",
            ].join(" ")}
          >
            {label}
          </button>
        ))}
      </nav>

      {tab === "mods" && (
        <div role="tabpanel" id="painel-mods" aria-labelledby="aba-mods">
          <ModsPanel s={s} onChanged={reload} />
        </div>
      )}

      <div
        role="tabpanel"
        id="painel-overview"
        aria-labelledby="aba-overview"
        className={
          tab === "overview"
            ? "grid grid-cols-[minmax(0,1fr)] gap-4 pb-14 md:pb-0"
            : "hidden"
        }
      >
        {s.demo && (
          <Notice>
            Servidor de demonstração: existe só para mostrar a interface
            preenchida. O painel não liga nada por causa dele.
          </Notice>
        )}
        {!s.port_published && (
          <Notice tone="warning">
            A porta {s.game_port} está fora da faixa publicada nesta máquina (
            {state.system.game_port_min}–{state.system.game_port_max}). Ninguém
            de fora desta máquina consegue entrar enquanto ela não for
            publicada.
          </Notice>
        )}

        <Card className="p-5">
          {running ? (
            <>
              <Label as="h2">quem está dentro</Label>
              <div className="mt-3">
                <PlayerList players={s.players} max={s.max_players} idle={s.idle_minutes} />
              </div>
              <dl className="mt-5 grid grid-cols-2 gap-x-8 gap-y-4 border-t border-borda pt-4 sm:grid-cols-4">
                <TemplateField label="no ar há">
                  {s.uptime_seconds > 0 ? duration(s.uptime_seconds) : "agora"}
                </TemplateField>
                <TemplateField label="RAM">
                  {s.memory_mb > 0 ? `${s.memory_mb.toFixed(0)} MB` : s.memory}
                </TemplateField>
                <TemplateField label="cabem">
                  {s.max_players || "—"}
                </TemplateField>
                <TemplateField
                  label={s.grace_left_seconds > 0 ? "não desliga por" : "vazio há"}
                >
                  {s.grace_left_seconds > 0
                    ? duration(s.grace_left_seconds)
                    : duration(s.empty_for_seconds)}
                </TemplateField>
              </dl>
            </>
          ) : starting ? (
            <>
              <Label as="h2">ligando</Label>
              <div className="mt-3 max-w-[26rem]">
                <Phases s={s} />
              </div>
            </>
          ) : (
            <>
              <Label as="h2">agora</Label>
              <p className="mt-2 text-sm text-fraco">{sleepingLine(s)}</p>
              <dl className="mt-5 grid grid-cols-2 gap-x-8 gap-y-4 border-t border-borda pt-4 sm:grid-cols-4">
                <TemplateField label="RAM reservada">{s.memory}</TemplateField>
                <TemplateField label="desliga vazio após">
                  {s.idle_minutes} min
                </TemplateField>
                <TemplateField label="acordar no login">
                  {s.wake_on_connect ? "ligado" : "desligado"}
                </TemplateField>
                <TemplateField label="quem pode jogar">
                  {s.whitelist.length === 0 ? "ninguém" : s.whitelist.length}
                </TemplateField>
              </dl>
            </>
          )}
          <ServerActions s={s} onChanged={reload} className="mt-5" />
        </Card>

        <Card className="p-5">
          <Label as="h2">linha do tempo</Label>
          <div className="mt-3">
            {events === null ? <ListSkeleton rows={5} /> : <Timeline events={events} />}
          </div>
        </Card>

        <WhitelistCard s={s} onChanged={reload} />
        <ServerSettings s={s} onChanged={reload} />
        <LogsCard id={s.id} />
        <Maintenance s={s} />
      </div>

      {tab === "overview" && (
        <div className="fixed inset-x-0 bottom-[calc(4.6rem+env(safe-area-inset-bottom,0px))] z-30 px-4 md:hidden">
          <div className="rounded-full border border-borda bg-superficie/95 p-1 shadow-lg backdrop-blur">
            <ServerActions s={s} onChanged={reload} compact stretch />
          </div>
        </div>
      )}
    </>
  );
}

function sleepingLine(s: Server): string {
  if (s.state === "stopping") return "salvando o mundo e desligando";
  if (s.action === "applying") return "aplicando a lista de mods";
  if (s.always_on) return "parado, mas marcado como sempre ligado";
  if (s.wake_on_connect && s.whitelist.length > 0) {
    return "dormindo — acorda sozinho quando alguém da lista entrar, ou no botão aqui embaixo";
  }
  if (s.wake_on_connect) return "dormindo — e não tem ninguém na lista para acordar";
  return "dormindo — só liga no botão";
}

function PlayerList({
  players,
  max,
  idle,
}: {
  players: string[];
  max: number;
  idle: number;
}) {
  if (players.length === 0) {
    return (
      <p className="text-sm text-fraco">
        ninguém dentro — desliga sozinho depois de {idle} min vazio
      </p>
    );
  }
  return (
    <>
      <ul className="flex flex-wrap gap-2">
        {players.map((p) => (
          <li
            key={p}
            className="entrando inline-flex max-w-full items-center gap-2 rounded-lg border border-borda py-1 pr-2.5 pl-1.5 text-sm"
          >
            <Avatar nick={p} size={22} />
            <span className="truncate">{p}</span>
          </li>
        ))}
      </ul>
      <p className="mt-2 text-meta text-tenue tabular-nums">
        {players.length}
        {max > 0 ? ` de ${max}` : ""} dentro agora
      </p>
    </>
  );
}

function WhitelistCard({ s, onChanged }: { s: Server; onChanged: () => void }) {
  const [text, setText] = useState(s.whitelist.join(", "));
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const current = s.whitelist.join(", ");
  const changed = text.trim() !== current.trim();

  useEffect(() => {
    setText(s.whitelist.join(", "));
  }, [s.whitelist]);

  async function save() {
    setSaving(true);
    setError("");
    setSaved(false);
    try {
      const names = text
        .split(/[,;\n]/)
        .map((n) => n.trim())
        .filter(Boolean);
      await api.updateServer(s.id, { whitelist: names });
      setSaved(true);
      onChanged();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card className="p-5">
      <Label as="h2">quem pode jogar (whitelist)</Label>
      <p className="mt-2 max-w-[68ch] text-meta leading-relaxed text-fraco">
        Esta lista faz duas coisas: entra na lista de permitidos do próprio
        Minecraft e decide quem consegue <strong>acordar</strong> o servidor
        dormindo. Lista vazia significa ninguém — de propósito, porque a porta
        do jogo fica aberta para a internet.
      </p>

      {s.whitelist.length === 0 && (
        <div className="mt-3">
          <Notice tone="warning">
            Lista vazia: ninguém acorda e ninguém entra neste servidor.
          </Notice>
        </div>
      )}

      {s.whitelist.length > 0 && (
        <ul className="mt-3 flex flex-wrap gap-1.5">
          {s.whitelist.map((n) => (
            <li
              key={n}
              className="inline-flex max-w-full items-center gap-1.5 rounded-lg border border-borda py-0.5 pr-2 pl-1 text-meta"
            >
              <Avatar nick={n} size={18} />
              <span className="truncate">{n}</span>
            </li>
          ))}
        </ul>
      )}

      <div className="mt-4">
        <TextField
          label="nicks separados por vírgula"
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setSaved(false);
          }}
          placeholder="Edu, Rafa, Bia"
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          help={
            s.state === "running"
              ? "Com o servidor no ar, a mudança vale na hora."
              : undefined
          }
        />
      </div>
      {error && (
        <div className="mt-2">
          <ErrorText>{error}</ErrorText>
        </div>
      )}
      <div className="mt-3 flex items-center gap-3">
        <Button
          variant="primary"
          loading={saving}
          disabled={!changed || s.demo}
          onClick={save}
        >
          Salvar lista
        </Button>
        {saved && !changed && (
          <span role="status" className="text-meta text-noar">
            salva
          </span>
        )}
      </div>
    </Card>
  );
}

function ServerSettings({ s, onChanged }: { s: Server; onChanged: () => void }) {
  const [name, setName] = useState(s.name);
  const [idle, setIdle] = useState(String(s.idle_minutes));
  const [grace, setGrace] = useState(String(s.grace_minutes));
  const [memory, setMemory] = useState(s.memory);
  const [motd, setMotd] = useState(s.sleeping_motd);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [needsRecreate, setNeedsRecreate] = useState(false);
  const [rconValue, setRconValue] = useState<string | null>(null);

  useEffect(() => {
    setName(s.name);
    setIdle(String(s.idle_minutes));
    setGrace(String(s.grace_minutes));
    setMemory(s.memory);
    setMotd(s.sleeping_motd);
  }, [s.name, s.idle_minutes, s.grace_minutes, s.memory, s.sleeping_motd]);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError("");
    try {
      const r = await api.updateServer(s.id, {
        name,
        memory,
        sleeping_motd: motd,
        idle_minutes: Number(idle),
        grace_minutes: Number(grace),
      });
      setNeedsRecreate(r.needs_recreate);
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card className="p-5">
      <Label as="h2">configurações</Label>
      <form onSubmit={save} className="mt-4 grid gap-4 sm:grid-cols-2">
        <TextField
          label="nome"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <TextField
          label="RAM do servidor"
          value={memory}
          onChange={(e) => setMemory(e.target.value)}
          help="vale quando o servidor for recriado"
        />
        <TextField
          label="desliga vazio após (min)"
          type="number"
          inputMode="numeric"
          min={1}
          value={idle}
          onChange={(e) => setIdle(e.target.value)}
        />
        <TextField
          label="não desliga nos primeiros (min)"
          type="number"
          inputMode="numeric"
          min={1}
          value={grace}
          onChange={(e) => setGrace(e.target.value)}
          help="tempo de folga depois de ligar"
        />
        <TextField
          label="mensagem na lista do Minecraft (dormindo)"
          value={motd}
          onChange={(e) => setMotd(e.target.value)}
          className="sm:col-span-2"
        />
        <div className="sm:col-span-2">
          <Button type="submit" variant="primary" loading={saving} disabled={s.demo}>
            Salvar
          </Button>
        </div>
      </form>

      {error && (
        <div className="mt-3">
          <ErrorText>{error}</ErrorText>
        </div>
      )}
      {needsRecreate && (
        <div className="mt-4">
          <Notice tone="warning">
            Salvo — mas RAM, imagem e variáveis do jogo só mudam quando o
            servidor é recriado (em manutenção, aqui embaixo). O mundo e o
            histórico não se perdem nisso.
          </Notice>
        </div>
      )}

      <div className="mt-5 space-y-4 border-t border-borda pt-4">
        <Toggle
          label="Sempre ligado"
          description="Não desliga sozinho e religa se cair."
          on={s.always_on}
          disabled={s.demo}
          onChange={async (v) => {
            await api.updateServer(s.id, { always_on: v });
            onChanged();
          }}
        />
        <Toggle
          label="Acordar quando alguém entrar"
          description="Aparece como “dormindo” na lista do Minecraft e liga sozinho quando alguém da lista tenta entrar."
          on={s.wake_on_connect}
          disabled={s.demo}
          onChange={async (v) => {
            await api.updateServer(s.id, { wake_on_connect: v });
            onChanged();
          }}
        />
      </div>

      <div className="mt-5 border-t border-borda pt-4">
        <Label as="h2">senha de administração do servidor</Label>
        <p className="mt-2 max-w-[68ch] text-meta leading-relaxed text-fraco">
          O painel criou esta senha e usa ela sozinho, para falar com o
          servidor enquanto ele está no ar. Quem joga nunca precisa dela.
        </p>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <code className="min-w-0 truncate font-mono text-meta text-fraco">
            {rconValue ?? "••••••••••••"}
          </code>
          {!rconValue && (
            <Button
              size="sm"
              icon={<Eye size={13} strokeWidth={1.9} />}
              onClick={async () => {
                const r = await api.rconPassword(s.id);
                setRconValue(r.rcon_password);
              }}
            >
              ver
            </Button>
          )}
        </div>
      </div>

      <details className="mt-5 border-t border-borda pt-4">
        <summary className="cursor-pointer text-sm text-fraco hover:text-tinta">
          detalhes técnicos
        </summary>
        <dl className="mt-4 grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-3">
          <TemplateField label="identificador">{s.id}</TemplateField>
          <TemplateField label="container">painel-{s.id}</TemplateField>
          <TemplateField label="imagem" title={s.image}>
            {s.image}
          </TemplateField>
          <TemplateField label="pasta de dados" title={s.data_dir}>
            {s.data_dir}
          </TemplateField>
          <TemplateField label="porta do jogo">{s.game_port || "—"}</TemplateField>
          <div className="sm:col-span-3">
            <Label>variáveis do container</Label>
            <ul className="mt-1.5 flex flex-wrap gap-1.5">
              {Object.entries(s.env).map(([k, v]) => (
                <li
                  key={k}
                  className="max-w-full truncate rounded-md border border-borda px-1.5 py-0.5 font-mono text-micro text-fraco"
                  title={`${k}=${v}`}
                >
                  {k}={v}
                </li>
              ))}
            </ul>
          </div>
          <p className="text-meta text-tenue sm:col-span-3">
            A senha de administração acima é a senha de RCON. O RCON escuta só
            na rede do Docker, nunca na máquina.
          </p>
        </dl>
      </details>
    </Card>
  );
}

function Maintenance({ s }: { s: Server }) {
  const navigate = useNavigate();
  const [confirming, setConfirming] = useState(false);
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [recreating, setRecreating] = useState(false);

  return (
    <Card className="p-5">
      <Label as="h2">manutenção</Label>

      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 max-w-[62ch]">
          <p className="text-sm font-medium">Recriar o servidor</p>
          <p className="text-meta text-fraco">
            Aplica RAM, imagem e variáveis novas. A pasta com o mundo e o
            histórico não se perdem.
          </p>
        </div>
        <Button
          icon={<RefreshCw size={14} strokeWidth={1.9} />}
          loading={recreating}
          disabled={s.demo || s.action !== ""}
          onClick={async () => {
            setRecreating(true);
            setError("");
            try {
              await api.action(s.id, "recreate");
            } catch (e) {
              setError(e instanceof Error ? e.message : String(e));
            } finally {
              setRecreating(false);
            }
          }}
        >
          Recriar
        </Button>
      </div>

      <div className="mt-5 flex flex-wrap items-center justify-between gap-3 border-t border-borda pt-4">
        <div className="min-w-0 max-w-[62ch]">
          <p className="text-sm font-medium">Remover do painel</p>
          <p className="text-meta text-fraco">
            Apaga o cadastro e desmonta o servidor.{" "}
            <strong>A pasta com o mundo fica onde está</strong> — o painel nunca
            apaga mundo de jogo.
          </p>
          {confirming && (
            <p className="mt-1.5 text-meta text-fraco">
              O mundo continua em{" "}
              <code className="font-mono break-all">{s.data_dir}</code>. Para
              usar de novo, crie um servidor com o mesmo nome e marque
              “reaproveitar a pasta”.
            </p>
          )}
        </div>
        {confirming ? (
          <div className="flex gap-2">
            <Button
              variant="primary"
              loading={working}
              onClick={async () => {
                setWorking(true);
                setError("");
                try {
                  await api.deleteServer(s.id);
                  navigate("/");
                } catch (e) {
                  setError(e instanceof Error ? e.message : String(e));
                  setWorking(false);
                }
              }}
            >
              Confirmar
            </Button>
            <Button onClick={() => setConfirming(false)}>Cancelar</Button>
          </div>
        ) : (
          <Button
            icon={<Trash2 size={14} strokeWidth={1.9} />}
            onClick={() => setConfirming(true)}
          >
            Remover
          </Button>
        )}
      </div>
      {error && (
        <div className="mt-3">
          <ErrorText>{error}</ErrorText>
        </div>
      )}
    </Card>
  );
}

function LogsCard({ id }: { id: string }) {
  const [lines, setLines] = useState<string[] | null>(null);
  const [warning, setWarning] = useState("");
  const [open, setOpen] = useState(false);
  const [follow, setFollow] = useState(true);
  const box = useRef<HTMLPreElement>(null);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    const load = async () => {
      try {
        const r = await api.logs(id, 300);
        if (!alive) return;
        setLines(r.lines ?? []);
        setWarning(r.warning ?? "");
      } catch {
        if (alive) setLines([]);
      }
    };
    load();
    const t = setInterval(load, 3000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, [id, open]);

  useEffect(() => {
    if (open && follow && box.current) {
      box.current.scrollTop = box.current.scrollHeight;
    }
  }, [lines, follow, open]);

  return (
    <Card className="overflow-hidden">
      <details onToggle={(e) => setOpen(e.currentTarget.open)}>
        <summary className="flex cursor-pointer items-center justify-between gap-3 px-5 py-4 text-sm text-fraco hover:text-tinta">
          <span>o que o servidor escreveu (log)</span>
          <span className="text-meta text-tenue">
            {open ? "esconder" : "mostrar"}
          </span>
        </summary>

        <div className="flex flex-wrap items-center justify-between gap-3 px-5 pb-3">
          {warning ? (
            <p className="text-meta text-tenue">{warning}</p>
          ) : (
            <p className="text-meta text-tenue">
              as últimas 300 linhas, direto do servidor
            </p>
          )}
          <label className="flex h-8 items-center gap-1.5 text-meta text-fraco">
            <input
              type="checkbox"
              checked={follow}
              onChange={(e) => setFollow(e.target.checked)}
              className="size-3.5 accent-current"
            />
            seguir o fim
          </label>
        </div>
        <pre
          ref={box}
          tabIndex={0}
          aria-label="log do servidor"
          className="max-h-[22rem] overflow-auto overscroll-contain border-t border-borda bg-elevada px-5 py-4 font-mono text-micro leading-[1.65] break-words whitespace-pre-wrap text-fraco"
        >
          {lines === null
            ? "carregando…"
            : lines.length
              ? lines.join("\n")
              : "nada ainda — o servidor não escreveu nenhuma linha"}
        </pre>
      </details>
    </Card>
  );
}
