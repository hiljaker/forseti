import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Audit",
};

export default function AuditPage() {
  return (
    <PagePlaceholder
      title="Audit"
      description="Audit event dengan filter actor, action, entity, dan waktu akan tampil di sini."
    />
  );
}
