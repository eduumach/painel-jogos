import { Link } from "react-router-dom";
import { ChevronRight } from "lucide-react";
import type { Server } from "../api";
import { Notice, Card, AppState, Badge } from "./base";
import { ServerActions } from "../screens/ServerDetail";
import { duration } from "../format";

export function ServerCard({
  s,
  onChanged,
}: {
  s: Server;
  onChanged: () => void;
}) {
  return (
    <Card className="p-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <Link
            to={`/server/${s.id}`}
            className="group inline-flex items-center gap-1 text-[15px] font-semibold tracking-[-0.01em] text-tinta"
          >
            {s.name}
            <ChevronRight
              size={15}
              strokeWidth={1.75}
              className="text-tenue transition-transform group-hover:translate-x-0.5"
            />
          </Link>
          <p className="mt-0.5 text-[12.5px] text-tenue">
            {s.game}
            {s.game_port ? ` · porta ${s.game_port}` : ""}
            {s.always_on ? " · sempre ligado" : ""}
          </p>
        </div>
        <div className="flex items-center gap-2.5">
          {s.demo && <Badge>demonstração</Badge>}
          <AppState state={s.state} action={s.action} size="large" />
        </div>
      </div>

      <dl className="mt-5 flex flex-wrap gap-x-8 gap-y-3 text-[13px]">
        <Metric label="jogadores">
          {s.state === "running" ? (
            s.players.length > 0 ? (
              <span className="text-tinta">{s.players.join(", ")}</span>
            ) : (
              <span className="text-tenue">ninguém</span>
            )
          ) : (
            <span className="text-tenue">—</span>
          )}
        </Metric>
        <Metric label="no ar há">
          {s.uptime_seconds > 0 ? duration(s.uptime_seconds) : "—"}
        </Metric>
        <Metric label="RAM">
          {s.memory_mb > 0 ? `${s.memory_mb.toFixed(0)} MB` : "—"}
        </Metric>
        {s.state === "running" && !s.always_on && s.grace_left_seconds > 0 && (
          <Metric label="carência">
            {duration(s.grace_left_seconds)}
            <span className="text-tenue"> sem desligar</span>
          </Metric>
        )}
        {s.state === "running" &&
          !s.always_on &&
          s.grace_left_seconds === 0 &&
          s.players.length === 0 && (
            <Metric label="vazio há">
              {duration(s.empty_for_seconds)}
              <span className="text-tenue"> / {s.idle_minutes} min</span>
            </Metric>
          )}
      </dl>

      {s.error && (
        <div className="mt-4">
          <Notice tone="warning">{s.error}</Notice>
        </div>
      )}
      {s.whitelist.length === 0 && !s.demo && (
        <div className="mt-4">
          <Notice tone="warning">
            Whitelist vazia: ninguém consegue acordar nem entrar neste servidor.
          </Notice>
        </div>
      )}

      <ServerActions s={s} onChanged={onChanged} className="mt-5" />
    </Card>
  );
}

function Metric({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="min-w-0">
      <dt className="text-[11px] font-medium tracking-wide text-tenue uppercase">
        {label}
      </dt>
      <dd className="mt-0.5 text-[13px] tabular-nums">{children}</dd>
    </div>
  );
}
