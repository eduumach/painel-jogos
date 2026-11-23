import { useEffect, useState } from "react";
import { api, type Session, type Total } from "../api";
import { Card, Label, PageTitle, Empty, ListSkeleton } from "../components/base";
import { SessionList } from "../components/SessionList";
import { Avatar } from "../components/Avatar";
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

  if (!loaded) {
    return (
      <>
        <PageTitle title="Jogadores" />
        <div className="grid gap-4">
          <Card className="p-5">
            <ListSkeleton rows={2} />
          </Card>
          <Card className="p-5">
            <ListSkeleton rows={5} />
          </Card>
        </div>
      </>
    );
  }

  return (
    <>
      <PageTitle
        title="Jogadores"
        subtitle={
          online.length === 0
            ? "ninguém online agora"
            : online.length === 1
              ? "1 pessoa online agora"
              : `${online.length} pessoas online agora`
        }
      />

      <div className="grid grid-cols-[minmax(0,1fr)] gap-4">
        <Card className="p-5">
          <Label as="h2">online agora</Label>
          <div className="mt-3">
            {online.length === 0 ? (
              <Empty hint="Quem entrar aparece aqui na hora, com o tempo de sessão correndo.">
                Ninguém jogando.
              </Empty>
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
          <Label as="h2">histórico de sessões</Label>
          <div className="mt-3">
            <SessionList sessions={history} limit={20} />
          </div>
        </Card>
      </div>
    </>
  );
}

function Totals({ title, totals }: { title: string; totals: Total[] }) {
  const max = Math.max(1, ...totals.map((t) => t.seconds));
  return (
    <Card className="p-5">
      <Label as="h2">{title}</Label>
      {totals.length === 0 ? (
        <Empty>Ninguém jogou neste período.</Empty>
      ) : (
        <ul className="mt-3 space-y-3">
          {totals.map((t) => (
            <li key={t.player}>
              <div className="flex items-baseline justify-between gap-3">
                <span className="flex min-w-0 items-center gap-1.5" title={t.player}>
                  <Avatar nick={t.player} size={18} />
                  <span className="truncate text-sm font-medium">{t.player}</span>
                </span>
                <span className="shrink-0 text-meta tabular-nums text-fraco">
                  {duration(t.seconds)}
                  <span className="text-tenue">
                    {" "}
                    · {t.sessions} {t.sessions === 1 ? "sessão" : "sessões"}
                  </span>
                </span>
              </div>
              <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-borda">
                <div
                  className="h-full origin-left rounded-full bg-fraco transition-transform duration-500 ease-[var(--ease-out)]"
                  style={{ transform: `scaleX(${t.seconds / max})` }}
                />
              </div>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
