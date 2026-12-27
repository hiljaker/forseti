# Architecture — FORSETTI v1

> Status: draft
> Depends on: SRS, Domain A–E
> Feeds: data model, API, ADR, implementation

## 1. Tujuan arsitektur

Menyediakan sistem yang:

- benar secara finansial,
- idempotent terhadap data dobel,
- bisa diaudit,
- cukup sederhana untuk proyek solo,
- menunjukkan kemampuan backend, database, async processing, dan observability.

## 2. Gaya arsitektur

**Modular monolith + separate worker process.**

- Satu codebase Go.
- API dan worker dijalankan sebagai process/container berbeda.
- Module boundary jelas di dalam codebase.
- Tidak ada microservices di v1.

Alasan:

- Solo developer.
- Domain masih bisa dipisahkan lewat package.
- Async processing tetap bisa.
- Menghindari biaya operasional microservices.

## 3. Konteks sistem

```
┌──────────────┐     ┌──────────────┐     ┌──────────────┐
│ Merchant     │     │ Provider     │     │ Bank         │
│ system       │     │ Alpha/Beta   │     │ statement    │
└──────┬───────┘     └──────┬───────┘     └──────┬───────┘
       │ API/CSV            │ file/API/webhook   │ CSV/XLSX
       └────────────┬───────┴────────────────────┘
                    ▼
            ┌───────────────┐
            │ FORSETTI API   │
            └──────┬────────┘
                   │
        ┌──────────┼──────────┐
        ▼          ▼          ▼
   PostgreSQL   RabbitMQ   S3Mock
        │          │          │
        └──────────┼──────────┘
                   ▼
            ┌───────────────┐
            │ FORSETTI Worker│
            └──────┬────────┘
                   ▼
            ┌───────────────┐
            │ Dashboard     │
            │ Next.js       │
            └───────────────┘
```

## 4. Komponen

| Komponen                    | Tanggung jawab                                                                  |
| --------------------------- | ------------------------------------------------------------------------------- |
| **API**                     | Auth, CRUD, ingestion endpoint, webhook, query, action                          |
| **Worker**                  | Normalisasi, matching, settlement, reserve, payout, bank, exception, period job |
| **PostgreSQL**              | Sumber kebenaran data                                                           |
| **RabbitMQ**                | Job queue, retry, DLQ                                                           |
| **S3-compatible**           | Raw file/payload; S3Mock saat lokal, R2 saat production                         |
| **Dashboard**               | Operasional finance                                                             |
| **OTel/Prometheus/Grafana** | Observability                                                                   |

## 5. Module boundary

```
internal/
├── domain/          # entity, value object, invariant
├── identity/        # org, user, role, auth
├── ingestion/       # file, API, webhook, raw source
├── normalization/   # adapter Alpha/Beta, mapping status
├── matching/        # rule, candidate, allocation, evidence
├── settlement/      # fee, tax, gross-to-net
├── reserve/         # policy, hold/release/application
├── payout/          # payout, allocation, suspense
├── bank/            # statement, bank match
├── exception/       # lifecycle, reason, approval
├── period/          # period, close, reopen, rerun
├── audit/           # audit event
├── reporting/       # dashboard, report
└── platform/        # db, queue, storage, auth, telemetry
```

Aturan:

- `domain` tidak bergantung pada infrastructure.
- Module berkomunikasi lewat interface/service, bukan query lintas tabel sembarangan.
- Tidak ada import melingkar.
- Semua akses tenant melewati repository yang menegakkan `organization_id`.

## 6. Alur data

### 6.1 Ingestion

```
File/API/Webhook
    ↓
Validasi awal
    ↓
Simpan raw source (object storage/DB)
    ↓
Buat import/event record
    ↓
Dedup
    ↓
Normalisasi
    ↓
Simpan normalized record
    ↓
Outbox event
    ↓
Queue
```

### 6.2 Reconciliation

```
Queue job (run_id, period)
    ↓
Worker memuat input snapshot
    ↓
Matching per lapisan
    ↓
Allocation + evidence
    ↓
Exception creation
    ↓
Update run status
    ↓
Audit + metrics
```

### 6.3 Settlement/reserve/payout/bank

