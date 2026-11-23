import type { ButtonHTMLAttributes, ReactNode } from "react";
import type { ServerState } from "../api";

function cx(...cs: (string | false | undefined)[]) {
  return cs.filter(Boolean).join(" ");
}

type ButtonVariant = "primary" | "secondary";
type ButtonSize = "md" | "sm";

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  icon?: ReactNode;
  loading?: boolean;
}

export function Button({
  variant = "secondary",
  size = "md",
  icon,
  loading,
  children,
  className,
  disabled,
  ...rest
}: ButtonProps) {
  const base =
    "inline-flex items-center justify-center gap-1.5 rounded-lg font-medium " +
    "whitespace-nowrap transition-[transform,background-color,border-color,color,opacity] " +
    "duration-150 ease-[var(--ease-out)] active:scale-[0.98] " +
    "disabled:cursor-not-allowed disabled:active:scale-100";
  const sizes: Record<ButtonSize, string> = {
    md: "h-9 px-3.5 text-sm",
    sm: "h-8 px-2.5 text-meta",
  };
  const styles: Record<ButtonVariant, string> = {
    primary:
      "bg-contraste text-contraste-tinta hover:opacity-85 active:opacity-75 " +
      "disabled:border disabled:border-borda disabled:bg-transparent disabled:text-tenue",
    secondary:
      "border border-borda text-tinta hover:bg-realce active:bg-elevada " +
      "disabled:text-tenue disabled:opacity-60",
  };
  return (
    <button
      {...rest}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={cx(base, sizes[size], styles[variant], className)}
    >
      {loading ? <Spinner /> : icon}
      {children}
    </button>
  );
}

function Spinner() {
  return (
    <span
      aria-hidden
      className="size-3.5 animate-spin rounded-full border-[1.5px] border-current border-t-transparent"
    />
  );
}

export function Card({
  children,
  className,
  id,
}: {
  children: ReactNode;
  className?: string;
  id?: string;
}) {
  return (
    <div
      id={id}
      className={cx(
        "rounded-card border border-borda bg-superficie shadow-card",
        className,
      )}
    >
      {children}
    </div>
  );
}

const labels: Record<ServerState, string> = {
  running: "no ar",
  stopped: "dormindo",
  starting: "subindo",
  stopping: "parando",
};

const dotColors: Record<ServerState, string> = {
  running: "bg-noar",
  stopped: "bg-dormindo",
  starting: "bg-espera",
  stopping: "bg-espera",
};

const actionLabels: Record<string, string> = {
  preparing: "baixando a imagem",
  applying: "aplicando mods",
};

const textColors: Record<ServerState, string> = {
  running: "text-noar",
  stopped: "text-fraco",
  starting: "text-espera",
  stopping: "text-espera",
};

export function AppState({
  state,
  action,
  size = "normal",
  announce,
}: {
  state: ServerState;
  action?: string;
  size?: "normal" | "large";
  announce?: boolean;
}) {
  const busy = action === "applying" || action === "preparing";
  const tone = busy ? "starting" : state;
  const transient = busy || state === "starting" || state === "stopping";
  const text = actionLabels[action ?? ""] ?? (labels[state] ?? state);
  return (
    <span
      role={announce ? "status" : undefined}
      className={cx(
        "inline-flex items-center gap-2 font-medium transition-colors duration-300",
        textColors[tone],
        size === "large" ? "text-lg" : "text-sm",
      )}
    >
      <span
        key={`${tone}-${busy}`}
        className={cx(
          "rounded-full transition-colors duration-300",
          dotColors[tone],
          size === "large" ? "size-2.5" : "size-2",
          transient && "pulsando",
          state === "stopped" && !busy && "respirando",
          state === "running" && "acordou",
        )}
      />
      {text}
    </span>
  );
}

export function Label({
  children,
  as = "span",
}: {
  children: ReactNode;
  as?: "span" | "h2";
}) {
  const className =
    "text-micro font-medium tracking-wide text-tenue uppercase";
  if (as === "h2") return <h2 className={className}>{children}</h2>;
  return <span className={className}>{children}</span>;
}

export function TemplateField({
  label,
  children,
  title,
}: {
  label: string;
  children: ReactNode;
  title?: string;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <Label>{label}</Label>
      <div className="truncate text-sm text-tinta tabular-nums" title={title}>
        {children}
      </div>
    </div>
  );
}

export function Empty({
  children,
  hint,
}: {
  children: ReactNode;
  hint?: ReactNode;
}) {
  return (
    <div className="px-1 py-8 text-center">
      <p className="text-sm text-fraco">{children}</p>
      {hint && (
        <p className="mx-auto mt-1 max-w-[46ch] text-meta text-tenue">{hint}</p>
      )}
    </div>
  );
}

export function PageTitle({
  title,
  subtitle,
  actions,
}: {
  title: string;
  subtitle?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <header className="mb-7 flex flex-wrap items-end justify-between gap-4">
      <div className="min-w-0">
        <h1 className="text-title font-semibold text-tinta">{title}</h1>
        {subtitle && <p className="mt-1.5 text-sm text-fraco">{subtitle}</p>}
      </div>
      {actions}
    </header>
  );
}

export function Bar({ fraction }: { fraction: number }) {
  const pct = Math.min(100, Math.max(0, fraction * 100));
  return (
    <div className="h-1 w-full overflow-hidden rounded-full bg-borda">
      <div
        className="h-full origin-left rounded-full bg-fraco transition-transform duration-500 ease-[var(--ease-out)]"
        style={{ transform: `scaleX(${pct / 100})` }}
      />
    </div>
  );
}

