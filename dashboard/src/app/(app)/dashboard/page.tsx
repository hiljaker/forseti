import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Dashboard",
};

export default function DashboardPage() {
  return (
    <PagePlaceholder
      title="Dashboard"
      description="Ringkasan lima angka, tiga lapis rekonsiliasi, dan daftar yang perlu perhatian akan tampil di sini."
    />
  );
}
