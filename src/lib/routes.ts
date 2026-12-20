// The dashboard is a static export, so IDs travel in the query string: a page
// file can't be generated at build time for an ID that doesn't exist yet.

export type ProjectSection = "releases" | "feedback" | "stats";

export function projectHref(projectId: string, section?: ProjectSection) {
  return `/project${section ? `/${section}` : ""}?id=${encodeURIComponent(projectId)}`;
}

export function issueHref(issueId: string, eventId?: string) {
  const event = eventId ? `&event=${encodeURIComponent(eventId)}` : "";
  return `/issue?id=${encodeURIComponent(issueId)}${event}`;
}
