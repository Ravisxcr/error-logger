import { contextSummary, frameLanguage, frameLocation, parseTimestamp, stringify } from "./format";
import type { Breadcrumb, Frame, IssueDetail, SentryException } from "./types";

// Renders an issue + one event as Markdown meant to be pasted into an AI assistant:
// the error first, then the stack trace with source context, then the surrounding evidence.

const MAX_BREADCRUMBS = 30;
const MAX_FRAMES_WITH_CONTEXT = 3;
const MAX_VALUE = 2000;

/** A fenced block whose fence is longer than any backtick run inside the content. */
function fence(body: string, lang = ""): string {
  const longest = Math.max(2, ...(body.match(/`+/g) ?? []).map((m) => m.length));
  const ticks = "`".repeat(longest + 1);
  return `${ticks}${lang}\n${body}\n${ticks}`;
}

const inline = (v: unknown) => `\`${stringify(v).replace(/`/g, "'").replace(/\s*\n\s*/g, " ")}\``;

function clip(s: string): string {
  return s.length > MAX_VALUE ? `${s.slice(0, MAX_VALUE)}… [truncated ${s.length - MAX_VALUE} chars]` : s;
}

function bullets(entries: [string, unknown][]): string {
  return entries
    .filter(([, v]) => v !== undefined && v !== null && v !== "")
    .map(([k, v]) => {
      const text = clip(stringify(v));
      return text.includes("\n") ? `- **${k}**:\n${fence(text)}` : `- **${k}**: ${inline(text)}`;
    })
    .join("\n");
}

function pairs(v: Record<string, string> | [string, string][] | undefined): [string, unknown][] {
  if (!v) return [];
  return Array.isArray(v) ? v : Object.entries(v);
}

function frameBlock(frame: Frame, platform: string | undefined, withContext: boolean): string {
  const fn = frame.function || "<anonymous>";
  const app = frame.in_app ? " (in app)" : "";
  let out = `- \`${fn}\` at \`${frameLocation(frame) || "?"}\`${app}`;
  if (withContext && frame.context_line !== undefined) {
    const start = (frame.lineno ?? 0) - (frame.pre_context?.length ?? 0);
    const lines = [
      ...(frame.pre_context ?? []).map((l, i) => ({ n: start + i, l, hit: false })),
      { n: frame.lineno ?? 0, l: frame.context_line, hit: true },
      ...(frame.post_context ?? []).map((l, i) => ({ n: (frame.lineno ?? 0) + 1 + i, l, hit: false })),
    ];
    const code = lines.map(({ n, l, hit }) => `${hit ? ">" : " "} ${frame.lineno ? String(n).padStart(5) + " | " : ""}${l}`).join("\n");
    out += `\n\n${indent(fence(code, frameLanguage(frame, platform)), "  ")}`;
  }
  if (withContext && frame.vars && Object.keys(frame.vars).length) {
    out += `\n\n  Local variables:\n\n${indent(fence(clip(JSON.stringify(frame.vars, null, 2)), "json"), "  ")}`;
  }
  return out;
}

const indent = (s: string, pad: string) => s.replace(/^/gm, pad);

function exceptionSection(exc: SentryException, platform: string | undefined, caption?: string): string {
  const head = `### ${caption ? `${caption}: ` : ""}${exc.type || "Error"}${exc.value ? `: ${exc.value.split("\n")[0]}` : ""}`;
  const parts = [head];
  if (exc.value?.includes("\n")) parts.push(fence(clip(exc.value)));
  const mech = exc.mechanism;
  if (mech) {
    parts.push(
      [mech.type && `mechanism: ${mech.type}`, mech.handled !== undefined && `handled: ${mech.handled ? "yes" : "no"}`]
        .filter(Boolean)
        .join(" · "),
    );
  }
  const frames = exc.stacktrace?.frames ?? [];
  if (frames.length === 0) {
    parts.push("_No stack trace was sent with this exception._");
    return parts.join("\n\n");
  }
  // Newest first, like the UI. Source context only for the first few in-app frames.
  const newest = [...frames].reverse();
  const hasApp = newest.some((f) => f.in_app);
  let withCtx = 0;
  const lines = newest.map((f) => {
    const ctx = (!hasApp || !!f.in_app) && withCtx < MAX_FRAMES_WITH_CONTEXT;
    if (ctx) withCtx++;
    return frameBlock(f, platform, ctx);
  });
  parts.push(`Stack trace (most recent call first):\n\n${lines.join("\n")}`);
  return parts.join("\n\n");
}

function breadcrumbLine(b: Breadcrumb): string {
  const t = parseTimestamp(b.timestamp);
  const time = t ? t.toISOString().slice(11, 23) : "";
  const what = [b.type, b.category].filter(Boolean).join("/");
  const data = b.data && Object.keys(b.data).length ? ` ${JSON.stringify(b.data)}` : "";
  return clip(`${time} [${b.level ?? "info"}] ${what}${b.message ? `: ${b.message}` : ""}${data}`.trim());
}

export function issueToMarkdown(data: IssueDetail): string {
  const { issue, event } = data;
  const out: string[] = [`# ${issue.title}`];

  const meta: [string, unknown][] = [
    ["Issue", issue.shortId],
    ["Project", issue.projectId],
    ["Status", issue.substatus ? `${issue.status} (${issue.substatus})` : issue.status],
    ["Level", issue.level],
    ["Culprit", issue.culprit],
    ["Platform", issue.platform],
    ["Handled", issue.handled === undefined ? undefined : issue.handled ? "yes" : "no"],
    ["Events", issue.count],
    ["Users affected", issue.users],
    ["First seen", issue.firstSeen],
    ["Last seen", issue.lastSeen],
    ["First release", issue.firstRelease],
    ["Event ID", data.eventId],
    ["Event received", data.receivedAt],
  ];
  out.push(bullets(meta));

  if (!event) {
    out.push("_No payload was stored for this event._");
    return out.join("\n\n") + "\n";
  }

  const exceptions = event.exception?.values ?? [];
  const message = event.message?.formatted || event.message?.message || event.logentry?.formatted || event.logentry?.message;
  if (message && exceptions.length === 0) out.push(`## Message\n\n${fence(clip(message))}`);

  if (exceptions.length) {
    // Sentry orders chained exceptions oldest-first; the last one is what was raised.
    const ordered = [...exceptions].reverse();
    out.push(
      `## Exception${exceptions.length > 1 ? "s (chained)" : ""}\n\n` +
        ordered
          .map((e, i) =>
            exceptionSection(e, event.platform, exceptions.length > 1 ? (i === 0 ? "Raised last" : "Caused by") : undefined),
          )
          .join("\n\n"),
    );
  }

  const crumbs = event.breadcrumbs?.values ?? [];
  if (crumbs.length) {
    const shown = crumbs.slice(-MAX_BREADCRUMBS);
    const note = shown.length < crumbs.length ? `Last ${shown.length} of ${crumbs.length}, oldest first:\n\n` : "Oldest first:\n\n";
    out.push(`## Breadcrumbs\n\n${note}${fence(shown.map(breadcrumbLine).join("\n"))}`);
  }

  const req = event.request;
  if (req) {
    const body = bullets([
      ["URL", req.url],
      ["Query", Array.isArray(req.query_string) ? req.query_string.map(([k, v]) => `${k}=${v}`).join("&") : req.query_string],
      ["Body", req.data],
    ]);
    const headers = pairs(req.headers);
    out.push(
      `## Request${req.method ? `: ${req.method}` : ""}` +
        (body ? `\n\n${body}` : "") +
        (headers.length ? `\n\nHeaders:\n\n${fence(headers.map(([k, v]) => `${k}: ${v}`).join("\n"))}` : ""),
    );
  }

  const env = bullets([
    ["Environment", event.environment],
    ["Release", event.release],
    ["Server", event.server_name],
    ["Runtime", contextSummary(event.contexts, "runtime")],
    ["OS", contextSummary(event.contexts, "os")],
    ["Browser", contextSummary(event.contexts, "browser")],
    ["SDK", [event.sdk?.name, event.sdk?.version].filter(Boolean).join(" ")],
    ["Transaction", event.transaction],
  ]);
  if (env) out.push(`## Environment\n\n${env}`);

  const user = bullets(Object.entries(event.user ?? {}));
  if (user) out.push(`## User\n\n${user}`);

  const tags = Object.entries(event.tags ?? {}).sort(([a], [b]) => a.localeCompare(b));
  if (tags.length) out.push(`## Tags\n\n${bullets(tags)}`);

  const contexts = Object.entries(event.contexts ?? {}).filter(([, v]) => v && typeof v === "object" && Object.keys(v).length);
  if (contexts.length) {
    out.push(
      `## Contexts\n\n` +
        contexts
          .map(([name, v]) => `### ${name}\n\n${bullets(Object.entries(v as Record<string, unknown>).sort(([a], [b]) => a.localeCompare(b)))}`)
          .join("\n\n"),
    );
  }

  const extra = Object.entries(event.extra ?? {}).sort(([a], [b]) => a.localeCompare(b));
  if (extra.length) out.push(`## Additional data\n\n${bullets(extra)}`);

  if (data.userReports.length) {
    out.push(
      `## User feedback\n\n` +
        data.userReports
          .map((f) => `- ${[f.name, f.email && `<${f.email}>`].filter(Boolean).join(" ") || "Anonymous"}: ${clip(f.comments).replace(/\n/g, " ")}`)
          .join("\n"),
    );
  }

  return out.join("\n\n") + "\n";
}

