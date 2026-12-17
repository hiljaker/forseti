import "server-only";

import { dehydrate, QueryClient, type DehydratedState } from "@tanstack/react-query";

import { getServerApi } from "@/api/server";

import { createApiQueries } from "./options";

export async function prefetchServerState(
  prefetch: (
    queries: ReturnType<typeof createApiQueries>,
    queryClient: QueryClient,
  ) => Promise<void>,
): Promise<DehydratedState> {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: false,
      },
    },
  });
  const queries = createApiQueries(await getServerApi());
  await prefetch(queries, queryClient);
  return dehydrate(queryClient);
}
