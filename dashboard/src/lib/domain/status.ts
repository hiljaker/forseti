export type StatusTone = "neutral" | "success" | "warning" | "danger" | "info";

export function exceptionSeverityTone(severity: string): StatusTone {
  switch (severity) {
    case "critical":
      return "danger";
    case "high":
      return "warning";
    case "medium":
      return "info";
    default:
      return "neutral";
  }
}

export function exceptionSeverityLabel(severity: string): string {
  switch (severity) {
    case "critical":
      return "Critical";
    case "high":
      return "High";
    case "medium":
      return "Medium";
    case "low":
      return "Low";
    default:
      return severity;
  }
}

export function exceptionStatusTone(status: string): StatusTone {
  switch (status) {
    case "resolved":
    case "closed":
      return "success";
    case "pending_approval":
    case "in_review":
      return "warning";
    case "reopened":
      return "danger";
    case "assigned":
      return "info";
    default:
      return "neutral";
  }
}

export function exceptionStatusLabel(status: string): string {
  switch (status) {
    case "open":
      return "Open";
    case "assigned":
      return "Assigned";
    case "in_review":
      return "In review";
    case "pending_approval":
      return "Menunggu approval";
    case "resolved":
      return "Resolved";
    case "closed":
      return "Closed";
    case "reopened":
      return "Reopened";
    default:
      return status;
  }
}

export function isOpenExceptionStatus(status: string): boolean {
  return (
    status === "open" ||
    status === "assigned" ||
    status === "in_review" ||
    status === "pending_approval" ||
    status === "reopened"
  );
}

export function layerLabel(layer: string): string {
  switch (layer) {
    case "payment":
      return "Payment";
    case "settlement":
      return "Settlement";
    case "bank":
      return "Bank";
    default:
      return layer;
  }
}

export function runStatusTone(status: string): StatusTone {
  switch (status) {
    case "completed":
      return "success";
    case "failed":
      return "danger";
    case "running":
      return "info";
    default:
      return "neutral";
  }
}

export function runStatusLabel(status: string): string {
  switch (status) {
    case "queued":
      return "Queued";
    case "running":
      return "Running";
    case "completed":
      return "Completed";
    case "failed":
      return "Failed";
    default:
      return status;
  }
}

export function importStatusTone(status: string): StatusTone {
  switch (status) {
    case "completed":
      return "success";
    case "completed_with_errors":
      return "warning";
    case "failed":
      return "danger";
    case "received":
    case "parsing":
    case "validating":
      return "info";
    default:
      return "neutral";
  }
}

export function importStatusLabel(status: string): string {
  switch (status) {
    case "received":
      return "Diterima";
    case "parsing":
      return "Parsing";
    case "validating":
      return "Validasi";
    case "completed":
      return "Selesai";
    case "completed_with_errors":
      return "Selesai dengan error";
    case "failed":
      return "Gagal";
    default:
      return status;
  }
}

export function importSourceLabel(sourceType: string): string {
  switch (sourceType) {
    case "provider_report":
      return "Provider report";
    case "bank_statement":
      return "Bank statement";
    case "expected_payment":
      return "Expected payment";
    default:
      return sourceType;
  }
}

export function periodStatusTone(status: string): StatusTone {
  switch (status) {
    case "open":
    case "reopened":
      return "success";
    case "pending_reopen":
    case "closing":
      return "warning";
    case "closed":
      return "info";
    default:
      return "neutral";
  }
}

export function periodStatusLabel(status: string): string {
  switch (status) {
    case "open":
      return "Open";
    case "closing":
      return "Closing";
    case "closed":
      return "Closed";
    case "pending_reopen":
      return "Menunggu reopen";
    case "reopened":
      return "Reopened";
    default:
      return status;
  }
}

export function approvalEntityLabel(entityType: string): string {
  switch (entityType) {
    case "exception":
      return "Exception";
    case "manual_match":
      return "Manual match";
    case "period_reopen":
      return "Period reopen";
    default:
      return entityType;
  }
}

export function approvalStatusTone(status: string): StatusTone {
  switch (status) {
    case "approved":
      return "success";
    case "rejected":
      return "danger";
    case "pending":
      return "warning";
    default:
      return "neutral";
  }
}

export function approvalStatusLabel(status: string): string {
  switch (status) {
    case "pending":
      return "Pending";
    case "approved":
      return "Approved";
    case "rejected":
      return "Rejected";
    default:
      return status;
  }
}
