import { NextResponse, type NextRequest } from "next/server";

import { stripCookieDomain } from "@/lib/api/proxy-cookie";
import { buildProxyUrl, ProxyPathError } from "@/lib/api/proxy-url";
import { getApiInternalUrl } from "@/lib/config/env";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";
export const preferredRegion = "sin1";
export const maxDuration = 30;

const forwardedRequestHeaders = [
  "accept",
  "content-type",
  "cookie",
  "authorization",
  "idempotency-key",
  "x-request-id",
  "origin",
  "referer",
  "x-forwarded-for",
  "x-real-ip",
] as const;

const forwardedResponseHeaders = [
  "content-type",
  "content-disposition",
  "retry-after",
  "x-request-id",
  "cache-control",
] as const;

type RouteContext = {
  params: Promise<{ path: string[] }>;
};

function proxyError(status: number, code: string, message: string): NextResponse {
  return NextResponse.json(
    {
      error: {
        code,
        message,
        field_errors: [],
        request_id: "",
      },
    },
    { status },
  );
}

async function proxyRequest(request: NextRequest, context: RouteContext): Promise<Response> {
  const { path } = await context.params;
  let target: URL;
  try {
    target = buildProxyUrl(getApiInternalUrl(), path, request.nextUrl.search);
  } catch (error) {
    if (error instanceof ProxyPathError) {
      return proxyError(404, "NOT_FOUND", "Endpoint tidak ditemukan.");
    }
    throw error;
  }

  const headers = new Headers();
  for (const name of forwardedRequestHeaders) {
    const value = request.headers.get(name);
    if (value) {
      headers.set(name, value);
    }
  }

  const method = request.method.toUpperCase();
  const init: RequestInit = {
    method,
    headers,
    cache: "no-store",
    redirect: "manual",
  };
  if (method !== "GET" && method !== "HEAD") {
    init.body = await request.arrayBuffer();
  }

  let upstream: Response;
  try {
    upstream = await fetch(target, init);
  } catch {
    return proxyError(502, "SERVICE_UNAVAILABLE", "API backend tidak dapat dihubungi.");
  }

  const responseHeaders = new Headers();
  for (const name of forwardedResponseHeaders) {
    const value = upstream.headers.get(name);
    if (value) {
      responseHeaders.set(name, value);
    }
  }
  for (const cookie of upstream.headers.getSetCookie()) {
    const sanitized = stripCookieDomain(cookie);
    if (sanitized) {
      responseHeaders.append("set-cookie", sanitized);
    }
  }

  const body = upstream.status === 204 || upstream.status === 304 ? null : await upstream.arrayBuffer();
  return new Response(body, { status: upstream.status, headers: responseHeaders });
}

export const GET = proxyRequest;
export const POST = proxyRequest;
export const PATCH = proxyRequest;
export const PUT = proxyRequest;
export const DELETE = proxyRequest;
export const HEAD = proxyRequest;
