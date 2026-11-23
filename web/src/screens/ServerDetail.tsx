import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ArrowLeft, Eye, Play, RefreshCw, RotateCcw, Square, Trash2 } from "lucide-react";
import { api, type Server, type Session } from "../api";
import {
  Notice,
  Button,
  TemplateField,
  Card,
  TextField,
  AppState as Bolinha,
  Label,
  Toggle,
  Badge,
  PageTitle,
  Empty,
} from "../components/base";
import { SessionList } from "../components/SessionList";
import { ModsPanel } from "../components/ModsPanel";
import { duration } from "../format";
import type { AppState } from "../api";

export function ServerDetail({
  state,
  reload,
}: {
  state: AppState | null;
  reload: () => void;
}) {
  const { id = "" } = useParams();
  const [tab, setTab] = useState<"overview" | "mods">("overview");
  const s = state?.servers.find((x) => x.id === id);
  const [sessions, setSessions] = useState<Session[]>([]);

  const loadSessions = useCallback(() => {
    api
      .serverSessions(id, 60)
      .then((r) => setSessions(r.sessions ?? []))
      .catch(() => setSessions([]));
  }, [id]);

  useEffect(() => {
    loadSessions();
    const t = setInterval(loadSessions, 10000);
    return () => clearInterval(t);
  }, [loadSessions]);

  if (!state) return <Empty>carregando…</Empty>;
  if (!s) return <Empty>Server “{id}” não está cadastrado.</Empty>;

  return (
    <>
      <Link
        to="/"
        className="mb-5 inline-flex items-center gap-1.5 text-[12.5px] text-fraco hover:text-tinta"
      >
        <ArrowLeft size={14} strokeWidth={1.75} />
        servidores
      </Link>

      <PageTitle
        title={s.name}
        subtitle={`${s.game} · ${s.image}`}
        actions={
          <div className="flex items-center gap-2.5">
            {s.demo && <Badge>demonstração</Badge>}
            <Bolinha state={s.state} action={s.action} size="large" />
          </div>
        }
      />

      <nav className="mb-5 flex gap-1 border-b border-borda">
        {(
          [
            ["overview", "Visão geral"],
            ["mods", "Mods"],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            onClick={() => setTab(key)}
            className={[
              "-mb-px border-b-2 px-3 pb-2 text-[13px] transition-colors",
              tab === key
                ? "border-tinta font-medium text-tinta"
                : "border-transparent text-fraco hover:text-tinta",
            ].join(" ")}
          >
            {label}
          </button>
        ))}
      </nav>

      {tab === "mods" && <ModsPanel s={s} onChanged={reload} />}

      <div className={tab === "overview" ? "grid gap-4" : "hidden"}>
        {s.demo && (
          <Notice>
            Servidor de demonstração: existe só para mostrar a interface
            preenchida. O controlador não liga container por causa dele.
          </Notice>
        )}
        {!s.port_published && (
          <Notice tone="warning">
            A porta {s.game_port} não está publicada no host (faixa{" "}
            {state.system.game_port_min}–{state.system.game_port_max}).
            Ninguém de fora desta máquina consegue entrar até ela ser publicada
            no compose.yml.
          </Notice>
        )}

        <Card className="p-5">
          <dl className="grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-4">
            <TemplateField label="no ar há">
              {s.uptime_seconds > 0 ? duration(s.uptime_seconds) : "—"}
            </TemplateField>
            <TemplateField label="RAM">
              {s.memory_mb > 0 ? `${s.memory_mb.toFixed(0)} MB` : "—"}
            </TemplateField>
            <TemplateField label="jogadores">
              {s.state === "running"
                ? `${s.players.length}${s.max_players ? ` / ${s.max_players}` : ""}`
                : "—"}
            </TemplateField>
            <TemplateField label={s.grace_left_seconds > 0 ? "carência" : "vazio há"}>
              {s.state !== "running"
                ? "—"
                : s.grace_left_seconds > 0
                  ? `${duration(s.grace_left_seconds)} sem desligar`
                  : duration(s.empty_for_seconds)}
            </TemplateField>
          </dl>
          <ServerActions s={s} onChanged={reload} className="mt-5" />
        </Card>

        {s.state === "running" && (
          <Card className="p-5">
            <Label>conectados agora</Label>
            {s.players.length === 0 ? (
              <p className="mt-2 text-[13px] text-tenue">
                ninguém — desliga sozinho depois de {s.idle_minutes} min
                vazio
              </p>
            ) : (
              <ul className="mt-2.5 flex flex-wrap gap-2">
                {s.players.map((j) => (
                  <li
                    key={j}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-borda px-2.5 py-1 text-[13px]"
                  >
                    <span className="size-1.5 rounded-full bg-noar" />
                    {j}
                  </li>
                ))}
              </ul>
            )}
          </Card>
        )}

        <WhitelistCard s={s} onChanged={reload} />
        <ServerSettings s={s} onChanged={reload} />
        <LogsCard id={s.id} />

        <Card className="p-5">
          <Label>histórico de sessões</Label>
          <div className="mt-3">
            <SessionList sessions={sessions} showServer={false} limit={12} />
          </div>
        </Card>

        <Maintenance s={s} />
      </div>
    </>
  );
}

