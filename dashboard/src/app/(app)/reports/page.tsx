import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import {
  buildReportsQueryString,
  parseReportsSearchParams,
  reportsApiFilters,
} from "@/features/reports/filters";
import { ReportsView } from "@/features/reports/reports-view";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Reports",
};

type ReportsPageProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export default async function ReportsPage({ searchParams }: ReportsPageProps) {
  await requireSession();
  const rawParams = await searchParams;
  const query = parseReportsSearchParams(rawParams);
  const apiFilters = reportsApiFilters(query);
  const state = await prefetchServerState(async (queries, queryClient) => {
    await Promise.all([
      queryClient.prefetchQuery(queries.periodsList({ limit: 200 })),
      queryClient.prefetchQuery(queries.providerAccounts()),
      queryClient.prefetchQuery(queries.reportsAging(apiFilters)),
      queryClient.prefetchQuery(queries.reportsSettlementVariance(apiFilters)),
      queryClient.prefetchQuery(queries.reportsBankStatus(apiFilters)),
    ]);
  });

  return (
    <HydrationBoundary state={state}>
      <ReportsView key={buildReportsQueryString(query)} />
    </HydrationBoundary>
  );
}
