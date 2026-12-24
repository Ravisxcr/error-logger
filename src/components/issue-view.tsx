"use client";

import Link from "next/link";
import { Fragment, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import useSWR from "swr";
import {
  Activity,
  AppWindow,
  AtSign,
  Boxes,
  Braces,
  Bug,
  CalendarClock,
  ChartColumn,
  Check,
  ChevronLeft,
  ChevronRight,
  ChevronsRight,
  CircleCheck,
  CircleDot,
  Clock,
  Cpu,
  Database,
  Download,
  EyeOff,
  FileText,
  Fingerprint,
  Flag,
  Globe,
  History,
  Languages,
  Layers,
  List,
  ListTree,
  Mail,
  MessageSquare,
  MessageSquareText,
  Monitor,
  Network,
  Package,
  Paperclip,
  Rocket,
  RotateCcw,
  Server,
  ShieldCheck,
  Smartphone,
  Tags,
  TriangleAlert,
  Trash2,
  User,
  Users,
  Workflow,
  type LucideIcon,
} from "lucide-react";
import { deleteIssues, updateIssues } from "@/lib/api";
import { absoluteTime, bytes, compact, contextSummary, plural, stringify } from "@/lib/format";
import type { ActivityItem, Attachment, IssueDetail, IssueStatus, Meta, SentryEvent } from "@/lib/types";
import { FeedbackItem } from "./project-views";
import { PageBody, PageHeader } from "./app-shell";
import { projectHref } from "@/lib/routes";
import { BreadcrumbTable } from "./breadcrumbs";
import { CodeBlock } from "./code-block";
import { useConfirm } from "./confirm";
import { PlatformIcon } from "./platform-icon";
import { ExceptionView } from "./stacktrace";
import { issueToMarkdown } from "@/lib/markdown";
import { Age, Button, CopyButton, CopyTextButton, EmptyState, LevelBadge, Panel, RelativeTime, Skeleton, Sparkline, cx } from "./ui";

type Tab = "details" | "events" | "json";

export function IssueView() {
  const search = useSearchParams();
  const issueId = search.get("id") ?? "";
  const router = useRouter();
  const pathname = usePathname();
  const eventId = search.get("event") ?? "";
  const tab = (["details", "events", "json"].includes(search.get("tab") ?? "") ? search.get("tab") : "details") as Tab;

  const key = `/api/v1/issues/${issueId}${eventId ? `?event=${encodeURIComponent(eventId)}` : ""}`;
  const { data, error, isLoading, mutate } = useSWR<IssueDetail>(key);
  const { data: meta } = useSWR<Meta>("/api/v1/meta");
  const confirm = useConfirm();

  const navigate = (next: { event?: string | null; tab?: Tab }) => {
    const params = new URLSearchParams(search);
    if (next.event !== undefined) {
      if (next.event) params.set("event", next.event);
      else params.delete("event");
    }
    if (next.tab) {
      if (next.tab === "details") params.delete("tab");
      else params.set("tab", next.tab);
    }
    const qs = params.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };

  if (error) {
    return (
      <PageBody>
        <Panel>
          <EmptyState icon={<TriangleAlert className="size-6" />} title={error.status === 404 ? "Issue not found" : "Couldn't load issue"}>
            <p>{error.status === 404 ? "It may have been deleted or evicted by retention." : String(error.message)}</p>
            <Link href="/" className="mt-3 inline-block text-link hover:underline">
              Back to projects
            </Link>
          </EmptyState>
        </Panel>
      </PageBody>
    );
  }
  if (isLoading || !data) return <DetailSkeleton />;

  const { issue, event, occurrences } = data;
  const index = occurrences.findIndex((o) => o.id === data.eventId);
  const [type, ...rest] = issue.title.split(": ");
  const message = rest.join(": ");
  const setStatus = async (status: IssueStatus) => {
    await updateIssues([issue.id], status);
    mutate();
  };

  const remove = async () => {
    const ok = await confirm({
      title: "Delete this issue?",
      description: `All ${plural(issue.count, "occurrence")} are permanently removed.`,
    });
    if (!ok) return;
    await deleteIssues([issue.id]);
    router.push(projectHref(issue.projectId));
  };

  return (
    <>
      <PageHeader
        crumbs={[
          { label: "Projects", href: "/" },
          { label: `Project ${issue.projectId}`, href: projectHref(issue.projectId) },
          { label: <span className="font-mono text-xs">{issue.shortId}</span> },
        ]}
        title={
          message ? (
            <>
              {type} <span className="font-normal text-fg-2">{message}</span>
            </>
          ) : (
            issue.title
          )
        }
        subtitle={issue.culprit && <span className="text-[13px]">{issue.culprit}</span>}
        actions={
          <>
            <HeaderStat icon={Activity} label="Events" value={compact(issue.count)} />
            <HeaderStat icon={Users} label="Users" value={compact(issue.users)} />
            <div className="ml-2 flex items-center gap-1.5">
              <CopyTextButton
                getText={() => issueToMarkdown(data)}
                label="Copy as Markdown (for AI assistants)"
                className="size-8"
              />
              {issue.status === "unresolved" ? (
                <>
                  <Button variant="primary" onClick={() => setStatus("resolved")}>
                    <Check className="size-3.5" /> Resolve
                  </Button>
                  <Button onClick={() => setStatus("ignored")}>
                    <EyeOff className="size-3.5" /> Ignore
                  </Button>
                </>
              ) : (
                <Button onClick={() => setStatus("unresolved")}>
                  <RotateCcw className="size-3.5" /> Unresolve
                </Button>
              )}
              {meta?.deleteEnabled && (
                <Button onClick={remove} size="icon" className="size-8 hover:text-[#e03e2f]" aria-label="Delete issue" title="Delete issue">
                  <Trash2 className="size-3.5" />
                </Button>
              )}
            </div>
          </>
        }
      >
        {issue.status !== "unresolved" && (
          <div
            className={cx(
              "mx-4 mb-3 flex items-start gap-2 rounded-md border px-3 py-2 text-[13px] sm:mx-6 sm:items-center lg:mx-8",
              issue.status === "resolved"
                ? "border-[#2ba185]/30 bg-[#2ba185]/10 text-[#1f7a64] dark:text-[#5fd0b0]"
                : "border-border bg-surface-2 text-fg-2",
            )}
          >
            {issue.status === "resolved" ? <Check className="size-4" /> : <EyeOff className="size-4" />}
            {issue.status === "resolved"
              ? "This issue was marked as resolved. A new event will reopen it as a regression."
              : "This issue is ignored. New events are still recorded but it stays out of the Unresolved list."}
          </div>
        )}
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 pb-3 text-xs text-muted sm:px-6 lg:px-8">
          <LevelBadge level={issue.level} />
          {issue.substatus === "regressed" && <span className="rounded bg-[#e03e2f]/10 px-1.5 py-px font-semibold text-[#d0382a] dark:text-[#f37a6e]">Regressed</span>}
          {issue.substatus === "new" && <span className="rounded bg-accent-soft px-1.5 py-px font-semibold text-link">New</span>}
          {issue.handled === false && (
            <span className="inline-flex items-center gap-1 font-semibold text-[#e03e2f]">
              <TriangleAlert className="size-3" /> Unhandled
            </span>
          )}
          {issue.handled === true && (
            <span className="inline-flex items-center gap-1 font-medium text-[#2ba185]">
              <ShieldCheck className="size-3" /> Handled
            </span>
          )}
          {issue.platform && (
            <span className="inline-flex items-center gap-1.5">
              <PlatformIcon platform={issue.platform} className="size-4" /> {issue.platform}
            </span>
          )}
          <span className="inline-flex items-center gap-1">
            <Clock className="size-3" /> <RelativeTime date={issue.lastSeen} /> <span className="text-border-strong">|</span>{" "}
            <Age date={issue.firstSeen} />
          </span>
          {issue.kind !== "event" && (
            <span className="inline-flex items-center gap-1 font-medium">
              <Boxes className="size-3" /> {issue.kind}
            </span>
          )}
        </div>
        <nav className="flex gap-5 overflow-x-auto px-4 [scrollbar-width:none] sm:gap-6 sm:px-6 lg:px-8" role="tablist">
          {(
            [
              ["details", "Details", FileText],
              ["events", `Events (${occurrences.length})`, List],
              ["json", "JSON", Braces],
            ] as [Tab, string, LucideIcon][]
          ).map(([id, label, TabIcon]) => (
            <button
              key={id}
              role="tab"
              aria-selected={tab === id}
              onClick={() => navigate({ tab: id })}
              className={cx(
                "-mb-px flex shrink-0 items-center gap-1.5 border-b-[3px] pb-2.5 text-sm font-medium whitespace-nowrap transition-colors",
                tab === id ? "border-accent text-fg" : "border-transparent text-muted hover:text-fg",
              )}
            >
              <TabIcon className="size-4" />
              {label}
            </button>
          ))}
        </nav>
      </PageHeader>

      <PageBody>
        {tab === "events" ? (
          <EventsTab data={data} onPick={(id, i) => navigate({ event: i === 0 ? null : id, tab: "details" })} />
        ) : tab === "json" ? (
          <JsonTab event={event} />
        ) : (
          <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]">
            <div className="min-w-0 space-y-4">
              <Panel bodyClassName="flex flex-wrap items-center gap-3 px-4 py-2.5">
                <div className="flex flex-wrap items-center gap-1 text-sm">
                  <Fingerprint className="size-4 text-muted" />
                  <span className="font-semibold">Event</span>{" "}
                  <span className="font-mono text-xs text-link">{data.eventId.slice(0, 12)}</span>
                  <CopyButton text={data.eventId} label="Copy event ID" className="ml-0.5 size-6 align-middle" />
                  <span className="text-muted">
                    · <RelativeTime date={data.receivedAt} />
                    {occurrences.length > 1 && ` · ${occurrences.length - index} of ${occurrences.length}`}
                  </span>
                </div>
                <div className="ml-auto flex items-center gap-1.5">
                  <Button size="sm" disabled={index >= occurrences.length - 1} onClick={() => navigate({ event: occurrences[index + 1]?.id })}>
                    <ChevronLeft className="size-3.5" /> Older
                  </Button>
                  <Button size="sm" disabled={index <= 0} onClick={() => navigate({ event: index - 1 === 0 ? null : occurrences[index - 1]?.id })}>
                    Newer <ChevronRight className="size-3.5" />
                  </Button>
                  <Button size="sm" disabled={index <= 0} onClick={() => navigate({ event: null })} title="Latest event">
                    <ChevronsRight className="size-3.5" />
                  </Button>
                </div>
              </Panel>
              {data.userReports.length > 0 && (
                <Panel icon={<MessageSquareText />} title={`User Feedback · ${data.userReports.length}`} bodyClassName="divide-y divide-border">
                  {data.userReports.map((f) => (
                    <FeedbackItem key={f.id} feedback={f} />
                  ))}
                </Panel>
              )}
              {event ? (
                <EventBody event={event} attachments={data.attachments} />
              ) : (
                <Panel bodyClassName="p-4 text-sm text-muted">No payload was stored for this event.</Panel>
              )}
            </div>
            <Sidebar data={data} event={event} />
          </div>
        )}
      </PageBody>
    </>
  );
}

