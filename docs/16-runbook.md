# Runbook — FORSETI v1

> Status: draft
> Depends on: architecture, SRS
> Feeds: operations, demo

## 1. Tujuan

Panduan menjalankan, memantau, dan memulihkan FORSETI di environment demo/dev.

## 2. Prasyarat

- Docker + Docker Compose.
- Go 1.26+.
- Node.js 20+ (dashboard).
- `make`, `psql`, `curl`.
- Port bebas: 8080 (API), 3000 (dashboard), 5432 (Postgres; pakai 5433 jika bentrok dengan Postgres native), 5672/15672 (RabbitMQ), 9000 (S3Mock), 4317/4318 (OTel), 9090 (Prometheus), 3001 (Grafana).

## 3. Environment variable

```env
APP_ENV=development
PORT=8080
LOG_LEVEL=info
SHUTDOWN_TIMEOUT=10s
SESSION_TTL=24h

DATABASE_URL=postgres://forseti:forseti@localhost:5432/forseti?sslmode=disable
DB_MAX_CONNS=10
WORKER_METRICS_ADDR=:9091

# Webhook signature (HMAC-SHA256), minimal 32 karakter.
WEBHOOK_SECRET_ALPHA=dev-alpha-webhook-secret-change-me
WEBHOOK_SECRET_BETA=dev-beta-webhook-secret-change-me
WEBHOOK_MAX_BYTES=1048576

# Opsional; kosong = DATABASE_URL. Isi direct URL Neon untuk migration.
MIGRATE_DATABASE_URL=

RABBITMQ_URL=amqp://forseti:forseti@localhost:5672/

S3_ENDPOINT=http://localhost:9000
S3_BUCKET=forseti-raw
S3_REGION=us-east-1
S3_ACCESS_KEY=forseti
S3_SECRET_KEY=forseti-secret

OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=

POSTGRES_USER=forseti
POSTGRES_PASSWORD=forseti
POSTGRES_DB=forseti
POSTGRES_PORT=5432

RABBITMQ_DEFAULT_USER=forseti
RABBITMQ_DEFAULT_PASS=forseti
RABBITMQ_PORT=5672
RABBITMQ_MANAGEMENT_PORT=15672

S3_HOST_PORT=9000

API_HOST_PORT=8080

PROMETHEUS_PORT=9090
GRAFANA_PORT=3001
GRAFANA_ADMIN_USER=admin
GRAFANA_ADMIN_PASSWORD=admin
OTEL_GRPC_PORT=4317
OTEL_HTTP_PORT=4318

# Opsional untuk test integrasi repository.
TEST_DATABASE_URL=postgres://forseti:forseti@localhost:5432/forseti_test?sslmode=disable
```

Config aplikasi membaca `APP_ENV`, `PORT`/`API_PORT`, `LOG_LEVEL`, `SHUTDOWN_TIMEOUT`, `SESSION_TTL`, `DATABASE_URL`, `DB_MAX_CONNS`, `IMPORT_MAX_BYTES`, `WEBHOOK_MAX_BYTES`, `WEBHOOK_SECRET_*`, `RABBITMQ_URL`, `S3_*`, dan `OTEL_EXPORTER_OTLP_*`. `cmd/migrate` memakai `MIGRATE_DATABASE_URL`, dengan fallback ke `DATABASE_URL`. Variabel infra dipakai Docker Compose. Di luar `production`, `DATABASE_URL` kosong memakai DSN lokal default; di `production` variabel itu wajib. Jangan commit secret asli.

Object storage lokal memakai S3Mock, bukan MinIO: image MinIO sudah tidak dipublikasikan dan repo-nya diarsipkan. S3Mock membuat bucket dari `S3_BUCKET` saat start, menerima kredensial dummy, dan menyimpan data secara sementara. Untuk production tetap gunakan R2/S3.

## 4. Services

```text
api
worker
migrate             # one-shot, jalan sebelum api/worker
postgres
rabbitmq
s3mock
otel-collector
prometheus
grafana
```

Dashboard frontend belum masuk Compose; menyusul di Sprint 12.

## 5. First-time setup

```bash
cp .env.example .env
make up
make ps
make logs
```

Health:

```bash
curl localhost:8080/healthz
curl localhost:8080/readyz
```

Seed demo belum tersedia; rencana di FST-13.

Catatan dashboard: folder `dashboard/` belum ada. Frontend menyusul di Sprint 12.

## 6. Migration

```bash
make migrate-up
make migrate-down      # rollback satu migration
make migrate-status
```

Untuk rollback lebih dari satu langkah:

```bash
go run ./cmd/migrate down 2
```

