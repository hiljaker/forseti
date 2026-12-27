# FORSETTI — Dokumentasi

FORSETTI adalah **payment reconciliation platform** untuk proyek portofolio backend. Dokumen di folder ini adalah sumber cerita proyek: kenapa dibuat, bagaimana domainnya, keputusan apa yang diambil, dan bagaimana sistem akan dibangun.

> **Status:** seluruh dokumen v1 (domain A–E, BRD/PRD/SRS, arsitektur, data model, API, test, acceptance, runbook, case study, ADR) selesai. Implementasi v1 selesai; hasil verifikasi dan load test tercatat di [case study](17-case-study.md) dan [runbook](16-runbook.md).

## Urutan baca

1. [Project brief](00-project-brief.md)
2. [Glossary](01-glossary.md)
3. [Domain A — Settlement accounting](02-domain-a-settlement.md)
4. [Domain B — Payment identity](03-domain-b-payment.md)
5. [Domain C — Exception policy](04-domain-c-exception.md)
6. [Domain D — Period management](05-domain-d-period.md)
7. [Domain E — Ingestion policy](06-domain-e-ingestion.md)
8. [Decision log](07-decision-log.md)
9. [BRD](08-brd.md), [PRD](09-prd.md), [SRS](10-srs.md)
10. [Architecture](11-architecture.md), [data model](12-data-model.md), [API](13-api.md)
11. [Test strategy](14-test-strategy.md), [acceptance](15-acceptance.md), [runbook](16-runbook.md)
12. [Case study](17-case-study.md), [ADR](adr/)

## Status dokumen

| File                                 | Isi                                     | Status   |
| ------------------------------------ | --------------------------------------- | -------- |
| `00-project-brief.md`                | Masalah, tujuan, scope, non-goals       | Draft    |
| `01-glossary.md`                     | Istilah domain                          | Draft    |
| `02-domain-a-settlement.md`          | Peta uang, biaya, reserve, payout, bank | Draft    |
| `03-domain-b-payment.md`             | Identitas pembayaran, retry, status     | Draft    |
| `04-domain-c-exception.md`           | Cara menangani selisih                  | Draft    |
| `05-domain-d-period.md`              | Tutup buku, late data, rerun            | Draft    |
| `06-domain-e-ingestion.md`           | File, API, webhook                      | Draft    |
| `07-decision-log.md`                 | Keputusan dan alasannya                 | Hidup    |
| `08-brd.md`                          | Business requirements                   | Draft    |
| `09-prd.md`                          | Product requirements                    | Draft    |
| `10-srs.md`                          | System requirements                     | Draft    |
| `11-architecture.md`                 | Bentuk sistem                           | Draft    |
| `12-data-model.md`                   | Tabel dan relasi                        | Draft    |
| `13-api.md`                          | Endpoint dan kontrak                    | Draft    |
| `14-test-strategy.md`                | Strategi tes                            | Draft    |
| `15-acceptance.md`                   | Skenario terima                         | Draft    |
| `16-runbook.md`                      | Operasi dan insiden                     | Reviewed |
| `17-case-study.md`                   | Cerita portofolio                       | Reviewed |
| `adr/`                               | Keputusan teknis                        | Accepted |
| `99-references.md`                   | Sumber riset                            | Draft    |
| `archive/domain-research-handoff.md` | Handoff awal                            | Arsip    |

## ADR

- [ADR-0001 — Modular monolith + worker](adr/0001-modular-monolith-worker.md)
- [ADR-0002 — Go + Gin + pgx/sqlc + PostgreSQL](adr/0002-go-gin-pgx-postgres.md)
- [ADR-0003 — RabbitMQ + transactional outbox](adr/0003-rabbitmq-outbox.md)
- [ADR-0004 — MinIO untuk raw source](adr/0004-minio-raw-storage.md)
- [ADR-0005 — Next.js dashboard](adr/0005-nextjs-dashboard.md)
- [ADR-0006 — Auth, RBAC, tenancy](adr/0006-auth-rbac-tenancy.md)
- [ADR-0007 — Observability](adr/0007-observability.md)
- [ADR-0008 — Idempotency dan dedup](adr/0008-idempotency-dedup.md)
- [ADR-0009 — Money dan time](adr/0009-money-time.md)
- [ADR-0010 — CI dan load test](adr/0010-ci-load-test.md)
- [ADR-0011 — Frontend stack](adr/0011-frontend-stack.md)
- [ADR-0012 — Deployment profiles](adr/0012-deployment-profiles.md)
- [ADR-0013 — Local object storage](adr/0013-local-object-storage.md)
- [ADR-0014 — Bank statement import CSV/XLSX](adr/0014-bank-statement-import.md)
- [ADR-0015 — Webhook signature, dedup, dan provider sync](adr/0015-webhook-signature-dedup.md)
- [ADR-0016 — Scope rule evaluator dan rule set hash](adr/0016-rule-evaluator-scope.md)
- [ADR-0017 — Retry, failed attempt, dan modification](adr/0017-retry-modification-scope.md)

## Aturan dokumen

1. Istilah hanya di `01-glossary.md`.
2. Keputusan hanya di `07-decision-log.md` dan `adr/`.
3. BRD/PRD/SRS merujuk ke domain dan keputusan, bukan menyalin.
4. Setiap requirement punya ID dan bisa dilacak ke domain/keputusan.
5. Setiap dokumen punya status: `draft`, `reviewed`, atau `accepted`.
6. Angka dan tarif di dokumen adalah contoh sintetis, bukan tarif resmi.
7. Implementasi tidak dimulai sebelum owner memberi konfirmasi.

## Konteks proyek

- Nama: **FORSETTI**.
- Kategori: payment reconciliation platform.
- Tiga lapisan: payment, settlement, bank.
- Pengguna utama: finance/reconciliation analyst.
- Currency v1: IDR.
- Dua provider sintetis: Alpha (batch-centric) dan Beta (ledger-centric).
- Tujuan: portofolio/edukasi, bukan komersial.
- Prinsip: **correctness lebih penting daripada automation rate**.