function EventBody({ event, attachments }: { event: SentryEvent; attachments: Attachment[] }) {
  const exceptions = event.exception?.values ?? [];
  const message = event.message?.formatted || event.message?.message || event.logentry?.formatted || event.logentry?.message;
  const crumbs = event.breadcrumbs?.values ?? [];
  const request = event.request
    ? compactEntries({
        method: event.request.method,
        url: event.request.url,
        query_string: event.request.query_string,
        headers: event.request.headers,
        data: event.request.data,
      })
    : [];
  const contexts = Object.entries(event.contexts ?? {}).filter(
    ([, v]) => v && typeof v === "object" && Object.keys(v as object).length > 0,
  );
  const extra = Object.entries(event.extra ?? {}).sort(([a], [b]) => a.localeCompare(b));
  const modules = Object.entries(event.modules ?? {}).sort(([a], [b]) => a.localeCompare(b));

  return (
    <div className="divide-y divide-border overflow-hidden rounded-lg border border-border bg-surface">
      {message && exceptions.length === 0 && (
        <Section icon={MessageSquare} title="Message">
          <div className="rounded-md bg-surface-2 p-3 font-mono text-[13px] wrap-break-word whitespace-pre-wrap">{message}</div>
        </Section>
      )}

      {exceptions.length > 0 && (
        <Section icon={Bug} title={exceptions.length > 1 ? "Stack Trace (chained exceptions)" : "Stack Trace"} bare>
          {exceptions
            .map((exc, i) => (
              <ExceptionView
                key={i}
                exception={exc}
                platform={event.platform}
                caption={exceptions.length > 1 ? (i === exceptions.length - 1 ? "Raised last" : "Caused by") : undefined}
              />
            ))
            .reverse()}
        </Section>
      )}

      {crumbs.length > 0 && (
        <Section icon={ListTree} title="Breadcrumbs" count={crumbs.length} bare>
          <BreadcrumbTable crumbs={crumbs} />
        </Section>
      )}

      {request.length > 0 && (
        <Section icon={Globe} title={`Request${event.request?.method ? `: ${event.request.method}` : ""}`}>
          {event.request?.url && <div className="mb-3 font-mono text-[13px] break-all text-link">{event.request.url}</div>}
          <KeyValues entries={request} />
        </Section>
      )}

      {contexts.length > 0 && (
        <Section icon={Layers} title="Contexts">
          <div className="grid gap-3 md:grid-cols-2">
            {contexts.map(([name, value]) => (
              <div key={name} className="rounded-md border border-border">
                <div className="flex items-center gap-2 border-b border-border bg-surface-2 px-3 py-2 text-[13px] font-semibold">
                  <ContextIcon name={name} />
                  {contextLabel(name)}
                </div>
                <dl className="divide-y divide-border text-[13px]">
                  {Object.entries(value as Record<string, unknown>)
                    .sort(([a], [b]) => a.localeCompare(b))
                    .map(([k, v]) => (
                      <div key={k} className="grid grid-cols-[minmax(5rem,40%)_1fr] gap-2 px-3 py-1.5">
                        <dt className="truncate text-muted" title={k}>
                          {k}
                        </dt>
                        <dd className="min-w-0 font-mono text-xs leading-5 wrap-break-word">{stringify(v)}</dd>
                      </div>
                    ))}
                </dl>
              </div>
            ))}
          </div>
        </Section>
      )}

      {attachments.length > 0 && (
        <Section icon={Paperclip} title="Attachments" count={attachments.length}>
          <ul className="divide-y divide-border rounded-md border border-border text-[13px]">
            {attachments.map((a) => (
              <li key={a.id} className="flex items-center gap-3 px-3 py-2">
                <Paperclip className="size-3.5 shrink-0 text-muted" />
                <span className="min-w-0 truncate font-medium" title={a.name}>
                  {a.name}
                </span>
                <span className="hidden truncate text-xs text-muted sm:inline">
                  {a.type}
                  {a.contentType ? ` · ${a.contentType}` : ""}
                </span>
                <span className="ml-auto shrink-0 text-xs text-muted tabular-nums">{bytes(a.size)}</span>
                <a
                  href={`/api/v1/attachments/${a.id}`}
                  download={a.name}
                  className="inline-flex shrink-0 items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-link hover:bg-surface-2"
                >
                  <Download className="size-3.5" /> Download
                </a>
              </li>
            ))}
          </ul>
        </Section>
      )}

      {extra.length > 0 && (
        <Section icon={Database} title="Additional Data">
          <KeyValues entries={extra} />
        </Section>
      )}

      {modules.length > 0 && (
        <details className="group">
          <summary className="flex cursor-pointer items-center gap-2 px-5 py-4 text-[15px] font-semibold hover:bg-surface-2">
            <ChevronRight className="size-4 text-muted transition-transform group-open:rotate-90" />
            <span className="flex size-6 items-center justify-center rounded-md bg-accent-soft text-accent">
              <Package className="size-3.5" />
            </span>
            Packages <span className="text-sm font-normal text-muted">{modules.length}</span>
          </summary>
          <div className="px-5 pb-5">
            <KeyValues entries={modules} />
          </div>
        </details>
      )}
    </div>
  );
}

