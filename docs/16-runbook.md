# Runbook — FORSETTI v1

> Status: reviewed (terverifikasi pada implementasi v1)
> Depends on: architecture, SRS
> Feeds: operations, demo

## 1. Tujuan

Panduan menjalankan, memantau, menguji, dan memulihkan FORSETTI di environment demo/dev.

## 2. Prasyarat

- Docker + Docker Compose.
- Go 1.26.12+ (lihat `go.mod`).
- Node.js 20+ untuk dashboard Next.js dan `make openapi-lint`.
- `make`, `curl`, `jq`.
- `psql` opsional (debug database).
- `golangci-lint`, `gitleaks`, `gosec` untuk gate lokal (`make install-*`).
- Port bebas: 8080 (API), 3000 (dashboard lokal), 5432/5433 (Postgres), 5672/15672 (RabbitMQ), 9000 (S3Mock), 4317/4318 (OTel), 9090 (Prometheus), 3001 (Grafana), 9091 (worker metrics).

## 3. Environment variable

File referensi lengkap ada di [`.env.example`](../.env.example). Variabel utama:

```env
APP_ENV=development
PORT=8080
LOG_LEVEL=info
SHUTDOWN_TIMEOUT=10s
SESSION_TTL=24h

DATABASE_URL=postgres://forsetti:forsetti@localhost:5432/forsetti?sslmode=disable
MIGRATE_DATABASE_URL=
DB_MAX_CONNS=10
IMPORT_MAX_BYTES=104857600

# Webhook signature (HMAC-SHA256), minimal 32 karakter.
WEBHOOK_SECRET_ALPHA=dev-alpha-webhook-secret-change-me
WEBHOOK_SECRET_BETA=dev-beta-webhook-secret-change-me
WEBHOOK_MAX_BYTES=1048576

# Threshold bisnis (opsional; default di .env.example).
MANUAL_MATCH_APPROVAL_THRESHOLD_MINOR=0
EXCEPTION_CRITICAL_AMOUNT_MINOR=100000000
EXCEPTION_HIGH_AMOUNT_MINOR=10000000
EXCEPTION_VARIANCE_TOLERANCE_MINOR=0
LATE_DATA_MATERIAL_AMOUNT_MINOR=10000000
LATE_DATA_MATERIAL_PERCENT_BPS=100
LATE_DATA_MATERIAL_RECORD_COUNT=10

# Seed dan load generator.
SEED_PASSWORD=forsetti-demo
ALLOW_DEMO_SEED=false
ALLOW_LOADGEN=false

RABBITMQ_URL=amqp://forsetti:forsetti@localhost:5672/
S3_ENDPOINT=http://localhost:9000
S3_BUCKET=forsetti-raw
S3_REGION=us-east-1
S3_ACCESS_KEY=forsetti
S3_SECRET_KEY=forsetti-secret

OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_EXPORTER_OTLP_HEADERS=

POSTGRES_USER=forsetti
POSTGRES_PASSWORD=forsetti
POSTGRES_DB=forsetti
POSTGRES_PORT=5432
WORKER_METRICS_ADDR=:9091

# Opsional untuk test integrasi dan load test.
TEST_DATABASE_URL=postgres://forsetti:forsetti@localhost:5432/forsetti_test?sslmode=disable
```

Config aplikasi membaca `APP_ENV`, `PORT`/`API_PORT`, `LOG_LEVEL`, `SHUTDOWN_TIMEOUT`, `SESSION_TTL`, `DATABASE_URL`, `DB_MAX_CONNS`, `IMPORT_MAX_BYTES`, `WEBHOOK_MAX_BYTES`, `WEBHOOK_SECRET_*`, threshold exception/late-data/manual-match, `RABBITMQ_URL`, `S3_*`, dan `OTEL_EXPORTER_OTLP_*`. `cmd/migrate` memakai `MIGRATE_DATABASE_URL`, fallback ke `DATABASE_URL`. Di luar `production`, `DATABASE_URL` kosong memakai DSN lokal default; di `production` variabel itu wajib. `cmd/seed` dan `cmd/loadgen` membaca environment proses, bukan file `.env`; muat dulu dengan `set -a; . ./.env; set +a`. Jangan commit secret asli.

