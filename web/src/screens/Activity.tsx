import { useEffect, useState } from "react";
import { api, type Event } from "../api";
import { Card, PageTitle, ListSkeleton } from "../components/base";
import { Timeline } from "../components/Timeline";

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
        if (alive) setLoaded(true);
      }
    };
    load();
    const t = setInterval(load, 5000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);

  return (
    <>
      <PageTitle
        title="Atividade"
        subtitle="Tudo que o painel fez e por quê — inclusive cada desligada por servidor vazio."
      />
      <Card className="p-5">
        {!loaded ? (
          <ListSkeleton rows={6} />
        ) : (
          <Timeline events={events} showServer limit={60} />
        )}
      </Card>
    </>
  );
}
