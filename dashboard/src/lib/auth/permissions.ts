export type Role = "analyst" | "supervisor" | "admin";

export type Permission =
  | "profile.read"
  | "financial.read"
  | "financial.write"
  | "exception.investigate"
  | "exception.resolve"
  | "exception.approve"
  | "approval.decide"
  | "period.close"
  | "period.write"
  | "organization.read"
  | "organization.write"
  | "config.read"
  | "config.rule.write"
  | "config.provider.write"
  | "config.bank.write"
  | "config.user.write"
  | "api_key.write"
  | "audit.read"
  | "report.export";

const rolePermissions: Record<Role, ReadonlySet<Permission>> = {
  analyst: new Set<Permission>([
    "profile.read",
    "financial.read",
    "financial.write",
    "exception.investigate",
    "exception.resolve",
    "organization.read",
    "config.read",
    "audit.read",
    "report.export",
  ]),
  supervisor: new Set<Permission>([
    "profile.read",
    "financial.read",
    "financial.write",
    "exception.investigate",
    "exception.resolve",
    "exception.approve",
    "approval.decide",
    "period.close",
    "organization.read",
    "config.read",
    "config.rule.write",
    "audit.read",
    "report.export",
  ]),
  admin: new Set<Permission>([
    "profile.read",
    "financial.read",
    "financial.write",
    "exception.investigate",
    "exception.resolve",
    "exception.approve",
    "approval.decide",
    "period.close",
    "organization.read",
    "organization.write",
    "config.read",
    "config.rule.write",
    "config.provider.write",
    "config.bank.write",
    "config.user.write",
    "period.write",
    "api_key.write",
    "audit.read",
    "report.export",
  ]),
};

export function isRole(value: string): value is Role {
  return value === "analyst" || value === "supervisor" || value === "admin";
}

export function can(roles: readonly string[], permission: Permission): boolean {
  return roles.some((role) => isRole(role) && rolePermissions[role].has(permission));
}

export function hasAnyRole(roles: readonly string[], allowed: readonly Role[]): boolean {
  return roles.some((role) => isRole(role) && allowed.includes(role));
}
