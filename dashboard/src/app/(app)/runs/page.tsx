import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import {
  buildRunsQueryString,
  parseRunsSearchParams,
  runsApiFilters,
} from "@/features/runs/filters";
import { RunsView } from "@/features/runs/runs-view";
import { can } from "@/lib/auth/permissions";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Runs",
};

type RunsPageProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export default async function RunsPage({ searchParams }: RunsPageProps) {
  const session = await requireSession();
  const rawParams = await searchParams;
  const query = parseRunsSearchParams(rawParams);
  const state = await prefetchServerState(async (queries, queryClient) => {
    const prefetches = [
      queryClient.prefetchQuery(queries.runsList(runsApiFilters(query))),
      queryClient.prefetchQuery(queries.providerAccounts()),
      queryClient.prefetchQuery(queries.bankAccounts()),
      queryClient.prefetchQuery(queries.periodsList({ limit: 200 })),
    ];
    if (query.run_id) {
      prefetches.push(queryClient.prefetchQuery(queries.runSummary(query.run_id)));
    }
    await Promise.all(prefetches);
  });

  return (
    <HydrationBoundary state={state}>
      <RunsView
        key={buildRunsQueryString(query)}
        canWrite={can(session.roles, "financial.write")}
      />
    </HydrationBoundary>
  );
}