Object storage lokal memakai S3Mock, bukan MinIO: S3Mock membuat bucket dari `S3_BUCKET` saat start, menerima kredensial dummy, dan menyimpan data sementara. Production tetap memakai R2/S3.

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

Dashboard Next.js tidak masuk Docker Compose; jalankan lokal dengan Node.js (`dashboard/`) atau deploy ke Vercel. Lihat bagian 7.3.

## 5. First-time setup

```bash
cp .env.example .env
make up
make ps
make logs
```

`make up` membangun image `migrate`, `api`, `worker`, menjalankan migration, lalu menyalakan API/worker setelah dependency sehat.

Health:

```bash
curl localhost:8080/healthz
curl localhost:8080/readyz
```

Seed demo (environment host harus dimuat karena `cmd/seed` tidak membaca `.env` otomatis):

```bash
set -a; . ./.env; set +a
make seed-demo
make demo
```

Catatan port: jika `POSTGRES_PORT` diubah (mis. `5433` karena bentrok Postgres native), sesuaikan juga port pada `DATABASE_URL` dan `TEST_DATABASE_URL`.

## 6. Migration

```bash
make migrate-up
make migrate-down      # rollback satu migration
make migrate-status
```

Rollback lebih dari satu langkah:

```bash
go run ./cmd/migrate down 2
```

`cmd/migrate` memakai `MIGRATE_DATABASE_URL` jika diisi; kalau kosong fallback ke `DATABASE_URL`.

Untuk Neon, jalankan migration dengan direct connection:

```bash
MIGRATE_DATABASE_URL='postgres://...direct.../forsetti?sslmode=require' make migrate-up
```

Migration ditanam ke binary lewat `migrations/embed.go`. Menambah migration berarti menambah pasangan `.up.sql` dan `.down.sql`, lalu `make sqlc` jika schema/query berubah.

Aturan:

- Migration harus reversible (`make test-migrations`).
- Jangan ubah migration yang sudah dijalankan.
- Backup sebelum migration di data penting.

## 7. Seed demo dan dataset

```bash
set -a; . ./.env; set +a
make migrate-up
make seed-demo
```

Seed membuat:

- identity untuk organisasi `nus` dan `acme`: user `analyst@example.test`, `supervisor@example.test`, `admin@example.test`, role Analyst/Supervisor/Admin;
- dataset domain sintetis untuk `nus`: provider account Alpha/Beta demo, bank account, fee schedule Alpha (at settlement) dan Beta (at payout), reserve policy Beta 5%, rule payment exact + bank reference, period Januari 2026, 20 expected payment (18 matched/90%, 2 overdue menjadi missing-provider exception), 18 provider transaction, financial entry fee/tax Alpha, 2 completed run payment, dan 3 bank entry (2 credit, 1 fee).

Password default `forsetti-demo`, override dengan `SEED_PASSWORD`. Seed idempotent: menjalankan ulang tidak menggandakan data dan tidak menimpa password user yang sudah ada (diverifikasi di E2E dengan dua kali `seed`). Email sama di dua organisasi dipakai untuk menguji login multi-org. Dataset sintetis tidak mengandung PII nyata. `SEED_DEMO_DATA=false` membuat seed hanya mengisi identity (dipakai UI E2E yang memakai fixture SQL sendiri). Saat `APP_ENV=production`, seed demo ditolak kecuali `ALLOW_DEMO_SEED=true` dan `SEED_PASSWORD` diisi.

### 7.1 Auth smoke test

```bash
curl -i -c /tmp/forsetti.cookies \
  -H 'Content-Type: application/json' \
  -d '{"organization_slug":"nus","email":"analyst@example.test","password":"forsetti-demo"}' \
  localhost:8080/v1/auth/login

curl -s -b /tmp/forsetti.cookies localhost:8080/v1/me

curl -i -b /tmp/forsetti.cookies -X POST localhost:8080/v1/auth/logout
```

Cookie `forsetti_session` bersifat `HttpOnly`, `SameSite=Lax`, dan `Secure` saat `APP_ENV=production`.

### 7.2 Demo script

```bash
make demo
# atau terhadap API lain:
DEMO_BASE_URL=http://localhost:8080 DEMO_PASSWORD=forsetti-demo ./scripts/demo.sh
```

Script (`scripts/demo.sh`, butuh `curl` + `jq`) memeriksa:

