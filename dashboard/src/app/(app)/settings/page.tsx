import { HydrationBoundary } from "@tanstack/react-query";
import type { Metadata } from "next";

import { SettingsView } from "@/features/settings/settings-view";
import { can } from "@/lib/auth/permissions";
import { requireSession } from "@/lib/auth/session";
import { prefetchServerState } from "@/lib/query/server";

export const metadata: Metadata = {
  title: "Settings",
};

function todayGMT7(): string {
  return new Date(Date.now() + 7 * 60 * 60 * 1000).toISOString().slice(0, 10);
}

export default async function SettingsPage() {
  const session = await requireSession();
  const canAPIKeyWrite = can(session.roles, "api_key.write");
  const canUserWrite = can(session.roles, "config.user.write");
  const state = await prefetchServerState(async (queries, queryClient) => {
    const prefetches = [
      queryClient.prefetchQuery(queries.providerAccounts()),
      queryClient.prefetchQuery(queries.bankAccounts()),
      queryClient.prefetchQuery(queries.expectedWindows({})),
      queryClient.prefetchQuery(queries.matchingRules()),
      queryClient.prefetchQuery(queries.organization()),
    ];
    if (canAPIKeyWrite) {
      prefetches.push(queryClient.prefetchQuery(queries.apiKeys()));
    }
    if (canUserWrite) {
      prefetches.push(queryClient.prefetchQuery(queries.joinRequestsPending()));
    }
    await Promise.all(prefetches);
  });

  return (
    <HydrationBoundary state={state}>
      <SettingsView
        canProviderWrite={can(session.roles, "config.provider.write")}
        canBankWrite={can(session.roles, "config.bank.write")}
        canRuleWrite={can(session.roles, "config.rule.write")}
        canAPIKeyWrite={canAPIKeyWrite}
        canOrganizationWrite={can(session.roles, "organization.write")}
        canUserWrite={canUserWrite}
        today={todayGMT7()}
      />
    </HydrationBoundary>
  );
}
