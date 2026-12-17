"use client";

import { getBrowserApi } from "@/api/browser";

import { createApiQueries } from "./options";

let browserQueries: ReturnType<typeof createApiQueries> | undefined;

export function getBrowserQueries(): ReturnType<typeof createApiQueries> {
  if (!browserQueries) {
    browserQueries = createApiQueries(getBrowserApi());
  }
  return browserQueries;
}