- `/healthz` dan `/readyz`;
- login analyst, supervisor, admin untuk organisasi `nus`;
- dashboard summary (`/v1/reports/summary`) dan memastikan data demo terisi;
- daftar + detail exception terbuka;
- daftar reconciliation run dan status bank report;
- RBAC: analyst ditolak `403` di `/v1/approvals`, admin ditolak `403` saat write expected payment, supervisor `200` di `/v1/approvals`.

Script yang sama dijalankan otomatis di harness `make test-e2e` sebelum test E2E.

### 7.3 Frontend lokal dan E2E

```bash
cd dashboard
cp .env.example .env    # API_INTERNAL_URL=http://127.0.0.1:8080 (hindari IPv6 ::1)
npm ci
npm run dev             # dipaksa ke http://localhost:3000; jangan pakai PORT=8080 dari .env API
```

Catatan: `npm run dev` menjalankan Next di port 3000. Jangan menjalankan `next dev` tanpa `-p 3000` di shell yang sudah mengekspor `PORT=8080` dari `.env` backend; Next akan merebut port API. Jika API Docker hanya bind IPv4, gunakan `API_INTERNAL_URL=http://127.0.0.1:8080`.

Perintah verifikasi frontend:

```bash
cd dashboard
npm run api:generate    # regenerate tipe dari api/openapi.yaml
npm run lint
npm run typecheck
npm test
npm run build
cd ..
./dashboard/scripts/e2e-frontend.sh   # PostgreSQL + API + Next + Playwright/axe
```

`npm run dev`/`build` membutuhkan `API_INTERNAL_URL`; di production variabel itu wajib diisi.

### 7.4 Load test 100k record

```bash
make load-test
```

`scripts/loadtest.sh` membuat database sementara dari `TEST_DATABASE_URL`, menjalankan migration, lalu `test/load` (build tag `load`):

- generator deterministik `internal/loadgen`: 20 provider account × 5.000 transaksi = 100.000 provider transaction, 100.000 provider event, 100.000 financial entry, 10.000 expected payment, 10.000 bank entry (2 bank account); COPY atomik, idempotent, tanpa PII;
- rekonsiliasi penuh 22 run (20 payment + 2 bank) dengan 8 worker paralel untuk account berbeda;
- pengukuran read API (reports, exceptions, runs, bank entries, payouts, periods, audit) dengan worker HTTP paralel;
- assertion: rekonsiliasi ≤ 5 menit dan API read p95 ≤ 300 ms.

Variabel opsional: `LOAD_TEST_API_DURATION` (default `10s`) dan `LOAD_TEST_API_WORKERS` (default `4`).

Hasil aktual pada mesin dev (PostgreSQL 16 Docker, Go 1.27.5): generate 13,2 detik; rekonsiliasi penuh 1 menit 42 detik (22 run completed, 2.500 allocation, 7.500 exception); API read p95 43,5 ms (1.501 request, 4 worker, 5 detik). Detail di [case study](17-case-study.md).

Untuk mengisi organisasi `load` pada database dev yang sedang berjalan:

```bash
set -a; . ./.env; set +a
make migrate-up
make load-data          # opsi: go run ./cmd/loadgen -org load -expected-per-account 500
```

`cmd/loadgen` menolak `APP_ENV=production` kecuali `ALLOW_LOADGEN=true`.

## 8. Health check

```bash
curl localhost:8080/healthz
curl localhost:8080/readyz
curl localhost:9091/healthz   # worker metrics/health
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

- Log JSON dengan `request_id`, `service`, `env`; access log API memuat method/path/route/status/duration; error worker memuat `import_id`/`event_id`/`run_id`.
- Metric Prometheus API di `GET /metrics` dan worker di `:9091/metrics` (health worker `:9091/healthz`): request count/latency, reconciliation run, import, outbox, queue error.
- Trace OTel untuk HTTP API dan query database; propagasi konteks trace lewat RabbitMQ belum diimplementasikan (batasan v1).
- Grafana dashboard: request rate, 5xx ratio, p95 latency, reconciliation runs, worker/import.
- Alert contoh: API error rate, queue depth, DLQ, run duration, exception aging.

URL lokal:

| Tool       | URL                     |
| ---------- | ----------------------- |
| Prometheus | `http://localhost:9090` |
| Grafana    | `http://localhost:3001` |
| OTel HTTP  | `http://localhost:4318` |