```
Normalized transaction
    ↓
Fee/tax calculation
    ↓
Net settlement
    ↓
Reserve hold/release/application
    ↓
Payout allocation
    ↓
Bank matching
    ↓
Exception/report
```

## 7. Konsistensi dan konkurensi

1. **Database transaction** untuk unit kerja yang mengubah uang.
2. **Row lock** saat allocation (`SELECT ... FOR UPDATE`).
3. **Unique constraint** untuk dedup.
4. **Optimistic version** untuk state yang sering berubah.
5. **Transactional outbox** untuk event internal.
6. **Idempotent worker**; job key = run/import/event ID.
7. **Retry** dengan backoff; DLQ untuk gagal permanen.
8. **Tidak ada double allocation**; invariant diuji dengan concurrent test.
9. **Rerun** tidak menimpa run lama.
10. **Close period** idempotent.

## 8. Idempotency dan dedup

| Sumber               | Kunci                                            |
| -------------------- | ------------------------------------------------ |
| API                  | `Idempotency-Key` + request hash                 |
| File                 | checksum file                                    |
| Baris                | `import_id + row_hash`                           |
| Webhook              | provider event ID                                |
| Provider transaction | `provider_account_id + provider_transaction_id`  |
| Modification         | `provider_account_id + provider_modification_id` |
| Allocation           | `expected_payment_id + provider_transaction_id`  |

Aturan:

- Unique constraint sebelum efek samping.
- Duplikat dicatat, bukan dihapus.
- Key sama + payload beda → `409`.
- Event lama tidak menimpa state baru.

## 9. Failure handling

| Failure          | Perlakuan                                |
| ---------------- | ---------------------------------------- |
| API validation   | 400, field errors                        |
| Duplicate        | 200/409 sesuai konteks, tanpa efek ganda |
| Webhook invalid  | 401/400, catat                           |
| Worker crash     | Job retry, idempotent                    |
| Queue penuh      | Backpressure, metric                     |
| Provider timeout | Retry backoff                            |
| Parsing error    | Quarantine row                           |
| Conflict event   | Quarantine, exception                    |
| DB deadlock      | Retry transaction terbatas               |
| DLQ              | Alert + manual replay                    |

## 10. Security

- Auth untuk UI (session cookie) dan API (bearer/API key).
- RBAC: Analyst/Supervisor/Admin.
- Tenant isolation di repository.
- TLS di produksi; dev boleh HTTP lokal.
- Secret via environment/secret manager.
- Input validation dan rate limit.
- Audit immutable.
- PII redaction pada raw payload.
- Cross-org test wajib.

## 11. Deployment

Docker Compose:

```yaml
services:
  api:
  worker:
  postgres:
  rabbitmq:
  s3mock:
  dashboard:
  prometheus:
  grafana:
  otel-collector:
```

- Migration dijalankan saat startup/CI.
- Volume untuk Postgres; data S3Mock lokal ephemeral (volume opsional).
- Health check.
- `.env.example`.
- Tidak ada Kubernetes di v1.

### Deployment profiles

| Komponen      | Local              | Free                                 | Paid            |
| ------------- | ------------------ | ------------------------------------ | --------------- |
| Frontend      | Next.js dev        | Vercel Hobby                         | Vercel          |
| API           | `cmd/api`          | Render free web                      | Render Starter  |
| Worker        | `cmd/worker`       | satu proses dengan API               | Render worker   |
| Database      | Postgres container | Neon Free                            | Render Postgres |
| Queue         | RabbitMQ container | CloudAMQP Free                       | CloudAMQP paid  |
| Raw storage   | S3Mock             | Cloudflare R2 Free                   | R2/S3           |
| Observability | OTel/Prom/Grafana  | Render logs + Grafana Cloud opsional | Grafana Cloud   |

### Production rules

- Browser memakai Vercel `/api/proxy` same-origin; cookie tidak cross-site.
- Backend membaca `PORT`, bind `0.0.0.0`, health `/healthz`.
- Migration lewat `cmd/migrate` dan pre-deploy/one-off job.
- Upload besar memakai presigned R2; upload kecil boleh lewat proxy.
- Free profile menjalankan API+worker dalam satu proses (`RUN_WORKER=true`).
- Keep-warm Render free via ping 5–10 menit.
- Region Singapore untuk Render/Vercel function jika tersedia.
- Detail: [ADR-0012](adr/0012-deployment-profiles.md).

