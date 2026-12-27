# ADR-0005 — Next.js dashboard

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent
- Refined by: [ADR-0011 — Frontend stack](0011-frontend-stack.md)

## Context

FORSETTI butuh dashboard operasional:

- ringkasan tiga lapisan,
- exception queue/detail,
- ingestion,
- run/period,
- laporan.

Backend adalah prioritas, tetapi UI harus cukup baik untuk demo.

## Decision

Gunakan **Next.js + TypeScript** untuk dashboard.

- App Router.
- Server-side data fetching ke API.
- Tabel padat, filter, status chip.
- Tidak ada design system berat.
- Detail stack frontend (MUI, TanStack Query, Axios, RHF/Zod, TanStack Table): [ADR-0011](0011-frontend-stack.md).

## Consequences

### Positif

- Cepat dibangun.
- Ekosistem besar.
- TypeScript konsisten.
- Mudah deploy.

### Negatif

- Stack tambahan.
- Perlu build pipeline.
- Bisa menarik fokus dari backend.

### Risiko

- UI over-engineered.
- Duplikasi logic API.
- Auth session lintas origin.

## Alternatif

- Go templates/HTMX: satu stack, tetapi UI lebih terbatas.
- SvelteKit: ringan, tetapi kurang umum.
- Tidak ada UI: demo kurang meyakinkan.

## Referensi

- [Architecture](../11-architecture.md)
- [PRD](../09-prd.md)
