"use client";

import Link from "next/link";
import { useParams, usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import useSWR from "swr";
import {
  Activity,
  Bug,
  ChartColumn,
  Check,
  CircleCheck,
  CircleDot,
  Clock,
  Code,
  EyeOff,
  Hash,
  Inbox,
  Layers,
  List,
  Rocket,
  RotateCcw,
  Search,
  Trash2,
  TriangleAlert,
  Users,
  X,
  Boxes,
  Signal,
  type LucideIcon,
} from "lucide-react";
import { deleteIssues, updateIssues } from "@/lib/api";
import { compact, plural } from "@/lib/format";
import type { Issue, IssueStatus, Meta, ProjectSummary } from "@/lib/types";
import { useSelection } from "@/lib/use-selection";
import { PageBody, PageHeader } from "./app-shell";
import { useConfirm } from "./confirm";
import { DsnSetup } from "./dsn-setup";
import { PlatformIcon } from "./platform-icon";
import { Age, Button, Checkbox, EmptyState, Kbd, LEVELS, LevelBadge, Panel, RelativeTime, Skeleton, Sparkline, cx } from "./ui";

const KINDS = [
  { value: "", label: "All types" },
  { value: "event", label: "Errors & messages" },
  { value: "transaction", label: "Transactions" },
];

// Issue stream tabs; "unresolved" is the default, as in Sentry.
const STATUS_TABS: { value: string; label: string; icon: LucideIcon }[] = [
  { value: "unresolved", label: "Unresolved", icon: CircleDot },
  { value: "resolved", label: "Resolved", icon: CircleCheck },
  { value: "ignored", label: "Ignored", icon: EyeOff },
  { value: "all", label: "All", icon: List },
];

const GRID = "grid grid-cols-[1.5rem_minmax(0,1fr)_2.75rem] items-center gap-x-3 md:grid-cols-[1.75rem_minmax(0,1fr)_10rem_5.5rem_5.5rem] md:gap-x-4";

export function IssuesView() {
  const { projectId } = useParams<{ projectId: string }>();
  const project = decodeURIComponent(projectId);
  const search = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();

  const q = search.get("q") ?? "";
  const level = search.get("level") ?? "";
  const kind = search.get("kind") ?? "";
  const environment = search.get("environment") ?? "";
  const status = search.get("status") ?? "unresolved";
  const setParam = (key: string, value: string) => {
    const next = new URLSearchParams(search);
    if (value) next.set(key, value);
    else next.delete(key);
    const qs = next.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };

  const params = new URLSearchParams({ q, level, kind, environment, status: status === "all" ? "" : status });
  const { data, error, isLoading, mutate } = useSWR<{ issues: Issue[] }>(
    `/api/v1/projects/${encodeURIComponent(project)}/issues?${params}`,
  );
  const { data: meta } = useSWR<Meta>("/api/v1/meta");
  const { data: projectsData } = useSWR<{ projects: ProjectSummary[] }>("/api/v1/projects");
  const summary = projectsData?.projects.find((p) => p.projectId === project);
  const issues = data?.issues ?? [];
  const selection = useSelection(issues.map((i) => i.id));
  const confirm = useConfirm();
  const canDelete = meta?.deleteEnabled ?? false;
  const filtered = Boolean(q || level || kind || environment);

  const setStatus = async (ids: string[], next: IssueStatus) => {
    await updateIssues(ids, next);
    selection.clear();
    mutate();
  };

  const remove = async (ids: string[]) => {
    const ok = await confirm({
      title: ids.length === 1 ? "Delete this issue?" : `Delete ${ids.length} issues?`,
      description: "The issue and all of its captured occurrences are permanently removed.",
    });
    if (!ok) return;
    await deleteIssues(ids);
    selection.clear();
    mutate();
  };

  return (
    <>
      <PageHeader
        crumbs={[{ label: "Projects", href: "/" }, { label: `Project ${project}` }]}
        title={
          <span className="flex items-center gap-2.5">
            <PlatformIcon platform={summary?.platform} className="size-6 rounded-md text-[9px]" />
            Issues
          </span>
        }
        actions={
          <div className="w-full sm:w-80">
            <DsnSetup projectId={project} compact />
          </div>
        }
      >
        <nav className="flex gap-5 overflow-x-auto px-4 [scrollbar-width:none] sm:gap-6 sm:px-6 lg:px-8" role="tablist" aria-label="Issue status">
          {STATUS_TABS.map((t) => (
            <button
              key={t.value}
              role="tab"
              aria-selected={status === t.value}
              onClick={() => setParam("status", t.value === "unresolved" ? "" : t.value)}
              className={cx(
                "-mb-px flex shrink-0 items-center gap-1.5 border-b-[3px] pb-2.5 text-sm font-medium whitespace-nowrap transition-colors",
                status === t.value ? "border-accent text-fg" : "border-transparent text-muted hover:text-fg",
              )}
            >
              <t.icon className="size-4" />
              {t.label}
              {t.value === "unresolved" && summary && (
                <span className="rounded-full bg-surface-3 px-1.5 text-[11px] text-muted tabular-nums">{compact(summary.unresolved)}</span>
              )}
            </button>
          ))}
        </nav>
      </PageHeader>
      <PageBody className="space-y-4">
        <div className="flex flex-wrap items-center gap-2">
          <SearchBox value={q} onChange={(v) => setParam("q", v)} />
          {(summary?.environments.length ?? 0) > 0 && (
            <Select icon={Layers} label="Environment" value={environment} onChange={(v) => setParam("environment", v)}>
              <option value="">All environments</option>
              {summary?.environments.map((e) => (
                <option key={e} value={e}>
                  {e}
                </option>
              ))}
            </Select>
          )}
          <Select icon={Signal} label="Level" value={level} onChange={(v) => setParam("level", v)}>
            <option value="">All levels</option>
            {LEVELS.map((l) => (
              <option key={l} value={l}>
                {l[0].toUpperCase() + l.slice(1)}
              </option>
            ))}
          </Select>
          <Select icon={Boxes} label="Type" value={kind} onChange={(v) => setParam("kind", v)}>
            {KINDS.map((k) => (
              <option key={k.value} value={k.value}>
                {k.label}
              </option>
            ))}
          </Select>
        </div>

        <Panel>
          <div className={cx(GRID, "h-11 border-b border-border bg-surface-2 px-4 text-xs font-semibold tracking-wide text-muted uppercase")}>
            <div>
              {issues.length > 0 && (
                <Checkbox label="Select all issues" checked={selection.all} indeterminate={selection.some} onChange={selection.setAll} />
              )}
            </div>
            {selection.selected.size > 0 ? (
              <div className="col-span-2 flex flex-wrap items-center gap-2 normal-case md:col-span-4">
                <span className="mr-1 font-medium text-fg">{selection.selected.size} selected</span>
                {status !== "resolved" && (
                  <Button size="sm" onClick={() => setStatus([...selection.selected], "resolved")}>
                    <Check className="size-3.5" /> Resolve
                  </Button>
                )}
                {status !== "ignored" && (
                  <Button size="sm" onClick={() => setStatus([...selection.selected], "ignored")}>
                    <EyeOff className="size-3.5" /> Ignore
                  </Button>
                )}
                {status !== "unresolved" && (
                  <Button size="sm" onClick={() => setStatus([...selection.selected], "unresolved")}>
                    <RotateCcw className="size-3.5" /> Unresolve
                  </Button>
                )}
                {canDelete && (
                  <Button size="sm" onClick={() => remove([...selection.selected])} className="hover:text-[#e03e2f]">
                    <Trash2 className="size-3.5" /> Delete
                  </Button>
                )}
              </div>
            ) : (
              <>
                <div className="flex items-center gap-1.5"><Bug className="size-3.5" />{data ? plural(issues.length, filtered ? "matching issue" : "issue") : "Issues"}</div>
                <div className="hidden items-center gap-1.5 md:flex"><ChartColumn className="size-3.5" /> Graph · 24h</div>
                <div className="flex items-center justify-end gap-1.5"><Activity className="size-3.5" /> <span className="hidden sm:inline">Events</span></div>
                <div className="hidden items-center justify-end gap-1.5 md:flex"><Users className="size-3.5" /> Users</div>
              </>
            )}
          </div>

          {error ? (
            <EmptyState icon={<TriangleAlert className="size-6" />} title="Couldn't load issues">
              {String(error.message)}
            </EmptyState>
          ) : isLoading && !data ? (
            <div className="divide-y divide-border">
              {[0, 1, 2, 3].map((i) => (
                <div key={i} className="space-y-2 px-4 py-4 pl-15">
                  <Skeleton className="h-4 w-2/3" />
                  <Skeleton className="h-3 w-1/3" />
                </div>
              ))}
            </div>
          ) : issues.length === 0 ? (
            <EmptyState icon={<Inbox className="size-6" />} title={filtered ? "No issues match these filters" : status === "unresolved" ? "No unresolved issues" : `No ${status === "all" ? "" : status + " "}issues`}>
              {filtered ? (
                <Button size="sm" className="mt-3" onClick={() => router.replace(pathname)}>
                  Clear filters
                </Button>
              ) : (
                "Issues reported for this project will show up here as they happen."
              )}
            </EmptyState>
          ) : (
            <ul className="divide-y divide-border">
              {issues.map((issue) => (
                <IssueRow
                  key={issue.id}
                  issue={issue}
                  selectable
                  selected={selection.selected.has(issue.id)}
                  onSelect={(on) => selection.toggle(issue.id, on)}
                />
              ))}
            </ul>
          )}
        </Panel>
      </PageBody>
    </>
  );
}

function IssueRow({
  issue,
  selectable,
  selected,
  onSelect,
}: {
  issue: Issue;
  selectable: boolean;
  selected: boolean;
  onSelect: (on: boolean) => void;
}) {
  const [type, ...rest] = issue.title.split(": ");
  const message = rest.join(": ");
  return (
    <li className={cx(GRID, "group relative px-4 py-3 hover:bg-surface-2", selected && "bg-accent-soft hover:bg-accent-soft")}>
      <div className="relative z-10 self-start pt-0.5">
        {selectable && <Checkbox label="Select issue" checked={selected} onChange={onSelect} />}
      </div>
      <div className="min-w-0">
        <Link href={`/issues/${issue.id}`} className="line-clamp-2 text-[15px] wrap-break-word text-fg md:line-clamp-1 after:absolute after:inset-0 group-hover:text-link">
          {message ? (
            <>
              <span className="font-semibold">{type}</span>
              <span className="text-fg-2"> {message}</span>
            </>
          ) : (
            <span className="font-semibold">{issue.title}</span>
          )}
        </Link>
        {issue.culprit && (
          <div className="mt-0.5 flex items-center gap-1 truncate text-[13px] text-muted">
            <Code className="size-3 shrink-0" />
            <span className="truncate">{issue.culprit}</span>
          </div>
        )}
        <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted">
          <span className="inline-flex items-center gap-0.5 font-mono text-[11px] font-medium text-fg-2">
            <Hash className="size-3 text-muted" />
            {issue.shortId}
          </span>
          <LevelBadge level={issue.level} />
          {issue.substatus === "regressed" && <span className="rounded bg-[#e03e2f]/10 px-1.5 py-px font-semibold text-[#d0382a] dark:text-[#f37a6e]">Regressed</span>}
          {issue.substatus === "new" && <span className="rounded bg-accent-soft px-1.5 py-px font-semibold text-link">New</span>}
          {issue.status === "resolved" && <span className="rounded bg-[#2ba185]/12 px-1.5 py-px font-semibold text-[#228a71] dark:text-[#5fd0b0]">Resolved</span>}
          {issue.status === "ignored" && <span className="rounded bg-surface-3 px-1.5 py-px font-semibold">Ignored</span>}
          {issue.handled === false && (
            <span className="inline-flex items-center gap-1 font-semibold text-[#e03e2f]">
              <TriangleAlert className="size-3" /> Unhandled
            </span>
          )}
          <span className="inline-flex items-center gap-1">
            <Clock className="size-3" />
            <RelativeTime date={issue.lastSeen} />
            <span className="text-border-strong">|</span>
            <Age date={issue.firstSeen} />
          </span>
          {issue.kind !== "event" && (
            <span className="inline-flex items-center gap-1 font-medium">
              <Boxes className="size-3" /> {issue.kind}
            </span>
          )}
          {issue.environment && (
            <span className="inline-flex items-center gap-1">
              <Layers className="size-3" /> {issue.environment}
            </span>
          )}
          {issue.release && (
            <span className="inline-flex min-w-0 items-center gap-1">
              <Rocket className="size-3 shrink-0" /> <span className="truncate">{issue.release}</span>
            </span>
          )}
        </div>
      </div>
      <div className="hidden md:block">
        <Sparkline data={issue.trend} />
      </div>
      <div className="text-right text-[15px] font-medium text-fg tabular-nums">{compact(issue.count)}</div>
      <div className="hidden text-right text-[15px] font-medium text-fg tabular-nums md:block">{compact(issue.users)}</div>
    </li>
  );
}

function Select({
  icon: Icon,
  label,
  value,
  onChange,
  children,
}: {
  icon: LucideIcon;
  label: string;
  value: string;
  onChange: (v: string) => void;
  children: React.ReactNode;
}) {
  return (
    <div className="relative">
      <Icon className={cx("pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2", value ? "text-link" : "text-muted")} />
      <select
        aria-label={label}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className={cx(
          "h-9 rounded-md border bg-surface pr-2.5 pl-8 text-sm shadow-[0_1px_2px_rgb(43_34_51/0.06)] outline-none focus:border-accent",
          value ? "border-accent text-link" : "border-border text-fg-2",
        )}
      >
        {children}
      </select>
    </div>
  );
}

function SearchBox({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const [text, setText] = useState(value);
  const input = useRef<HTMLInputElement>(null);

  // Sync when the URL changes externally (e.g. "Clear filters").
  const [prev, setPrev] = useState(value);
  if (prev !== value) {
    setPrev(value);
    setText(value);
  }

  // Latest callback without restarting the debounce when the parent re-renders.
  const onChangeRef = useRef(onChange);
  useEffect(() => {
    onChangeRef.current = onChange;
  });

  useEffect(() => {
    if (text === value) return;
    const t = setTimeout(() => onChangeRef.current(text.trim()), 250);
    return () => clearTimeout(t);
  }, [text, value]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement;
      if (e.key === "/" && !["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName)) {
        e.preventDefault();
        input.current?.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return (
    <div className="relative min-w-60 flex-1">
      <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted" />
      <input
        ref={input}
        type="search"
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => e.key === "Escape" && setText("")}
        placeholder="Search issues by title or culprit…"
        className="h-9 w-full rounded-md border border-border bg-surface pr-16 pl-9 text-sm shadow-[0_1px_2px_rgb(43_34_51/0.06)] outline-none placeholder:text-muted focus:border-accent focus:ring-2 focus:ring-accent/20 [&::-webkit-search-cancel-button]:hidden"
      />
      <div className="absolute top-1/2 right-2 flex -translate-y-1/2 items-center">
        {text ? (
          <Button size="icon" variant="ghost" className="size-6" aria-label="Clear search" onClick={() => setText("")}>
            <X className="size-3.5" />
          </Button>
        ) : (
          <Kbd>/</Kbd>
        )}
      </div>
    </div>
  );
}