## 12. Stack decisions

| Layer         | Pilihan                                                       | Alasan                                   | ADR               |
| ------------- | ------------------------------------------------------------- | ---------------------------------------- | ----------------- |
| Backend       | Go                                                            | Performa, konkurensi, portofolio backend | ADR-0002          |
| HTTP          | Gin                                                           | Ekosistem, middleware, recognizability   | ADR-0002          |
| DB            | PostgreSQL                                                    | Transaksi, constraint, JSONB             | ADR-0002          |
| DB access     | pgx/v5 + sqlc                                                 | SQL eksplisit, type-safe                 | ADR-0002          |
| Queue         | RabbitMQ                                                      | Retry, DLQ, sederhana                    | ADR-0003          |
| Storage       | S3-compatible (S3Mock lokal, R2 production)                   | Raw file                                 | ADR-0004/ADR-0013 |
| Dashboard     | Next.js + TypeScript + MUI + TanStack Query + Axios + RHF/Zod | UI operasional, data padat               | ADR-0005/ADR-0011 |
| Observability | OTel + Prometheus + Grafana                                   | Standar                                  | ADR-0007          |
| Container     | Docker Compose                                                | Sederhana                                | ADR-0001          |
| CI            | GitHub Actions                                                | Umum                                     | ADR-0010          |
| Load test     | k6                                                            | Ringan                                   | ADR-0010          |

## 13. Trade-off

| Keputusan        | Kelebihan                     | Kekurangan                              |
| ---------------- | ----------------------------- | --------------------------------------- |
| Modular monolith | Sederhana, cepat, mudah debug | Boundary bisa bocor jika tidak disiplin |
| Separate worker  | Async, scaling terpisah       | Dua process untuk dioperasikan          |
| PostgreSQL       | Kuat, transaksional           | Perlu tuning untuk volume besar         |
| RabbitMQ         | Retry/DLQ matang              | Operasional tambahan                    |
| S3Mock lokal     | S3-compatible, ringan         | Mock; presigned tidak divalidasi        |
| Next.js          | UI cepat                      | Stack tambahan                          |
| Gin              | Populer                       | Bukan stdlib murni                      |
| pgx/sqlc         | SQL eksplisit                 | Generate code, kurva belajar            |
| Tanpa Redis      | Lebih sedikit komponen        | Cache/rate limit harus DB/in-memory     |
| Tanpa K8s        | Sederhana                     | Tidak menunjukkan orchestration         |

## 14. Non-goals arsitektur

- Microservices.
- Kubernetes.
- Multi-region.
- Event sourcing penuh.
- CQRS kompleks.
- Real-time streaming.
- Direct bank API.
- Multi-currency.

## 15. ADR

Semua sudah accepted:

- [ADR-0001 — Modular monolith + worker](adr/0001-modular-monolith-worker.md)
- [ADR-0002 — Go + Gin + pgx/sqlc + PostgreSQL](adr/0002-go-gin-pgx-postgres.md)
- [ADR-0003 — RabbitMQ + transactional outbox](adr/0003-rabbitmq-outbox.md)
- [ADR-0004 — MinIO raw storage](adr/0004-minio-raw-storage.md)
- [ADR-0005 — Next.js dashboard](adr/0005-nextjs-dashboard.md)
- [ADR-0006 — Auth, RBAC, tenancy](adr/0006-auth-rbac-tenancy.md)
- [ADR-0007 — Observability](adr/0007-observability.md)
- [ADR-0008 — Idempotency dan dedup](adr/0008-idempotency-dedup.md)
- [ADR-0009 — Money dan time](adr/0009-money-time.md)
- [ADR-0010 — CI dan load test](adr/0010-ci-load-test.md)
- [ADR-0011 — Frontend stack](adr/0011-frontend-stack.md)
- [ADR-0012 — Deployment profiles](adr/0012-deployment-profiles.md)
- [ADR-0013 — Local object storage](adr/0013-local-object-storage.md)

## 16. Open questions

- Target deployment demo (laptop vs VPS).
- Kapan `api/openapi.yaml` ditulis (sebelum atau sesudah handler stabil).
