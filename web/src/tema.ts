export type Tema = "auto" | "claro" | "escuro";

const KEY = "painel-tema";

export function currentTema(): Tema {
  try {
    const saved = localStorage.getItem(KEY);
    if (saved === "claro" || saved === "escuro") return saved;
  } catch {
    return "auto";
  }
  return "auto";
}

export function applyTema(tema: Tema) {
  const root = document.documentElement;
  if (tema === "auto") delete root.dataset.tema;
  else root.dataset.tema = tema;
  const dark =
    tema === "escuro" ||
    (tema === "auto" && window.matchMedia("(prefers-color-scheme: dark)").matches);
  for (const meta of document.querySelectorAll('meta[name="theme-color"]')) {
    meta.remove();
  }
  const meta = document.createElement("meta");
  meta.name = "theme-color";
  meta.content = dark ? "#0a0a0a" : "#fbfbfa";
  document.head.appendChild(meta);
}

export function setTema(tema: Tema) {
  try {
    if (tema === "auto") localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, tema);
  } catch {
    // sem localStorage vale só nesta aba
  }
  applyTema(tema);
}
