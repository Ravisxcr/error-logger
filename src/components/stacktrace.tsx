"use client";

import { useState } from "react";
import { Braces, Bug, ChevronDown, FileCode, Library, Link2, Package } from "lucide-react";
import { frameLanguage } from "@/lib/format";
import type { Frame, SentryException } from "@/lib/types";
import { CodeBlock, type CodeLine } from "./code-block";
import { KeyValues } from "./issue-view";
import { cx } from "./ui";

export function ExceptionView({
  exception,
  platform,
  caption,
}: {
  exception: SentryException;
  platform?: string;
  caption?: string;
}) {
  const frames = exception.stacktrace?.frames ?? [];
  const hasAppFrames = frames.some((f) => f.in_app);
  const [mostRelevant, setMostRelevant] = useState(hasAppFrames);
  const [newestFirst, setNewestFirst] = useState(true);

  // Sentry sends frames oldest-first; the crash site is the last frame.
  const indexed = frames.map((frame, index) => ({ frame, index }));
  const visible = indexed.filter(({ frame }) => !mostRelevant || frame.in_app);
  const ordered = newestFirst ? [...visible].reverse() : visible;
  const crashIndex = [...indexed].reverse().find(({ frame }) => frame.in_app)?.index ?? frames.length - 1;
  const mechanism = exception.mechanism;

  return (
    <div>
      {caption && (
        <div className="mb-1.5 flex items-center gap-1.5 text-xs font-semibold tracking-wide text-muted uppercase">
          {caption === "Caused by" ? <Link2 className="size-3.5" /> : <Bug className="size-3.5" />}
          {caption}
        </div>
      )}
      <div className="flex flex-wrap items-start gap-3">
        <div className="min-w-0 flex-1">
          <h3 className="flex items-center gap-2 text-[15px] font-semibold">
            <span className="flex size-6 items-center justify-center rounded-md bg-[#e03e2f]/10 text-[#d0382a] dark:text-[#f37a6e]">
              <Bug className="size-3.5" />
            </span>
            {exception.type || "Error"}
          </h3>
          {exception.value && <p className="mt-0.5 text-[13px] wrap-break-word whitespace-pre-wrap text-fg-2">{exception.value}</p>}
          {mechanism && (
            <div className="mt-2 flex flex-wrap gap-1.5 text-xs">
              {mechanism.type && <MechanismTag k="mechanism" v={mechanism.type} />}
              {mechanism.handled !== undefined && <MechanismTag k="handled" v={mechanism.handled ? "yes" : "no"} bad={!mechanism.handled} />}
            </div>
          )}
        </div>
        {frames.length > 0 && (
          <div className="flex flex-wrap items-center gap-2">
            {hasAppFrames && (
              <Segmented
                options={[
                  [true, "Most Relevant"],
                  [false, "Full Stack Trace"],
                ]}
                value={mostRelevant}
                onChange={setMostRelevant}
              />
            )}
            <select
              aria-label="Frame order"
              value={newestFirst ? "newest" : "oldest"}
              onChange={(e) => setNewestFirst(e.target.value === "newest")}
              className="h-7 rounded-md border border-border bg-surface px-2 text-xs text-fg-2"
            >
              <option value="newest">Newest first</option>
              <option value="oldest">Oldest first</option>
            </select>
          </div>
        )}
      </div>

      {frames.length === 0 ? (
        <p className="mt-3 text-[13px] text-muted">No stack trace was sent with this exception.</p>
      ) : (
        <div className="mt-3 overflow-hidden rounded-md border border-border">
          <div className="divide-y divide-border">
            {ordered.map(({ frame, index }) => (
              <FrameRow key={index} frame={frame} platform={platform} defaultOpen={index === crashIndex} />
            ))}
          </div>
          {mostRelevant && visible.length < frames.length && (
            <button
              onClick={() => setMostRelevant(false)}
              className="w-full border-t border-border bg-surface-2 px-4 py-2 text-left text-xs font-medium text-link hover:bg-surface-3"
            >
              <Library className="mr-1.5 inline size-3.5 align-[-2px]" />
              Show {frames.length - visible.length} more frames from libraries
            </button>
          )}
        </div>
      )}
    </div>
  );
}

