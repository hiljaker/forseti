import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Periods",
};

export default function PeriodsPage() {
  return (
    <PagePlaceholder
      title="Periods"
      description="Status periode, close/reopen, dan ringkasan periode akan tampil di sini."
    />
  );
}
