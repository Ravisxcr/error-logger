"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import clsx from "clsx";
import { Check, Copy } from "lucide-react";
import { absoluteTime, relativeTime } from "@/lib/format";

export { clsx as cx };

type ButtonProps = React.ComponentProps<"button"> & {
  variant?: "default" | "ghost" | "danger" | "primary";
  size?: "xs" | "sm" | "md" | "icon";
};

export function Button({ variant = "default", size = "md", className, ...props }: ButtonProps) {
  return (
    <button
      type="button"
      {...props}
      className={clsx(
        "inline-flex items-center justify-center gap-1.5 rounded-md font-medium whitespace-nowrap transition-colors",
        "focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-accent disabled:pointer-events-none disabled:opacity-45",
        size === "xs" && "h-6 px-2 text-xs",
        size === "sm" && "h-7 px-2.5 text-xs",
        size === "md" && "h-8 px-3 text-sm",
        size === "icon" && "size-7",
        variant === "default" && "border border-border bg-surface text-fg-2 shadow-[0_1px_2px_rgb(43_34_51/0.06)] hover:border-border-strong",
        variant === "ghost" && "text-muted hover:bg-surface-3 hover:text-fg",
        variant === "danger" && "bg-[#e03e2f] text-white shadow-sm hover:bg-[#c7352a]",
        variant === "primary" && "bg-accent text-accent-fg shadow-sm hover:bg-accent-hover",
        className,
      )}
    />
  );
}

/** Bordered panel, optionally with a tinted header bar. */
export function Panel({
  icon,
  title,
  actions,
  className,
  bodyClassName,
  children,
}: {
  icon?: React.ReactNode;
  title?: React.ReactNode;
  actions?: React.ReactNode;
  className?: string;
  bodyClassName?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={clsx("overflow-hidden rounded-lg border border-border bg-surface shadow-[0_1px_2px_rgb(43_34_51/0.04)]", className)}>
      {(title || actions) && (
        <div className="flex min-h-10 items-center gap-2 border-b border-border bg-surface-2 px-4 py-2 text-xs font-semibold tracking-wide text-muted uppercase">
          {icon && <span className="flex text-muted [&>svg]:size-3.5">{icon}</span>}
          {title}
          {actions && <div className="ml-auto flex items-center gap-1.5 normal-case">{actions}</div>}
        </div>
      )}
      <div className={bodyClassName}>{children}</div>
    </div>
  );
}

export const LEVEL_STYLES: Record<string, { dot: string; text: string; bar: string; soft: string }> = {
  fatal: { dot: "bg-[#c43058]", text: "text-[#c43058] dark:text-[#f0758f]", bar: "bg-[#c43058]", soft: "bg-[#c43058]/12" },
  error: { dot: "bg-[#e03e2f]", text: "text-[#d0382a] dark:text-[#f37a6e]", bar: "bg-[#e03e2f]", soft: "bg-[#e03e2f]/10" },
  warning: { dot: "bg-[#f5b000]", text: "text-[#a86e00] dark:text-[#f8c94a]", bar: "bg-[#f5b000]", soft: "bg-[#f5b000]/14" },
  info: { dot: "bg-[#3d74db]", text: "text-[#2f62c4] dark:text-[#80a8f0]", bar: "bg-[#3d74db]", soft: "bg-[#3d74db]/12" },
  debug: { dot: "bg-[#9386a0]", text: "text-muted", bar: "bg-[#9386a0]", soft: "bg-[#9386a0]/14" },
};
export const LEVELS = ["fatal", "error", "warning", "info", "debug"] as const;
export const levelStyle = (level: string) => LEVEL_STYLES[level] ?? LEVEL_STYLES.debug;

export function LevelBadge({ level, className }: { level: string; className?: string }) {
  const s = levelStyle(level);
  return (
    <span className={clsx("inline-flex items-center gap-1.5 text-xs font-semibold capitalize", s.text, className)}>
      <span className={clsx("h-3 w-1 rounded-full", s.dot)} />
      {level}
    </span>
  );
}

export function Tag({ children, className, title }: { children: React.ReactNode; className?: string; title?: string }) {
  return (
    <span
      title={title}
      className={clsx(
        "inline-flex max-w-full items-center gap-1 truncate rounded-full border border-border bg-surface px-2 py-px text-xs text-fg-2",
        className,
      )}
    >
      {children}
    </span>
  );
}

