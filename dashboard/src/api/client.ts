import type { AxiosInstance } from "axios";

import { getJson, postJson, postNoContent } from "./http";
import type { components } from "./schema";

export type Schemas = components["schemas"];
export type AuthResponse = Schemas["AuthResponse"];
export type ApiKeyAuthResponse = Schemas["ApiKeyAuthResponse"];
export type MeResponse = AuthResponse | ApiKeyAuthResponse;

export function createApiClient(http: AxiosInstance) {
  return {
    auth: {
      login: (payload: Schemas["LoginRequest"]) =>
        postJson<AuthResponse>(http, "/v1/auth/login", payload),
      logout: () => postNoContent(http, "/v1/auth/logout"),
      me: () => getJson<MeResponse>(http, "/v1/me"),
    },
  };
}

export type ApiClient = ReturnType<typeof createApiClient>;
