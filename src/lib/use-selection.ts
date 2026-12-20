"use client";

import { useCallback, useMemo, useState } from "react";

/** Checkbox selection over a list of ids that may change underneath it. */
export function useSelection(ids: string[]) {
  const [picked, setPicked] = useState<Set<string>>(new Set());
  // Forget selections for rows that disappeared (deleted or evicted).
  const selected = useMemo(() => new Set(ids.filter((id) => picked.has(id))), [ids, picked]);

  const toggle = useCallback((id: string, on: boolean) => {
    setPicked((prev) => {
      const next = new Set(prev);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });
  }, []);

  return {
    selected,
    toggle,
    all: ids.length > 0 && selected.size === ids.length,
    some: selected.size > 0 && selected.size < ids.length,
    setAll: (on: boolean) => setPicked(on ? new Set(ids) : new Set()),
    clear: () => setPicked(new Set()),
  };
}
