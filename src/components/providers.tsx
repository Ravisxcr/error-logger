"use client";

import { createContext, useContext, useEffect, useRef, useState } from "react";
import { SWRConfig, useSWRConfig } from "swr";
import { fetcher } from "@/lib/api";
import { ConfirmProvider } from "./confirm";

export type LiveStatus = "connecting" | "live" | "offline";

const LiveContext = createContext<LiveStatus>("connecting");
export const useLiveStatus = () => useContext(LiveContext);

export function Providers({ children }: { children: React.ReactNode }) {
  return (
    <SWRConfig value={{ fetcher, keepPreviousData: true, revalidateOnFocus: true, errorRetryCount: 3 }}>
      <LiveUpdates>
        <ConfirmProvider>{children}</ConfirmProvider>
      </LiveUpdates>
    </SWRConfig>
  );
}

/**
 * Subscribes to the server's change stream and revalidates every SWR query
 * when anything is captured or deleted, so all open views stay current
 * without polling.
 */
function LiveUpdates({ children }: { children: React.ReactNode }) {
  const { mutate } = useSWRConfig();
  const [status, setStatus] = useState<LiveStatus>("connecting");
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  useEffect(() => {
    const source = new EventSource("/api/v1/stream");
    const refreshAll = () => {
      // Coalesce bursts (an SDK flushing many events) into one refetch.
      clearTimeout(timer.current);
      timer.current = setTimeout(() => mutate(() => true), 150);
    };
    source.addEventListener("ready", () => {
      setStatus("live");
      // Catch up on anything that happened while disconnected.
      refreshAll();
    });
    source.addEventListener("change", refreshAll);
    source.onerror = () => setStatus(source.readyState === EventSource.CLOSED ? "offline" : "connecting");
    return () => {
      clearTimeout(timer.current);
      source.close();
    };
  }, [mutate]);

  return <LiveContext value={status}>{children}</LiveContext>;
}