function FrameRow({ frame, platform, defaultOpen }: { frame: Frame; platform?: string; defaultOpen: boolean }) {
  const hasContext = Boolean(frame.context_line || frame.pre_context?.length || frame.post_context?.length);
  const vars = Object.entries(frame.vars ?? {});
  const expandable = hasContext || vars.length > 0;
  const file = frame.filename || frame.abs_path || frame.module || "<unknown>";

  return (
    <details open={defaultOpen && expandable} className="group/frame">
      <summary
        className={cx(
          "flex items-center gap-2 px-3 py-2 text-[13px]",
          frame.in_app ? "bg-surface" : "bg-surface-2 text-muted",
          expandable ? "cursor-pointer hover:bg-surface-3" : "cursor-default",
        )}
      >
        {frame.in_app ? (
          <FileCode className="size-3.5 shrink-0 text-accent" />
        ) : (
          <Package className="size-3.5 shrink-0 text-muted" />
        )}
        <span className="min-w-0 flex-1 truncate">
          <span className={cx("font-semibold", frame.in_app ? "text-fg" : "text-fg-2")}>{file}</span>
          {frame.function && (
            <>
              <span className="text-muted"> in </span>
              <span className={cx("font-semibold", frame.in_app ? "text-fg" : "text-fg-2")}>{frame.function}</span>
            </>
          )}
          {frame.lineno ? (
            <>
              <span className="text-muted"> at line </span>
              <span className="font-medium text-fg-2">
                {frame.lineno}
                {frame.colno ? `:${frame.colno}` : ""}
              </span>
            </>
          ) : null}
        </span>
        {frame.in_app && (
          <span className="shrink-0 rounded-full border border-accent/40 bg-accent-soft px-2 py-px text-[11px] font-semibold text-link">In App</span>
        )}
        <ChevronDown
          className={cx("size-4 shrink-0 text-muted transition-transform group-open/frame:rotate-180", !expandable && "invisible")}
        />
      </summary>
      {expandable && (
        <div className="border-t border-border">
          {hasContext && <FrameContext frame={frame} language={frameLanguage(frame, platform)} />}
          {vars.length > 0 && (
            <div className="border-t border-border bg-surface p-3">
              <div className="mb-2 flex items-center gap-1.5 text-xs font-semibold tracking-wide text-muted uppercase">
                <Braces className="size-3.5" /> Local variables
              </div>
              <KeyValues entries={vars} />
            </div>
          )}
        </div>
      )}
    </details>
  );
}

function FrameContext({ frame, language }: { frame: Frame; language: string }) {
  const pre = frame.pre_context ?? [];
  const post = frame.post_context ?? [];
  const source = [...pre, frame.context_line ?? "", ...post];
  const lineno = frame.lineno ?? 0;
  const start = lineno ? Math.max(1, lineno - pre.length) : 0;
  const lines: CodeLine[] = source.map((_, i) => ({
    number: lineno ? start + i : undefined,
    current: i === pre.length,
  }));
  return <CodeBlock code={source.join("\n")} language={language} lines={lines} className="py-1.5" />;
}

function MechanismTag({ k, v, bad }: { k: string; v: string; bad?: boolean }) {
  return (
    <span className="inline-flex overflow-hidden rounded border border-border">
      <span className="bg-surface-2 px-1.5 py-px text-muted">{k}</span>
      <span className={cx("px-1.5 py-px font-medium", bad ? "text-[#e03e2f]" : "text-fg-2")}>{v}</span>
    </span>
  );
}

function Segmented<T extends string | boolean>({
  options,
  value,
  onChange,
}: {
  options: [T, string][];
  value: T;
  onChange: (v: T) => void;
}) {
  return (
    <div className="flex overflow-hidden rounded-md border border-border text-xs">
      {options.map(([v, label], i) => (
        <button
          key={String(v)}
          onClick={() => onChange(v)}
          aria-pressed={value === v}
          className={cx(
            "h-7 px-2.5 font-medium whitespace-nowrap",
            i > 0 && "border-l border-border",
            value === v ? "bg-accent-soft text-link" : "bg-surface text-muted hover:text-fg",
          )}
        >
          {label}
        </button>
      ))}
    </div>
  );
}
