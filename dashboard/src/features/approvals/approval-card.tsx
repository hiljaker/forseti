"use client";

import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { getBrowserApi } from "@/api/browser";
import type { Approval } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { StatusDot } from "@/components/data/status-dot";
import {
  approvalEntityLabel,
  approvalStatusLabel,
  approvalStatusTone,
} from "@/lib/domain/status";
import { formatDateTime } from "@/lib/format/date";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";
import { fontFamilies } from "@/theme/tokens";

export function ApprovalCard({ approval }: { approval: Approval }) {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const [note, setNote] = useState("");
  const [pendingDecision, setPendingDecision] = useState<"approve" | "reject" | null>(null);
  const [error, setError] = useState<string | null>(null);

  const isPending = approval.status === "pending";

  const decide = async (approve: boolean) => {
    setError(null);
    setPendingDecision(approve ? "approve" : "reject");
    try {
      await getBrowserApi().approvals.decide(approval.id, approve, note.trim() || undefined);
      notify(approve ? "Approval disetujui." : "Approval ditolak.", "success");
      setNote("");
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: queryKeys.approvals.all() }),
        queryClient.invalidateQueries({ queryKey: queryKeys.exceptions.all() }),
      ]);
    } catch (decisionError) {
      setError(normalizeApiError(decisionError).message);
    } finally {
      setPendingDecision(null);
    }
  };

  const entityLink =
    approval.entity_type === "exception" ? (
      <Link href={`/exceptions/${approval.entity_id}`} className="link-accent">
        Buka exception
      </Link>
    ) : approval.entity_type === "period_reopen" ? (
      <Link href="/periods" className="link-accent">
        Buka periods
      </Link>
    ) : null;

  return (
    <Paper component="article" sx={{ p: 2.5 }}>
      <Box
        sx={{
          display: "flex",
          alignItems: "flex-start",
          justifyContent: "space-between",
          gap: 2,
          flexWrap: "wrap",
        }}
      >
        <Box>
          <Box sx={{ display: "flex", alignItems: "center", gap: 1.5, flexWrap: "wrap" }}>
            <Typography variant="h3" component="h3">
              {approvalEntityLabel(approval.entity_type)}
            </Typography>
            <StatusDot
              tone={approvalStatusTone(approval.status)}
              label={approvalStatusLabel(approval.status)}
            />
          </Box>
          <Typography
            variant="caption"
            color="text.secondary"
            className="mono"
            sx={{ display: "block", mt: 0.5 }}
          >
            {approval.id} · entity {approval.entity_id}
          </Typography>
        </Box>
        {entityLink}
      </Box>

      <Box
        sx={{
          mt: 1.5,
          display: "flex",
          gap: 2,
          flexWrap: "wrap",
          typography: "caption",
          color: "text.secondary",
        }}
      >
        <Typography variant="caption" color="text.secondary">
          Diminta oleh {approval.requested_by_type}
          {approval.requested_by ? ` · ${approval.requested_by.slice(0, 8)}...` : ""}
        </Typography>
        {approval.decided_at ? (
          <Typography variant="caption" color="text.secondary">
            Diputuskan {formatDateTime(approval.decided_at)}
          </Typography>
        ) : null}
      </Box>

      <Box sx={{ mt: 1.5 }}>
        <Typography variant="caption" color="text.secondary" sx={{ display: "block", mb: 0.75 }}>
          Payload approval
        </Typography>
        <Box
          component="pre"
          sx={{
            m: 0,
            p: 1.5,
            backgroundColor: "background.default",
            border: "1px solid",
            borderColor: "divider",
            borderRadius: 1,
            overflowX: "auto",
            fontFamily: fontFamilies.mono,
            fontSize: "0.875rem",
            lineHeight: 1.55,
            whiteSpace: "pre-wrap",
            wordBreak: "break-word",
          }}
        >
          {JSON.stringify(approval.payload, null, 2)}
        </Box>
      </Box>

      {approval.note ? (
        <Typography variant="body2" sx={{ mt: 1.5 }}>
          Catatan: {approval.note}
        </Typography>
      ) : null}

      {isPending ? (
        <Box sx={{ mt: 2 }}>
          {error ? (
            <Alert severity="error" variant="outlined" role="alert" sx={{ mb: 1.5 }}>
              {error}
            </Alert>
          ) : null}
          <Stack spacing={1.5}>
            <TextField
              label="Catatan keputusan (opsional)"
              value={note}
              onChange={(event) => setNote(event.target.value)}
              multiline
              minRows={2}
              fullWidth
              disabled={pendingDecision !== null}
            />
            <Stack direction={{ xs: "column", sm: "row" }} spacing={1.25}>
              <Button
                variant="contained"
                loading={pendingDecision === "approve"}
                disabled={pendingDecision !== null}
                onClick={() => {
                  void decide(true);
                }}
              >
                Approve
              </Button>
              <Button
                variant="outlined"
                color="error"
                loading={pendingDecision === "reject"}
                disabled={pendingDecision !== null}
                onClick={() => {
                  void decide(false);
                }}
              >
                Reject
              </Button>
            </Stack>
          </Stack>
        </Box>
      ) : null}
    </Paper>
  );
}