Cek metric dan trace:

```bash
curl localhost:8080/metrics | grep forsetti_http
curl localhost:9091/metrics | grep forsetti_worker
docker compose logs -f otel-collector
```

Grafana login default `admin` / `admin`.

## 12. Deployment

### 12.1 Local demo

1. Build image (`make up`).
2. Migration (`make migrate-up` atau service `migrate`).
3. Seed (`make seed-demo`).
4. Demo script (`make demo`).
5. Smoke test manual di dashboard.
6. Catat versi.

### 12.2 Free profile (Vercel + Render)

Prasyarat akun: Vercel, Render, Neon, CloudAMQP, Cloudflare, UptimeRobot, opsional Grafana Cloud.

1. Buat Neon Postgres; simpan `DATABASE_URL` pooled dan `MIGRATE_DATABASE_URL` direct dengan `sslmode=require`.
2. Buat CloudAMQP RabbitMQ; simpan `RABBITMQ_URL` (`amqps`).
3. Buat bucket R2; aktifkan CORS untuk origin Vercel (method `GET, HEAD, PUT, POST`, header `*`, atau minimal `Content-Type`) untuk upload presigned; simpan endpoint/key.
4. Deploy Render web service memakai Blueprint [`render.yaml`](../render.yaml): image `deploy/docker/Dockerfile`, region `singapore`, plan free, health check `/healthz`, `preDeployCommand: /app/migrate up`, dan `RUN_WORKER=true` (API + worker dalam satu proses). Isi env `sync: false` mengikuti `.env.render.example`, termasuk `ALLOWED_ORIGINS` = origin Vercel (wajib di production); `TRUSTED_PROXIES` opsional untuk `X-Forwarded-For`; readiness `/readyz`.
5. Deploy Vercel dari folder `dashboard` dengan `API_INTERNAL_URL` ke URL Render. `dashboard/vercel.json` memakai region `sin1`; route `/api/proxy` berjalan same-origin (`maxDuration = 30`), meneruskan `Origin`/`Set-Cookie`, menghapus atribut `Domain` (cookie host-only, `HttpOnly`, `Secure`, `SameSite=Lax`), dan `next.config.ts` memasang security headers (nosniff, frame DENY, referrer no-referrer, HSTS, permissions policy).
6. Pasang UptimeRobot ping `/healthz` tiap 5–10 menit.
7. Aktifkan Vercel Deployment Protection untuk Preview Deployment. Preview hanya boleh memakai backend demo/sintetis terpisah (jangan `API_INTERNAL_URL`/secret Neon/Render production); build non-production otomatis mengirim `X-Robots-Tag: noindex, nofollow`.
8. Smoke test: login → import kecil (multipart) dan file >4 MB (presigned PUT ke R2) → run → exception → approval → close.
9. Opsional: OTel ke Grafana Cloud.

Verifikasi deployment dan troubleshooting:

- Cek `https://<render-service>.onrender.com/healthz` dan `/readyz`; targetnya `database=ok`, `queue=ok`, `storage=ok`.
- `storage=unavailable`: periksa `S3_ENDPOINT` (`https://<account-id>.r2.cloudflarestorage.com`, atau endpoint jurisdiction EU bila bucket EU), `S3_BUCKET`, `S3_REGION=auto`, dan token R2 berizin **Object Read & Write** untuk bucket tersebut. `Access Denied` pada `HeadBucket` berarti token/scope/bucket/endpoint tidak cocok.
- Semua endpoint data mengembalikan 500 sementara `/v1/me` jalan: cek migration Neon dari workstation (`set -a; . ./.env.production.local; set +a; go run ./cmd/migrate status`). Target `version=33 dirty=false`; jalankan `go run ./cmd/migrate up` bila tertinggal. Untuk service Render yang dibuat manual, pastikan Pre-Deploy Command `/app/migrate up` atau migrasi dijalankan sebelum smoke.
- Import tersangkut di status `received`: pastikan `RUN_WORKER=true` di Render (free profile menjalankan API + embedded worker dalam satu service), lalu redeploy.
- Login/dashboard gagal menghubungi backend: pastikan `API_INTERNAL_URL` di Vercel Production mengarah ke URL Render dan sudah redeploy setelah env diubah.
- Upload file besar gagal di browser tetapi endpoint presign 201: pastikan CORS bucket R2 mengizinkan origin Vercel dengan method `PUT` dan header `Content-Type`; lalu ulangi dari dashboard.
- `ALLOWED_ORIGINS` wajib berisi origin Vercel production (`https://<domain-vercel>`, origin saja tanpa path).

