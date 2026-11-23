import type { ButtonHTMLAttributes, ReactNode } from "react";
import type { ServerState } from "../api";

function cx(...cs: (string | false | undefined)[]) {
  return cs.filter(Boolean).join(" ");
}

type ButtonVariant = "primary" | "secondary";

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  icon?: ReactNode;
  loading?: boolean;
}

export function Button({
  variant = "secondary",
  icon,
  loading,
  children,
  className,
  disabled,
  ...rest
}: ButtonProps) {
  const base =
    "inline-flex h-9 items-center justify-center gap-1.5 rounded-lg px-3.5 " +
    "text-[13px] font-medium whitespace-nowrap transition-colors " +
    "disabled:cursor-not-allowed";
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
      className={cx(base, styles[variant], className)}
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
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cx(
        "rounded-card border border-borda bg-superficie",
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
}: {
  state: ServerState;
  action?: string;
  size?: "normal" | "large";
}) {
  const transient = state === "starting" || state === "stopping";
  const text =
    action === "preparing" ? "baixando image" : (labels[state] ?? state);
  return (
    <span
      className={cx(
        "inline-flex items-center gap-2 font-medium",
        textColors[state],
        size === "large" ? "text-[15px]" : "text-[13px]",
      )}
    >
      <span
        className={cx(
          "rounded-full",
          dotColors[state],
          size === "large" ? "size-2.5" : "size-2",
          transient && "pulsando",
        )}
      />
      {text}
    </span>
  );
}

export function Label({ children }: { children: ReactNode }) {
  return (
    <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
      {children}
    </span>
  );
}

export function TemplateField({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <Label>{label}</Label>
      <div className="truncate text-[13px] text-tinta">{children}</div>
    </div>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return (
    <p className="px-1 py-8 text-center text-[13px] text-tenue">{children}</p>
  );
}

export function PageTitle({
  title,
  subtitle,
  actions,
}: {
  title: string;
  subtitle?: string;
  actions?: ReactNode;
}) {
  return (
    <header className="mb-7 flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-[22px] font-semibold tracking-[-0.01em] text-tinta">
          {title}
        </h1>
        {subtitle && (
          <p className="mt-1 text-[13px] text-fraco">{subtitle}</p>
        )}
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
        className="h-full rounded-full bg-fraco transition-[width] duration-500"
        style={{ width: `${pct}%` }}
      />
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
      <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
        {label}
      </span>
      <input
        {...rest}
        className={cx(
          "mt-1.5 h-9 w-full rounded-lg border bg-superficie px-3 text-[13.5px] text-tinta placeholder:text-tenue",
          error ? "border-alerta" : "border-borda",
          className,
        )}
      />
      {help && !error && (
        <span className="mt-1 block text-[12px] text-tenue">{help}</span>
      )}
      {error && <span className="mt-1 block text-[12px] text-alerta">{error}</span>}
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
      <span className="text-[11px] font-medium tracking-wide text-tenue uppercase">
        {label}
      </span>
      <select
        {...rest}
        className={cx(
          "mt-1.5 h-9 w-full rounded-lg border border-borda bg-superficie px-2.5 text-[13.5px] text-tinta",
          className,
        )}
      >
        {options.map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
      {help && <span className="mt-1 block text-[12px] text-tenue">{help}</span>}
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
        <p className="text-[13px] font-medium text-tinta">{label}</p>
        {description && <p className="text-[12.5px] text-fraco">{description}</p>}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={on}
        aria-label={label}
        disabled={disabled}
        onClick={() => onChange(!on)}
        className={cx(
          "relative h-5 w-9 shrink-0 rounded-full transition-colors disabled:opacity-40",
          on ? "bg-contraste" : "bg-borda-forte",
        )}
      >
        <span
          className={cx(
            "absolute top-0.5 size-4 rounded-full bg-superficie transition-[left]",
            on ? "left-[1.125rem]" : "left-0.5",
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
        "rounded-lg border px-3 py-2 text-[12.5px]",
        tone === "warning"
          ? "border-espera/40 bg-elevada text-espera"
          : "border-borda bg-elevada text-fraco",
      )}
    >
      {children}
    </p>
  );
}

export function Badge({ children }: { children: ReactNode }) {
  return (
    <span className="rounded-md border border-borda px-1.5 py-0.5 text-[10.5px] font-medium tracking-wide text-tenue uppercase">
      {children}
    </span>
  );
}
