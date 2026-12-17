import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import { ForbiddenNotice } from "@/components/feedback/forbidden-notice";
import {
  approvalApiFilters,
  buildApprovalQueryString,
  parseApprovalSearchParams,
} from "@/features/approvals/filters";
import { ApprovalsView } from "@/features/approvals/approvals-view";
import { can } from "@/lib/auth/permissions";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Approvals",
};

type ApprovalsPageProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export default async function ApprovalsPage({ searchParams }: ApprovalsPageProps) {
  const session = await requireSession();
  if (!can(session.roles, "approval.decide")) {
    return (
      <ForbiddenNotice
        title="Approvals"
        message="Hanya supervisor yang dapat melihat queue approval dan memutuskan approval."
      />
    );
  }
  const rawParams = await searchParams;
  const query = parseApprovalSearchParams(rawParams);
  const apiFilters = approvalApiFilters(query);
  const state = await prefetchServerState(async (queries, queryClient) => {
    await queryClient.prefetchQuery(queries.approvalsList(apiFilters));
  });
  const filterKey = buildApprovalQueryString(query);

  return (
    <HydrationBoundary state={state}>
      <ApprovalsView key={filterKey} />
    </HydrationBoundary>
  );
}
