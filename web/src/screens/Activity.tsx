import { useEffect, useState } from "react";
import { api, type Event } from "../api";
import { Card, PageTitle, Empty } from "../components/base";
import { dateTime } from "../format";

const labels: Record<string, string> = {
  started: "ligou",
  stopped: "desligou",
  restarted: "reiniciou",
  recreated: "container recriado",
  ready: "ficou pronto",
  joined: "entrou",
  left: "saiu",
  created: "criado",
  removed: "removido",
  edited: "editado",
  imported: "importado",
  container_created: "container criado",
  wake_on_connect: "acordou ao conectar",
  login_refused: "login recusado",
  always_on: "sempre ligado",
  sessions_closed: "sessões fechadas",
  reconciled: "reconciliação",
  panel_configured: "painel configurado",
  password_changed: "senha trocada",
  token_created: "token criado",
  token_revoked: "token revogado",
  warning: "aviso",
  error: "erro",
};

export function Activity() {
  const [events, setEvents] = useState<Event[]>([]);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const r = await api.events(undefined, 120);
        if (!alive) return;
        setEvents(r.events ?? []);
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
        title="Atividade"
        subtitle="Tudo que o controlador fez e por quê — inclusive cada desligada por inatividade."
      />
      <Card className="p-5">
        {events.length === 0 ? (
          <Empty>Nada registrado ainda.</Empty>
        ) : (
          <ul className="divide-y divide-borda">
            {events.slice(0, 40).map((e) => (
              <li
                key={e.id}
                className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 py-2.5 first:pt-0 last:pb-0"
              >
                <span className="w-[6.5rem] shrink-0 text-[12px] tabular-nums text-tenue">
                  {dateTime(e.created_at)}
                </span>
                <span className="text-[13px] font-medium text-tinta">
                  {labels[e.kind] ?? e.kind}
                </span>
                {e.server && (
                  <span className="text-[12px] text-tenue">{e.server}</span>
                )}
                {e.detail && (
                  <span className="basis-full pl-[6.5rem] text-[12.5px] text-fraco sm:basis-auto sm:pl-0">
                    {e.detail}
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}
        {events.length > 40 && (
          <p className="pt-3 text-[12px] text-tenue">
            mais {events.length - 40} events no histórico
          </p>
        )}
      </Card>
    </>
  );
}
