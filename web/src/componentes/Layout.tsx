import { useState } from "react";
import { NavLink, Outlet } from "react-router-dom";
import {
  Activity,
  Gamepad2,
  LogOut,
  Menu,
  PlusCircle,
  Settings,
  Users,
  X,
} from "lucide-react";
import type { Sistema } from "../api";
import { api } from "../api";
import { Barra } from "./base";
import { gb } from "../formato";

const itens = [
  { para: "/", rotulo: "Servidores", Icone: Gamepad2 },
  { para: "/novo", rotulo: "Novo servidor", Icone: PlusCircle },
  { para: "/jogadores", rotulo: "Jogadores", Icone: Users },
  { para: "/atividade", rotulo: "Atividade", Icone: Activity },
  { para: "/configuracoes", rotulo: "Configurações", Icone: Settings },
];

export function Layout({
  sistema,
  conexao,
  aoSair,
}: {
  sistema?: Sistema;
  conexao: string;
  aoSair: () => void;
}) {
  const [menuAberto, setMenuAberto] = useState(false);

  return (
    <div className="min-h-dvh bg-fundo">
      {/* barra de topo: só aparece em tela estreita */}
      <div className="sticky top-0 z-30 flex h-14 items-center gap-3 border-b border-borda bg-fundo px-4 md:hidden">
        <button
          onClick={() => setMenuAberto(true)}
          aria-label="abrir menu"
          className="-ml-1.5 rounded-lg p-1.5 text-fraco hover:bg-realce"
        >
          <Menu size={18} strokeWidth={1.75} />
        </button>
        <span className="text-[13px] font-semibold tracking-[-0.01em]">
          painel de jogos
        </span>
        <Pontinho conexao={conexao} className="ml-auto" />
      </div>

      {/* véu do menu no celular */}
      {menuAberto && (
        <button
          aria-label="fechar menu"
          onClick={() => setMenuAberto(false)}
          className="fixed inset-0 z-40 bg-black/20 md:hidden"
        />
      )}

      <aside
        className={[
          "fixed inset-y-0 left-0 z-50 flex w-[244px] flex-col border-r border-borda bg-fundo",
          "transition-transform duration-200 md:translate-x-0",
          menuAberto ? "translate-x-0" : "-translate-x-full",
        ].join(" ")}
      >
        <div className="flex h-14 shrink-0 items-center justify-between px-5">
          <div className="flex items-center gap-2">
            <span className="text-[13.5px] font-semibold tracking-[-0.01em]">
              painel de jogos
            </span>
            <Pontinho conexao={conexao} />
          </div>
          <button
            onClick={() => setMenuAberto(false)}
            aria-label="fechar menu"
            className="rounded-lg p-1 text-fraco hover:bg-realce md:hidden"
          >
            <X size={16} strokeWidth={1.75} />
          </button>
        </div>

        <nav className="flex flex-1 flex-col gap-0.5 px-3">
          {itens.map(({ para, rotulo, Icone }) => (
            <NavLink
              key={para}
              to={para}
              end={para === "/"}
              onClick={() => setMenuAberto(false)}
              className={({ isActive }) =>
                [
                  "flex h-9 items-center gap-2.5 rounded-lg px-2.5 text-[13px] transition-colors",
                  isActive
                    ? "bg-realce font-medium text-tinta"
                    : "text-fraco hover:bg-realce hover:text-tinta",
                ].join(" ")
              }
            >
              <Icone size={16} strokeWidth={1.75} />
              {rotulo}
            </NavLink>
          ))}
        </nav>

        <div className="shrink-0 space-y-3 px-5 pb-5">
          {sistema && <ResumoDragon sistema={sistema} />}
          <button
            onClick={async () => {
              await api.sair();
              aoSair();
            }}
            className="flex items-center gap-2 text-[12px] text-tenue transition-colors hover:text-tinta"
          >
            <LogOut size={14} strokeWidth={1.75} />
            sair
          </button>
        </div>
      </aside>

      <main className="md:pl-[244px]">
        <div className="mx-auto w-full max-w-5xl px-5 py-8 md:px-10 md:py-10">
          <Outlet />
        </div>
      </main>
    </div>
  );
}

function ResumoDragon({ sistema }: { sistema: Sistema }) {
  const usada = sistema.host_ram_total_mb - sistema.host_ram_livre_mb;
  const temRam = sistema.host_ram_total_mb > 0;
  return (
    <div className="space-y-2 border-t border-borda pt-4">
      <div className="flex items-baseline justify-between text-[11.5px]">
        <span className="text-tenue">RAM da máquina</span>
        <span className="text-fraco tabular-nums">
          {temRam ? `${gb(usada)} / ${gb(sistema.host_ram_total_mb)}` : "—"}
        </span>
      </div>
      {temRam && <Barra fracao={usada / Math.max(1, sistema.host_ram_total_mb)} />}
      <p className="text-[11.5px] text-tenue">
        {sistema.servidores_no_ar} de {sistema.servidores_total} no ar
        {sistema.jogadores_online > 0 &&
          ` · ${sistema.jogadores_online} jogando`}
      </p>
      <p className="text-[11.5px] text-tenue tabular-nums">
        controlador: {sistema.controlador_rss_mb.toFixed(0)} MB
      </p>
    </div>
  );
}

function Pontinho({
  conexao,
  className = "",
}: {
  conexao: string;
  className?: string;
}) {
  const aoVivo = conexao === "ao-vivo";
  return (
    <span
      title={aoVivo ? "ao vivo" : "sem conexão com o controlador"}
      className={[
        "size-1.5 shrink-0 rounded-full",
        aoVivo ? "bg-noar" : "bg-espera pulsando",
        className,
      ].join(" ")}
    />
  );
}
