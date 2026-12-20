import type { Metadata } from "next";
import { Suspense } from "react";
import { IssuesView } from "@/components/issues-view";

export const metadata: Metadata = { title: "Issues" };

// The view reads the route param and filter query on the client and loads its
// data from the Go API, so it renders inside a Suspense boundary.
export default function ProjectPage() {
  return (
    <Suspense>
      <IssuesView />
    </Suspense>
  );
}
