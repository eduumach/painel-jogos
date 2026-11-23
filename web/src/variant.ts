export type Ui = "limpo" | "pixel";

const KEY = "painel-ui";

let cached: Ui | null = null;

export function currentUi(): Ui {
  if (cached) return cached;
  const fromUrl = new URLSearchParams(window.location.search).get("ui");
  if (fromUrl === "pixel" || fromUrl === "limpo") {
    cached = fromUrl;
    try {
      localStorage.setItem(KEY, fromUrl);
    } catch {
      cached = fromUrl;
    }
    return cached;
  }
  try {
    const saved = localStorage.getItem(KEY);
    cached = saved === "pixel" ? "pixel" : "limpo";
  } catch {
    cached = "limpo";
  }
  return cached;
}

export function setUi(ui: Ui) {
  try {
    localStorage.setItem(KEY, ui);
  } catch {
    // sem localStorage o jeito escolhido vale só para esta aba, pela URL
  }
  const url = new URL(window.location.href);
  url.searchParams.set("ui", ui);
  window.location.href = url.toString();
}