export function ServerActions({
  s,
  onChanged,
  className = "",
}: {
  s: Server;
  onChanged: () => void;
  className?: string;
}) {
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState("");
  const busyNow = s.action !== "" || busy !== null;

  async function run(action: "start" | "stop" | "restart") {
    setBusy(action);
    setError("");
    try {
      await api.action(s.id, action);
      onChanged();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(null);
    }
  }

  const isStopped = s.state === "stopped";

  return (
    <div className={className}>
      <div className="flex flex-wrap gap-2">
        {isStopped ? (
          <Button
            variant="primary"
            icon={<Play size={14} strokeWidth={2} />}
            loading={busy === "start" || s.action === "starting" || s.action === "preparing"}
            disabled={busyNow || s.demo}
            onClick={() => run("start")}
          >
            Ligar
          </Button>
        ) : (
          <>
            <Button
              icon={<Square size={13} strokeWidth={2} />}
              loading={busy === "stop" || s.action === "stopping"}
              disabled={busyNow || s.demo}
              onClick={() => run("stop")}
            >
              Desligar
            </Button>
            <Button
              icon={<RotateCcw size={14} strokeWidth={1.9} />}
              loading={busy === "restart" || s.action === "restarting"}
              disabled={busyNow || s.demo}
              onClick={() => run("restart")}
            >
              Reiniciar
            </Button>
          </>
        )}
        {s.state === "starting" && (
          <span className="self-center text-[12.5px] text-fraco">
            esperando o RCON responder — costuma levar de 30s a 2 min
          </span>
        )}
      </div>
      {error && <p className="mt-2 text-[12.5px] text-alerta">{error}</p>}
    </div>
  );
}