Catatan free:

- Render free spin-down dan punya kuota jam.
- Neon autosuspend dan connection limit.
- CloudAMQP free punya limit koneksi/pesan.
- Vercel Function punya limit body; upload besar lewat presigned R2.
- Keep-warm hanya selama masih dalam kuota.

### 12.3 Paid profile

1. Render web service dengan `RUN_WORKER=false` + background worker terpisah dari image yang sama (`/app/worker`, plan starter).
2. Render Postgres atau Neon paid.
3. CloudAMQP paid.
4. R2/S3.
5. Tanpa keep-warm.
6. Grafana Cloud.

### 12.4 Environment production

| Variable                          | Dipakai    | Catatan                |
| --------------------------------- | ---------- | ---------------------- |
| `PORT`                            | API        | Dari Render            |
| `APP_ENV`                         | API/worker | `production`           |
| `DATABASE_URL`                    | API/worker | SSL required           |
| `RABBITMQ_URL`                    | API/worker | `amqps`                |
| `S3_ENDPOINT`                     | API/worker | R2/S3                  |
| `S3_BUCKET`                       | API/worker |                        |
| `S3_ACCESS_KEY` / `S3_SECRET_KEY` | API/worker | Secret                 |
| `WEBHOOK_SECRET_ALPHA/BETA`       | API        | Secret 32+ karakter    |
| `API_INTERNAL_URL`                | Dashboard  | URL Render (server-only) |
| `ALLOWED_ORIGINS`                 | API        | Wajib production; origin dashboard Vercel |
| `TRUSTED_PROXIES`                 | API        | Opsional IP/CIDR proxy untuk forwarded headers |
| `API_RATE_LIMIT_PER_MINUTE`       | API        | Default 600 per user/API key |
| `REGISTRATION_ENABLED`            | API        | Default `true`; `false` menutup pendaftaran mandiri |
| `OTEL_EXPORTER_OTLP_ENDPOINT`     | API/worker | Opsional               |

Jangan simpan secret di repo atau client bundle. `render.yaml`/`dashboard/vercel.json` adalah konfigurasi deployment; nilai secret dan origin diisi di dashboard Render/Vercel. Preview deployment wajib dilindungi Deployment Protection dan memakai data sintetis backend terpisah.

## 13. Security

- Ganti secret default (`WEBHOOK_SECRET_*`, password seed, kredensial DB).
- Jangan expose Postgres/RabbitMQ/S3Mock ke publik.
- Aktifkan TLS di production; cookie sesi `Secure` saat `APP_ENV=production`.
- Login dibatasi rate limit (5/menit per IP+akun); API terautentikasi default 600 request/menit per user/API key; admin bersifat superuser (seluruh permission, termasuk approval dan close period) tanpa guard self-approval; analyst hanya melihat exception unassigned/assigned ke dirinya.
- Self-registration (`/v1/auth/register`, `/v1/auth/join-requests`) dibatasi rate limit per IP, tanpa verifikasi email, dan dapat ditutup dengan `REGISTRATION_ENABLED=false`. Permintaan bergabung menunggu persetujuan Admin (tab Pengguna di Settings).
- `ALLOWED_ORIGINS` mengaktifkan CORS allowlist dan Origin/CSRF check untuk mutasi cookie-session; production mewajibkan nilainya. `TRUSTED_PROXIES` membatasi header forwarded yang dipercaya.
- Preview Vercel dilindungi Deployment Protection, memakai data sintetis non-production, dan mengirim `X-Robots-Tag: noindex`.
- Raw payload webhook diredaksi field PII-nya sebelum disimpan; raw source, provider event, dan audit immutable.
- Jalankan `make security` (gitleaks, gosec, govulncheck) dan `make openapi-lint`.
- Review audit event berkala.

## 14. Kontak/ownership

- Owner: pemilik proyek.
- Escalation: belum ada (proyek solo).
