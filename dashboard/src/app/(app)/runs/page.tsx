import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Runs",
};

export default function RunsPage() {
  return (
    <PagePlaceholder
      title="Runs"
      description="Daftar reconciliation run, match rate, durasi, dan rule version akan tampil di sini."
    />
  );
}