function Sidebar({ data, event }: { data: IssueDetail; event: SentryEvent | null }) {
  const { issue } = data;
  const user = (
    [
      [Fingerprint, "id", event?.user?.id],
      [Mail, "email", event?.user?.email],
      [AtSign, "username", event?.user?.username],
      [Network, "ip_address", event?.user?.ip_address],
    ] as [LucideIcon, string, unknown][]
  ).filter(([, , v]) => v !== undefined && v !== null && v !== "");
  const env = (
    [
      [Layers, "Environment", event?.environment],
      [Rocket, "Release", event?.release],
      [Cpu, "Runtime", contextSummary(event?.contexts, "runtime")],
      [Monitor, "OS", contextSummary(event?.contexts, "os")],
      [Globe, "Browser", contextSummary(event?.contexts, "browser")],
      [Server, "Server", event?.server_name],
      [Package, "SDK", [event?.sdk?.name, event?.sdk?.version].filter(Boolean).join(" ")],
    ] as [LucideIcon, string, string | undefined][]
  ).filter(([, , v]) => v) as [LucideIcon, string, string][];

  return (
    <aside className="space-y-4">
      <Panel icon={<ChartColumn />} title="Last 24 hours" bodyClassName="p-4">
        <Sparkline data={issue.trend} className="h-14" />
        <dl className="mt-4 grid grid-cols-2 gap-3 text-[13px]">
          <div>
            <dt className="flex items-center gap-1 text-xs text-muted">
              <CalendarClock className="size-3" /> First seen
            </dt>
            <dd className="mt-0.5 font-medium" title={absoluteTime(issue.firstSeen)}>
              <RelativeTime date={issue.firstSeen} />
            </dd>
          </div>
          <div>
            <dt className="flex items-center gap-1 text-xs text-muted">
              <Clock className="size-3" /> Last seen
            </dt>
            <dd className="mt-0.5 font-medium" title={absoluteTime(issue.lastSeen)}>
              <RelativeTime date={issue.lastSeen} />
            </dd>
          </div>
        </dl>
      </Panel>

      {(issue.firstRelease || data.lastRelease) && (
        <Panel icon={<Rocket />} title="Releases" bodyClassName="divide-y divide-border">
          {issue.firstRelease && <Row icon={Flag} k="First seen in" v={issue.firstRelease} />}
          {data.lastRelease && <Row icon={Rocket} k="Last seen in" v={data.lastRelease} />}
        </Panel>
      )}

      {data.tags.length > 0 && <TagsPanel tags={data.tags} />}

      {env.length > 0 && (
        <Panel icon={<Server />} title="Environment" bodyClassName="divide-y divide-border">
          {env.map(([icon, k, v]) => (
            <Row key={k} icon={icon} k={k} v={v} />
          ))}
        </Panel>
      )}

      {user.length > 0 && (
        <Panel icon={<User />} title="User" bodyClassName="divide-y divide-border">
          {user.map(([icon, k, v]) => (
            <Row key={k} icon={icon} k={k} v={stringify(v)} mono />
          ))}
        </Panel>
      )}

      {data.activity.length > 0 && (
        <Panel icon={<History />} title="Activity" bodyClassName="p-4">
          <ol className="relative space-y-3.5 border-l border-border pl-5">
            {data.activity.map((a, i) => {
              const { icon: ActIcon, label, tone } = activityStyle(a);
              return (
                <li key={i} className="relative text-[13px]">
                  <span className={cx("absolute top-0 -left-8 flex size-6 items-center justify-center rounded-full ring-4 ring-surface", tone)}>
                    <ActIcon className="size-3.5" />
                  </span>
                  <div className="font-medium">{label}</div>
                  <div className="text-xs text-muted" title={absoluteTime(a.datetime)}>
                    <RelativeTime date={a.datetime} />
                  </div>
                </li>
              );
            })}
          </ol>
        </Panel>
      )}
    </aside>
  );
}