/** Small vertical-bar chart, like the "Graph" column of an issue stream. */
export function Sparkline({ data, className, label }: { data: number[]; className?: string; label?: string }) {
  const max = Math.max(1, ...data);
  return (
    <div
      className={clsx("flex h-6 items-end gap-px", className)}
      role="img"
      aria-label={label ?? `${data.reduce((a, b) => a + b, 0)} events in the last 24 hours`}
      title={label ?? `${data.reduce((a, b) => a + b, 0)} events in the last 24 hours`}
    >
      {data.map((n, i) => (
        <div
          key={i}
          className={clsx("flex-1 rounded-[1px]", n ? "bg-accent/70" : "bg-border")}
          style={{ height: n ? `${Math.max(15, (n / max) * 100)}%` : "2px" }}
        />
      ))}
    </div>
  );
}

export function Checkbox({
  checked,
  indeterminate,
  onChange,
  label,
}: {
  checked: boolean;
  indeterminate?: boolean;
  onChange: (checked: boolean) => void;
  label: string;
}) {
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (ref.current) ref.current.indeterminate = !!indeterminate;
  }, [indeterminate]);
  return (
    <input
      ref={ref}
      type="checkbox"
      aria-label={label}
      checked={checked}
      onChange={(e) => onChange(e.target.checked)}
      onClick={(e) => e.stopPropagation()}
      className="size-4 cursor-pointer rounded accent-[var(--accent)]"
    />
  );
}

export function EmptyState({ icon, title, children }: { icon: React.ReactNode; title: string; children?: React.ReactNode }) {
  return (
    <div className="flex flex-col items-center px-6 py-14 text-center">
      <div className="mb-4 flex size-12 items-center justify-center rounded-full bg-accent-soft text-accent">{icon}</div>
      <h2 className="text-base font-semibold">{title}</h2>
      {children && <div className="mt-1.5 max-w-xl text-sm text-muted">{children}</div>}
    </div>
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={clsx("animate-pulse rounded bg-surface-3", className)} />;
}

export function Kbd({ children }: { children: React.ReactNode }) {
  return <kbd className="rounded border border-border bg-surface-2 px-1.5 py-px font-mono text-[10px] text-muted">{children}</kbd>;
}

/** A labelled button that copies text produced lazily at click time. */
export function CopyTextButton({ getText, label, className }: { getText: () => string; label: string; className?: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <Button
      size="icon"
      title={copied ? "Copied!" : label}
      aria-label={label}
      className={className}
      onClick={async () => {
        await navigator.clipboard.writeText(getText());
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      }}
    >
      {copied ? <Check className="size-3.5 text-emerald-500" /> : <Copy className="size-3.5" />}
    </Button>
  );
}

export function CopyButton({ text, label = "Copy", className }: { text: string; label?: string; className?: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <Button
      size="icon"
      variant="ghost"
      title={label}
      aria-label={label}
      className={className}
      onClick={async (e) => {
        e.stopPropagation();
        await navigator.clipboard.writeText(text);
        setCopied(true);
        setTimeout(() => setCopied(false), 1200);
      }}
    >
      {copied ? <Check className="size-3.5 text-emerald-500" /> : <Copy className="size-3.5" />}
    </Button>
  );
}

// A shared clock so every relative timestamp re-renders together.
let now = 0;
const listeners = new Set<() => void>();
let interval: ReturnType<typeof setInterval> | undefined;
function subscribe(cb: () => void) {
  listeners.add(cb);
  interval ??= setInterval(() => {
    now = Date.now();
    listeners.forEach((l) => l());
  }, 15_000);
  return () => {
    listeners.delete(cb);
    if (listeners.size === 0) {
      clearInterval(interval);
      interval = undefined;
    }
  };
}
function getNow() {
  if (!now) now = Date.now();
  return now;
}

export function RelativeTime({ date, className }: { date: string; className?: string }) {
  const current = useSyncExternalStore(subscribe, getNow, () => 0);
  const ref = Math.max(current, new Date(date).getTime());
  return (
    <time dateTime={date} title={absoluteTime(date)} className={className}>
      {current ? relativeTime(date, ref) : ""}
    </time>
  );
}

/** "3 min ago" / "2 days old" style age without the "ago". */
export function Age({ date }: { date: string }) {
  const current = useSyncExternalStore(subscribe, getNow, () => 0);
  if (!current) return null;
  const text = relativeTime(date, Math.max(current, new Date(date).getTime())).replace(/ ago$/, "");
  return (
    <time dateTime={date} title={absoluteTime(date)}>
      {text === "just now" ? "new" : `${text} old`}
    </time>
  );
}
