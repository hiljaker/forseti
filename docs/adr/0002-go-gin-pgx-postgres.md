# ADR-0002 — Go + Gin + pgx/sqlc + PostgreSQL

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent

## Context

FORSETTI butuh:

- backend yang kuat untuk transaksi dan konkurensi,
- SQL eksplisit untuk invariant finansial,
- type safety,
- performa yang cukup untuk 100k record,
- stack yang umum di portofolio backend.

## Decision

- **Bahasa:** Go.
- **HTTP:** Gin.
- **Database:** PostgreSQL.
- **DB access:** pgx/v5 + sqlc.
- **Migration:** SQL migration tool.

## Consequences

### Positif

- SQL eksplisit dan bisa di-review.
- Type-safe query generation.
- Transaksi dan constraint kuat.
- Go cocok untuk worker/konkurensi.
- Gin punya middleware dan ekosistem.

### Negatif

- Tanpa ORM, lebih banyak SQL manual.
- sqlc menambah langkah generate.
- Gin bukan stdlib murni.
- Perlu disiplin query/transaction.

### Risiko

- Query kompleks menjadi panjang.
- N+1 jika tidak hati-hati.
- Migration conflict.

## Alternatif

- GORM: cepat, tetapi query tersembunyi dan kontrol lebih rendah.
- chi/stdlib: lebih ringan, tetapi ekosistem lebih kecil.
- MySQL: kurang cocok untuk JSONB/constraint tertentu.

## Referensi

- [Architecture](../11-architecture.md)
- [Data model](../12-data-model.md)