export function Progress({ label }: { label: string }) {
  return (
    <div role="status" className="flex items-center gap-2.5">
      <span className="relative h-1 w-full max-w-[12rem] overflow-hidden rounded-full bg-borda">
        <span className="correndo absolute inset-y-0 left-0 w-1/5 rounded-full bg-fraco" />
      </span>
      <span className="text-meta text-fraco tabular-nums">{label}</span>
    </div>
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <span className={cx("esqueleto block rounded-md", className)} />;
}

export function CardsSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div aria-busy="true" aria-label="carregando" className="grid gap-4">
      {Array.from({ length: rows }, (_, i) => (
        <Card key={i} className="p-5">
          <div className="flex items-start justify-between gap-4">
            <div className="w-full max-w-[14rem] space-y-2">
              <Skeleton className="h-4 w-2/3" />
              <Skeleton className="h-3 w-full" />
            </div>
            <Skeleton className="h-3 w-20" />
          </div>
          <div className="mt-6 flex gap-8">
            {Array.from({ length: 3 }, (_, k) => (
              <div key={k} className="w-20 space-y-2">
                <Skeleton className="h-2.5 w-full" />
                <Skeleton className="h-3 w-2/3" />
              </div>
            ))}
          </div>
          <div className="mt-6 flex gap-2">
            <Skeleton className="h-9 w-24 rounded-lg" />
            <Skeleton className="h-9 w-24 rounded-lg" />
          </div>
        </Card>
      ))}
    </div>
  );
}

export function ListSkeleton({ rows = 4 }: { rows?: number }) {
  return (
    <div aria-busy="true" aria-label="carregando" className="space-y-3">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex items-center justify-between gap-4">
          <Skeleton className="h-3 w-40" />
          <Skeleton className="h-3 w-16" />
        </div>
      ))}
    </div>
  );
}

export function TextField({
  label,
  help,
  error,
  className,
  ...rest
}: React.InputHTMLAttributes<HTMLInputElement> & {
  label: string;
  help?: string;
  error?: string;
}) {
  return (
    <label className="block">
      <span className="text-micro font-medium tracking-wide text-tenue uppercase">
        {label}
      </span>
      <input
        {...rest}
        aria-invalid={error ? true : undefined}
        className={cx(
          "mt-1.5 h-9 w-full rounded-lg border bg-superficie px-3 text-base text-tinta",
          "transition-colors duration-150 placeholder:text-tenue",
          error ? "border-alerta" : "border-borda hover:border-borda-forte",
          className,
        )}
      />
      {help && !error && (
        <span className="mt-1 block text-meta text-tenue">{help}</span>
      )}
      {error && (
        <span role="alert" className="mt-1 block text-meta text-alerta">
          {error}
        </span>
      )}
    </label>
  );
}

export function Select({
  label,
  help,
  options,
  className,
  ...rest
}: React.SelectHTMLAttributes<HTMLSelectElement> & {
  label: string;
  help?: string;
  options: string[];
}) {
  return (
    <label className="block">
      <span className="text-micro font-medium tracking-wide text-tenue uppercase">
        {label}
      </span>
      <select
        {...rest}
        className={cx(
          "mt-1.5 h-9 w-full rounded-lg border border-borda bg-superficie px-2.5 text-base text-tinta",
          "transition-colors duration-150 hover:border-borda-forte",
          className,
        )}
      >
        {options.map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
      {help && <span className="mt-1 block text-meta text-tenue">{help}</span>}
    </label>
  );
}

export function Toggle({
  on,
  onChange,
  label,
  description,
  disabled,
}: {
  on: boolean;
  onChange: (v: boolean) => void;
  label: string;
  description?: string;
  disabled?: boolean;
}) {
  return (
    <div className="flex items-center justify-between gap-4">
      <div className="min-w-0">
        <p className="text-sm font-medium text-tinta">{label}</p>
        {description && (
          <p className="max-w-[62ch] text-meta text-fraco">{description}</p>
        )}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={on}
        aria-label={label}
        disabled={disabled}
        onClick={() => onChange(!on)}
        className={cx(
          "relative h-5 w-9 shrink-0 rounded-full transition-colors duration-200",
          "before:absolute before:-inset-2.5 before:content-[''] disabled:opacity-40",
          on ? "bg-contraste" : "bg-borda-forte",
        )}
      >
        <span
          className={cx(
            "absolute top-0.5 left-0.5 size-4 rounded-full bg-superficie",
            "transition-transform duration-200 ease-[var(--ease-out)]",
            on ? "translate-x-4" : "translate-x-0",
          )}
        />
      </button>
    </div>
  );
}

export function Notice({
  tone = "neutral",
  children,
}: {
  tone?: "neutral" | "warning";
  children: ReactNode;
}) {
  return (
    <p
      className={cx(
        "rounded-lg border px-3 py-2 text-meta",
        tone === "warning"
          ? "border-espera/40 bg-elevada text-espera"
          : "border-borda bg-elevada text-fraco",
      )}
    >
      {children}
    </p>
  );
}

export function ErrorText({ children }: { children: ReactNode }) {
  return (
    <p role="alert" className="text-meta text-alerta">
      {children}
    </p>
  );
}

export function Badge({ children }: { children: ReactNode }) {
  return (
    <span className="shrink-0 rounded-md border border-borda px-1.5 py-0.5 text-micro font-medium tracking-wide text-tenue uppercase">
      {children}
    </span>
  );
}