`cmd/migrate` memakai `MIGRATE_DATABASE_URL` jika diisi. Kalau kosong, nilainya fallback ke `DATABASE_URL`.

Untuk Neon, jalankan migration dengan direct connection:

```bash
MIGRATE_DATABASE_URL='postgres://...direct.../forseti?sslmode=require' make migrate-up
```

Migration ditanam ke binary lewat `migrations/embed.go`. Menambah migration baru berarti menambah pasangan `.up.sql` dan `.down.sql`, lalu menjalankan `make sqlc` jika schema berubah.

Aturan:

- Migration harus reversible.
- Jangan ubah migration yang sudah dijalankan.
- Backup sebelum migration di data penting.

## 7. Seed demo

```bash
make migrate-up
make seed-demo
```

Seed saat ini membuat identity demo:

- organization `nus` dan `acme`;
- user `analyst@example.test`, `supervisor@example.test`, `admin@example.test` di masing-masing organization;
- role Analyst/Supervisor/Admin untuk tiap user;
- password default `forseti-demo`, override dengan `SEED_PASSWORD`. Saat `APP_ENV=production`, seed demo ditolak kecuali `ALLOW_DEMO_SEED=true` dan `SEED_PASSWORD` diisi.

Email sama di dua organization dipakai untuk menguji login multi-org. Seed idempotent dan tidak menimpa password user yang sudah ada.

Data domain lain (provider account, bank account, fee schedule, expected payment, report, bank statement, exception) menyusul di sprint terkait.

### 7.1 Auth smoke test

```bash
curl -i -c /tmp/forseti.cookies \
  -H 'Content-Type: application/json' \
  -d '{"organization_slug":"nus","email":"analyst@example.test","password":"forseti-demo"}' \
  localhost:8080/v1/auth/login

curl -s -b /tmp/forseti.cookies localhost:8080/v1/me

curl -i -b /tmp/forseti.cookies -X POST localhost:8080/v1/auth/logout
```

Cookie `forseti_session` bersifat `HttpOnly`, `SameSite=Lax`, dan `Secure` saat `APP_ENV=production`.

## 8. Health check

```bash
curl localhost:8080/healthz
curl localhost:8080/readyz
```

`readyz` memeriksa database, RabbitMQ, dan object storage. Respons sukses:

```json
{
  "status": "ok",
  "checks": { "database": "ok", "queue": "ok", "storage": "ok" }
}
```

Jika salah satu dependency gagal atau belum dikonfigurasi, status menjadi `503`. Nilai check bisa `ok`, `unavailable`, atau `not configured`.

## 9. Insiden umum

### 9.1 API tidak merespons

1. Cek container: `docker compose ps`.
2. Cek log: `docker compose logs api --tail=200`.
3. Cek DB/queue/storage.
4. Cek port.
5. Restart API jika perlu.

### 9.2 Worker backlog

1. Cek queue depth di RabbitMQ management.
2. Cek log worker.
3. Cek job yang stuck.
4. Tambah worker/scale jika perlu.
5. Jangan purge queue tanpa investigasi.

### 9.3 DLQ bertambah

1. Lihat pesan DLQ.
2. Cek error.
3. Perbaiki data/kode.
4. Replay terbatas.
5. Catat di audit/insiden.

### 9.4 Ingestion error tinggi

1. Buka import detail.
2. Lihat row errors.
3. Cek format/encoding/header.
4. Minta file koreksi.
5. Jangan edit raw source.

### 9.5 Reconciliation stuck

1. Cek run status.
2. Cek worker log dengan `run_id`.
3. Cek lock DB.
4. Cek queue.
5. Retry run; jangan buat run paralel untuk periode sama tanpa alasan.

### 9.6 Double allocation alert

1. Hentikan worker terkait.
2. Identifikasi allocation.
3. Cek audit/evidence.
4. Reversal allocation yang salah.
5. Buat exception.
6. Post-mortem.

### 9.7 Period close ditolak

1. Lihat exception critical/high.
2. Selesaikan/approve.
3. Cek ingestion belum selesai.
4. Cek reserve/payout mismatch.
5. Ulangi close.

### 9.8 Webhook gagal

1. Cek signature.
2. Cek event ID/dedup.
3. Cek log.
4. Minta provider kirim ulang.
5. Jangan memproses manual tanpa raw payload.

### 9.9 DB connection penuh

1. Cek `pg_stat_activity`.
2. Cek long transaction.
3. Cek pool config.
4. Kill query yang aman.
5. Restart API/worker jika perlu.

### 9.10 Storage penuh

1. Cek log S3Mock dan volume data (jika dipersist).
2. Cek retensi raw.
3. Arsipkan/hapus sesuai policy.
4. Jangan hapus data audit.

