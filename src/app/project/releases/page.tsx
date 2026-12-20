import type { Metadata } from "next";
import { Suspense } from "react";
import { ReleasesView } from "@/components/project-views";

export const metadata: Metadata = { title: "Releases" };

export default function Page() {
  return (
    <Suspense>
      <ReleasesView />
    </Suspense>
  );
}
