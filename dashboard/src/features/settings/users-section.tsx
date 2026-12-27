"use client";

import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Select from "@mui/material/Select";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { getBrowserApi } from "@/api/browser";
import type { JoinRequest, RoleName } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { formatDateTime } from "@/lib/format/date";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";

const roleOptions: { value: RoleName; label: string; hint: string }[] = [
  { value: "analyst", label: "Analyst", hint: "Menelusuri exception dan mengusulkan resolusi" },
  { value: "supervisor", label: "Supervisor", hint: "Approval, close/reopen period" },
  { value: "admin", label: "Admin", hint: "Superuser dan konfigurasi organisasi" },
];

function roleLabel(role: RoleName): string {
  return roleOptions.find((option) => option.value === role)?.label ?? role;
}

function PendingJoinRequestRow({
  request,
  onDone,
}: {
  request: JoinRequest;
  onDone: () => Promise<void>;
}) {
  const { notify } = useSnackbar();
  const [role, setRole] = useState<RoleName>("analyst");
  const [pendingAction, setPendingAction] = useState<"approve" | "reject" | null>(null);

  const approve = async () => {
    setPendingAction("approve");
    try {
      await getBrowserApi().joinRequests.approve(request.id, role);
      notify(`Permintaan ${request.email} disetujui sebagai ${roleLabel(role)}.`, "success");
      await onDone();
    } catch (error) {
      notify(normalizeApiError(error).message, "error");
    } finally {
      setPendingAction(null);
    }
  };

  const reject = async () => {
    setPendingAction("reject");
    try {
      await getBrowserApi().joinRequests.reject(request.id);
      notify(`Permintaan ${request.email} ditolak.`, "success");
      await onDone();
    } catch (error) {
      notify(normalizeApiError(error).message, "error");
    } finally {
      setPendingAction(null);
    }
  };

  const isBusy = pendingAction !== null;

  return (
    <Box
      sx={{
        py: 2,
        display: "flex",
        flexDirection: { xs: "column", md: "row" },
        gap: 2,
        alignItems: { xs: "stretch", md: "flex-start" },
        justifyContent: "space-between",
      }}
    >
      <Box sx={{ minWidth: 0 }}>
        <Typography sx={{ fontSize: "0.9375rem", fontWeight: 600 }}>
          {request.name}
        </Typography>
        <Typography variant="body2" color="text.secondary">
          {request.email}
        </Typography>
        <Typography variant="caption" color="text.secondary">
          Diajukan {formatDateTime(request.requested_at)}
        </Typography>
      </Box>

      <Stack
        direction={{ xs: "column", sm: "row" }}
        spacing={1}
        sx={{ alignItems: { xs: "stretch", sm: "center" }, flexShrink: 0 }}
      >
        <Select
          size="small"
          value={role}
          onChange={(event) => setRole(event.target.value as RoleName)}
          disabled={isBusy}
          inputProps={{ "aria-label": `Role untuk ${request.email}` }}
          sx={{ minWidth: 150 }}
        >
          {roleOptions.map((option) => (
            <MenuItem key={option.value} value={option.value}>
              {option.label}
            </MenuItem>
          ))}
        </Select>
        <Button
          variant="contained"
          size="small"
          loading={pendingAction === "approve"}
          disabled={isBusy}
          onClick={() => {
            void approve();
          }}
        >
          Setujui
        </Button>
        <Button
          variant="outlined"
          size="small"
          color="error"
          loading={pendingAction === "reject"}
          disabled={isBusy}
          onClick={() => {
            void reject();
          }}
        >
          Tolak
        </Button>
      </Stack>
    </Box>
  );
}

export function SettingsUsersSection() {
  const queryClient = useQueryClient();
  const queries = getBrowserQueries();
  const joinRequestsQuery = useQuery(queries.joinRequestsPending());

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: queryKeys.joinRequests.all() });
  };

  if (joinRequestsQuery.isPending) {
    return (
      <Paper sx={{ p: 2.5, maxWidth: 880 }}>
        <Skeleton variant="text" width="30%" height={30} />
        <Skeleton variant="rounded" height={72} sx={{ mt: 2 }} />
        <Skeleton variant="rounded" height={72} sx={{ mt: 1.5 }} />
      </Paper>
    );
  }

  if (joinRequestsQuery.isError) {
    return (
      <QueryErrorNotice
        message="Permintaan bergabung tidak dapat dimuat."
        onRetry={() => {
          void joinRequestsQuery.refetch();
        }}
      />
    );
  }

  const requests = joinRequestsQuery.data.data;

  return (
    <Paper component="section" aria-label="Permintaan bergabung" sx={{ p: 2.5, maxWidth: 880 }}>
      <Typography variant="h3" component="h3">
        Pengguna
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
        Permintaan bergabung memerlukan persetujuan Admin. Pilih role yang sesuai
        sebelum menyetujui; role menentukan aksi yang boleh dilakukan di workspace.
      </Typography>

      {requests.length === 0 ? (
        <Box sx={{ mt: 2.5, py: 3, borderTop: "1px solid", borderColor: "divider" }}>
          <Typography sx={{ fontWeight: 600 }}>Tidak ada permintaan bergabung</Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, maxWidth: "60ch" }}>
            Bagikan slug organisasi Anda kepada calon anggota. Permintaan baru akan
            muncul di sini untuk disetujui atau ditolak.
          </Typography>
        </Box>
      ) : (
        <Box
          component="ul"
          sx={{
            listStyle: "none",
            p: 0,
            m: 0,
            mt: 2,
            borderTop: "1px solid",
            borderColor: "divider",
          }}
        >
          {requests.map((request, index) => (
            <Box
              key={request.id}
              component="li"
              sx={{
                borderBottom: index < requests.length - 1 ? "1px solid" : "none",
                borderColor: "divider",
              }}
            >
              <PendingJoinRequestRow request={request} onDone={refresh} />
            </Box>
          ))}
        </Box>
      )}
    </Paper>
  );
}
