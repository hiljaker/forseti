import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import {
  buildPeriodsQueryString,
  parsePeriodsSearchParams,
  periodsApiFilters,
} from "@/features/periods/filters";
import { PeriodsView } from "@/features/periods/periods-view";
import { can } from "@/lib/auth/permissions";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Periods",
};

type PeriodsPageProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export default async function PeriodsPage({ searchParams }: PeriodsPageProps) {
  const session = await requireSession();
  const rawParams = await searchParams;
  const query = parsePeriodsSearchParams(rawParams);
  const state = await prefetchServerState(async (queries, queryClient) => {
    await queryClient.prefetchQuery(queries.periodsList(periodsApiFilters(query)));
  });

  return (
    <HydrationBoundary state={state}>
      <PeriodsView
        key={buildPeriodsQueryString(query)}
        canCreate={can(session.roles, "period.write")}
        canClose={can(session.roles, "period.close")}
        canRequestReopen={can(session.roles, "financial.write")}
      />
    </HydrationBoundary>
  );
}
