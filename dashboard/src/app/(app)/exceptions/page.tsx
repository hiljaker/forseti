import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Exceptions",
};

export default function ExceptionsPage() {
  return (
    <PagePlaceholder
      title="Exceptions"
      description="Queue exception dengan filter layer, severity, status, dan assignee akan tampil di sini."
    />
  );
}
