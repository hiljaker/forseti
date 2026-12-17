import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import { AuditView } from "@/features/audit/audit-view";
import {
  auditApiFilters,
  buildAuditQueryString,
  parseAuditSearchParams,
} from "@/features/audit/filters";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Audit",
};

type AuditPageProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export default async function AuditPage({ searchParams }: AuditPageProps) {
  await requireSession();
  const rawParams = await searchParams;
  const query = parseAuditSearchParams(rawParams);
  const state = await prefetchServerState(async (queries, queryClient) => {
    await queryClient.prefetchQuery(queries.auditList(auditApiFilters(query)));
  });

  return (
    <HydrationBoundary state={state}>
      <AuditView key={buildAuditQueryString({ ...query, cursor: undefined })} />
    </HydrationBoundary>
  );
}
