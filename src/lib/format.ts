import type { Frame } from "./types";

const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: "auto", style: "narrow" });
const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["year", 31_536_000],
  ["month", 2_592_000],
  ["week", 604_800],
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
  ["second", 1],
];

export function relativeTime(date: string | number | Date, now = Date.now()): string {
  const seconds = Math.round((new Date(date).getTime() - now) / 1000);
  if (Math.abs(seconds) < 5) return "just now";
  for (const [unit, size] of UNITS) {
    if (Math.abs(seconds) >= size || unit === "second") {
      return rtf.format(Math.round(seconds / size), unit);
    }
  }
  return "";
}

const dtf = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "medium" });
export const absoluteTime = (date: string | number | Date) => dtf.format(new Date(date));

const tf = new Intl.DateTimeFormat(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
export const clockTime = (date: Date) => tf.format(date);

export function plural(n: number, word: string) {
  return `${n.toLocaleString()} ${word}${n === 1 ? "" : "s"}`;
}

export function bytes(n: number): string {
  if (n < 1024) return `${n} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let v = n / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v < 10 ? 1 : 0)} ${units[i]}`;
}

export const compact = (n: number) =>
  new Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 }).format(n);

/** Parses Sentry timestamps: float seconds or an ISO string. */
export function parseTimestamp(ts: number | string | undefined): Date | null {
  if (ts === undefined || ts === null || ts === "") return null;
  const d = typeof ts === "number" ? new Date(ts * 1000) : new Date(ts);
  return Number.isNaN(d.getTime()) ? null : d;
}

export function stringify(value: unknown): string {
  if (typeof value === "string") return value;
  if (value === null || value === undefined) return "null";
  return JSON.stringify(value, null, 2);
}

const EXT_LANG: Record<string, string> = {
  py: "python", pyw: "python",
  js: "javascript", mjs: "javascript", cjs: "javascript", jsx: "jsx",
  ts: "typescript", mts: "typescript", cts: "typescript", tsx: "tsx",
  go: "go", rs: "rust", kt: "kotlin", kts: "kotlin", swift: "swift",
  c: "cpp", h: "cpp", cc: "cpp", cpp: "cpp", hpp: "cpp", cxx: "cpp",
  json: "json", yaml: "yaml", yml: "yaml", sql: "sql",
};
const PLATFORM_LANG: Record<string, string> = {
  python: "python", node: "javascript", javascript: "javascript", go: "go", golang: "go",
  rust: "rust", kotlin: "kotlin", swift: "swift", cocoa: "swift", native: "cpp",
};

export function frameLanguage(frame: Frame, platform?: string): string {
  const file = frame.filename || frame.abs_path || "";
  const ext = file.split(/[?#]/)[0].split(".").pop()?.toLowerCase() ?? "";
  return EXT_LANG[ext] ?? PLATFORM_LANG[(platform ?? "").toLowerCase()] ?? "plain";
}

export function frameLocation(frame: Frame): string {
  const file = frame.filename || frame.abs_path || frame.module || "";
  if (!frame.lineno) return file;
  return `${file}:${frame.lineno}${frame.colno ? `:${frame.colno}` : ""}`;
}

/** "CPython 3.12.3" style summary of a context group (os, runtime, browser). */
export function contextSummary(contexts: Record<string, unknown> | undefined, key: string): string {
  const ctx = contexts?.[key];
  if (!ctx || typeof ctx !== "object") return "";
  const c = ctx as Record<string, unknown>;
  const name = String(c.name ?? c.family ?? "");
  if (!name) return "";
  const version = c.version ? String(c.version) : "";
  if (!version) return name;
  return version.toLowerCase().startsWith(name.toLowerCase()) ? version : `${name} ${version}`;
}

/** The DSN an SDK should use to report to this server. */
export function dsnFor(projectId: string | number = 1): string {
  if (typeof window === "undefined") return `http://public@localhost:9000/${projectId}`;
  const { protocol, host } = window.location;
  return `${protocol}//public@${host}/${projectId}`;
}
