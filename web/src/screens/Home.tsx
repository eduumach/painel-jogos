import { Link } from "react-router-dom";
import { Plus } from "../icons";
import type { AppState } from "../api";
import { ServerCard } from "../components/ServerCard";
import { Button, Card, CardsSkeleton, PageTitle } from "../components/base";

export function Home({
  state,
  reload,
}: {
  state: AppState | null;
  reload: () => void;
}) {
  const servers = state?.servers ?? [];
  const running = servers.filter((s) => s.state === "running").length;
  const online = state?.system.players_online ?? 0;

  return (
    <>
      <PageTitle
        title="Servidores"
        subtitle={
          !state
            ? "carregando…"
            : servers.length === 0
              ? "nenhum servidor ainda"
              : `${running} de ${servers.length} no ar · ${
                  online === 0
                    ? "ninguém jogando agora"
                    : online === 1
                      ? "1 pessoa jogando agora"
                      : `${online} pessoas jogando agora`
                }`
        }
        actions={
          <Link to="/new">
            <Button variant="primary" icon={<Plus size={14} strokeWidth={2} />}>
              Novo servidor
            </Button>
          </Link>
        }
      />
      {!state ? (
        <CardsSkeleton />
      ) : servers.length === 0 ? (
        <Card className="p-8 text-center">
          <p className="text-base font-medium">Nenhum servidor ainda.</p>
          <p className="mx-auto mt-1.5 max-w-sm text-sm leading-relaxed text-fraco">
            Escolha o jogo, dê um nome e pronto. O painel cria a pasta do
            mundo, cuida da senha de administração e deixa o servidor dormindo
            até alguém querer jogar.
          </p>
          <Link to="/new" className="mt-5 inline-block">
            <Button variant="primary" icon={<Plus size={14} strokeWidth={2} />}>
              Criar servidor
            </Button>
          </Link>
        </Card>
      ) : (
        <div className="grid grid-cols-[minmax(0,1fr)] gap-4">
          {servers.map((s) => (
            <ServerCard key={s.id} s={s} onChanged={reload} />
          ))}
        </div>
      )}
    </>
  );
}
