import { useEffect, useState } from "react";
import { api, type Evento } from "../api";
import { Card, TituloPagina, Vazio } from "../componentes/base";
import { dataHora } from "../formato";

// Rótulos legíveis para os tipos de evento que o controlador grava.
const rotulos: Record<string, string> = {
  ligado: "ligou",
  desligado: "desligou",
  reiniciado: "reiniciou",
  pronto: "ficou pronto",
  entrou: "entrou",
  saiu: "saiu",
  container_criado: "container criado",
  wake_on_connect: "acordou ao conectar",
  sempre_ligado: "sempre ligado",
  sessoes_fechadas: "sessões fechadas",
  reconciliacao: "reconciliação",
  erro: "erro",
};

export function Atividade() {
  const [eventos, setEventos] = useState<Evento[]>([]);
  const [carregou, setCarregou] = useState(false);

  useEffect(() => {
    let vivo = true;
    const buscar = async () => {
      try {
        const r = await api.eventos(undefined, 120);
        if (!vivo) return;
        setEventos(r.eventos ?? []);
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
        titulo="Atividade"
        subtitulo="Tudo que o controlador fez e por quê — inclusive cada desligada por inatividade."
      />
      <Card className="p-5">
        {eventos.length === 0 ? (
          <Vazio>Nada registrado ainda.</Vazio>
        ) : (
          <ul className="divide-y divide-borda">
            {eventos.slice(0, 40).map((e) => (
              <li
                key={e.id}
                className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 py-2.5 first:pt-0 last:pb-0"
              >
                <span className="w-[6.5rem] shrink-0 text-[12px] tabular-nums text-tenue">
                  {dataHora(e.criado_em)}
                </span>
                <span className="text-[13px] font-medium text-tinta">
                  {rotulos[e.tipo] ?? e.tipo}
                </span>
                {e.servidor && (
                  <span className="text-[12px] text-tenue">{e.servidor}</span>
                )}
                {e.detalhe && (
                  <span className="basis-full pl-[6.5rem] text-[12.5px] text-fraco sm:basis-auto sm:pl-0">
                    {e.detalhe}
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}
        {eventos.length > 40 && (
          <p className="pt-3 text-[12px] text-tenue">
            mais {eventos.length - 40} eventos no histórico
          </p>
        )}
      </Card>
    </>
  );
}
