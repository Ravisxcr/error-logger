import { cx } from "./ui";

const PLATFORMS: Record<string, { label: string; bg: string; fg: string }> = {
  python: { label: "Py", bg: "#3776ab", fg: "#ffd43b" },
  javascript: { label: "JS", bg: "#f0db4f", fg: "#323330" },
  node: { label: "N", bg: "#3c873a", fg: "#ffffff" },
  go: { label: "Go", bg: "#00add8", fg: "#ffffff" },
  ruby: { label: "Rb", bg: "#cc342d", fg: "#ffffff" },
  php: { label: "P", bg: "#777bb3", fg: "#ffffff" },
  java: { label: "J", bg: "#e76f00", fg: "#ffffff" },
  csharp: { label: "C#", bg: "#68217a", fg: "#ffffff" },
  rust: { label: "Rs", bg: "#3b2a20", fg: "#f4a37f" },
  cocoa: { label: "Sw", bg: "#f05138", fg: "#ffffff" },
  native: { label: "C", bg: "#5c6bc0", fg: "#ffffff" },
};

/** A small colored tile standing in for an SDK platform's logo. */
export function PlatformIcon({ platform, className }: { platform?: string; className?: string }) {
  const p = PLATFORMS[(platform ?? "").toLowerCase()];
  return (
    <span
      title={platform || "unknown platform"}
      className={cx(
        "inline-flex shrink-0 items-center justify-center rounded-[4px] font-mono text-[8px] leading-none font-bold",
        !p && "bg-white/15 text-current",
        className,
      )}
      style={p ? { backgroundColor: p.bg, color: p.fg } : undefined}
    >
      {p ? p.label : "?"}
    </span>
  );
}
