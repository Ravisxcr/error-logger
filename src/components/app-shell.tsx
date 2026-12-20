"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import useSWR from "swr";
import { Bug, ChartColumn, FolderKanban, LayoutGrid, Menu, MessageSquareText, Moon, PanelLeftClose, PanelLeftOpen, Rocket, Sun, X, type LucideIcon } from "lucide-react";
import { compact } from "@/lib/format";
import { projectHref, type ProjectSection } from "@/lib/routes";
import type { ProjectSummary } from "@/lib/types";
import { useLiveStatus } from "./providers";
import { PlatformIcon } from "./platform-icon";
import { cx } from "./ui";

export function AppShell({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-screen">
      <aside data-rail className="sticky top-0 hidden h-screen w-60 rail:w-14 shrink-0 flex-col bg-[linear-gradient(294deg,#2f1937_35%,#452650_62%,#52305c_100%)] text-[#cfc2db] lg:flex">
        <Brand />
        <Suspense>
          <SidebarNav />
        </Suspense>
        <SidebarFooter />
      </aside>
      <div className="flex min-w-0 flex-1 flex-col">
        <MobileBar />
        <main className="flex-1">{children}</main>
      </div>
    </div>
  );
}

function Brand() {
  return (
    <Link href="/" className="flex h-16 shrink-0 items-center gap-2.5 px-5 text-[15px] font-semibold text-white rail:justify-center rail:px-0" title="Error Logger">
      <span className="flex size-8 items-center justify-center rounded-lg bg-white/12 ring-1 ring-white/15">
        <Bug className="size-[18px]" />
      </span>
      <span className="rail:sr-only">Error Logger</span>
    </Link>
  );
}

function SidebarNav() {
  const pathname = usePathname();
  const openId = useSearchParams().get("id");
  const { data } = useSWR<{ projects: ProjectSummary[] }>("/api/v1/projects");
  const projects = data?.projects ?? [];

  return (
    <nav className="flex-1 overflow-y-auto px-3 py-2">
      <NavItem href="/" active={pathname === "/"} icon={<LayoutGrid className="size-4" />}>
        Projects
      </NavItem>
      <div className="mt-6 mb-2 flex items-center gap-1.5 px-2 text-[11px] font-semibold tracking-wider text-[#a28fb3] uppercase rail:justify-center rail:px-0" title="Issues by project">
        <FolderKanban className="size-3.5" /> <span className="rail:sr-only">Issues by project</span>
      </div>
      {projects.length === 0 && <p className="px-2 text-xs text-[#a28fb3] rail:hidden">No projects yet</p>}
      {projects.map((p) => {
        const open = pathname.startsWith("/project") && openId === p.projectId;
        return (
          <div key={p.projectId}>
            <NavItem
              href={projectHref(p.projectId)}
              active={open && pathname === "/project"}
              icon={<PlatformIcon platform={p.platform} className="size-4" />}
              badge={compact(p.issues)}
              title={`Project ${p.projectId}`}
            >
              Project {p.projectId}
            </NavItem>
            {open && (
              <div className="mb-1 ml-4 border-l border-white/10 pl-2 rail:ml-0 rail:border-l-0 rail:pl-0">
                {PROJECT_SECTIONS.map(([slug, label, Icon]) => (
                  <NavItem key={slug} href={projectHref(p.projectId, slug)} active={pathname === `/project/${slug}`} icon={<Icon className="size-3.5" />} title={label}>
                    {label}
                  </NavItem>
                ))}
              </div>
            )}
          </div>
        );
      })}
    </nav>
  );
}

// Per-project sections other than the issue stream, as in Sentry's sidebar.
const PROJECT_SECTIONS: [ProjectSection, string, LucideIcon][] = [
  ["releases", "Releases", Rocket],
  ["feedback", "User Feedback", MessageSquareText],
  ["stats", "Stats", ChartColumn],
];

function NavItem({
  href,
  active,
  icon,
  badge,
  title,
  children,
}: {
  href: string;
  active: boolean;
  icon: React.ReactNode;
  badge?: string;
  /** Tooltip; defaults to the label when it is plain text. */
  title?: string;
  children: React.ReactNode;
}) {
  return (
    <Link
      href={href}
      title={title ?? (typeof children === "string" ? children : undefined)}
      className={cx(
        "relative mb-0.5 flex h-9 items-center gap-2.5 rounded-md px-2 text-sm transition-colors rail:justify-center rail:gap-0 rail:px-0",
        active ? "bg-white/12 font-medium text-white" : "hover:bg-white/6 hover:text-white",
      )}
    >
      {active && <span className="absolute top-1.5 bottom-1.5 -left-3 w-1 rounded-r bg-[#a796f7]" />}
      {icon}
      <span className="truncate rail:sr-only">{children}</span>
      {badge && <span className="ml-auto rounded-full bg-white/10 px-1.5 text-[11px] text-[#dccfe7] tabular-nums rail:hidden">{badge}</span>}
    </Link>
  );
}

function SidebarFooter() {
  return (
    <div className="space-y-1 border-t border-white/10 p-3">
      <div className="flex items-center gap-1 rail:flex-col">
        <LiveIndicator />
        <ThemeToggle className="ml-auto text-[#cfc2db] hover:bg-white/10 hover:text-white rail:ml-0" />
        <SidebarToggle />
      </div>
    </div>
  );
}