// As in Sentry: a preview of four tags, one row each, and the rest on demand.
const PREVIEW_TAGS = ["transaction", "url", "user", "release", "environment"];
const TAG_COLORS = ["bg-[#6c5fc7]", "bg-[#9a8fe0]", "bg-[#c2b9ef]", "bg-[#dcd6f7]", "bg-[#ebe7fb]"];

/** "<1%" for a sliver, and never "100%" while there are other values. */
function share(count: number, total: number, only: boolean) {
  const pct = (count / total) * 100;
  if (pct < 0.5) return "<1%";
  return !only && Math.round(pct) >= 100 ? ">99%" : `${Math.round(pct)}%`;
}

function TagsPanel({ tags }: { tags: IssueDetail["tags"] }) {
  const [all, setAll] = useState(false);
  const rank = (key: string) => (PREVIEW_TAGS.includes(key) ? PREVIEW_TAGS.indexOf(key) : PREVIEW_TAGS.length);
  const sorted = [...tags].sort((a, b) => rank(a.key) - rank(b.key) || a.key.localeCompare(b.key));
  return (
    <Panel icon={<Tags />} title={`Tags · ${tags.length}`} bodyClassName="p-4 text-xs">
      {all ? (
        <div className="space-y-3">
          {sorted.map((t) => (
            <TagValues key={t.key} summary={t} />
          ))}
        </div>
      ) : (
        <div className="grid grid-cols-[minmax(0,auto)_30%_min-content_minmax(0,1fr)] items-center gap-x-2 gap-y-1.5">
          {sorted.slice(0, 4).map((t) => (
            <Fragment key={t.key}>
              <span className="truncate font-semibold text-fg-2">{t.key}</span>
              <TagBar summary={t} />
              <span className="text-right text-muted tabular-nums">{share(t.topValues[0]?.count ?? 0, t.totalValues, t.uniqueValues <= 1)}</span>
              <span className="truncate text-fg-2" title={t.topValues[0]?.value}>
                {t.topValues[0]?.value}
              </span>
            </Fragment>
          ))}
        </div>
      )}
      <button type="button" onClick={() => setAll(!all)} className="mt-3 text-link hover:underline">
        {all ? "Show fewer tags" : "View all tags"}
      </button>
    </Panel>
  );
}

