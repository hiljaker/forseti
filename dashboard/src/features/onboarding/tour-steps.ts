import type { Step } from "react-joyride";

import { can } from "@/lib/auth/permissions";

export type TourStepInput = {
  roles: readonly string[];
  isDesktop: boolean;
};

function moduleSummary(roles: readonly string[]): string {
  const parts = [
    "Ingestion untuk upload laporan dan provider sync",
    "Runs untuk menjalankan rekonsiliasi",
    "Periods untuk menutup periode",
    "Reports untuk ekspor laporan",
  ];
  if (can(roles, "approval.decide")) {
    parts.splice(1, 0, "Approvals untuk memutus approval");
  }
  if (can(roles, "config.user.write")) {
    parts.push(
      "Settings untuk provider, bank, rule, API key, organisasi, dan tab Pengguna untuk menyetujui permintaan bergabung",
    );
  }
  return parts.join("; ");
}

export function buildTourSteps({ roles, isDesktop }: TourStepInput): Step[] {
  const roleSummary = roles.length > 0 ? roles.join(", ") : "anggota";
  const navTarget = isDesktop ? "#main-nav" : "#mobile-menu-button";

  return [
    {
      target: "#dashboard-header",
      placement: "bottom",
      title: "Selamat datang di FORSETTI",
      content: `Anda masuk sebagai ${roleSummary}. FORSETTI mencocokkan tiga lapis: payment, settlement, dan bank. Setiap angka berasal dari API dan keputusan tercatat di audit.`,
    },
    {
      target: "#dashboard-position",
      placement: "auto",
      title: "Papan posisi",
      content:
        "Ringkasan ini menunjukkan match rate dan angka utama periode berjalan: expected payment, match, exception, reserve, dan payout.",
    },
    {
      target: "#dashboard-exceptions",
      placement: "auto",
      title: "Antrian exception",
      content:
        "Selisih yang belum selesai muncul di sini. Buka baris untuk melihat sumber data, evidence, dan mengusulkan resolusi atau approval.",
    },
    {
      target: navTarget,
      placement: "bottom",
      title: "Pindah modul",
      content: isDesktop
        ? `Gunakan navigasi atas untuk berpindah modul: ${moduleSummary(roles)}.`
        : `Buka tombol menu di kiri atas untuk berpindah modul: ${moduleSummary(roles)}.`,
    },
  ];
}
