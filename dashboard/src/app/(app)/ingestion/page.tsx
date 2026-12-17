import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import { ImportsView } from "@/features/ingestion/imports-view";
import {
  buildIngestionQueryString,
  ingestionApiFilters,
  parseIngestionSearchParams,
} from "@/features/ingestion/filters";
import { can } from "@/lib/auth/permissions";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Ingestion",
};

type IngestionPageProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export default async function IngestionPage({ searchParams }: IngestionPageProps) {
  const session = await requireSession();
  const rawParams = await searchParams;
  const query = parseIngestionSearchParams(rawParams);
  const apiFilters = ingestionApiFilters(query);
  const state = await prefetchServerState(async (queries, queryClient) => {
    const prefetches = [
      queryClient.prefetchQuery(queries.importsList(apiFilters)),
      queryClient.prefetchQuery(queries.providerAccounts()),
      queryClient.prefetchQuery(queries.bankAccounts()),
    ];
    if (query.import_id) {
      prefetches.push(
        queryClient.prefetchQuery(queries.importDetail(query.import_id)),
        queryClient.prefetchQuery(queries.importErrors(query.import_id)),
      );
    }
    await Promise.all(prefetches);
  });

  return (
    <HydrationBoundary state={state}>
      <ImportsView
        key={buildIngestionQueryString(query)}
        canUpload={can(session.roles, "financial.write")}
      />
    </HydrationBoundary>
  );
}
