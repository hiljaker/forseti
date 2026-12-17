import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import { ExceptionDetailView } from "@/features/exceptions/exception-detail-view";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Detail Exception",
};

export default async function ExceptionDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const session = await requireSession();
  const { id } = await params;
  const state = await prefetchServerState(async (queries, queryClient) => {
    await queryClient.prefetchQuery(queries.exceptionDetail(id));
  });

  return (
    <HydrationBoundary state={state}>
      <ExceptionDetailView
        exceptionId={id}
        currentUser={{ id: session.user.id, name: session.user.name }}
        roles={session.roles}
      />
    </HydrationBoundary>
  );
}
