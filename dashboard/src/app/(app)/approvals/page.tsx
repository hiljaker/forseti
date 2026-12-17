import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Approvals",
};

export default function ApprovalsPage() {
  return (
    <PagePlaceholder
      title="Approvals"
      description="Queue approval supervisor untuk exception, manual match, dan period reopen akan tampil di sini."
    />
  );
}
