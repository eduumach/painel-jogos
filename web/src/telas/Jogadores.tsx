import { useEffect, useState } from "react";
import { api, type Sessao, type Total } from "../api";
import { Card, Etiqueta, TituloPagina, Vazio } from "../componentes/base";
import { LinhasSessao } from "../componentes/LinhasSessao";
import { duracao } from "../formato";

export function Jogadores() {
  const [online, setOnline] = useState<Sessao[]>([]);
  const [historico, setHistorico] = useState<Sessao[]>([]);
  const [t7, setT7] = useState<Total[]>([]);
  const [t30, setT30] = useState<Total[]>([]);
  const [carregou, setCarregou] = useState(false);

  useEffect(() => {
    let vivo = true;
    const buscar = async () => {
      try {
        const r = await api.jogadores();
        if (!vivo) return;
        setOnline(r.online ?? []);
        setHistorico(r.historico ?? []);
        setT7(r.totais_7 ?? []);
        setT30(r.totais_30 ?? []);
        setCarregou(true);
      } catch {
        /* a próxima volta tenta de novo */
      }
    };
    buscar();
    const t = setInterval(buscar, 5000);
    return () => {
      vivo = false;
      clearInterval(t);
    };
  }, []);

  if (!carregou) return <Vazio>carregando…</Vazio>;

  return (
    <>
      <TituloPagina
        titulo="Jogadores"
        subtitulo={
          online.length
            ? `${online.length} online agora`
            : "ninguém online agora"
        }
      />

      <div className="grid gap-4">
        <Card className="p-5">
          <Etiqueta>online agora</Etiqueta>
          <div className="mt-3">
            {online.length === 0 ? (
              <Vazio>Ninguém jogando.</Vazio>
            ) : (
              <LinhasSessao sessoes={online} />
            )}
          </div>
        </Card>

        <div className="grid gap-4 sm:grid-cols-2">
          <Totais titulo="últimos 7 dias" totais={t7} />
          <Totais titulo="últimos 30 dias" totais={t30} />
        </div>

        <Card className="p-5">
          <Etiqueta>histórico de sessões</Etiqueta>
          <div className="mt-3">
            <LinhasSessao sessoes={historico} limite={20} />
          </div>
        </Card>
      </div>
    </>
  );
}

function Totais({ titulo, totais }: { titulo: string; totais: Total[] }) {
  const maior = Math.max(1, ...totais.map((t) => t.Segundos));
  return (
    <Card className="p-5">
      <Etiqueta>{titulo}</Etiqueta>
      {totais.length === 0 ? (
        <Vazio>Sem registro.</Vazio>
      ) : (
        <ul className="mt-3 space-y-3">
          {totais.map((t) => (
            <li key={t.Jogador}>
              <div className="flex items-baseline justify-between gap-3">
                <span className="truncate text-[13px] font-medium">
                  {t.Jogador}
                </span>
                <span className="shrink-0 text-[12.5px] tabular-nums text-fraco">
                  {duracao(t.Segundos)}
                  <span className="text-tenue">
                    {" "}
                    · {t.Sessoes} {t.Sessoes === 1 ? "sessão" : "sessões"}
                  </span>
                </span>
              </div>
              <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-borda">
                <div
                  className="h-full rounded-full bg-fraco"
                  style={{ width: `${(t.Segundos / maior) * 100}%` }}
                />
              </div>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
