import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import { DashboardView } from "@/features/dashboard/dashboard-view";
import { can } from "@/lib/auth/permissions";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Dashboard",
};

export default async function DashboardPage() {
  const session = await requireSession();
  const canDecideApprovals = can(session.roles, "approval.decide");
  const state = await prefetchServerState(async (queries, queryClient) => {
    await Promise.all([
      queryClient.prefetchQuery(queries.reportsSummary({})),
      queryClient.prefetchQuery(queries.reportsAging({})),
      queryClient.prefetchQuery(queries.exceptionsList({ limit: 5 })),
      queryClient.prefetchQuery(queries.runsList({ limit: 5 })),
      queryClient.prefetchQuery(queries.importsList({})),
      ...(canDecideApprovals
        ? [queryClient.prefetchQuery(queries.approvalsList({ status: "pending", limit: 100 }))]
        : []),
    ]);
  });

  return (
    <HydrationBoundary state={state}>
      <DashboardView canDecideApprovals={canDecideApprovals} />
    </HydrationBoundary>
  );
}
