import { Link } from "react-router-dom";
import { Plus } from "lucide-react";
import type { AppState } from "../api";
import { ServerCard } from "../components/ServerCard";
import { Button, Card, PageTitle } from "../components/base";

export function Home({
  state,
  reload,
}: {
  state: AppState | null;
  reload: () => void;
}) {
  const servers = state?.servers ?? [];
  const running = servers.filter((s) => s.state === "running").length;

  return (
    <>
      <PageTitle
        title="Servidores"
        subtitle={
          !state
            ? "carregando…"
            : servers.length === 0
              ? "nenhum servidor ainda"
              : `${running} de ${servers.length} no ar · ${state.system.players_online} jogando agora`
        }
        actions={
          <Link to="/new">
            <Button variant="primary" icon={<Plus size={14} strokeWidth={2} />}>
              Novo servidor
            </Button>
          </Link>
        }
      />
      {state && servers.length === 0 ? (
        <Card className="p-8 text-center">
          <p className="text-[14px] font-medium">Nenhum servidor ainda.</p>
          <p className="mx-auto mt-1.5 max-w-sm text-[13px] leading-relaxed text-fraco">
            Crie o primeiro a partir de um template. O painel cria a pasta de
            dados, gera a senha do RCON e deixa ele dormindo até alguém querer
            jogar.
          </p>
          <Link to="/new" className="mt-5 inline-block">
            <Button variant="primary" icon={<Plus size={14} strokeWidth={2} />}>
              Criar server
            </Button>
          </Link>
        </Card>
      ) : (
        <div className="grid gap-4">
          {servers.map((s) => (
            <ServerCard key={s.id} s={s} onChanged={reload} />
          ))}
        </div>
      )}
    </>
  );
}