function WhitelistCard({ s, onChanged }: { s: Server; onChanged: () => void }) {
  const [text, setTexto] = useState(s.whitelist.join(", "));
  const [setSaving2, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const current = s.whitelist.join(", ");
  const changed = text.trim() !== current.trim();

  useEffect(() => {
    setTexto(s.whitelist.join(", "));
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
      <Label>quem pode jogar</Label>
      <p className="mt-2 text-[12.5px] leading-relaxed text-fraco">
        Esta lista faz duas coisas: vai para o <code>whitelist.json</code> do
        servidor e decide quem consegue <strong>acordar</strong> o servidor
        dormindo. Lista vazia significa ninguém — de propósito, porque a porta
        do jogo fica aberta para a internet.
      </p>

      {s.whitelist.length === 0 && (
        <div className="mt-3">
          <Notice tone="warning">
            Whitelist vazia: ninguém acorda e ninguém entra neste servidor.
          </Notice>
        </div>
      )}

      {s.whitelist.length > 0 && (
        <ul className="mt-3 flex flex-wrap gap-1.5">
          {s.whitelist.map((n) => (
            <li
              key={n}
              className="rounded-lg border border-borda px-2 py-0.5 text-[12.5px]"
            >
              {n}
            </li>
          ))}
        </ul>
      )}

      <div className="mt-4">
        <TextField
          label="nicks separados por vírgula"
          value={text}
          onChange={(e) => {
            setTexto(e.target.value);
            setSaved(false);
          }}
          placeholder="Edu, Rafa, Bia"
          help={
            s.state === "running"
              ? "Com o servidor no ar, a mudança é aplicada na hora por RCON."
              : undefined
          }
        />
      </div>
      {error && <p className="mt-2 text-[12.5px] text-alerta">{error}</p>}
      <div className="mt-3 flex items-center gap-3">
        <Button
          variant="primary"
          loading={setSaving2}
          disabled={!changed || s.demo}
          onClick={save}
        >
          Salvar whitelist
        </Button>
        {saved && !changed && (
          <span className="text-[12.5px] text-noar">salva</span>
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
  const [setSaving2, setSaving] = useState(false);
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
      <Label>configurações</Label>
      <form onSubmit={save} className="mt-4 grid gap-4 sm:grid-cols-2">
        <TextField label="nome" value={name} onChange={(e) => setName(e.target.value)} />
        <TextField
          label="RAM da JVM"
          value={memory}
          onChange={(e) => setMemory(e.target.value)}
          help="só vale no próximo container"
        />
        <TextField
          label="desliga vazio após (min)"
          type="number"
          min={1}
          value={idle}
          onChange={(e) => setIdle(e.target.value)}
        />
        <TextField
          label="carência pós-ligada (min)"
          type="number"
          min={1}
          value={grace}
          onChange={(e) => setGrace(e.target.value)}
          help="não desliga nesses primeiros minutos"
        />
        <TextField
          label="MOTD dormindo"
          value={motd}
          onChange={(e) => setMotd(e.target.value)}
          className="sm:col-span-2"
        />
        <div className="sm:col-span-2">
          <Button type="submit" variant="primary" loading={setSaving2} disabled={s.demo}>
            Salvar
          </Button>
        </div>
      </form>

      {error && <p className="mt-3 text-[12.5px] text-alerta">{error}</p>}
      {needsRecreate && (
        <div className="mt-4">
          <Notice tone="warning">
            Salvo — mas RAM, imagem e variáveis do jogo só mudam quando o
            container é recriado. O mundo e o histórico não se perdem nisso.
          </Notice>
        </div>
      )}

      <div className="mt-5 space-y-4 border-t border-borda pt-4">
        <Toggle
          label="Sempre ligado"
          description="Ignora o auto-desligar e religa sozinho se cair."
          on={s.always_on}
          disabled={s.demo}
          onChange={async (v) => {
            await api.updateServer(s.id, { always_on: v });
            onChanged();
          }}
        />
        <Toggle
          label="Acordar quando alguém entrar"
          description="Responde a lista de servidores com “dormindo” e liga no login de quem está na whitelist."
          on={s.wake_on_connect}
          disabled={s.demo}
          onChange={async (v) => {
            await api.updateServer(s.id, { wake_on_connect: v });
            onChanged();
          }}
        />
      </div>

      <dl className="mt-5 grid grid-cols-2 gap-x-8 gap-y-4 border-t border-borda pt-4 sm:grid-cols-3">
        <TemplateField label="porta do jogo">{s.game_port || "—"}</TemplateField>
        <TemplateField label="pasta de dados">{s.data_dir}</TemplateField>
        <TemplateField label="container">painel-{s.id}</TemplateField>
        <div className="sm:col-span-3">
          <Label>variáveis do jogo</Label>
          <ul className="mt-1.5 flex flex-wrap gap-1.5">
            {Object.entries(s.env).map(([k, v]) => (
              <li
                key={k}
                className="rounded-md border border-borda px-1.5 py-0.5 font-mono text-[11.5px] text-fraco"
              >
                {k}={v}
              </li>
            ))}
          </ul>
        </div>
        <div className="sm:col-span-3">
          <Label>senha do RCON</Label>
          <div className="mt-1.5 flex items-center gap-2">
            <code className="font-mono text-[12.5px] text-fraco">
              {rconValue ?? "••••••••••••"}
            </code>
            {!rconValue && (
              <Button
                icon={<Eye size={13} strokeWidth={1.9} />}
                onClick={async () => {
                  const r = await api.rconPassword(s.id);
                  setRconValue(r.rcon_password);
                }}
                className="h-7 px-2 text-[12px]"
              >
                ver
              </Button>
            )}
          </div>
          <p className="mt-1 text-[12px] text-tenue">
            Gerada pelo painel. O RCON escuta só na rede do Docker, nunca no
            host.
          </p>
        </div>
      </dl>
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
      <Label>manutenção</Label>

      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <p className="text-[13px] font-medium">Recriar o container</p>
          <p className="text-[12.5px] text-fraco">
            Aplica RAM, imagem e variáveis novas. A pasta de dados (o mundo) e
            o histórico de sessões não se perdem.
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
        <div className="min-w-0">
          <p className="text-[13px] font-medium">Remover do painel</p>
          <p className="text-[12.5px] text-fraco">
            Apaga o cadastro e o container. <strong>A pasta de dados fica
            onde está</strong> — o painel nunca apaga mundo de jogo.
          </p>
          {confirming && (
            <p className="mt-1.5 text-[12.5px] text-fraco">
              O mundo continua em{" "}
              <code className="font-mono">{s.data_dir}</code>. Para usar de
              novo, crie um servidor com o mesmo nome e marque “reaproveitar a
              pasta”.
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
      {error && <p className="mt-3 text-[12.5px] text-alerta">{error}</p>}
    </Card>
  );
}

function LogsCard({ id }: { id: string }) {
  const [lines, setLines] = useState<string[]>([]);
  const [warning, setWarning] = useState("");
  const [follow, setFollow] = useState(true);
  const box = useRef<HTMLPreElement>(null);

  useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const r = await api.logs(id, 300);
        if (!alive) return;
        setLines(r.lines ?? []);
        setWarning(r.warning ?? "");
      } catch {
        
      }
    };
    load();
    const t = setInterval(load, 3000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, [id]);

  useEffect(() => {
    if (follow && box.current) {
      box.current.scrollTop = box.current.scrollHeight;
    }
  }, [lines, follow]);

  return (
    <Card className="overflow-hidden">
      <div className="flex items-center justify-between gap-3 px-5 pt-5 pb-3">
        <Label>logs do container</Label>
        <label className="flex items-center gap-1.5 text-[12px] text-fraco">
          <input
            type="checkbox"
            checked={follow}
            onChange={(e) => setFollow(e.target.checked)}
            className="accent-current"
          />
          seguir o fim
        </label>
      </div>
      {warning && <p className="px-5 pb-3 text-[12.5px] text-tenue">{warning}</p>}
      <pre
        ref={box}
        className="max-h-[22rem] overflow-auto border-t border-borda bg-elevada px-5 py-4 font-mono text-[11.5px] leading-[1.65] whitespace-pre-wrap text-fraco"
      >
        {lines.length ? lines.join("\n") : "sem logs ainda"}
      </pre>
    </Card>
  );
}
