"use client";

import Link from "next/link";
import useSWR from "swr";
import { Activity, Bug, ChartColumn, ChevronRight, Clock, MoreHorizontal, Plug, Radio, Trash2, TriangleAlert, type LucideIcon } from "lucide-react";
import { deleteProjects } from "@/lib/api";
import { projectHref } from "@/lib/routes";
import { compact, plural } from "@/lib/format";
import type { Meta, ProjectSummary } from "@/lib/types";
import { useSelection } from "@/lib/use-selection";
import { PageBody, PageHeader } from "./app-shell";
import { useConfirm } from "./confirm";
import { DsnSetup } from "./dsn-setup";
import { PlatformIcon } from "./platform-icon";
import { Button, Checkbox, EmptyState, LEVELS, Panel, RelativeTime, Skeleton, Sparkline, cx, levelStyle } from "./ui";

export function ProjectsView() {
  const { data, error, isLoading, mutate } = useSWR<{ projects: ProjectSummary[] }>("/api/v1/projects");
  const { data: meta } = useSWR<Meta>("/api/v1/meta");
  const projects = data?.projects ?? [];
  const selection = useSelection(projects.map((p) => p.projectId));
  const confirm = useConfirm();
  const canDelete = meta?.deleteEnabled ?? false;

  const remove = async (ids: string[]) => {
    const ok = await confirm({
      title: ids.length === 1 ? `Delete project ${ids[0]}?` : `Delete ${ids.length} projects?`,
      description: "Every issue and captured event in these projects is permanently removed.",
    });
    if (!ok) return;
    await deleteProjects(ids);
    selection.clear();
    mutate();
  };

  const totals = projects.reduce((t, p) => ({ issues: t.issues + p.issues, events: t.events + p.events }), { issues: 0, events: 0 });

  return (
    <>
      <PageHeader
        title="Projects"
        subtitle={
          data
            ? `${plural(projects.length, "project")} · ${plural(totals.issues, "issue")} · ${plural(totals.events, "event")}`
            : "Everything your apps reported, grouped by DSN project ID."
        }
        actions={
          canDelete &&
          selection.selected.size > 0 && (
            <Button variant="danger" onClick={() => remove([...selection.selected])}>
              <Trash2 className="size-3.5" /> Delete {selection.selected.size}
            </Button>
          )
        }
      />
      <PageBody className="space-y-6">
        {error ? (
          <Panel>
            <EmptyState icon={<TriangleAlert className="size-6" />} title="Couldn't reach the API">
              {String(error.message)}
            </EmptyState>
          </Panel>
        ) : isLoading ? (
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-44 rounded-lg" />
            ))}
          </div>
        ) : projects.length === 0 ? (
          <Panel>
            <EmptyState icon={<Radio className="size-6" />} title="Waiting for the first event">
              <p>Point a Sentry SDK at this server and trigger an error. It will show up here instantly.</p>
              <div className="mt-6">
                <DsnSetup />
              </div>
            </EmptyState>
          </Panel>
        ) : (
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {projects.map((p) => (
              <ProjectCard
                key={p.projectId}
                project={p}
                selectable={canDelete}
                selected={selection.selected.has(p.projectId)}
                onSelect={(on) => selection.toggle(p.projectId, on)}
                onDelete={() => remove([p.projectId])}
              />
            ))}
          </div>
        )}

        {projects.length > 0 && (
          <details className="group">
            <summary className="flex cursor-pointer items-center gap-1.5 text-sm font-medium text-link">
              <ChevronRight className="size-4 transition-transform group-open:rotate-90" />
              <Plug className="size-4" />
              Connect another app
            </summary>
            <Panel className="mt-3" bodyClassName="p-4">
              <DsnSetup projectId={String(nextProjectId(projects))} />
            </Panel>
          </details>
        )}
      </PageBody>
    </>
  );
}

function ProjectCard({
  project: p,
  selectable,
  selected,
  onSelect,
  onDelete,
}: {
  project: ProjectSummary;
  selectable: boolean;
  selected: boolean;
  onSelect: (on: boolean) => void;
  onDelete: () => void;
}) {
  const last24h = p.trend.reduce((a, b) => a + b, 0);
  return (
    <div
      className={cx(
        "group relative flex flex-col rounded-lg border bg-surface shadow-[0_1px_2px_rgb(43_34_51/0.04)] transition-shadow hover:shadow-md",
        selected ? "border-accent ring-1 ring-accent" : "border-border",
      )}
    >
      <div className="flex items-center gap-3 px-4 pt-4">
        <PlatformIcon platform={p.platform} className="size-8 rounded-md text-[11px]" />
        <div className="min-w-0 flex-1">
          <Link href={projectHref(p.projectId)} className="block truncate text-[15px] font-semibold after:absolute after:inset-0 hover:text-link">
            Project {p.projectId}
          </Link>
          <div className="text-xs text-muted">{p.platform || "unknown platform"}</div>
        </div>
        {selectable && (
          <div className="relative z-10 flex items-center gap-1">
            <Button
              size="icon"
              variant="ghost"
              aria-label={`Delete project ${p.projectId}`}
              title="Delete project"
              className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
              onClick={onDelete}
            >
              <Trash2 className="size-3.5" />
            </Button>
            <Checkbox label={`Select project ${p.projectId}`} checked={selected} onChange={onSelect} />
          </div>
        )}
        {!selectable && <MoreHorizontal className="size-4 text-muted" />}
      </div>

      <div className="px-4 pt-4">
        <div className="flex items-baseline justify-between text-xs text-muted">
          <span className="flex items-center gap-1"><ChartColumn className="size-3" /> Events, last 24 hours</span>
          <span className="font-semibold text-fg tabular-nums">{last24h.toLocaleString()}</span>
        </div>
        <Sparkline data={p.trend} className="mt-2 h-12" />
      </div>

      <div className="mt-4 grid grid-cols-3 divide-x divide-border border-t border-border text-center">
        <Stat icon={Bug} label="Issues" value={compact(p.issues)} />
        <Stat icon={Activity} label="Events" value={compact(p.events)} />
        <Stat icon={Clock} label="Last event" value={<RelativeTime date={p.lastSeen} />} />
      </div>
      <LevelBar levels={p.levels} total={p.issues} />
    </div>
  );
}

function Stat({ icon: Icon, label, value }: { icon: LucideIcon; label: string; value: React.ReactNode }) {
  return (
    <div className="px-2 py-2.5">
      <div className="flex items-center justify-center gap-1 text-[11px] font-medium tracking-wide text-muted uppercase">
        <Icon className="size-3" />
        {label}
      </div>
      <div className="mt-0.5 text-sm font-semibold tabular-nums">{value}</div>
    </div>
  );
}

function LevelBar({ levels, total }: { levels: Record<string, number>; total: number }) {
  const known = [...LEVELS, ...Object.keys(levels).filter((l) => !(LEVELS as readonly string[]).includes(l))];
  return (
    <div
      className="flex h-1 overflow-hidden rounded-b-lg"
      title={known
        .filter((l) => levels[l])
        .map((l) => `${levels[l]} ${l}`)
        .join(", ")}
    >
      {known.map((l) => (levels[l] ? <div key={l} className={levelStyle(l).bar} style={{ width: `${(levels[l] / total) * 100}%` }} /> : null))}
    </div>
  );
}

function nextProjectId(projects: ProjectSummary[]) {
  const nums = projects.map((p) => Number(p.projectId)).filter(Number.isInteger);
  return nums.length ? Math.max(...nums) + 1 : 1;
}
