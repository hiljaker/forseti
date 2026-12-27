# ADR-0006 — Auth, RBAC, dan tenant isolation

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent

## Context

FORSETTI punya:

- role Analyst/Supervisor/Admin,
- data finansial per organisasi,
- acceptance test cross-org.

Handoff menyebut 1 organisasi untuk demo, tetapi model harus mendukung isolasi.

## Decision

- UI memakai **session cookie**.
- API memakai **Bearer token/API key**.
- Login UI menyertakan `organization_slug` karena email unik per organisasi.
- RBAC di middleware + service.
- Semua query tenant-owned wajib `organization_id`.
- Enforcement di repository, bukan hanya handler.
- Test dengan organisasi kedua.
- Production: browser memakai **Vercel `/api/proxy` same-origin**; cookie host-only, `HttpOnly`, `Secure`, `SameSite=Lax`; backend tidak set `Domain`.
- Direct cross-site API hanya jika terpaksa: `SameSite=None; Secure` + CORS allowlist + Origin check.

## Consequences

### Positif

- Sederhana dan cukup untuk v1.
- Isolasi diuji.
- Role jelas.

### Negatif

- Belum ada SSO/MFA.
- Session management harus hati-hati.
- API key rotation manual.

### Risiko

- Query lupa filter org.
- Role escalation.
- Cookie CSRF.

## Alternatif

- JWT: stateless, tetapi revocation lebih rumit.
- OAuth/SSO: overkill untuk v1.
- Single-tenant: tidak menutup kontradiksi handoff.

## Referensi

- [SRS](../10-srs.md)
- [Data model](../12-data-model.md)
- [ADR-0012 — Deployment profiles](0012-deployment-profiles.md)
