export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, { cache: "no-store", ...init });
  if (!res.ok) {
    let message = res.statusText;
    try {
      message = (await res.json()).error ?? message;
    } catch {}
    throw new ApiError(res.status, message);
  }
  return res.json() as Promise<T>;
}

/** SWR fetcher: keys are API URLs. */
export const fetcher = <T>(url: string) => request<T>(url);

export function deleteIssues(ids: string[]) {
  return request<{ deleted: number }>("/api/v1/issues/delete", jsonPost({ ids }));
}

export function deleteProjects(ids: string[]) {
  return request<{ deleted: number }>("/api/v1/projects/delete", jsonPost({ ids }));
}

function jsonPost(body: unknown): RequestInit {
  return { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
}

export function updateIssues(ids: string[], status: "resolved" | "unresolved" | "ignored") {
  return request<{ updated: number }>("/api/v1/issues/update", jsonPost({ ids, status }));
}
