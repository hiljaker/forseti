import { queryOptions } from "@tanstack/react-query";

import type { ApiClient } from "@/api/client";

import { queryKeys } from "./keys";

export function createApiQueries(api: ApiClient) {
  return {
    me: () =>
      queryOptions({
        queryKey: queryKeys.me(),
        queryFn: () => api.auth.me(),
        staleTime: 5 * 60_000,
      }),
  };
}
