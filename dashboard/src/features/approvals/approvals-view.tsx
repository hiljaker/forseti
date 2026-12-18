"use client";

import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useQuery } from "@tanstack/react-query";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { getBrowserQueries } from "@/lib/query/browser";

import { ApprovalCard } from "./approval-card";
import { ApprovalFilterBar } from "./filter-bar";
import {
  approvalApiFilters,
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

      <ApprovalFilterBar
        key={buildApprovalQueryString(query)}
        query={query}
        onApply={(next) => {
          goTo({ entity_type: next.entity_type, status: next.status });
        }}
        onReset={() => goTo({ status: "pending" })}
      />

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
          <Stack spacing={1.5} alignItems="flex-start">
            <Typography variant="body2" color="text.secondary">
              {query.entity_type || query.status !== "pending"
                ? "Tidak ada approval untuk filter ini."
                : "Tidak ada approval pending saat ini."}
            </Typography>
            <Stack direction={{ xs: "column", sm: "row" }} spacing={1}>
              {query.entity_type || query.status !== "pending" ? (
                <Button
                  variant="outlined"
                  size="small"
                  onClick={() => goTo({ status: "pending" })}
                >
                  Reset filter
                </Button>
              ) : null}
              {query.status !== "all" ? (
                <Button
                  variant="text"
                  size="small"
                  onClick={() =>
                    goTo({
                      ...(query.entity_type ? { entity_type: query.entity_type } : {}),
                      status: "all",
                    })
                  }
                >
                  Lihat semua status
                </Button>
              ) : null}
            </Stack>
          </Stack>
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
