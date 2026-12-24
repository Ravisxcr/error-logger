import { cx } from "./ui";

type Style = { label: string; bg: string; fg: string };

const W = "#ffffff";

/** Known Sentry platform ids (https://docs.sentry.io/platforms/) -> tile style. */
const PLATFORMS: Record<string, Style> = {
  python: { label: "Py", bg: "#3776ab", fg: "#ffd43b" },
  javascript: { label: "JS", bg: "#f0db4f", fg: "#323330" },
  typescript: { label: "TS", bg: "#3178c6", fg: W },
  node: { label: "N", bg: "#3c873a", fg: W },
  go: { label: "Go", bg: "#00add8", fg: W },
  ruby: { label: "Rb", bg: "#cc342d", fg: W },
  php: { label: "P", bg: "#777bb3", fg: W },
  java: { label: "J", bg: "#e76f00", fg: W },
  kotlin: { label: "Kt", bg: "#7f52ff", fg: W },
  groovy: { label: "Gr", bg: "#4298b8", fg: W },
  scala: { label: "Sc", bg: "#dc322f", fg: W },
  clojure: { label: "Cj", bg: "#5881d8", fg: "#8fd14f" },
  csharp: { label: "C#", bg: "#68217a", fg: W },
  dotnet: { label: ".N", bg: "#512bd4", fg: W },
  fsharp: { label: "F#", bg: "#378bba", fg: W },
  rust: { label: "Rs", bg: "#3b2a20", fg: "#f4a37f" },
  cocoa: { label: "Sw", bg: "#f05138", fg: W },
  swift: { label: "Sw", bg: "#f05138", fg: W },
  objc: { label: "Oc", bg: "#438eff", fg: W },
  apple: { label: "Ap", bg: "#555555", fg: W },
  native: { label: "C", bg: "#5c6bc0", fg: W },
  c: { label: "C", bg: "#5c6bc0", fg: W },
  cpp: { label: "C+", bg: "#00599c", fg: W },
  powershell: { label: "PS", bg: "#012456", fg: "#e8e8e8" },
  bash: { label: "$_", bg: "#2b2f33", fg: "#7ee787" },
  shell: { label: "$_", bg: "#2b2f33", fg: "#7ee787" },
  perl: { label: "Pl", bg: "#39457e", fg: W },
  lua: { label: "Lu", bg: "#000080", fg: W },
  r: { label: "R", bg: "#276dc3", fg: W },
  julia: { label: "Jl", bg: "#9558b2", fg: W },
  elixir: { label: "Ex", bg: "#4b275f", fg: "#d1b3e6" },
  erlang: { label: "Er", bg: "#a90533", fg: W },
  haskell: { label: "Hs", bg: "#5e5086", fg: W },
  ocaml: { label: "OC", bg: "#ec6813", fg: W },
  dart: { label: "Da", bg: "#0175c2", fg: W },
  flutter: { label: "Fl", bg: "#02569b", fg: "#54c5f8" },
  android: { label: "An", bg: "#3ddc84", fg: "#073042" },
  unity: { label: "Un", bg: "#222c37", fg: W },
  unreal: { label: "Ue", bg: "#0e1128", fg: W },
  godot: { label: "Gd", bg: "#478cbf", fg: W },
  electron: { label: "El", bg: "#2f3241", fg: "#9feaf9" },
  "react-native": { label: "RN", bg: "#20232a", fg: "#61dafb" },
  react: { label: "Re", bg: "#20232a", fg: "#61dafb" },
  vue: { label: "Vu", bg: "#42b883", fg: "#35495e" },
  angular: { label: "Ng", bg: "#dd0031", fg: W },
  svelte: { label: "Sv", bg: "#ff3e00", fg: W },
  nextjs: { label: "Nx", bg: "#000000", fg: W },
  deno: { label: "De", bg: "#000000", fg: "#70ffaf" },
  bun: { label: "Bn", bg: "#fbf0df", fg: "#14151a" },
  cfml: { label: "CF", bg: "#2e75b6", fg: W },
  zig: { label: "Zg", bg: "#f7a41d", fg: "#1a1a1a" },
  nim: { label: "Nm", bg: "#ffe953", fg: "#2a2a2a" },
  crystal: { label: "Cr", bg: "#1a1a1a", fg: W },
  other: { label: "•", bg: "#6b7280", fg: W },
};

function lookup(platform: string): Style | undefined {
  const key = platform.toLowerCase().trim();
  if (PLATFORMS[key]) return PLATFORMS[key];
  // Framework variants like "python-django", "javascript.react", "node-express":
  // try the full segments, then the leading language segment.
  const parts = key.split(/[-._:/\s]+/).filter(Boolean);
  for (let n = parts.length - 1; n >= 1; n--) {
    const joined = parts.slice(0, n).join("-");
    if (PLATFORMS[joined]) return PLATFORMS[joined];
  }
  return parts.length ? PLATFORMS[parts[0]] : undefined;
}

/** Deterministic tile for platforms we have no brand style for: initials + hashed hue. */
function generated(platform: string): Style {
  const name = platform.trim();
  let hash = 0;
  for (let i = 0; i < name.length; i++) hash = (hash * 31 + name.charCodeAt(i)) >>> 0;
  const words = name.split(/[-._:/\s]+/).filter(Boolean);
  const label =
    words.length > 1
      ? (words[0][0] + words[1][0]).toUpperCase()
      : name.slice(0, 2).replace(/^./, (c) => c.toUpperCase());
  return { label, bg: `hsl(${hash % 360} 45% 38%)`, fg: W };
}

/** A small colored tile standing in for an SDK platform's logo. */
export function PlatformIcon({ platform, className }: { platform?: string; className?: string }) {
  const name = (platform ?? "").trim();
  const p = name ? (lookup(name) ?? generated(name)) : undefined;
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
