# ADR-0003 — RabbitMQ + transactional outbox

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent

## Context

FORSETTI punya job async:

- normalisasi,
- matching,
- settlement,
- reserve,
- payout,
- bank reconciliation,
- retry/DLQ.

Konsistensi antara commit database dan publish event harus dijaga.

## Decision

- Gunakan **RabbitMQ** untuk queue/job.
- Gunakan **transactional outbox** untuk event internal.
- Consumer harus idempotent.
- Retry dengan backoff; DLQ untuk gagal permanen.
- Local: RabbitMQ container. Production: **CloudAMQP** (managed RabbitMQ) via `amqps`; kode sama.
- Free tier CloudAMQP punya limit koneksi/pesan; cek kuota saat deploy.

## Consequences

### Positif

- Retry/DLQ matang.
- Tidak ada event hilang antara DB dan queue.
- Bisa replay dari DLQ.
- Operasional sederhana dibanding Kafka.

### Negatif

- Tambahan service.
- At-least-once, bukan exactly-once.
- Perlu idempotent consumer.
- Perlu monitoring queue.

### Risiko

- Outbox menumpuk jika publisher mati.
- DLQ tidak dipantau.
- Duplicate job.

## Alternatif

- PostgreSQL job table: lebih sederhana, tetapi retry/DLQ harus dibangun sendiri.
- Kafka: lebih kuat, tetapi overkill.
- SQS: cloud dependency.

## Referensi

- [Architecture](../11-architecture.md)
- [SRS](../10-srs.md)
- [ADR-0012 — Deployment profiles](0012-deployment-profiles.md)