function TagBar({ summary }: { summary: IssueDetail["tags"][number] }) {
  return (
    <div className="flex h-2 overflow-hidden rounded-sm bg-border" role="img" aria-label="Tag distribution">
      {summary.topValues.map((v, i) => (
        <div key={v.value} className={cx("h-full", TAG_COLORS[i])} style={{ width: `${(v.count / summary.totalValues) * 100}%` }} title={`${v.value}: ${v.count}`} />
      ))}
    </div>
  );
}

function TagValues({ summary }: { summary: IssueDetail["tags"][number] }) {
  const shown = summary.topValues.slice(0, 3);
  const other = summary.totalValues - shown.reduce((a, v) => a + v.count, 0);
  const rows = other > 0 ? [...shown, { value: "Other", count: other }] : shown;
  return (
    <div>
      <div className="mb-1 font-semibold text-fg-2">{summary.key}</div>
      {rows.map((v) => (
        <div key={v.value} className="flex items-center gap-2 py-0.5" title={`${v.count} of ${summary.totalValues} tagged events`}>
          <span className="min-w-0 flex-1 truncate text-fg-2">{v.value}</span>
          <span className="text-muted tabular-nums">{share(v.count, summary.totalValues, rows.length === 1)}</span>
          <div className="h-3 w-11 shrink-0 overflow-hidden rounded-sm bg-surface-2">
            <div className="h-full bg-border-strong" style={{ width: `${(v.count / summary.totalValues) * 100}%` }} />
          </div>
        </div>
      ))}
    </div>
  );
}

