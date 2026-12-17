"use client";

import ArrowBackIcon from "@mui/icons-material/ArrowBack";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState, type ReactNode } from "react";

import { getBrowserApi } from "@/api/browser";
import type { ExceptionDetail } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { can } from "@/lib/auth/permissions";
import {
  exceptionSeverityLabel,
  exceptionSeverityTone,
  exceptionStatusLabel,
  exceptionStatusTone,
  isOpenExceptionStatus,
  layerLabel,
} from "@/lib/domain/status";
import { formatDateTime } from "@/lib/format/date";
import { formatMinor } from "@/lib/format/money";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";
import { fontFamilies } from "@/theme/tokens";

import { ExceptionEvidenceHistory } from "./evidence-history";
import { ExceptionReopenForm } from "./reopen-form";
import { ExceptionResolutionForm } from "./resolution-form";
import { ExceptionSourcesPanel } from "./sources-panel";

function Fact({ label, value }: { label: string; value: ReactNode }) {
  return (
    <Box sx={{ backgroundColor: "background.paper", px: 2, py: 1.5, minWidth: 0 }}>
      <Typography
        sx={{
          fontSize: "0.66rem",
          fontWeight: 600,
          letterSpacing: "0.03em",
          textTransform: "uppercase",
          color: "text.secondary",
        }}
      >
        {label}
      </Typography>
      <Typography
        component="div"
        sx={{
          mt: 0.5,
          fontSize: "0.78rem",
          fontWeight: 500,
          wordBreak: "break-word",
        }}
      >
        {value}
      </Typography>
    </Box>
  );
}

function DetailSkeleton() {
  return (
    <Stack spacing={3}>
      <Skeleton variant="text" width={160} height={20} />
      <Skeleton variant="text" width="40%" height={38} />
      <Paper sx={{ p: 2 }}>
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "repeat(2, minmax(0, 1fr))", md: "repeat(4, minmax(0, 1fr))" },
            gap: 1.5,
          }}
        >
          {Array.from({ length: 8 }, (_, index) => (
            <Skeleton key={index} variant="rounded" height={58} />
          ))}
        </Box>
      </Paper>
      <Paper sx={{ p: 2.5 }}>
        <Skeleton variant="text" width="28%" height={30} />
        <Skeleton variant="rounded" height={140} sx={{ mt: 1.5 }} />
      </Paper>
    </Stack>
  );
}

function assigneeText(detail: ExceptionDetail, currentUser: { id: string; name: string }) {
  if (!detail.assignee_id) {
    return "Belum di-assign";
  }
  if (detail.assignee_id === currentUser.id) {
    return `${currentUser.name} (Anda)`;
  }
  return <span className="mono">{detail.assignee_id}</span>;
}

