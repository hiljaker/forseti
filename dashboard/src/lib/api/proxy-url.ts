export class ProxyPathError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "ProxyPathError";
  }
}

export function buildProxyUrl(apiBase: string, segments: readonly string[], search: string): URL {
  if (segments.length === 0 || segments[0] !== "v1") {
    throw new ProxyPathError("Hanya endpoint /v1 yang diproksikan.");
  }
  for (const segment of segments) {
    if (
      segment === "" ||
      segment === "." ||
      segment === ".." ||
      segment.includes("/") ||
      segment.includes("\\")
    ) {
      throw new ProxyPathError("Path proxy tidak valid.");
    }
  }
  const base = apiBase.endsWith("/") ? apiBase : `${apiBase}/`;
  const url = new URL(segments.map((segment) => encodeURIComponent(segment)).join("/"), base);
  url.search = search;
  return url;
}