function activityStyle(a: ActivityItem): { icon: LucideIcon; label: string; tone: string } {
  switch (a.type) {
    case "first_seen":
      return { icon: Flag, label: "First seen", tone: "bg-accent-soft text-accent" };
    case "set_resolved":
      return { icon: CircleCheck, label: "Marked as resolved", tone: "bg-[#2ba185]/15 text-[#228a71] dark:text-[#5fd0b0]" };
    case "set_unresolved":
      return { icon: CircleDot, label: "Marked as unresolved", tone: "bg-[#f5b000]/15 text-[#a86e00] dark:text-[#f8c94a]" };
    case "set_ignored":
      return { icon: EyeOff, label: "Ignored", tone: "bg-surface-3 text-muted" };
    case "set_regression":
      return { icon: RotateCcw, label: "Regressed: seen again after being resolved", tone: "bg-[#e03e2f]/12 text-[#d0382a] dark:text-[#f37a6e]" };
    default:
      return { icon: Activity, label: a.type, tone: "bg-surface-3 text-muted" };
  }
}

/** A labelled sidebar row with a leading icon. */
function Row({ icon: Icon, k, v, mono }: { icon: LucideIcon; k: string; v: string; mono?: boolean }) {
  return (
    <div className="flex items-center gap-2 px-4 py-2 text-[13px]">
      <Icon className="size-3.5 shrink-0 text-muted" />
      <span className="text-muted">{k}</span>
      <span className={cx("ml-auto truncate text-right", mono ? "font-mono text-xs" : "font-medium")} title={v}>
        {v}
      </span>
    </div>
  );
}

