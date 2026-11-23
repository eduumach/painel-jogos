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
import type { SystemInfo } from "../api";
import { api } from "../api";
import { Bar } from "./base";
import { gb } from "../format";

const navItems = [
  { to: "/", label: "Servidores", Icon: Gamepad2 },
  { to: "/new", label: "Novo servidor", Icon: PlusCircle },
  { to: "/players", label: "Jogadores", Icon: Users },
  { to: "/activity", label: "Atividade", Icon: Activity },
  { to: "/settings", label: "Configurações", Icon: Settings },
];

export function Layout({
  system,
  connection,
  onSignOut,
}: {
  system?: SystemInfo;
  connection: string;
  onSignOut: () => void;
}) {
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <div className="min-h-dvh bg-fundo">
      {}
      <div className="sticky top-0 z-30 flex h-14 items-center gap-3 border-b border-borda bg-fundo px-4 md:hidden">
        <button
          onClick={() => setMenuOpen(true)}
          aria-label="abrir menu"
          className="-ml-1.5 rounded-lg p-1.5 text-fraco hover:bg-realce"
        >
          <Menu size={18} strokeWidth={1.75} />
        </button>
        <span className="text-[13px] font-semibold tracking-[-0.01em]">
          painel de jogos
        </span>
        <ConnectionDot connection={connection} className="ml-auto" />
      </div>

      {}
      {menuOpen && (
        <button
          aria-label="fechar menu"
          onClick={() => setMenuOpen(false)}
          className="fixed inset-0 z-40 bg-black/20 md:hidden"
        />
      )}

      <aside
        className={[
          "fixed inset-y-0 left-0 z-50 flex w-[244px] flex-col border-r border-borda bg-fundo",
          "transition-transform duration-200 md:translate-x-0",
          menuOpen ? "translate-x-0" : "-translate-x-full",
        ].join(" ")}
      >
        <div className="flex h-14 shrink-0 items-center justify-between px-5">
          <div className="flex items-center gap-2">
            <span className="text-[13.5px] font-semibold tracking-[-0.01em]">
              painel de jogos
            </span>
            <ConnectionDot connection={connection} />
          </div>
          <button
            onClick={() => setMenuOpen(false)}
            aria-label="fechar menu"
            className="rounded-lg p-1 text-fraco hover:bg-realce md:hidden"
          >
            <X size={16} strokeWidth={1.75} />
          </button>
        </div>

        <nav className="flex flex-1 flex-col gap-0.5 px-3">
          {navItems.map(({ to, label, Icon }) => (
            <NavLink
              key={to}
              to={to}
              end={to === "/"}
              onClick={() => setMenuOpen(false)}
              className={({ isActive }) =>
                [
                  "flex h-9 items-center gap-2.5 rounded-lg px-2.5 text-[13px] transition-colors",
                  isActive
                    ? "bg-realce font-medium text-tinta"
                    : "text-fraco hover:bg-realce hover:text-tinta",
                ].join(" ")
              }
            >
              <Icon size={16} strokeWidth={1.75} />
              {label}
            </NavLink>
          ))}
        </nav>

        <div className="shrink-0 space-y-3 px-5 pb-5">
          {system && <MachineSummary system={system} />}
          <button
            onClick={async () => {
              await api.signOut();
              onSignOut();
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

function MachineSummary({ system }: { system: SystemInfo }) {
  const used = system.host_ram_total_mb - system.host_ram_free_mb;
  const hasRam = system.host_ram_total_mb > 0;
  return (
    <div className="space-y-2 border-t border-borda pt-4">
      <div className="flex items-baseline justify-between text-[11.5px]">
        <span className="text-tenue">RAM da máquina</span>
        <span className="text-fraco tabular-nums">
          {hasRam ? `${gb(used)} / ${gb(system.host_ram_total_mb)}` : "—"}
        </span>
      </div>
      {hasRam && <Bar fraction={used / Math.max(1, system.host_ram_total_mb)} />}
      <p className="text-[11.5px] text-tenue">
        {system.servers_running} de {system.servers_total} no ar
        {system.players_online > 0 &&
          ` · ${system.players_online} jogando`}
      </p>
      <p className="text-[11.5px] text-tenue tabular-nums">
        controlador: {system.controller_rss_mb.toFixed(0)} MB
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
  return (
    <span
      title={live ? "ao vivo" : "sem conexão com o controlador"}
      className={[
        "size-1.5 shrink-0 rounded-full",
        live ? "bg-noar" : "bg-espera pulsando",
        className,
      ].join(" ")}
    />
  );
}