## 10. Backup dan restore

- Backup Postgres harian (demo).
- Backup object storage/raw (production: R2).
- Test restore minimal sekali.
- Simpan backup di luar container.

## 11. Observability

- Log JSON dengan `request_id`, `run_id`, `import_id`, `event_id` (field run/import/event ditambahkan saat modul terkait tersedia).
- Metric Prometheus: request count/latency dan reconciliation run.
- Trace OTel: HTTP API, query DB, startup/stop worker.
- Propagasi trace API → worker lewat queue menyusul saat consumer queue tersedia.
- Dashboard Grafana: request rate, 5xx ratio, p95 latency, reconciliation runs.
- Alert contoh: API error rate, queue depth, DLQ, run duration, exception aging.

URL lokal:

| Tool       | URL                     |
| ---------- | ----------------------- |
| Prometheus | `http://localhost:9090` |
| Grafana    | `http://localhost:3001` |
| OTel HTTP  | `http://localhost:4318` |

Cek metric dan trace:

```bash
curl localhost:8080/metrics | grep forseti_http
docker compose logs -f otel-collector
```

Grafana login default `admin` / `admin`.

## 12. Deployment

### 12.1 Local demo

1. Build image.
2. Jalankan Compose.
3. Migration.
4. Seed.
5. Smoke test.
6. Catat versi.

### 12.2 Free profile (Vercel + Render)

Prasyarat akun: Vercel, Render, Neon, CloudAMQP, Cloudflare, UptimeRobot, opsional Grafana Cloud.

1. Buat Neon Postgres; simpan `DATABASE_URL` pooled dan `MIGRATE_DATABASE_URL` direct dengan `sslmode=require`.
2. Buat CloudAMQP RabbitMQ; simpan `RABBITMQ_URL` (`amqps`).
3. Buat bucket R2; aktifkan CORS untuk origin Vercel; simpan endpoint/key.
4. Deploy Render web service:
   - Dockerfile `deploy/docker/Dockerfile` (target default `api`).
   - Env: `APP_ENV=production`, `DATABASE_URL`, `RABBITMQ_URL`, `S3_*`.
   - `RUN_WORKER=true`.
   - `PORT` dari Render.
   - Health check `/healthz`; readiness `/readyz`.
   - Migration via `cmd/migrate`/pre-deploy.
5. Deploy Vercel:
   - Root directory `dashboard`.
   - `API_INTERNAL_URL` ke Render.
   - `npm ci` + `npm run build`.
6. Pasang UptimeRobot ping `/healthz` tiap 5–10 menit.
7. Smoke test: login → import → run → exception → approval → close.
8. Opsional: OTel ke Grafana Cloud.

Catatan free:

- Render free spin-down dan punya kuota jam.
- Neon autosuspend dan connection limit.
- CloudAMQP free punya limit koneksi/pesan.
- Vercel Function punya limit body; upload besar lewat presigned R2.
- Keep-warm hanya selama masih dalam kuota.

### 12.3 Paid profile

1. Render web service + background worker terpisah.
2. Render Postgres atau Neon paid.
3. CloudAMQP paid.
4. R2/S3.
5. Tanpa keep-warm.
6. Grafana Cloud.

### 12.4 Environment production

| Variable                          | Dipakai    | Catatan                |
| --------------------------------- | ---------- | ---------------------- |
| `PORT`                            | API        | Dari Render            |
| `DATABASE_URL`                    | API/worker | SSL required           |
| `RABBITMQ_URL`                    | API/worker | `amqps`                |
| `S3_ENDPOINT`                     | API/worker | R2/S3                  |
| `S3_BUCKET`                       | API/worker |                        |
| `S3_ACCESS_KEY` / `S3_SECRET_KEY` | API/worker | Secret                 |
| `WEBHOOK_SECRET_ALPHA/BETA`       | API        | Secret 32+ karakter    |
| `SESSION_SECRET`                  | API        | Secret                 |
| `RUN_WORKER`                      | API        | `true` di free profile |
| `ALLOWED_ORIGINS`                 | API        | Hanya jika direct API  |
| `API_INTERNAL_URL`                | Dashboard  | URL Render             |
| `OTEL_EXPORTER_OTLP_ENDPOINT`     | API/worker | Opsional               |

Jangan simpan secret di repo atau client bundle.

## 13. Security

- Ganti secret default.
- Jangan expose Postgres/RabbitMQ/S3Mock ke publik.
- Aktifkan TLS jika di VPS.
- Batasi akses dashboard.
- Review audit.

## 14. Kontak/ownership

- Owner: pemilik proyek.
- Escalation: belum ada (proyek solo).
