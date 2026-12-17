import "server-only";

import { cache } from "react";
import { redirect } from "next/navigation";

import type { AuthResponse } from "@/api/client";
import { isApiError } from "@/api/http";
import { getServerApi } from "@/api/server";

export type Session = AuthResponse;

export const getSession = cache(async (): Promise<Session | null> => {
  try {
    const api = await getServerApi();
    const me = await api.auth.me();
    if (me.auth_type !== "session") {
      return null;
    }
    return me;
  } catch (error) {
    if (isApiError(error, 401)) {
      return null;
    }
    throw error;
  }
});

export async function requireSession(): Promise<Session> {
  const session = await getSession();
  if (!session) {
    redirect("/login");
  }
  return session;
}
