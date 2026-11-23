// Formatação de tempo e tamanho, em português.

export function duracao(segundos: number): string {
  const s = Math.max(0, Math.floor(segundos));
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  const mr = m % 60;
  if (h < 24) return mr ? `${h}h ${mr}min` : `${h}h`;
  const d = Math.floor(h / 24);
  const hr = h % 24;
  return hr ? `${d}d ${hr}h` : `${d}d`;
}

export function dataHora(unix: number): string {
  return new Date(unix * 1000).toLocaleString("pt-BR", {
    day: "2-digit",
    month: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function hora(unix: number): string {
  return new Date(unix * 1000).toLocaleTimeString("pt-BR", {
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function diaRelativo(unix: number): string {
  const d = new Date(unix * 1000);
  const hoje = new Date();
  const mesmoDia = (a: Date, b: Date) =>
    a.getFullYear() === b.getFullYear() &&
    a.getMonth() === b.getMonth() &&
    a.getDate() === b.getDate();
  if (mesmoDia(d, hoje)) return "hoje";
  const ontem = new Date(hoje.getTime() - 86400000);
  if (mesmoDia(d, ontem)) return "ontem";
  return d.toLocaleDateString("pt-BR", { day: "2-digit", month: "2-digit" });
}

export function gb(mb: number): string {
  return `${(mb / 1024).toFixed(1)} GB`;
}

export function mb(v: number): string {
  if (v >= 1024) return gb(v);
  return `${Math.round(v)} MB`;
}
