import { NavLink, Outlet } from "react-router-dom";
import {
  Activity,
  Gamepad,
  LogOut,
  PlusCircle,
  Settings,
  Users,
} from "../icons";
import type { Server, SystemInfo } from "../api";
import { api } from "../api";
import { Bar } from "./base";
import { Palette, SearchButton } from "./Palette";
import { gb } from "../format";

const navItems = [
  { to: "/", label: "Servidores", Icon: Gamepad },
  { to: "/new", label: "Novo", Icon: PlusCircle },
  { to: "/players", label: "Jogadores", Icon: Users },
  { to: "/activity", label: "Atividade", Icon: Activity },
  { to: "/settings", label: "Ajustes", Icon: Settings },
];

export function Layout({
  system,
  servers = [],
  connection,
  exposed = false,
  onSignOut,
}: {
  system?: SystemInfo;
  servers?: Server[];
  connection: string;
  exposed?: boolean;
  onSignOut: () => void;
}) {
  return (
    <div className="min-h-dvh bg-fundo">
      <Palette servers={servers} />

      <a
        href="#conteudo"
        className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-60 focus:rounded-lg focus:border focus:border-borda focus:bg-superficie focus:px-3 focus:py-2 focus:text-sm"
      >
        ir para o conteúdo
      </a>

      <div className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-borda bg-fundo px-4 pt-[env(safe-area-inset-top,0px)] md:hidden">
        <span className="text-sm font-semibold tracking-[-0.01em]">
          painel de jogos
        </span>
        <ConnectionDot connection={connection} className="ml-1.5" />
        <SearchButton className="ml-auto h-9" />
      </div>

      <aside className="fixed inset-y-0 left-0 z-50 hidden w-[244px] flex-col border-r border-borda bg-fundo pl-[env(safe-area-inset-left,0px)] md:flex">
        <div className="flex h-14 shrink-0 items-center gap-2 px-5">
          <span className="text-base font-semibold tracking-[-0.01em]">
            painel de jogos
          </span>
          <ConnectionDot connection={connection} />
        </div>

        <div className="px-3 pb-2">
          <SearchButton className="h-9 w-full" />
        </div>

        <nav className="flex flex-1 flex-col gap-0.5 overflow-y-auto overscroll-contain px-3">
          {navItems.map(({ to, label, Icon }) => (
            <NavLink
              key={to}
              to={to}
              end={to === "/"}
              className={({ isActive }) =>
                [
                  "flex h-9 items-center gap-2.5 rounded-lg px-2.5 text-sm transition-colors",
                  isActive
                    ? "bg-realce font-medium text-tinta"
                    : "text-fraco hover:bg-realce hover:text-tinta",
                ].join(" ")
              }
            >
              <Icon size={16} strokeWidth={1.75} />
              {label === "Novo" ? "Novo servidor" : label}
            </NavLink>
          ))}
        </nav>

        <div className="shrink-0 space-y-3 px-5 pt-3 pb-5">
          {system && <MachineSummary system={system} />}
          <button
            onClick={async () => {
              await api.signOut();
              onSignOut();
            }}
            className="flex h-8 items-center gap-2 text-meta text-tenue transition-colors hover:text-tinta"
          >
            <LogOut size={14} strokeWidth={1.75} />
            sair
          </button>
        </div>
      </aside>

      <main id="conteudo" className="md:pl-[244px]">
        <div className="mx-auto w-full max-w-5xl px-5 py-6 pb-[calc(6rem+env(safe-area-inset-bottom))] md:px-10 md:py-10 md:pb-10">
          {exposed && <InternetWarning />}
          <Outlet />
        </div>
      </main>

      <nav
        aria-label="seções do painel"
        className="fixed inset-x-0 bottom-0 z-40 flex justify-center pb-[max(0.5rem,env(safe-area-inset-bottom))] md:hidden"
      >
        <ul className="flex items-center gap-0.5 rounded-full border border-borda bg-superficie/95 p-1 shadow-lg backdrop-blur">
          {navItems.map(({ to, label, Icon }) => (
            <li key={to}>
              <NavLink
                to={to}
                end={to === "/"}
                className={({ isActive }) =>
                  [
                    "flex h-12 w-[4.1rem] flex-col items-center justify-center gap-0.5 rounded-full text-micro transition-colors",
                    isActive
                      ? "bg-realce font-medium text-tinta"
                      : "text-tenue active:bg-realce",
                  ].join(" ")
                }
              >
                <Icon size={18} strokeWidth={1.75} />
                {label}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
    </div>
  );
}

function InternetWarning() {
  return (
    <div
      role="status"
      className="mb-5 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-espera/40 bg-elevada px-3 py-2 text-meta text-espera"
    >
      <span>
        <strong>Este painel está sendo acessado pela internet.</strong> Enquanto
        a porta estiver aberta no roteador, qualquer um que a encontre chega
        nesta tela de senha.
      </span>
      <NavLink to="/settings" className="underline underline-offset-2">
        ver o ajuste “só rede local”
      </NavLink>
    </div>
  );
}

function MachineSummary({ system }: { system: SystemInfo }) {
  const total = system.containers_ram_total_mb;
  const used = system.containers_ram_used_mb;
  return (
    <div className="space-y-2 border-t border-borda pt-4">
      {total > 0 && (
        <>
          <div className="flex items-baseline justify-between gap-2 text-micro">
            <span className="text-tenue">RAM dos servidores</span>
            <span className="text-fraco tabular-nums">
              {gb(used)} / {gb(total)}
            </span>
          </div>
          <Bar fraction={used / total} />
        </>
      )}
      <p className="text-micro text-tenue">
        {system.servers_running} de {system.servers_total} no ar
        {system.players_online > 0 && ` · ${system.players_online} jogando`}
      </p>
    </div>
  );
}

function ConnectionDot({
  connection,
  className = "",
}: {
  connection: string;
  className?: string;
}) {
  const live = connection === "live";
  const text = live ? "ao vivo" : "sem conexão com o painel";
  return (
    <span
      role="img"
      aria-label={text}
      title={text}
      className={[
        "size-1.5 shrink-0 rounded-full transition-colors duration-300",
        live ? "bg-noar" : "bg-espera pulsando",
        className,
      ].join(" ")}
    />
  );
}
