"use client";

import Link from "next/link";
import { useParams, usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import useSWR from "swr";
import { ChartColumn, Layers, MessageSquareText, Rocket, TriangleAlert, type LucideIcon } from "lucide-react";
import { absoluteTime, bytes, compact, plural } from "@/lib/format";
import type { CategoryOutcomes, Feedback, OutcomeStats, ProjectSummary, ReleaseHealth } from "@/lib/types";
import { PageBody, PageHeader } from "./app-shell";
import { PlatformIcon } from "./platform-icon";
import { EmptyState, Panel, RelativeTime, Skeleton, cx } from "./ui";

function useProject() {
  const { projectId } = useParams<{ projectId: string }>();
  const project = decodeURIComponent(projectId);
  const { data } = useSWR<{ projects: ProjectSummary[] }>("/api/v1/projects");
  return { project, summary: data?.projects.find((p) => p.projectId === project) };
}

function Header({ title, icon: Icon, children }: { title: string; icon: LucideIcon; children?: React.ReactNode }) {
  const { project, summary } = useProject();
  return (
    <PageHeader
      crumbs={[{ label: "Projects", href: "/" }, { label: `Project ${project}`, href: `/projects/${encodeURIComponent(project)}` }, { label: title }]}
      title={
        <span className="flex items-center gap-2.5">
          <PlatformIcon platform={summary?.platform} className="size-6 rounded-md text-[9px]" />
          <Icon className="size-5 text-muted" />
          {title}
        </span>
      }
      actions={children}
    />
  );
}

function Failed({ error }: { error: Error }) {
  return (
    <Panel>
      <EmptyState icon={<TriangleAlert className="size-6" />} title="Couldn't load this page">
        <p>{String(error.message)}</p>
      </EmptyState>
    </Panel>
  );
}

/* ---------------------------------------------------------------- Releases */

export function ReleasesView() {
  const { project, summary } = useProject();
  const search = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const environment = search.get("environment") ?? "";
  const qs = environment ? `?environment=${encodeURIComponent(environment)}` : "";
  const { data, error, isLoading } = useSWR<{ releases: ReleaseHealth[] }>(`/api/v1/projects/${encodeURIComponent(project)}/releases${qs}`);
  const releases = data?.releases ?? [];

  return (
    <>
      <Header title="Releases" icon={Rocket}>
        {(summary?.environments.length ?? 0) > 0 && (
          <label className="relative flex h-8 items-center gap-1.5 rounded-md border border-border bg-surface pr-2 pl-2.5 text-sm">
            <Layers className="size-3.5 text-muted" />
            <span className="sr-only">Environment</span>
            <select
              value={environment}
              onChange={(e) => router.replace(e.target.value ? `${pathname}?environment=${encodeURIComponent(e.target.value)}` : pathname)}
              className="bg-transparent outline-none"
            >
              <option value="">All environments</option>
              {summary?.environments.map((e) => (
                <option key={e}>{e}</option>
              ))}
            </select>
          </label>
        )}
      </Header>
      <PageBody>
        {error ? (
          <Failed error={error} />
        ) : isLoading ? (
          <Skeleton className="h-64 rounded-lg" />
        ) : releases.length === 0 ? (
          <Panel>
            <EmptyState icon={<Rocket className="size-6" />} title="No releases yet">
              <p>
                Set <code className="font-mono text-xs">release</code> in your SDK&apos;s init. Its sessions (on by default in most SDKs) then show
                crash-free rates here, as in Sentry&apos;s Release Health.
              </p>
            </EmptyState>
          </Panel>
        ) : (
          <Panel>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[44rem] text-[13px]">
                <thead className="border-b border-border bg-surface-2 text-left text-xs font-semibold tracking-wide text-muted uppercase">
                  <tr>
                    <th className="px-4 py-2.5">Release</th>
                    <th className="px-4 py-2.5">Crash-free sessions</th>
                    <th className="px-4 py-2.5">Crash-free users</th>
                    <th className="px-4 py-2.5 text-right">Sessions</th>
                    <th className="px-4 py-2.5 text-right">New issues</th>
                    <th className="px-4 py-2.5 text-right">Last session</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {releases.map((r) => (
                    <tr key={r.version} className="align-top">
                      <td className="px-4 py-3">
                        <div className="font-mono text-xs font-medium break-all">{r.version}</div>
                        <div className="mt-0.5 text-xs text-muted">{r.dateCreated && !r.dateCreated.startsWith("0001") ? <>Created <RelativeTime date={r.dateCreated} /></> : null}</div>
                      </td>
                      <td className="px-4 py-3">
                        <Rate value={r.crashFreeSessions} />
                        {r.sessions > 0 && <SessionBar r={r} />}
                      </td>
                      <td className="px-4 py-3">
                        <Rate value={r.crashFreeUsers} />
                        {r.users > 0 && <div className="mt-1 text-xs text-muted">{plural(r.users, "user")}</div>}
                      </td>
                      <td className="px-4 py-3 text-right tabular-nums">{compact(r.sessions)}</td>
                      <td className="px-4 py-3 text-right tabular-nums">{r.newIssues}</td>
                      <td className="px-4 py-3 text-right text-muted">{r.lastSessionAt ? <RelativeTime date={r.lastSessionAt} /> : "-"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Panel>
        )}
      </PageBody>
    </>
  );
}

function Rate({ value }: { value?: number }) {
  if (value === undefined || value === null) return <span className="text-muted">No sessions</span>;
  const tone = value >= 99 ? "text-[#228a71] dark:text-[#5fd0b0]" : value >= 95 ? "text-[#a86e00] dark:text-[#f8c94a]" : "text-[#d0382a] dark:text-[#f37a6e]";
  return <span className={cx("text-sm font-semibold tabular-nums", tone)}>{value >= 99.995 ? "100" : value.toFixed(value >= 99 ? 2 : 1)}%</span>;
}

/** Healthy / errored / abnormal / crashed split of a release's sessions. */
function SessionBar({ r }: { r: ReleaseHealth }) {
  const parts: [string, number, string][] = [
    ["Healthy", r.healthy, "bg-[#2ba185]"],
    ["Errored", r.errored, "bg-[#f5b000]"],
    ["Abnormal", r.abnormal, "bg-[#9386a0]"],
    ["Crashed", r.crashed, "bg-[#e03e2f]"],
  ];
  return (
    <div className="mt-1.5 w-40">
      <div className="flex h-1.5 gap-0.5 overflow-hidden rounded-full">
        {parts.filter(([, n]) => n > 0).map(([label, n, color]) => (
          <div key={label} className={cx("h-full", color)} style={{ width: `${(n / r.sessions) * 100}%` }} title={`${label}: ${n}`} />
        ))}
      </div>
      <div className="mt-1 text-xs text-muted">
        {parts
          .filter(([label, n]) => n > 0 && label !== "Healthy")
          .map(([label, n]) => `${n} ${label.toLowerCase()}`)
          .join(" · ") || "All healthy"}
      </div>
    </div>
  );
}

/* ----------------------------------------------------------- User feedback */

export function FeedbackView() {
  const { project } = useProject();
  const { data, error, isLoading } = useSWR<{ feedback: Feedback[] }>(`/api/v1/projects/${encodeURIComponent(project)}/feedback`);
  const feedback = data?.feedback ?? [];
  return (
    <>
      <Header title="User Feedback" icon={MessageSquareText} />
      <PageBody>
        {error ? (
          <Failed error={error} />
        ) : isLoading ? (
          <Skeleton className="h-64 rounded-lg" />
        ) : feedback.length === 0 ? (
          <Panel>
            <EmptyState icon={<MessageSquareText className="size-6" />} title="No feedback yet">
              <p>Feedback sent with the SDK&apos;s user feedback API (or a <code className="font-mono text-xs">user_report</code>) shows up here, linked to the issue it&apos;s about.</p>
            </EmptyState>
          </Panel>
        ) : (
          <Panel bodyClassName="divide-y divide-border">
            {feedback.map((f) => (
              <FeedbackItem key={f.id} feedback={f} showIssue />
            ))}
          </Panel>
        )}
      </PageBody>
    </>
  );
}

export function FeedbackItem({ feedback: f, showIssue }: { feedback: Feedback; showIssue?: boolean }) {
  const who = f.name || f.email || "Anonymous";
  return (
    <div className="flex gap-3 px-4 py-3.5 text-[13px]">
      <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-accent-soft text-xs font-semibold text-accent uppercase">
        {who.slice(0, 1)}
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <span className="font-semibold">{who}</span>
          {f.name && f.email && <span className="text-xs text-muted">{f.email}</span>}
          <span className="ml-auto text-xs text-muted" title={absoluteTime(f.dateAdded)}>
            <RelativeTime date={f.dateAdded} />
          </span>
        </div>
        <p className="mt-1 wrap-break-word whitespace-pre-wrap">{f.comments}</p>
        {showIssue && f.issue && (
          <Link href={`/issues/${f.issue.id}${f.eventId ? `?event=${encodeURIComponent(f.eventId)}` : ""}`} className="mt-1.5 inline-flex max-w-full items-center gap-1.5 text-xs text-link hover:underline">
            <span className="font-mono">{f.issue.shortId}</span>
            <span className="truncate">{f.issue.title}</span>
          </Link>
        )}
      </div>
    </div>
  );
}

/* -------------------------------------------------------------------- Stats */

const CATEGORY_LABELS: Record<string, string> = {
  error: "Errors",
  transaction: "Transactions",
  attachment: "Attachments",
  session: "Sessions",
  user_report_v2: "User feedback",
  profile: "Profiles",
  profile_chunk: "Profile chunks",
  replay: "Replays",
  span: "Spans",
  monitor: "Cron check-ins",
  log_item: "Logs",
  metric_bucket: "Metrics",
  security: "Security reports",
};
const categoryLabel = (c: string) => CATEGORY_LABELS[c] ?? c;
const OUTCOME_LABELS: Record<string, string> = {
  filtered: "Filtered",
  rate_limited: "Rate limited",
  invalid: "Invalid",
  abuse: "Abuse",
  client_discard: "Client discard",
};

const RANGES = [7, 30, 90];

export function StatsView() {
  const { project } = useProject();
  const [days, setDays] = useState(30);
  const { data, error, isLoading } = useSWR<OutcomeStats>(`/api/v1/projects/${encodeURIComponent(project)}/stats?days=${days}`);
  const [picked, setPicked] = useState("");
  const category = picked && data?.series[picked] ? picked : (data?.categories[0]?.category ?? "");
  const fmt = (c: string, n: number) => (c === "attachment" ? bytes(n) : n.toLocaleString());

  return (
    <>
      <Header title="Stats" icon={ChartColumn}>
        <div className="flex rounded-md border border-border bg-surface p-0.5" role="group" aria-label="Time range">
          {RANGES.map((d) => (
            <button
              key={d}
              type="button"
              onClick={() => setDays(d)}
              aria-pressed={days === d}
              className={cx("h-7 rounded px-2.5 text-xs font-medium", days === d ? "bg-accent text-accent-fg" : "text-muted hover:text-fg")}
            >
              {d}d
            </button>
          ))}
        </div>
      </Header>
      <PageBody className="space-y-4">
        {error ? (
          <Failed error={error} />
        ) : isLoading || !data ? (
          <Skeleton className="h-64 rounded-lg" />
        ) : data.categories.length === 0 ? (
          <Panel>
            <EmptyState icon={<ChartColumn className="size-6" />} title="No usage in this period">
              <p>
                Every item an SDK sends is counted here by outcome: accepted, filtered, invalid, or dropped by the SDK itself (its client reports), as on
                Sentry&apos;s Stats page.
              </p>
            </EmptyState>
          </Panel>
        ) : (
          <>
            <div className="flex flex-wrap gap-2" role="tablist" aria-label="Data category">
              {data.categories.map((c) => (
                <button
                  key={c.category}
                  role="tab"
                  aria-selected={category === c.category}
                  onClick={() => setPicked(c.category)}
                  className={cx(
                    "rounded-lg border px-3 py-2 text-left",
                    category === c.category ? "border-accent bg-accent-soft" : "border-border bg-surface hover:border-border-strong",
                  )}
                >
                  <div className="text-xs font-medium text-muted">{categoryLabel(c.category)}</div>
                  <div className="text-lg font-semibold tabular-nums">{c.category === "attachment" ? bytes(c.total) : compact(c.total)}</div>
                </button>
              ))}
            </div>

            {category && (
              <Panel icon={<ChartColumn />} title={`${categoryLabel(category)} per day`} bodyClassName="p-4">
                <DailyChart points={data.series[category] ?? []} format={(n) => fmt(category, n)} />
              </Panel>
            )}

            <Panel title="Outcomes by category">
              <div className="overflow-x-auto">
                <table className="w-full min-w-[40rem] text-[13px]">
                  <thead className="border-b border-border bg-surface-2 text-right text-xs font-semibold tracking-wide text-muted uppercase">
                    <tr>
                      <th className="px-4 py-2.5 text-left">Category</th>
                      <th className="px-4 py-2.5">Accepted</th>
                      <th className="px-4 py-2.5">Filtered</th>
                      <th className="px-4 py-2.5">Rate limited</th>
                      <th className="px-4 py-2.5">Invalid</th>
                      <th className="px-4 py-2.5">Client discard</th>
                      <th className="px-4 py-2.5">Total</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border text-right tabular-nums">
                    {data.categories.map((c: CategoryOutcomes) => (
                      <tr key={c.category}>
                        <td className="px-4 py-2.5 text-left font-medium">{categoryLabel(c.category)}</td>
                        {[c.accepted, c.filtered, c.rateLimited, c.invalid, c.clientDiscard, c.total].map((n, i) => (
                          <td key={i} className={cx("px-4 py-2.5", n === 0 && "text-muted")}>
                            {n === 0 ? "-" : fmt(c.category, n)}
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Panel>

            {data.reasons.length > 0 && (
              <Panel title="Dropped: reasons">
                <div className="overflow-x-auto">
                  <table className="w-full min-w-[36rem] text-[13px]">
                    <thead className="border-b border-border bg-surface-2 text-left text-xs font-semibold tracking-wide text-muted uppercase">
                      <tr>
                        <th className="px-4 py-2.5">Outcome</th>
                        <th className="px-4 py-2.5">Reason</th>
                        <th className="px-4 py-2.5">Category</th>
                        <th className="px-4 py-2.5 text-right">Quantity</th>
                        <th className="px-4 py-2.5 text-right">Last seen</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border">
                      {data.reasons.map((r) => (
                        <tr key={`${r.outcome}/${r.category}/${r.reason}`}>
                          <td className="px-4 py-2.5">{OUTCOME_LABELS[r.outcome] ?? r.outcome}</td>
                          <td className="px-4 py-2.5 font-mono text-xs">{r.reason || "-"}</td>
                          <td className="px-4 py-2.5">{categoryLabel(r.category)}</td>
                          <td className="px-4 py-2.5 text-right tabular-nums">{fmt(r.category, r.quantity)}</td>
                          <td className="px-4 py-2.5 text-right text-muted">
                            <RelativeTime date={r.lastSeen} />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </Panel>
            )}
          </>
        )}
      </PageBody>
    </>
  );
}

const ACCEPTED = "bg-[#6c5fc7] dark:bg-[#8c7ff0]";
const DROPPED = "bg-[#e8853a] dark:bg-[#d9742a]";
const dayFormat = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" });

/** Stacked daily bars: accepted below, dropped above, with a hover tooltip. */
function DailyChart({ points, format }: { points: OutcomeStats["series"][string]; format: (n: number) => string }) {
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.max(1, ...points.map((p) => p.accepted + p.dropped));
  const active = hover !== null ? points[hover] : null;
  return (
    <div>
      <div className="mb-3 flex flex-wrap items-center gap-4 text-xs text-fg-2">
        <span className="flex items-center gap-1.5">
          <span className={cx("size-2.5 rounded-sm", ACCEPTED)} /> Accepted
        </span>
        <span className="flex items-center gap-1.5">
          <span className={cx("size-2.5 rounded-sm", DROPPED)} /> Dropped
        </span>
        <span className="ml-auto text-muted tabular-nums">
          {active ? (
            <>
              {dayFormat.format(new Date(active.date))}: {format(active.accepted)} accepted · {format(active.dropped)} dropped
            </>
          ) : (
            <>Hover a day for details</>
          )}
        </span>
      </div>
      <div className="flex h-40 items-end gap-0.5 border-b border-border" onMouseLeave={() => setHover(null)}>
        {points.map((p, i) => {
          const total = p.accepted + p.dropped;
          return (
            <div
              key={p.date}
              className={cx("flex h-full flex-1 flex-col justify-end", hover === i && "bg-surface-3/60")}
              onMouseEnter={() => setHover(i)}
              aria-label={`${dayFormat.format(new Date(p.date))}: ${format(p.accepted)} accepted, ${format(p.dropped)} dropped`}
              role="img"
            >
              {total > 0 && (
                <div className="flex flex-col gap-0.5" style={{ height: `${(total / max) * 100}%` }}>
                  {p.dropped > 0 && <div className={cx("rounded-t-sm", DROPPED, p.accepted === 0 && "rounded-b-none")} style={{ flexGrow: p.dropped, minHeight: 2 }} />}
                  {p.accepted > 0 && <div className={cx(ACCEPTED, p.dropped === 0 && "rounded-t-sm")} style={{ flexGrow: p.accepted, minHeight: 2 }} />}
                </div>
              )}
            </div>
          );
        })}
      </div>
      <div className="mt-1.5 flex justify-between text-[11px] text-muted tabular-nums">
        <span>{points[0] && dayFormat.format(new Date(points[0].date))}</span>
        <span>{points.length > 0 && dayFormat.format(new Date(points[points.length - 1].date))}</span>
      </div>
    </div>
  );
}
