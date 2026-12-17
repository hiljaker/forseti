import axios, { type AxiosInstance, type AxiosRequestConfig } from "axios";

import type { components } from "./schema";

export type ApiFieldError = components["schemas"]["FieldError"];

type ErrorPayload = {
  code: string;
  message: string;
  fieldErrors: ApiFieldError[];
  requestId: string;
};

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fieldErrors: ApiFieldError[];
  readonly requestId: string;

  constructor(options: {
    status: number;
    code: string;
    message: string;
    fieldErrors?: ApiFieldError[];
    requestId?: string;
  }) {
    super(options.message);
    this.name = "ApiError";
    this.status = options.status;
    this.code = options.code;
    this.fieldErrors = options.fieldErrors ?? [];
    this.requestId = options.requestId ?? "";
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseFieldErrors(value: unknown): ApiFieldError[] {
  if (!Array.isArray(value)) {
    return [];
  }
  const fieldErrors: ApiFieldError[] = [];
  for (const item of value) {
    if (isRecord(item) && typeof item.field === "string" && typeof item.message === "string") {
      fieldErrors.push({ field: item.field, message: item.message });
    }
  }
  return fieldErrors;
}

function parseErrorPayload(data: unknown): ErrorPayload | null {
  if (!isRecord(data) || !isRecord(data.error)) {
    return null;
  }
  const body = data.error;
  if (typeof body.code !== "string" || typeof body.message !== "string") {
    return null;
  }
  return {
    code: body.code,
    message: body.message,
    fieldErrors: parseFieldErrors(body.field_errors),
    requestId: typeof body.request_id === "string" ? body.request_id : "",
  };
}

const statusFallbacks: Record<number, { code: string; message: string }> = {
  400: { code: "VALIDATION_ERROR", message: "Input belum valid. Periksa kembali isian Anda." },
  401: { code: "UNAUTHORIZED", message: "Sesi tidak valid atau sudah berakhir. Silakan masuk kembali." },
  403: { code: "FORBIDDEN", message: "Anda tidak memiliki akses untuk aksi ini." },
  404: { code: "NOT_FOUND", message: "Data yang diminta tidak ditemukan." },
  409: { code: "STATE_CONFLICT", message: "Aksi tidak dapat dilakukan pada status data saat ini." },
  413: { code: "PAYLOAD_TOO_LARGE", message: "Ukuran file melebihi batas yang diizinkan." },
  422: { code: "UNPROCESSABLE", message: "Data valid secara format tetapi melanggar aturan." },
  429: { code: "RATE_LIMITED", message: "Terlalu banyak permintaan. Coba lagi beberapa saat lagi." },
};

export function normalizeApiError(error: unknown): ApiError {
  if (error instanceof ApiError) {
    return error;
  }
  if (axios.isAxiosError(error)) {
    const status = error.response?.status ?? 0;
    const payload = parseErrorPayload(error.response?.data);
    const fallback = statusFallbacks[status];
    if (payload) {
      return new ApiError({
        status,
        code: payload.code,
        message: payload.message,
        fieldErrors: payload.fieldErrors,
        requestId: payload.requestId,
      });
    }
    if (status === 0) {
      return new ApiError({
        status: 0,
        code: "NETWORK_ERROR",
        message: "Tidak dapat terhubung ke server. Periksa koneksi Anda lalu coba lagi.",
      });
    }
    if (status >= 500) {
      const headerRequestId = error.response?.headers["x-request-id"];
      return new ApiError({
        status,
        code: "INTERNAL_ERROR",
        message: "Terjadi kesalahan pada server. Coba lagi atau hubungi admin.",
        requestId: typeof headerRequestId === "string" ? headerRequestId : "",
      });
    }
    return new ApiError({
      status,
      code: fallback?.code ?? "REQUEST_FAILED",
      message: fallback?.message ?? "Permintaan tidak dapat diproses.",
    });
  }
  return new ApiError({
    status: 0,
    code: "UNKNOWN_ERROR",
    message: error instanceof Error ? error.message : "Terjadi kesalahan yang tidak terduga.",
  });
}

export function isApiError(error: unknown, status?: number): error is ApiError {
  return error instanceof ApiError && (status === undefined || error.status === status);
}

export function createHttpClient(options: {
  baseURL: string;
  headers?: Record<string, string>;
  withCredentials?: boolean;
}): AxiosInstance {
  const client = axios.create({
    baseURL: options.baseURL,
    timeout: 15_000,
    withCredentials: options.withCredentials ?? false,
    headers: {
      Accept: "application/json",
      ...options.headers,
    },
  });
  client.interceptors.response.use(
    (response) => response,
    (error: unknown) => Promise.reject(normalizeApiError(error)),
  );
  return client;
}

export async function getJson<T>(
  client: AxiosInstance,
  url: string,
  config?: AxiosRequestConfig,
): Promise<T> {
  const response = await client.get<T>(url, config);
  return response.data;
}

export async function postJson<T>(
  client: AxiosInstance,
  url: string,
  data?: unknown,
  config?: AxiosRequestConfig,
): Promise<T> {
  const response = await client.post<T>(url, data, config);
  return response.data;
}

export async function patchJson<T>(
  client: AxiosInstance,
  url: string,
  data?: unknown,
  config?: AxiosRequestConfig,
): Promise<T> {
  const response = await client.patch<T>(url, data, config);
  return response.data;
}

export async function postNoContent(
  client: AxiosInstance,
  url: string,
  data?: unknown,
  config?: AxiosRequestConfig,
): Promise<void> {
  await client.post(url, data, config);
}

export function toQueryParams(
  filters: Record<string, string | number | boolean | null | undefined>,
): Record<string, string | number | boolean> {
  const params: Record<string, string | number | boolean> = {};
  for (const [key, value] of Object.entries(filters)) {
    if (value === null || value === undefined || value === "") {
      continue;
    }
    params[key] = value;
  }
  return params;
}
