import "server-only";

import { cache } from "react";
import { cookies } from "next/headers";

import { getApiInternalUrl } from "@/lib/config/env";

import { createApiClient } from "./client";
import { createHttpClient } from "./http";

export const getServerApi = cache(async () => {
  const cookieStore = await cookies();
  const cookieHeader = cookieStore
    .getAll()
    .map((cookie) => `${cookie.name}=${cookie.value}`)
    .join("; ");
  const http = createHttpClient({
    baseURL: getApiInternalUrl(),
    ...(cookieHeader ? { headers: { Cookie: cookieHeader } } : {}),
  });
  return createApiClient(http);
});
