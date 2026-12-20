"use client";

import { useState } from "react";
import { Activity, Database, Globe, MousePointerClick, Navigation, Terminal, TriangleAlert } from "lucide-react";
import { clockTime, parseTimestamp, stringify } from "@/lib/format";
import type { Breadcrumb } from "@/lib/types";
import { cx, levelStyle } from "./ui";

const COLLAPSED = 8;

function crumbIcon(c: Breadcrumb) {
  const kind = `${c.type ?? ""} ${c.category ?? ""}`.toLowerCase();
  if (c.level === "error" || c.level === "fatal") return { icon: TriangleAlert, color: "bg-[#e03e2f]" };
  if (/http|fetch|xhr/.test(kind)) return { icon: Globe, color: "bg-[#2ba185]" };
  if (/db|query|sql/.test(kind)) return { icon: Database, color: "bg-[#8a3fb5]" };
  if (/navigation/.test(kind)) return { icon: Navigation, color: "bg-[#3d74db]" };
  if (/ui|click/.test(kind)) return { icon: MousePointerClick, color: "bg-[#6c5fc7]" };
  if (/console|log/.test(kind)) return { icon: Terminal, color: "bg-[#80708f]" };
  return { icon: Activity, color: "bg-[#80708f]" };
}

export function BreadcrumbTable({ crumbs }: { crumbs: Breadcrumb[] }) {
  const [expanded, setExpanded] = useState(false);
  // Most recent first: the crumbs closest to the error matter most.
  const ordered = [...crumbs].reverse();
  const shown = expanded ? ordered : ordered.slice(0, COLLAPSED);
  const tableCols = "sm:grid-cols-[2.5rem_8rem_minmax(0,1fr)_4.5rem_5.5rem] sm:items-start sm:gap-3";
  const rowCols = `sm:grid ${tableCols}`;

  return (
    <div className="overflow-hidden rounded-md border border-border">
      <div className={cx("hidden border-b border-border bg-surface-2 px-3 py-2 text-xs font-semibold tracking-wide text-muted uppercase sm:grid", tableCols)}>
        <span>Type</span>
        <span>Category</span>
        <span>Description</span>
        <span>Level</span>
        <span className="text-right">Time</span>
      </div>
      <ol className="divide-y divide-border">
        {shown.map((c, i) => {
          const ts = parseTimestamp(c.timestamp);
          const data = c.data && Object.keys(c.data).length ? c.data : null;
          const { icon: Icon, color } = crumbIcon(c);
          return (
            // Phones: icon beside a stacked card (category · level · time, then
            // the description). sm and up: the same nodes laid out as table
            // columns via `sm:contents` and explicit grid placement.
            <li key={i} className={cx("flex gap-3 px-3 py-2 text-[13px]", rowCols, i === 0 && "bg-accent-soft/50")}>
              <span className={cx("flex size-6 shrink-0 items-center justify-center rounded-full text-white sm:col-start-1 sm:row-start-1", color)}>
                <Icon className="size-3.5" />
              </span>
              <div className="min-w-0 flex-1 sm:contents">
                <div className="flex items-baseline gap-2 sm:contents">
                  <span className="min-w-0 truncate pt-0.5 font-medium sm:col-start-2 sm:row-start-1" title={c.category || c.type}>
                    {c.category || c.type || "default"}
                  </span>
                  <span className={cx("shrink-0 pt-0.5 text-xs font-medium capitalize sm:col-start-4 sm:row-start-1", levelStyle(c.level ?? "info").text)}>
                    {c.level ?? "info"}
                  </span>
                  <span className="ml-auto shrink-0 pt-0.5 text-right font-mono text-xs text-muted tabular-nums sm:col-start-5 sm:row-start-1 sm:ml-0">
                    {ts ? clockTime(ts) : "—"}
                  </span>
                </div>
                <div className="min-w-0 pt-0.5 sm:col-start-3 sm:row-start-1">
                  {c.message && <p className="wrap-break-word whitespace-pre-wrap">{c.message}</p>}
                  {data && (
                    <pre className="mt-1 overflow-x-auto rounded bg-surface-2 px-2 py-1 font-mono text-xs text-fg-2">
                      {Object.entries(data)
                        .map(([k, v]) => `${k}: ${stringify(v)}`)
                        .join("\n")}
                    </pre>
                  )}
                </div>
              </div>
            </li>
          );
        })}
      </ol>
      {ordered.length > COLLAPSED && (
        <button
          onClick={() => setExpanded((e) => !e)}
          className="w-full border-t border-border bg-surface-2 px-3 py-2 text-left text-xs font-medium text-link hover:bg-surface-3"
        >
          {expanded ? "Show fewer" : `Show ${ordered.length - COLLAPSED} older breadcrumbs`}
        </button>
      )}
    </div>
  );
}
