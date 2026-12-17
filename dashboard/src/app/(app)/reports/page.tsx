import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Reports",
};

export default function ReportsPage() {
  return (
    <PagePlaceholder
      title="Reports"
      description="Match rate, exception aging, settlement variance, bank status, dan export CSV akan tampil di sini."
    />
  );
}
