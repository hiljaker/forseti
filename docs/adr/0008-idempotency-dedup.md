# ADR-0008 — Idempotency dan dedup

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent

## Context

Data bisa datang berkali-kali:

- webhook duplikat,
- file di-upload ulang,
- API request timeout lalu retry,
- event tidak berurutan.

Tanpa dedup, uang bisa tergandakan.

## Decision

- API: `Idempotency-Key` + request hash; key sama + payload beda → 409.
- File: checksum.
- Baris: `import_id + row_hash`.
- Webhook: provider event ID; fallback hash.
- Provider transaction: `provider_account_id + provider_transaction_id`.
- Modification: `provider_account_id + provider_modification_id`.
- Duplikat dicatat, bukan dihapus.
- Unique constraint sebelum efek samping.

## Consequences

### Positif

- Retry aman.
- Tidak ada double financial entry.
- Audit duplikat.

### Negatif

- Perlu tabel idempotency.
- Perlu TTL/cleanup.
- Provider tanpa event ID perlu fallback.

### Risiko

- Hash collision (rendah).
- Key reuse dengan payload beda.
- Fallback hash tidak stabil.

## Alternatif

- Best-effort dedup: berisiko.
- Exactly-once: tidak realistis.
- Tanpa dedup: tidak acceptable.

## Referensi

- [Domain B](../03-domain-b-payment.md)
- [Domain E](../06-domain-e-ingestion.md)
