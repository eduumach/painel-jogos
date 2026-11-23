import { devSet, type DevSet } from "./worst";

const sets: { key: DevSet | "real"; label: string }[] = [
  { key: "real", label: "Dados reais" },
  { key: "worst", label: "Pior caso" },
  { key: "empty", label: "Vazio" },
  { key: "one", label: "Um" },
];

export function DevDataSwitch() {
  const current = devSet() ?? "real";
  return (
    <div
      style={{ fontFamily: "system-ui, sans-serif" }}
      className="fixed bottom-3 left-1/2 z-90 flex -translate-x-1/2 gap-0.5 rounded-full bg-neutral-200 p-0.5 text-[11px] shadow-sm dark:bg-neutral-800"
    >
      {sets.map(({ key, label }) => {
        const url = key === "real" ? "?" : `?data=${key}`;
        return (
          <a
            key={key}
            href={url}
            className={[
              "rounded-full px-2.5 py-1 text-neutral-700 dark:text-neutral-200",
              current === key ? "bg-white shadow-sm dark:bg-neutral-600" : "",
            ].join(" ")}
          >
            {label}
          </a>
        );
      })}
    </div>
  );
}
