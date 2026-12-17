import type { Metadata } from "next";

import { PagePlaceholder } from "@/components/layout/page-placeholder";

export const metadata: Metadata = {
  title: "Settings",
};

export default function SettingsPage() {
  return (
    <PagePlaceholder
      title="Settings"
      description="Provider, bank, fee schedule, reserve policy, rule, expected window, API key, dan organisasi akan tampil di sini."
    />
  );
}
