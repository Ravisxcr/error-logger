// Shapes returned by the Go API (internal/api, internal/store).

export type Level = "fatal" | "error" | "warning" | "info" | "debug" | (string & {});

export interface Meta {
  version: string;
  deleteEnabled: boolean;
}

export interface ProjectSummary {
  projectId: string;
  name: string;
  unresolved: number;
  environments: string[];
  issues: number;
  events: number;
  lastSeen: string;
  levels: Record<string, number>;
  platform?: string;
  trend: number[];
}

export type IssueStatus = "unresolved" | "resolved" | "ignored";

export interface Issue {
  id: string;
  shortId: string;
  projectId: string;
  status: IssueStatus;
  substatus?: string;
  logger?: string;
  firstRelease?: string;
  kind: string;
  level: Level;
  title: string;
  culprit?: string;
  platform?: string;
  environment?: string;
  release?: string;
  handled?: boolean;
  count: number;
  firstSeen: string;
  lastSeen: string;
  latestEventId: string;
  users: number;
  trend: number[];
}

export interface EventRef {
  id: string;
  receivedAt: string;
}

export interface IssueDetail {
  issue: Issue;
  eventId: string;
  receivedAt: string;
  event: SentryEvent | null;
  attachments: Attachment[];
  userReports: Feedback[];
  occurrences: EventRef[];
  tags: TagSummary[];
  activity: ActivityItem[];
  lastRelease?: string;
  environments: string[];
}

export interface Attachment {
  id: string;
  eventId: string;
  type: string;
  name: string;
  contentType?: string;
  size: number;
  dateAdded: string;
}

export interface Feedback {
  id: string;
  eventId?: string;
  name?: string;
  email?: string;
  comments: string;
  dateAdded: string;
  issue?: { id: string; shortId: string; title: string };
}

export interface ReleaseHealth {
  version: string;
  dateCreated: string;
  newIssues: number;
  sessions: number;
  healthy: number;
  errored: number;
  abnormal: number;
  crashed: number;
  users: number;
  crashedUsers: number;
  crashFreeSessions?: number;
  crashFreeUsers?: number;
  lastSessionAt?: string;
}

export interface CategoryOutcomes {
  category: string;
  total: number;
  accepted: number;
  filtered: number;
  rateLimited: number;
  invalid: number;
  clientDiscard: number;
}

export interface OutcomeStats {
  since: string;
  categories: CategoryOutcomes[];
  reasons: { outcome: string; category: string; reason: string; quantity: number; lastSeen: string }[];
  series: Record<string, { date: string; accepted: number; dropped: number }[]>;
}

export interface TagSummary {
  key: string;
  totalValues: number;
  uniqueValues: number;
  topValues: { value: string; count: number; firstSeen: string; lastSeen: string }[];
}

export interface ActivityItem {
  type: "first_seen" | "set_resolved" | "set_unresolved" | "set_ignored" | "set_regression" | (string & {});
  datetime: string;
  data?: Record<string, unknown>;
}

// Normalized Sentry event as re-serialized by internal/sentry.

export interface SentryEvent {
  event_id: string;
  type?: string;
  timestamp?: number | string;
  platform?: string;
  level?: string;
  logger?: string;
  transaction?: string;
  culprit?: string;
  server_name?: string;
  release?: string;
  dist?: string;
  environment?: string;
  message?: SentryMessage;
  logentry?: SentryMessage;
  exception?: { values?: SentryException[] };
  breadcrumbs?: { values?: Breadcrumb[] };
  request?: SentryRequest;
  user?: { id?: string | number; email?: string; username?: string; ip_address?: string };
  sdk?: { name?: string; version?: string };
  contexts?: Record<string, unknown>;
  tags?: Record<string, string>;
  extra?: Record<string, unknown>;
  fingerprint?: string[];
  modules?: Record<string, string>;
}

export interface SentryMessage {
  formatted?: string;
  message?: string;
  params?: unknown[];
}

export interface SentryException {
  type?: string;
  value?: string;
  module?: string;
  stacktrace?: { frames?: Frame[] };
  mechanism?: { type?: string; handled?: boolean; source?: string };
}

export interface Frame {
  filename?: string;
  abs_path?: string;
  function?: string;
  module?: string;
  lineno?: number;
  colno?: number;
  context_line?: string;
  pre_context?: string[];
  post_context?: string[];
  in_app?: boolean;
  vars?: Record<string, unknown>;
}

export interface Breadcrumb {
  timestamp?: number | string;
  type?: string;
  category?: string;
  level?: string;
  message?: string;
  data?: Record<string, unknown>;
}

export interface SentryRequest {
  url?: string;
  method?: string;
  query_string?: string | [string, string][];
  headers?: Record<string, string> | [string, string][];
  data?: unknown;
}
