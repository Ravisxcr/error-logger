import type { Metadata } from "next";
import { Suspense } from "react";
import { StatsView } from "@/components/project-views";

export const metadata: Metadata = { title: "Stats" };

export default function Page() {
  return (
    <Suspense>
      <StatsView />
    </Suspense>
  );
}
