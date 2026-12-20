import type { Metadata } from "next";
import { Suspense } from "react";
import { FeedbackView } from "@/components/project-views";

export const metadata: Metadata = { title: "User Feedback" };

export default function Page() {
  return (
    <Suspense>
      <FeedbackView />
    </Suspense>
  );
}
