import { Link } from "react-router-dom";
import { Plus } from "lucide-react";
import type { Estado } from "../api";
import { CardServidor } from "../componentes/CardServidor";
import { Botao, Card, TituloPagina } from "../componentes/base";

export function Inicio({
  estado,
  recarregar,
}: {
  estado: Estado | null;
  recarregar: () => void;
}) {
  const servidores = estado?.servidores ?? [];
  const noAr = servidores.filter((s) => s.estado === "no_ar").length;

  return (
    <>
      <TituloPagina
        titulo="Servidores"
        subtitulo={
          !estado
            ? "carregando…"
            : servidores.length === 0
              ? "nenhum servidor ainda"
              : `${noAr} de ${servidores.length} no ar · ${estado.sistema.jogadores_online} jogando agora`
        }
        acoes={
          <Link to="/novo">
            <Botao variacao="primario" icone={<Plus size={14} strokeWidth={2} />}>
              Novo servidor
            </Botao>
          </Link>
        }
      />
      {estado && servidores.length === 0 ? (
        <Card className="p-8 text-center">
          <p className="text-[14px] font-medium">Nenhum servidor ainda.</p>
          <p className="mx-auto mt-1.5 max-w-sm text-[13px] leading-relaxed text-fraco">
            Crie o primeiro a partir de um template. O painel cria a pasta de
            dados, gera a senha do RCON e deixa ele dormindo até alguém querer
            jogar.
          </p>
          <Link to="/novo" className="mt-5 inline-block">
            <Botao variacao="primario" icone={<Plus size={14} strokeWidth={2} />}>
              Criar servidor
            </Botao>
          </Link>
        </Card>
      ) : (
        <div className="grid gap-4">
          {servidores.map((s) => (
            <CardServidor key={s.id} s={s} aoAgir={recarregar} />
          ))}
        </div>
      )}
    </>
  );
}
