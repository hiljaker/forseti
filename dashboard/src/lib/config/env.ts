import "server-only";

export function getApiInternalUrl(): string {
  const configured = process.env.API_INTERNAL_URL?.trim();
  if (configured) {
    return configured.replace(/\/$/, "");
  }
  if (process.env.NODE_ENV === "production") {
    throw new Error("API_INTERNAL_URL wajib diisi di production");
  }
  return "http://localhost:8080";
}