export function ExceptionDetailView({
  exceptionId,
  currentUser,
  roles,
}: {
  exceptionId: string;
  currentUser: { id: string; name: string };
  roles: string[];
}) {
  const queries = getBrowserQueries();
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const detailQuery = useQuery(queries.exceptionDetail(exceptionId));
  const [actionError, setActionError] = useState<string | null>(null);
  const [isAssigning, setIsAssigning] = useState(false);

  const canInvestigate = can(roles, "exception.investigate");
  const canResolve = can(roles, "exception.resolve");
  const canApprove = can(roles, "exception.approve");
  const canDecideApprovals = can(roles, "approval.decide");

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: queryKeys.exceptions.all() });
  };

  const handleAssign = async (detail: ExceptionDetail) => {
    setActionError(null);
    setIsAssigning(true);
    try {
      await getBrowserApi().exceptions.assign(detail.id, { assignee_id: currentUser.id });
      notify("Exception di-assign ke Anda.", "success");
      refresh();
    } catch (error) {
      setActionError(normalizeApiError(error).message);
    } finally {
      setIsAssigning(false);
    }
  };

  if (detailQuery.isPending) {
    return <DetailSkeleton />;
  }

  if (detailQuery.isError) {
    return (
      <Stack spacing={2}>
        <Link href="/exceptions" className="link-accent" style={{ fontSize: "0.8rem" }}>
          Kembali ke queue
        </Link>
        <QueryErrorNotice
          message={
            normalizeApiError(detailQuery.error).status === 404
              ? "Exception tidak ditemukan dalam organisasi ini."
              : normalizeApiError(detailQuery.error).message
          }
          onRetry={() => {
            void detailQuery.refetch();
          }}
        />
      </Stack>
    );
  }

  const detail = detailQuery.data;
  const canChangeStatus = isOpenExceptionStatus(detail.status) && detail.status !== "pending_approval";
  const canAssign = canInvestigate && canChangeStatus && detail.assignee_id !== currentUser.id;
  const showResolutionForm = canResolve && canChangeStatus;
  const showReopenForm = canApprove && (detail.status === "resolved" || detail.status === "closed");
  const isReadOnly = !canInvestigate && !canResolve;

  return (
    <Stack spacing={3}>
      <Box>
        <Link
          href="/exceptions"
          className="link-accent"
          style={{ display: "inline-flex", alignItems: "center", gap: 4, fontSize: "0.78rem" }}
        >
          <ArrowBackIcon sx={{ fontSize: 16 }} />
          Kembali ke queue
        </Link>

        <Box
          sx={{
            mt: 1.5,
            display: "flex",
            alignItems: "flex-start",
            justifyContent: "space-between",
            gap: 2,
            flexWrap: "wrap",
          }}
        >
          <Box>
            <Typography variant="h2" component="h2">
              {detail.type}
            </Typography>
            <Typography
              variant="caption"
              color="text.secondary"
              className="mono"
              sx={{ display: "block", mt: 0.5 }}
            >
              {detail.reason_code} · {layerLabel(detail.layer)} · {detail.id}
            </Typography>
            <Box sx={{ display: "flex", alignItems: "center", gap: 2, mt: 1.25, flexWrap: "wrap" }}>
              <StatusDot
                tone={exceptionSeverityTone(detail.severity)}
                label={exceptionSeverityLabel(detail.severity)}
              />
              <StatusDot
                tone={exceptionStatusTone(detail.status)}
                label={exceptionStatusLabel(detail.status)}
              />
              {detail.is_overdue ? (
                <StatusDot tone="danger" label="Lewat SLA" />
              ) : null}
              {detail.is_escalated ? <StatusDot tone="warning" label="Escalated" /> : null}
            </Box>
          </Box>

          <Box sx={{ textAlign: { xs: "left", sm: "right" } }}>
            <Typography
              sx={{
                fontFamily: fontFamilies.mono,
                fontSize: "1.25rem",
                fontWeight: 600,
                fontVariantNumeric: "tabular-nums",
              }}
            >
              {formatMinor(detail.amount_minor, detail.currency)}
            </Typography>
            <Typography variant="caption" color="text.secondary">
              Nominal exception
            </Typography>
            {canAssign ? (
              <Box sx={{ mt: 1.25 }}>
                <Button
                  variant="outlined"
                  size="small"
                  loading={isAssigning}
                  disabled={isAssigning}
                  onClick={() => {
                    void handleAssign(detail);
                  }}
                >
                  {detail.assignee_id ? "Ambil alih exception" : "Ambil exception"}
                </Button>
              </Box>
            ) : null}
          </Box>
        </Box>
      </Box>

      {actionError ? (
        <Alert severity="error" variant="outlined" role="alert">
          {actionError}
        </Alert>
      ) : null}

      {isReadOnly ? (
        <Alert severity="info" variant="outlined">
          Admin memiliki akses baca saja untuk data finansial. Investigasi dan resolusi
          dilakukan analyst atau supervisor.
        </Alert>
      ) : null}

      {detail.status === "pending_approval" ? (
        <Alert severity="warning" variant="outlined">
          Exception menunggu keputusan approval supervisor.
          {canDecideApprovals ? (
            <>
              {" "}
              <Link href="/approvals" className="link-accent">
                Buka approvals
              </Link>
            </>
          ) : null}
        </Alert>
      ) : null}

      <Paper
        component="section"
        aria-label="Ringkasan exception"
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "repeat(2, minmax(0, 1fr))", md: "repeat(4, minmax(0, 1fr))" },
          gap: "1px",
          backgroundColor: "divider",
          overflow: "hidden",
        }}
      >
        <Fact label="Assignee" value={assigneeText(detail, currentUser)} />
        <Fact
          label="Entity"
          value={
            <>
              {detail.entity_type}
              <span className="mono" style={{ display: "block", fontSize: "0.7rem" }}>
                {detail.entity_id}
              </span>
            </>
          }
        />
        <Fact label="Dibuka" value={formatDateTime(detail.opened_at)} />
        <Fact label="Jatuh tempo" value={formatDateTime(detail.due_at)} />
        <Fact label="Umur" value={`${detail.aging_days} hari · ${detail.aging_bucket}`} />
        <Fact
          label="Run"
          value={
            detail.run_id ? (
              <span className="mono" style={{ fontSize: "0.7rem" }}>
                {detail.run_id}
              </span>
            ) : (
              "-"
            )
          }
        />
        <Fact label="Resolved" value={formatDateTime(detail.resolved_at)} />
        <Fact label="Closed" value={formatDateTime(detail.closed_at)} />
      </Paper>

      <ExceptionSourcesPanel detail={detail} />

      {showResolutionForm ? (
        <ExceptionResolutionForm
          exceptionId={detail.id}
          defaultReasonCode={detail.reason_code}
          onCompleted={refresh}
        />
      ) : null}

      {showReopenForm ? (
        <ExceptionReopenForm exceptionId={detail.id} onCompleted={refresh} />
      ) : null}

      <ExceptionEvidenceHistory detail={detail} />
    </Stack>
  );
}
