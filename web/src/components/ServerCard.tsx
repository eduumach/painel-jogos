import { Link } from "react-router-dom";
import { ChevronRight } from "../icons";
import type { Server } from "../api";
import { Notice, Card, AppState, Badge } from "./base";
import { ServerActions } from "./ServerActions";
import { Avatar } from "./Avatar";
import { duration } from "../format";

export function ServerCard({
  s,
  onChanged,
}: {
  s: Server;
  onChanged: () => void;
}) {
  const running = s.state === "running";
  const starting = s.state === "starting" || s.action === "applying";
  return (
    <Card className="entrando p-5">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
        <div className="min-w-0">
          <Link
            to={`/server/${s.id}`}
            className="group inline-flex max-w-full items-center gap-1 text-lg font-semibold tracking-[-0.01em] text-tinta"
          >
            <span className="truncate">{s.name}</span>
            <ChevronRight
              size={15}
              strokeWidth={1.75}
              className="shrink-0 text-tenue transition-colors group-hover:text-tinta"
            />
          </Link>
          <p className="mt-0.5 truncate text-meta text-tenue">
            {s.game}
            {s.game_port ? ` · porta ${s.game_port}` : ""}
            {s.always_on ? " · sempre ligado" : ""}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-2.5">
          {s.demo && <Badge>demonstração</Badge>}
          <AppState state={s.state} action={s.action} size="large" />
        </div>
      </div>

      {running && (
        <>
          <div className="mt-4">
            <PlayerRow players={s.players} max={s.max_players} />
          </div>
          <dl className="mt-4 flex flex-wrap gap-x-8 gap-y-3 text-sm">
            <Metric label="no ar há">
              {s.uptime_seconds > 0 ? duration(s.uptime_seconds) : "agora"}
            </Metric>
            <Metric label="RAM">
              {s.memory_mb > 0 ? `${s.memory_mb.toFixed(0)} MB` : s.memory}
            </Metric>
            {!s.always_on && s.grace_left_seconds > 0 && (
              <Metric label="não desliga por">
                {duration(s.grace_left_seconds)}
              </Metric>
            )}
            {!s.always_on &&
              s.grace_left_seconds === 0 &&
              s.players.length === 0 && (
                <Metric label="vazio há">
                  {duration(s.empty_for_seconds)}
                  <span className="text-tenue"> / {s.idle_minutes} min</span>
                </Metric>
              )}
          </dl>
        </>
      )}

      {!running && !starting && (
        <dl className="mt-5 flex flex-wrap gap-x-8 gap-y-3 text-sm">
          <Metric label="agora" wide>
            <span className="text-fraco">{sleepingLine(s)}</span>
          </Metric>
          <Metric label="RAM reservada">{s.memory}</Metric>
          <Metric label="desliga vazio após">{s.idle_minutes} min</Metric>
          <Metric label="quem pode jogar">
            {s.whitelist.length === 0
              ? "ninguém na lista"
              : `${s.whitelist.length} ${s.whitelist.length === 1 ? "nome" : "nomes"}`}
          </Metric>
        </dl>
      )}

      {s.error && (
        <div className="mt-4">
          <Notice tone="warning">{s.error}</Notice>
        </div>
      )}
      {s.whitelist.length === 0 && !s.demo && (
        <div className="mt-4">
          <Notice tone="warning">
            Ninguém na lista de quem pode jogar: ninguém consegue acordar nem
            entrar neste servidor.
          </Notice>
        </div>
      )}

      <ServerActions s={s} onChanged={onChanged} compact phases className="mt-5" />
    </Card>
  );
}

function sleepingLine(s: Server): string {
  if (s.state === "stopping") return "salvando o mundo e desligando";
  if (s.always_on) return "parado, mas marcado como sempre ligado";
  if (s.wake_on_connect && s.whitelist.length > 0) {
    return "dormindo — acorda sozinho quando alguém da lista entrar";
  }
  if (s.wake_on_connect) return "dormindo — ninguém na lista para acordar";
  return "dormindo — só liga no botão";
}

function PlayerRow({ players, max }: { players: string[]; max: number }) {
  if (players.length === 0) {
    return (
      <p className="text-sm text-tenue">
        ninguém dentro{max > 0 ? ` · cabem ${max}` : ""}
      </p>
    );
  }
  const shown = players.slice(0, 8);
  const rest = players.length - shown.length;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
      {shown.map((p) => (
        <span key={p} className="flex min-w-0 items-center gap-1.5">
          <Avatar nick={p} size={20} />
          <span className="max-w-[9rem] truncate text-sm">{p}</span>
        </span>
      ))}
      {rest > 0 && (
        <span className="text-sm text-fraco" title={players.join(", ")}>
          +{rest}
        </span>
      )}
      <span className="text-meta text-tenue tabular-nums">
        {players.length}
        {max > 0 ? ` / ${max}` : ""} dentro
      </span>
    </div>
  );
}

function Metric({
  label,
  children,
  wide,
}: {
  label: string;
  children: React.ReactNode;
  wide?: boolean;
}) {
  return (
    <div className={wide ? "min-w-0 flex-1 basis-[12rem]" : "min-w-0"}>
      <dt className="text-micro font-medium tracking-wide text-tenue uppercase">
        {label}
      </dt>
      <dd className="mt-0.5 text-sm tabular-nums">{children}</dd>
    </div>
  );
}
