import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import { ExceptionQueueView } from "@/features/exceptions/queue-view";
import {
  buildExceptionQueryString,
  exceptionApiFilters,
  parseExceptionQueueSearchParams,
} from "@/features/exceptions/filters";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Exceptions",
};

type ExceptionsPageProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export default async function ExceptionsPage({ searchParams }: ExceptionsPageProps) {
  const session = await requireSession();
  const rawParams = await searchParams;
  const query = parseExceptionQueueSearchParams(rawParams);
  const apiFilters = exceptionApiFilters(query, 50);
  const state = await prefetchServerState(async (queries, queryClient) => {
    await queryClient.prefetchQuery(queries.exceptionsList(apiFilters));
  });
  const filterKey = buildExceptionQueryString({ ...query, cursor: undefined });

  return (
    <HydrationBoundary state={state}>
      <ExceptionQueueView key={filterKey} currentUserId={session.user.id} />
    </HydrationBoundary>
  );
}
