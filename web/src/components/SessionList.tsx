import type { Session } from "../api";
import { Empty } from "./base";
import { Avatar } from "./Avatar";
import { dateTime, relativeDay, duration, timeOf } from "../format";

export function SessionList({
  sessions,
  showServer = true,
  limit = 30,
}: {
  sessions: Session[];
  showServer?: boolean;
  limit?: number;
}) {
  if (sessions.length === 0) {
    return (
      <Empty hint="Cada entrada e saída de jogador vira uma linha aqui, com o tempo jogado.">
        Nenhuma sessão ainda.
      </Empty>
    );
  }

  const shown = sessions.slice(0, limit);
  const rest = sessions.length - shown.length;

  return (
    <>
    <ul className="divide-y divide-borda">
      {shown.map((s) => (
        <li
          key={s.id}
          className="flex flex-wrap items-baseline gap-x-3 gap-y-1 py-2.5 first:pt-0 last:pb-0"
        >
          <span className="flex min-w-0 max-w-[16rem] items-center gap-1.5">
            <Avatar nick={s.player} size={18} />
            <span className="truncate text-sm font-medium text-tinta">
              {s.player}
            </span>
          </span>
          {showServer && (
            <span className="min-w-0 max-w-[12rem] truncate text-meta text-tenue">
              {s.server}
            </span>
          )}
          <span className="ml-auto flex items-baseline gap-2.5 text-meta tabular-nums">
            <span className="text-fraco">
              {relativeDay(s.joined_at)} {timeOf(s.joined_at)}
              {s.left_at ? ` → ${timeOf(s.left_at)}` : ""}
            </span>
            {s.open ? (
              <span className="inline-flex items-center gap-1.5 font-medium text-noar">
                <span className="size-1.5 rounded-full bg-noar" />
                {duration(s.duration_s)}
              </span>
            ) : (
              <span
                className="font-medium text-tinta"
                title={
                  s.end_reason
                    ? `saiu em ${dateTime(s.left_at ?? 0)} — ${s.end_reason}`
                    : undefined
                }
              >
                {duration(s.duration_s)}
              </span>
            )}
          </span>
        </li>
      ))}
    </ul>
    {rest > 0 && (
      <p className="pt-3 text-meta text-tenue">
        mais {rest} {rest === 1 ? "sessão" : "sessões"} no histórico
      </p>
    )}
    </>
  );
}