const CONTEXT_ICONS: Record<string, LucideIcon> = {
  os: Monitor,
  app: AppWindow,
  device: Smartphone,
  runtime: Cpu,
  browser: Globe,
  trace: Workflow,
  culture: Languages,
  cloud_resource: Server,
  gpu: Cpu,
};

function ContextIcon({ name }: { name: string }) {
  const Icon = CONTEXT_ICONS[name] ?? Boxes;
  return <Icon className="size-3.5 text-muted" />;
}

function EventsTab({ data, onPick }: { data: IssueDetail; onPick: (id: string, index: number) => void }) {
  return (
    <Panel>
      <div className="grid grid-cols-[minmax(0,1fr)_6rem] gap-4 sm:grid-cols-[minmax(0,1fr)_12rem_10rem] border-b border-border bg-surface-2 px-4 py-2.5 text-xs font-semibold tracking-wide text-muted uppercase">
        <span className="flex items-center gap-1.5"><Fingerprint className="size-3.5" /> Event ID</span>
        <span className="hidden items-center gap-1.5 sm:flex"><CalendarClock className="size-3.5" /> Received</span>
        <span className="flex items-center justify-end gap-1.5"><Clock className="size-3.5" /> Age</span>
      </div>
      <ul className="divide-y divide-border">
        {data.occurrences.map((o, i) => (
          <li key={o.id}>
            <button
              onClick={() => onPick(o.id, i)}
              className={cx(
                "grid w-full grid-cols-[minmax(0,1fr)_6rem] items-center gap-4 sm:grid-cols-[minmax(0,1fr)_12rem_10rem] px-4 py-2.5 text-left text-[13px] hover:bg-surface-2",
                o.id === data.eventId && "bg-accent-soft",
              )}
            >
              <span className="truncate font-mono text-xs text-link">
                {o.id}
                {i === 0 && <span className="ml-2 rounded-full bg-accent px-1.5 py-px font-sans text-[10px] font-semibold text-white">latest</span>}
              </span>
              <span className="hidden text-fg-2 sm:block">{absoluteTime(o.receivedAt)}</span>
              <span className="text-right text-muted">
                <RelativeTime date={o.receivedAt} />
              </span>
            </button>
          </li>
        ))}
      </ul>
      {data.issue.count > data.occurrences.length && (
        <p className="border-t border-border px-4 py-2.5 text-xs text-muted">
          {data.issue.count - data.occurrences.length} older occurrences were trimmed by retention (EVENTS_PER_ISSUE).
        </p>
      )}
    </Panel>
  );
}

