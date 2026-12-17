import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Detail Exception",
};

export default async function ExceptionDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return (
    <PagePlaceholder
      title="Detail exception"
      description={`Detail merchant, provider, bank, riwayat, dan aksi untuk exception ${id} akan tampil di sini.`}
    />
  );
}
