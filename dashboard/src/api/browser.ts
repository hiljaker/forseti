"use client";

import { createApiClient, type ApiClient } from "./client";
import { createHttpClient } from "./http";

let browserApi: ApiClient | undefined;

export function getBrowserApi(): ApiClient {
  if (!browserApi) {
    const http = createHttpClient({
      baseURL: "/api/proxy",
      withCredentials: true,
    });
    browserApi = createApiClient(http);
  }
  return browserApi;
}