// The state lives on <html>, like the theme, so it is applied before first paint.
function SidebarToggle() {
  const toggle = () => {
    const root = document.documentElement;
    const collapse = root.dataset.sidebar !== "collapsed";
    if (collapse) root.dataset.sidebar = "collapsed";
    else delete root.dataset.sidebar;
    try {
      localStorage.setItem("sidebar", collapse ? "collapsed" : "expanded");
    } catch {}
  };
  return (
    <button
      type="button"
      onClick={toggle}
      aria-label="Toggle sidebar"
      title="Toggle sidebar"
      // Hidden in the mobile drawer, which has its own close button.
      className="hidden size-7 items-center justify-center rounded-md hover:bg-white/10 hover:text-white lg:flex [[role=dialog]_&]:hidden"
    >
      <PanelLeftClose className="size-4 rail:hidden" />
      <PanelLeftOpen className="hidden size-4 rail:block" />
    </button>
  );
}

function MobileBar() {
  const [open, setOpen] = useState(false);

  // Close the drawer on Escape, and stop the page scrolling behind it.
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    window.addEventListener("keydown", onKey);
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = "";
    };
  }, [open]);

  return (
    <>
      <div className="sticky top-0 z-30 flex h-12 items-center gap-2 bg-[#2f1937] px-2 text-white lg:hidden">
        <button
          type="button"
          onClick={() => setOpen(true)}
          aria-label="Open navigation"
          aria-expanded={open}
          className="flex size-9 items-center justify-center rounded-md hover:bg-white/10"
        >
          <Menu className="size-5" />
        </button>
        <Link href="/" className="flex items-center gap-2 font-semibold">
          <Bug className="size-4" /> Error Logger
        </Link>
        <div className="ml-auto flex items-center gap-1">
          <LiveIndicator />
          <ThemeToggle className="text-[#cfc2db] hover:bg-white/10" />
        </div>
      </div>

      {open && (
        <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal="true" aria-label="Navigation">
          <div className="absolute inset-0 bg-[rgb(26_20_31/0.55)]" onClick={() => setOpen(false)} />
          <aside
            // Any link tap navigates away, so close the drawer.
            onClick={(e) => (e.target as HTMLElement).closest("a") && setOpen(false)}
            className="absolute inset-y-0 left-0 flex w-72 max-w-[85vw] flex-col bg-[linear-gradient(294deg,#2f1937_35%,#452650_62%,#52305c_100%)] text-[#cfc2db] shadow-2xl"
          >
            <div className="flex items-center pr-2">
              <Brand />
              <button
                type="button"
                onClick={() => setOpen(false)}
                aria-label="Close navigation"
                className="ml-auto flex size-9 items-center justify-center rounded-md hover:bg-white/10"
              >
                <X className="size-5" />
              </button>
            </div>
            <Suspense>
              <SidebarNav />
            </Suspense>
            <SidebarFooter />
          </aside>
        </div>
      )}
    </>
  );
}

function LiveIndicator() {
  const status = useLiveStatus();
  const label = { live: "Live", connecting: "Connecting…", offline: "Offline" }[status];
  const color = { live: "bg-[#2ba185]", connecting: "bg-[#f5b000]", offline: "bg-[#e03e2f]" }[status];
  return (
    <span
      className="inline-flex items-center gap-2 rounded-md px-2 py-1 text-xs rail:gap-0"
      title={status === "live" ? "Receiving updates in real time" : "Waiting for the live update stream"}
    >
      <span className="relative flex size-2">
        {status === "live" && <span className={cx("animate-pulse-ring absolute inset-0 rounded-full", color)} />}
        <span className={cx("relative size-2 rounded-full", color)} />
      </span>
      <span className="rail:sr-only">{label}</span>
    </span>
  );
}

function ThemeToggle({ className }: { className?: string }) {
  const toggle = () => {
    const root = document.documentElement;
    const next = root.dataset.theme === "dark" ? "light" : "dark";
    root.dataset.theme = next;
    try {
      localStorage.setItem("theme", next);
    } catch {}
  };
  return (
    <button
      type="button"
      onClick={toggle}
      aria-label="Toggle color theme"
      title="Toggle color theme"
      className={cx("flex size-7 items-center justify-center rounded-md", className)}
    >
      <Sun className="hidden size-4 dark:block" />
      <Moon className="size-4 dark:hidden" />
    </button>
  );
}

/** White header band with breadcrumbs, title and actions. */
export function PageHeader({
  crumbs,
  title,
  subtitle,
  actions,
  children,
}: {
  crumbs?: { label: React.ReactNode; href?: string }[];
  title: React.ReactNode;
  subtitle?: React.ReactNode;
  actions?: React.ReactNode;
  children?: React.ReactNode;
}) {
  return (
    <header className="border-b border-border bg-surface">
      <div className="px-4 pt-4 pb-4 sm:px-6 sm:pt-5 lg:px-8">
        {crumbs && crumbs.length > 0 && (
          <nav className="mb-2 flex items-center gap-1.5 text-sm text-muted" aria-label="Breadcrumb">
            {crumbs.map((c, i) => (
              <span key={i} className="flex items-center gap-1.5">
                {i > 0 && <span className="text-border-strong">/</span>}
                {c.href ? (
                  <Link href={c.href} className="hover:text-link">
                    {c.label}
                  </Link>
                ) : (
                  <span>{c.label}</span>
                )}
              </span>
            ))}
          </nav>
        )}
        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:gap-4">
          <div className="min-w-0 flex-1">
            <h1 className="text-[19px] leading-tight sm:text-[22px] font-semibold wrap-break-word text-fg">{title}</h1>
            {subtitle && <div className="mt-1 text-sm text-muted">{subtitle}</div>}
          </div>
          {actions && <div className="flex flex-wrap items-center gap-2 sm:shrink-0">{actions}</div>}
        </div>
      </div>
      {children}
    </header>
  );
}

export function PageBody({ children, className }: { children: React.ReactNode; className?: string }) {
  return <div className={cx("px-4 py-5 sm:px-6 sm:py-6 lg:px-8", className)}>{children}</div>;
}
