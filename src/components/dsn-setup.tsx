"use client";

import { useState, useSyncExternalStore } from "react";
import { KeyRound } from "lucide-react";
import { dsnFor } from "@/lib/format";
import { CodeBlock } from "./code-block";
import { PlatformIcon } from "./platform-icon";
import { CopyButton, cx } from "./ui";

const SNIPPETS: Record<string, { lang: string; platform: string; code: (dsn: string) => string }> = {
  Python: {
    lang: "python",
    platform: "python",
    code: (dsn) => `# pip install sentry-sdk
import sentry_sdk

sentry_sdk.init(dsn="${dsn}")

raise ValueError("Oops, something went wrong!")`,
  },
  "Node.js": {
    lang: "javascript",
    platform: "node",
    code: (dsn) => `// npm install @sentry/node
const Sentry = require("@sentry/node");

Sentry.init({ dsn: "${dsn}" });

Sentry.captureException(new Error("Oops, something went wrong!"));`,
  },
  Go: {
    lang: "go",
    platform: "go",
    code: (dsn) => `// go get github.com/getsentry/sentry-go
sentry.Init(sentry.ClientOptions{Dsn: "${dsn}"})
defer sentry.Flush(2 * time.Second)

sentry.CaptureException(errors.New("oops, something went wrong"))`,
  },
  Browser: {
    lang: "javascript",
    platform: "javascript",
    code: (dsn) => `// npm install @sentry/browser
import * as Sentry from "@sentry/browser";

Sentry.init({ dsn: "${dsn}" });`,
  },
};

const noop = () => () => {};

export function DsnSetup({ projectId = "1", compact = false }: { projectId?: string; compact?: boolean }) {
  const [tab, setTab] = useState("Python");
  // The DSN depends on the browser's location, so compute it client-side only.
  const dsn = useSyncExternalStore(noop, () => dsnFor(projectId), () => "");
  const snippet = SNIPPETS[tab];

  return (
    <div className="w-full text-left">
      <div className="flex items-center gap-2 rounded-lg border border-border bg-surface-2 py-1 pr-1 pl-3 font-mono text-sm">
        <KeyRound className="size-3.5 shrink-0 text-muted" />
        <span className="shrink-0 text-xs text-muted">DSN</span>
        <span className="truncate">{dsn}</span>
        <CopyButton text={dsn} label="Copy DSN" className="ml-auto shrink-0" />
      </div>
      {!compact && (
        <>
          <p className="mt-2 text-xs text-muted">
            Any key works and the path number becomes the project ID, so use a different number per app.
          </p>
          <div className="mt-4 overflow-hidden rounded-lg border border-border">
            <div className="flex gap-1 border-b border-border bg-surface-2/60 px-2 pt-2" role="tablist">
              {Object.keys(SNIPPETS).map((name) => (
                <button
                  key={name}
                  role="tab"
                  aria-selected={tab === name}
                  onClick={() => setTab(name)}
                  className={cx(
                    "-mb-px flex items-center gap-1.5 rounded-t-md border border-transparent px-3 py-1.5 text-xs font-medium outline-none focus-visible:ring-2 focus-visible:ring-accent/40",
                    tab === name ? "border-border border-b-code-bg bg-code-bg text-fg" : "text-muted hover:text-fg",
                  )}
                >
                  <PlatformIcon platform={SNIPPETS[name].platform} className="size-4" />
                </button>
              ))}
            </div>
            <div className="relative">
              <CopyButton text={snippet.code(dsn)} label="Copy snippet" className="absolute top-2 right-2 z-10" />
              <CodeBlock code={snippet.code(dsn)} language={snippet.lang} className="py-3" />
            </div>
          </div>
        </>
      )}
    </div>
  );
}
