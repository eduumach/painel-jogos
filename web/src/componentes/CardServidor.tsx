import { Link } from "react-router-dom";
import { ChevronRight } from "lucide-react";
import type { Servidor } from "../api";
import { Aviso, Card, Estado, Pastilha } from "./base";
import { Acoes } from "../telas/Servidor";
import { duracao } from "../formato";

/** CardServidor: nome, jogo, estado, jogadores, uptime e os três botões. */
export function CardServidor({
  s,
  aoAgir,
}: {
  s: Servidor;
  aoAgir: () => void;
}) {
  return (
    <Card className="p-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <Link
            to={`/servidor/${s.id}`}
            className="group inline-flex items-center gap-1 text-[15px] font-semibold tracking-[-0.01em] text-tinta"
          >
            {s.nome}
            <ChevronRight
              size={15}
              strokeWidth={1.75}
              className="text-tenue transition-transform group-hover:translate-x-0.5"
            />
          </Link>
          <p className="mt-0.5 text-[12.5px] text-tenue">
            {s.jogo}
            {s.porta_jogo ? ` · porta ${s.porta_jogo}` : ""}
            {s.sempre_ligado ? " · sempre ligado" : ""}
          </p>
        </div>
        <div className="flex items-center gap-2.5">
          {s.demo && <Pastilha>demonstração</Pastilha>}
          <Estado estado={s.estado} acao={s.acao} tamanho="grande" />
        </div>
      </div>

      <dl className="mt-5 flex flex-wrap gap-x-8 gap-y-3 text-[13px]">
        <Metrica rotulo="jogadores">
          {s.estado === "no_ar" ? (
            s.jogadores.length > 0 ? (
              <span className="text-tinta">{s.jogadores.join(", ")}</span>
            ) : (
              <span className="text-tenue">ninguém</span>
            )
          ) : (
            <span className="text-tenue">—</span>
          )}
        </Metrica>
        <Metrica rotulo="no ar há">
          {s.uptime_seg > 0 ? duracao(s.uptime_seg) : "—"}
        </Metrica>
        <Metrica rotulo="RAM">
          {s.mem_mb > 0 ? `${s.mem_mb.toFixed(0)} MB` : "—"}
        </Metrica>
        {s.estado === "no_ar" && !s.sempre_ligado && s.carencia_restante_seg > 0 && (
          <Metrica rotulo="carência">
            {duracao(s.carencia_restante_seg)}
            <span className="text-tenue"> sem desligar</span>
          </Metrica>
        )}
        {s.estado === "no_ar" &&
          !s.sempre_ligado &&
          s.carencia_restante_seg === 0 &&
          s.jogadores.length === 0 && (
            <Metrica rotulo="vazio há">
              {duracao(s.vazio_ha_seg)}
              <span className="text-tenue"> / {s.minutos_inatividade} min</span>
            </Metrica>
          )}
      </dl>

      {s.erro && (
        <div className="mt-4">
          <Aviso tom="atencao">{s.erro}</Aviso>
        </div>
      )}
      {s.whitelist.length === 0 && !s.demo && (
        <div className="mt-4">
          <Aviso tom="atencao">
            Whitelist vazia: ninguém consegue acordar nem entrar neste servidor.
          </Aviso>
        </div>
      )}

      <Acoes s={s} aoAgir={aoAgir} className="mt-5" />
    </Card>
  );
}

function Metrica({
  rotulo,
  children,
}: {
  rotulo: string;
  children: React.ReactNode;
}) {
  return (
    <div className="min-w-0">
      <dt className="text-[11px] font-medium tracking-wide text-tenue uppercase">
        {rotulo}
      </dt>
      <dd className="mt-0.5 text-[13px] tabular-nums">{children}</dd>
    </div>
  );
}
