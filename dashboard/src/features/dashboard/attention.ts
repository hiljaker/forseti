import type {
  Approval,
  ExceptionAgingReport,
  ImportBatch,
  ReconciliationRun,
  ReportSummary,
} from "@/api/client";
import type { StatusTone } from "@/lib/domain/status";
import { formatMinor } from "@/lib/format/money";

export type AttentionItem = {
  id: string;
  tone: StatusTone;
  title: string;
  detail: string;
  actionLabel: string;
  href: string;
};

export type AttentionInput = {
  summary?: ReportSummary;
  aging?: ExceptionAgingReport;
  runs?: ReconciliationRun[];
  imports?: ImportBatch[];
  approvals?: Approval[];
};

function severityCount(aging: ExceptionAgingReport, severity: string): number {
  return aging.by_severity.find((item) => item.severity === severity)?.count ?? 0;
}

function bucketCount(aging: ExceptionAgingReport, bucket: string): number {
  return aging.buckets.find((item) => item.bucket === bucket)?.count ?? 0;
}

export function buildAttentionItems({
  summary,
  aging,
  runs = [],
  imports = [],
  approvals = [],
}: AttentionInput): AttentionItem[] {
  const items: AttentionItem[] = [];

  if (aging) {
    const critical = severityCount(aging, "critical");
    if (critical > 0) {
      items.push({
        id: "exception-critical",
        tone: "danger",
        title: `${critical} exception critical masih terbuka`,
        detail: "Selesaikan atau eskalasi sebelum periode ditutup.",
        actionLabel: "Lihat exception",
        href: "/exceptions?severity=critical",
      });
    }
    const high = severityCount(aging, "high");
    if (high > 0) {
      items.push({
        id: "exception-high",
        tone: "warning",
        title: `${high} exception high menunggu penyelesaian`,
        detail: "Exception high memblokir penutupan periode sampai selesai.",
        actionLabel: "Lihat exception",
        href: "/exceptions?severity=high",
      });
    }
    const overSevenDays = bucketCount(aging, ">7d");
    if (overSevenDays > 0) {
      items.push({
        id: "exception-aging",
        tone: "warning",
        title: `${overSevenDays} exception berumur lebih dari 7 hari`,
        detail: "Tinjau exception tertua agar tidak menumpuk.",
        actionLabel: "Lihat exception",
        href: "/exceptions",
      });
    }
  }

  if (summary && summary.bank_awaiting_minor > 0) {
    items.push({
      id: "bank-awaiting",
      tone: "warning",
      title: "Bank credit masih menunggu pencocokan",
      detail: `${formatMinor(summary.bank_awaiting_minor)} bank credit belum cocok dengan payout atau ledger.`,
      actionLabel: "Lihat bank status",
      href: "/reports?section=bank-status",
    });
  }

  const failedRuns = runs.filter((run) => run.status === "failed").length;
  if (failedRuns > 0) {
    items.push({
      id: "run-failed",
      tone: "danger",
      title: `${failedRuns} run gagal`,
      detail: "Periksa pesan error run lalu jalankan ulang setelah penyebabnya jelas.",
      actionLabel: "Lihat runs",
      href: "/runs?status=failed",
    });
  }

  const importsWithErrors = imports.filter(
    (item) =>
      item.status === "failed" ||
      item.status === "completed_with_errors" ||
      item.invalid_rows > 0,
  ).length;
  if (importsWithErrors > 0) {
    items.push({
      id: "import-errors",
      tone: "warning",
      title: `${importsWithErrors} import memiliki baris error`,
      detail: "Tinjau error per baris sebelum menjalankan rekonsiliasi.",
      actionLabel: "Lihat ingestion",
      href: "/ingestion",
    });
  }

  const pendingApprovals = approvals.filter((item) => item.status === "pending").length;
  if (pendingApprovals > 0) {
    items.push({
      id: "approval-pending",
      tone: "warning",
      title: `${pendingApprovals} approval menunggu keputusan`,
      detail: "Tinjau evidence dan dampaknya sebelum disetujui atau ditolak.",
      actionLabel: "Buka approvals",
      href: "/approvals",
    });
  }

  return items;
}