function JsonTab({ event }: { event: SentryEvent | null }) {
  const raw = JSON.stringify(event, null, 2);
  return (
    <Panel icon={<Braces />} title="Raw event JSON" actions={<CopyButton text={raw} label="Copy JSON" />}>
      <CodeBlock code={raw} language="json" className="max-h-[70vh] py-3" />
    </Panel>
  );
}

function Section({
  icon: Icon,
  title,
  count,
  bare,
  children,
}: {
  icon: LucideIcon;
  title: string;
  count?: number;
  bare?: boolean;
  children: React.ReactNode;
}) {
  return (
    <section className="py-5">
      <h2 className="mb-3 flex items-center gap-2 px-5 text-[15px] font-semibold">
        <span className="flex size-6 items-center justify-center rounded-md bg-accent-soft text-accent">
          <Icon className="size-3.5" />
        </span>
        {title}
        {count !== undefined && <span className="text-sm font-normal text-muted">{count}</span>}
      </h2>
      <div className={bare ? "space-y-4 px-5" : "px-5"}>{children}</div>
    </section>
  );
}

export function KeyValues({ entries }: { entries: [string, unknown][] }) {
  return (
    <dl className="space-y-1 text-[13px]">
      {entries.map(([k, v]) => (
        <div key={k} className="grid grid-cols-[minmax(6rem,30%)_1fr] gap-3">
          <dt className="truncate py-1.5 text-muted" title={k}>
            {k}
          </dt>
          <dd className="min-w-0 rounded bg-surface-2 px-2 py-1.5 font-mono text-xs leading-5 wrap-break-word whitespace-pre-wrap">
            {stringify(v)}
          </dd>
        </div>
      ))}
    </dl>
  );
}

function HeaderStat({ icon: Icon, label, value }: { icon: LucideIcon; label: string; value: string }) {
  return (
    <div className="min-w-16 text-right">
      <div className="flex items-center justify-end gap-1 text-[11px] font-semibold tracking-wide text-muted uppercase">
        <Icon className="size-3" />
        {label}
      </div>
      <div className="text-xl font-semibold tabular-nums">{value}</div>
    </div>
  );
}

function compactEntries(obj: Record<string, unknown>): [string, unknown][] {
  return Object.entries(obj).filter(([, v]) => v !== undefined && v !== null && v !== "");
}

const CONTEXT_LABELS: Record<string, string> = {
  os: "Operating System",
  app: "App",
  device: "Device",
  runtime: "Runtime",
  browser: "Browser",
  trace: "Trace",
  culture: "Culture",
  cloud_resource: "Cloud Resource",
  gpu: "GPU",
};

function contextLabel(name: string) {
  return CONTEXT_LABELS[name] ?? name.charAt(0).toUpperCase() + name.slice(1).replace(/_/g, " ");
}

function DetailSkeleton() {
  return (
    <>
      <div className="space-y-3 border-b border-border bg-surface px-8 py-6">
        <Skeleton className="h-4 w-48" />
        <Skeleton className="h-7 w-2/3" />
        <Skeleton className="h-4 w-1/3" />
      </div>
      <PageBody className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]">
        <Skeleton className="h-96 rounded-lg" />
        <Skeleton className="h-64 rounded-lg" />
      </PageBody>
    </>
  );
}
