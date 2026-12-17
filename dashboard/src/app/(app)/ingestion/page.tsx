import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Ingestion",
};

export default function IngestionPage() {
  return (
    <PagePlaceholder
      title="Ingestion"
      description="Upload file, status import, dan daftar error per baris akan tampil di sini."
    />
  );
}
