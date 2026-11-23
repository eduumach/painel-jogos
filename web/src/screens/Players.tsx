import { useEffect, useState } from "react";
import { api, type Session, type Total } from "../api";
import { Card, Label, PageTitle, Empty } from "../components/base";
import { SessionList } from "../components/SessionList";
import { duration } from "../format";

export function Players() {
  const [online, setOnline] = useState<Session[]>([]);
  const [history, setHistory] = useState<Session[]>([]);
  const [week, setWeek] = useState<Total[]>([]);
  const [month, setMonth] = useState<Total[]>([]);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const r = await api.players();
        if (!alive) return;
        setOnline(r.online ?? []);
        setHistory(r.history ?? []);
        setWeek(r.totals_7 ?? []);
        setMonth(r.totals_30 ?? []);
        setLoaded(true);
      } catch {
        
      }
    };
    load();
    const t = setInterval(load, 5000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);

  if (!loaded) return <Empty>carregando…</Empty>;

  return (
    <>
      <PageTitle
        title="Jogadores"
        subtitle={
          online.length
            ? `${online.length} online agora`
            : "ninguém online agora"
        }
      />

      <div className="grid gap-4">
        <Card className="p-5">
          <Label>online agora</Label>
          <div className="mt-3">
            {online.length === 0 ? (
              <Empty>Ninguém jogando.</Empty>
            ) : (
              <SessionList sessions={online} />
            )}
          </div>
        </Card>

        <div className="grid gap-4 sm:grid-cols-2">
          <Totals title="últimos 7 dias" totals={week} />
          <Totals title="últimos 30 dias" totals={month} />
        </div>

        <Card className="p-5">
          <Label>histórico de sessões</Label>
          <div className="mt-3">
            <SessionList sessions={history} limit={20} />
          </div>
        </Card>
      </div>
    </>
  );
}

function Totals({ title, totals }: { title: string; totals: Total[] }) {
  const max = Math.max(1, ...totals.map((t) => t.Seconds));
  return (
    <Card className="p-5">
      <Label>{title}</Label>
      {totals.length === 0 ? (
        <Empty>Sem registro.</Empty>
      ) : (
        <ul className="mt-3 space-y-3">
          {totals.map((t) => (
            <li key={t.Player}>
              <div className="flex items-baseline justify-between gap-3">
                <span className="truncate text-[13px] font-medium">
                  {t.Player}
                </span>
                <span className="shrink-0 text-[12.5px] tabular-nums text-fraco">
                  {duration(t.Seconds)}
                  <span className="text-tenue">
                    {" "}
                    · {t.Sessions} {t.Sessions === 1 ? "sessão" : "sessões"}
                  </span>
                </span>
              </div>
              <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-borda">
                <div
                  className="h-full rounded-full bg-fraco"
                  style={{ width: `${(t.Seconds / max) * 100}%` }}
                />
              </div>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
