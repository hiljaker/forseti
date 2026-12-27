# ADR-0001 — Modular monolith + worker process

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent

## Context

FORSETTI punya API dan background processing (ingestion, matching, settlement, reserve, payout, bank). Proyek solo, tujuan portofolio. Microservices akan menambah biaya operasional tanpa kebutuhan domain yang nyata.

## Decision

Gunakan **modular monolith + separate worker process**:

- satu codebase Go,
- API dan worker dijalankan sebagai process/container berbeda,
- module boundary di dalam codebase,
- komunikasi async lewat queue.

## Consequences

### Positif

- Lebih sederhana untuk solo developer.
- Boundary domain tetap jelas.
- Worker bisa di-scale terpisah.
- Debug dan deploy lebih mudah.

### Negatif

- Boundary bisa bocor jika tidak disiplin.
- Dua process untuk dioperasikan.
- Scaling horizontal API/worker perlu perencanaan.

### Risiko

- Module menjadi coupled tanpa review.
- Shared database table antar-module.

## Alternatif

- Single process: lebih sederhana, tetapi background job bercampur dengan API.
- Microservices: terlalu berat untuk v1.

## Referensi

- [Architecture](../11-architecture.md)
