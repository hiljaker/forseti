export const DEFAULT_POST_LOGIN_PATH = "/dashboard";

export function safeRedirectPath(value: string | null | undefined): string {
  if (!value) {
    return DEFAULT_POST_LOGIN_PATH;
  }
  const trimmed = value.trim();
  if (
    !trimmed.startsWith("/") ||
    trimmed.startsWith("//") ||
    trimmed.startsWith("/login") ||
    trimmed.includes("://") ||
    trimmed.includes("\\")
  ) {
    return DEFAULT_POST_LOGIN_PATH;
  }
  return trimmed;
}
