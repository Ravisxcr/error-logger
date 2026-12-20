import type { Metadata } from "next";
import { Suspense } from "react";
import { IssueView } from "@/components/issue-view";

export const metadata: Metadata = { title: "Issue" };

export default function IssuePage() {
  return (
    <Suspense>
      <IssueView />
    </Suspense>
  );
}
