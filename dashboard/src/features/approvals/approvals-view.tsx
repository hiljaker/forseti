"use client";

import Box from "@mui/material/Box";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useQuery } from "@tanstack/react-query";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { getBrowserQueries } from "@/lib/query/browser";

import { ApprovalCard } from "./approval-card";
import {
  approvalApiFilters,
  approvalEntityFilters,
  approvalStatusFilters,
  buildApprovalQueryString,
  parseApprovalSearchParams,
  type ApprovalQueueQuery,
} from "./filters";

function ApprovalSkeleton() {
  return (
    <Stack spacing={2}>
      {Array.from({ length: 3 }, (_, index) => (
        <Paper key={index} sx={{ p: 2.5 }}>
          <Skeleton variant="text" width="30%" height={28} />
          <Skeleton variant="rounded" height={96} sx={{ mt: 1.5 }} />
        </Paper>
      ))}
    </Stack>
  );
}

export function ApprovalsView() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const query = parseApprovalSearchParams(Object.fromEntries(searchParams.entries()));
  const queries = getBrowserQueries();
  const approvalsQuery = useQuery(queries.approvalsList(approvalApiFilters(query)));

  const goTo = (next: ApprovalQueueQuery) => {
    const queryString = buildApprovalQueryString(next);
    router.replace(queryString ? `${pathname}?${queryString}` : pathname, { scroll: false });
  };

  const approvals = approvalsQuery.data?.data ?? [];

  return (
    <Stack spacing={2.5}>
      <Box component="header">
        <Typography variant="h2" component="h2">
          Approval queue
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.75 }}>
          Review payload dan dampak sebelum menyetujui atau menolak approval.
        </Typography>
      </Box>

      <Paper component="section" aria-label="Filter approval" sx={{ p: 2 }}>
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 220px))" },
            gap: 1.5,
          }}
        >
          <TextField
            select
            label="Entity type"
            value={query.entity_type ?? ""}
            onChange={(event) => {
              const value = event.target.value;
              const entityType = approvalEntityFilters.find((item) => item.value === value)?.value;
              goTo({ ...query, ...(entityType ? { entity_type: entityType } : {}) });
            }}
            fullWidth
          >
            <MenuItem value="">Semua entity</MenuItem>
            {approvalEntityFilters.map((item) => (
              <MenuItem key={item.value} value={item.value}>
                {item.label}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            label="Status"
            value={query.status}
            onChange={(event) => {
              const status = approvalStatusFilters.find((item) => item.value === event.target.value);
              if (status) {
                goTo({ ...query, status: status.value });
              }
            }}
            fullWidth
          >
            {approvalStatusFilters.map((item) => (
              <MenuItem key={item.value} value={item.value}>
                {item.label}
              </MenuItem>
            ))}
          </TextField>
        </Box>
      </Paper>

      {approvalsQuery.isPending ? (
        <ApprovalSkeleton />
      ) : approvalsQuery.isError ? (
        <QueryErrorNotice
          message="Daftar approval tidak dapat dimuat."
          onRetry={() => {
            void approvalsQuery.refetch();
          }}
        />
      ) : approvals.length === 0 ? (
        <Paper sx={{ p: 3 }}>
          <Typography variant="body2" color="text.secondary">
            Tidak ada approval untuk filter ini.
          </Typography>
        </Paper>
      ) : (
        <Stack spacing={2}>
          {approvals.map((approval) => (
            <ApprovalCard key={approval.id} approval={approval} />
          ))}
        </Stack>
      )}
    </Stack>
  );
}
