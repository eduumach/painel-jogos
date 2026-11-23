import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Search } from "../icons";
import type { Server } from "../api";
import { AppState } from "./base";

export const openSearchEvent = "painel:abrir-busca";

function plain(v: string) {
  return v
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "");
}

export function Palette({ servers }: { servers: Server[] }) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [index, setIndex] = useState(0);
  const navigate = useNavigate();
  const input = useRef<HTMLInputElement>(null);

  const found = useMemo(() => {
    const q = plain(query.trim());
    if (!q) return servers;
    return servers.filter(
      (s) => plain(s.name).includes(q) || plain(s.id).includes(q),
    );
  }, [servers, query]);

  useEffect(() => {
    const onOpen = () => setOpen(true);
    window.addEventListener(openSearchEvent, onOpen);
    return () => window.removeEventListener(openSearchEvent, onOpen);
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const typing =
        e.target instanceof HTMLElement &&
        ["INPUT", "TEXTAREA", "SELECT"].includes(e.target.tagName);
      if ((e.key === "k" || e.key === "K") && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        setOpen((v) => !v);
        return;
      }
      if (e.key === "/" && !typing && !open) {
        e.preventDefault();
        setOpen(true);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  useEffect(() => {
    if (!open) {
      setQuery("");
      setIndex(0);
      return;
    }
    input.current?.focus();
  }, [open]);

  if (!open) return null;

  const go = (id: string) => {
    setOpen(false);
    navigate(`/server/${id}`);
  };

  return (
    <div
      className="fixed inset-0 z-70 flex items-start justify-center bg-veu px-4 pt-[12vh]"
      onClick={() => setOpen(false)}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="buscar servidor"
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-[32rem] overflow-hidden rounded-card border border-borda bg-superficie shadow-lg"
      >
        <div className="flex items-center gap-2.5 border-b border-borda px-4">
          <Search size={16} strokeWidth={1.75} className="shrink-0 text-tenue" />
          <input
            ref={input}
            value={query}
            placeholder="buscar servidor"
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
            onChange={(e) => {
              setQuery(e.target.value);
              setIndex(0);
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") setOpen(false);
              // O foco não sai da busca: a lista anda de seta, e sem isto o
              // Tab vai parar na página atrás do diálogo.
              if (e.key === "Tab") e.preventDefault();
              if (e.key === "ArrowDown") {
                e.preventDefault();
                setIndex((i) => Math.min(found.length - 1, i + 1));
              }
              if (e.key === "ArrowUp") {
                e.preventDefault();
                setIndex((i) => Math.max(0, i - 1));
              }
              if (e.key === "Enter" && found[index]) go(found[index].id);
            }}
            className="h-12 w-full bg-transparent text-base text-tinta outline-none placeholder:text-tenue"
          />
        </div>

        {found.length === 0 ? (
          <p className="px-4 py-6 text-center text-sm text-tenue">
            nenhum servidor com esse nome
          </p>
        ) : (
          <ul className="max-h-[50vh] overflow-y-auto overscroll-contain py-1.5">
            {found.map((s, i) => (
              <li key={s.id}>
                <button
                  onMouseEnter={() => setIndex(i)}
                  onClick={() => go(s.id)}
                  className={[
                    "flex w-full items-center gap-3 px-4 py-2 text-left",
                    i === index ? "bg-realce" : "",
                  ].join(" ")}
                >
                  <span className="min-w-0 flex-1 truncate text-sm font-medium text-tinta">
                    {s.name}
                  </span>
                  <AppState state={s.state} action={s.action} />
                </button>
              </li>
            ))}
          </ul>
        )}

        <p className="border-t border-borda px-4 py-2 text-micro text-tenue">
          Enter abre · ↑ ↓ navega · Esc fecha
        </p>
      </div>
    </div>
  );
}

export function SearchButton({ className = "" }: { className?: string }) {
  return (
    <button
      onClick={() => window.dispatchEvent(new Event(openSearchEvent))}
      aria-label="buscar servidor"
      className={[
        "flex items-center gap-2 rounded-lg border border-borda px-2.5 text-meta text-tenue",
        "transition-colors hover:border-borda-forte hover:text-fraco",
        className,
      ].join(" ")}
    >
      <Search size={14} strokeWidth={1.75} />
      <span className="hidden sm:inline">buscar</span>
      <kbd className="ml-auto hidden font-sans text-micro text-tenue md:inline">
        ⌘K
      </kbd>
    </button>
  );
}
