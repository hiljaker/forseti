# FORSETTI

Payment reconciliation platform untuk proyek portofolio. Dokumentasi domain, requirements, arsitektur, dan backlog ada di [`docs/`](docs/).

## Status

Implementasi v1 selesai untuk seluruh domain inti:

- identity, RBAC, tenancy, API key, dan audit immutable;
- registrasi mandiri (buat workspace atau ajukan bergabung) dan onboarding pertama login;
- ingestion file/provider/bank, webhook bertanda tangan + redaksi PII, outbox + worker;
- payment matching, settlement/fee/tax, reserve ledger, payout, dan bank reconciliation;
- exception lifecycle, approval matrix, period close/reopen, late data, rerun;
- reporting API, dashboard Next.js, OpenAPI + tipe TypeScript generated;
- security/concurrency/E2E/load test, seed demo, dan dokumentasi operasional.

Permission matrix mengikuti [`docs/09-prd.md`](docs/09-prd.md#7-permission-matrix). Ringkasan operasi ada di [`docs/16-runbook.md`](docs/16-runbook.md) dan hasil implementasi di [`docs/17-case-study.md`](docs/17-case-study.md).

## Prasyarat

- Go 1.26.12+ (lihat `go.mod`)
- Make
- Git
- Docker + Docker Compose
- `curl` dan `jq` untuk `make demo`
- `golangci-lint` v2.15.0 untuk `make lint`/`make ci` (`make install-golangci-lint`)
- `gitleaks` dan `gosec` untuk `make security` (`make install-gitleaks`, `make install-gosec`)
- Node.js 20+ untuk dashboard dan `make openapi-lint`

## Cepat mulai

```bash
cp .env.example .env
make up
```

Atau jalankan semuanya dengan satu skrip (dependency Compose, migration, seed demo, API, worker, dashboard):

```bash
./scripts/start.sh   # atau: make start
```

Skrip berhenti otomatis saat Ctrl-C. Jika port Postgres default bentrok dengan Postgres lain, ubah `DATABASE_URL`, `TEST_DATABASE_URL`, dan `POSTGRES_PORT` di `.env` ke port yang sama.

Atau jalankan service dari host:

```bash
cp .env.example .env
docker compose up -d postgres rabbitmq s3mock otel-collector
set -a; . ./.env; set +a
make migrate-up
go run ./cmd/api
go run ./cmd/worker
```

Health endpoint:

```bash
curl localhost:8080/healthz
curl localhost:8080/readyz
```

`/readyz` memeriksa database, RabbitMQ, dan object storage. Status `503` jika salah satu dependency gagal atau belum dikonfigurasi.

## Docker Compose

```bash
cp .env.example .env
make up
make ps
make logs
make down
```

| Service             | Host port |
| ------------------- | --------: |
| API                 |    `8080` |
| Postgres            |    `5432` |
| RabbitMQ AMQP       |    `5672` |
| RabbitMQ management |   `15672` |
| S3Mock (S3 API)     |    `9000` |
| OTel collector gRPC |    `4317` |
| OTel collector HTTP |    `4318` |
| Prometheus          |    `9090` |
| Grafana             |    `3001` |

`make up` membangun image API/worker/migrate secara berurutan, menjalankan migration, lalu menyalakan API dan worker setelah dependency sehat. Seed demo tersedia lewat `make seed-demo`.

Object storage lokal memakai S3Mock (`adobe/s3mock`), karena image MinIO sudah tidak dipublikasikan lagi. S3Mock membuat bucket otomatis dan menerima kredensial dummy. Data lokal bersifat sementara dan hilang saat container dihapus.

## Database dan migration

```bash
make migrate-up       # terapkan semua migration
make migrate-down     # rollback satu migration
make migrate-status   # versi dan status dirty
```

Migration ada di [`migrations/`](migrations/) dan ditanam ke binary `cmd/migrate` lewat `embed`. Schema awal mencakup organizations, users, roles, user_roles, provider_accounts, dan bank_accounts.

`cmd/migrate` memakai `MIGRATE_DATABASE_URL` jika diisi; kalau kosong, fallback ke `DATABASE_URL`. Untuk Neon, pakai direct connection untuk migration dan pooled connection untuk runtime:

```bash
MIGRATE_DATABASE_URL='postgres://...direct.../forsetti?sslmode=require' make migrate-up
```

Query SQL ada di [`internal/repository/queries/`](internal/repository/queries/). Setelah mengubah query atau schema:

```bash
make sqlc
```

`make sqlc` membutuhkan binary `sqlc`:

```bash
go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
```

Test integrasi repository memakai Postgres terpisah:

```bash
docker compose exec postgres createdb -U forsetti forsetti_test
TEST_DATABASE_URL='postgres://forsetti:forsetti@localhost:5432/forsetti_test?sslmode=disable' make test-integration
```

Tanpa `TEST_DATABASE_URL`, test integrasi di-skip.

## Seed demo

```bash
set -a; . ./.env; set +a
make seed-demo
make demo
```

Seed membuat dua organisasi (`nus`, `acme`), masing-masing tiga user (`analyst@example.test`, `supervisor@example.test`, `admin@example.test`) dengan role Analyst/Supervisor/Admin. Email yang sama sengaja dipakai di kedua organisasi untuk menguji login multi-org. Untuk `nus`, seed juga membuat dataset domain sintetis yang konsisten: provider/bank account, fee schedule, reserve policy, matching rules, period Jan 2026, 20 expected payment (18 matched = 90%, 2 exception), 18 provider transaction, 2 completed run, dan 3 bank entry.

Password default `forsetti-demo`; override dengan `SEED_PASSWORD`. Seed idempotent: data yang sudah ada tidak digandakan dan password user lama tidak ditimpa. Jalankan migration sebelum seed. `cmd/seed` tidak membaca `.env` otomatis, jadi muat environment dulu. Saat `APP_ENV=production`, seed demo ditolak kecuali `ALLOW_DEMO_SEED=true` dan `SEED_PASSWORD` diisi.

`make demo` menjalankan `scripts/demo.sh` (butuh `curl` + `jq`) terhadap API lokal: health, login multi-role, dashboard summary, exception detail, run, bank report, dan pemeriksaan RBAC. Script ini juga dijalankan di `make test-e2e`.

### Load test 100k record

```bash
set -a; . ./.env; set +a
make load-test
```

`make load-test` membuat database sementara dari `TEST_DATABASE_URL`, menjalankan migration, generate dataset sintetis deterministik (100.000 provider transaction + 100.000 event + 100.000 financial entry + 10.000 expected payment + 10.000 bank entry), menjalankan rekonsiliasi penuh 22 run, dan mengukur p95 read API. Acceptance: rekonsiliasi ≤ 5 menit dan p95 ≤ 300 ms. Untuk mengisi organisasi `load` pada database dev, gunakan `make load-data` (`cmd/loadgen`).

## Auth

```bash
curl -i -c /tmp/forsetti.cookies \
  -H 'Content-Type: application/json' \
  -d '{"organization_slug":"nus","email":"analyst@example.test","password":"forsetti-demo"}' \
  localhost:8080/v1/auth/login

curl -s -b /tmp/forsetti.cookies localhost:8080/v1/me

curl -i -b /tmp/forsetti.cookies -X POST localhost:8080/v1/auth/logout
```

Session disimpan di database; cookie `forsetti_session` hanya berisi token acak, `HttpOnly`, `SameSite=Lax`, dan `Secure` saat `APP_ENV=production`.

API client memakai API key yang dibuat admin. Plaintext key hanya muncul sekali:

```bash
curl -s -b /tmp/forsetti.cookies \
  -H 'Content-Type: application/json' \
  -d '{"name":"Ingestion worker","role":"analyst"}' \
  localhost:8080/v1/api-keys

curl -s -H 'Authorization: Bearer fsk_...' localhost:8080/v1/me
```

Aksi API key tercatat di audit sebagai actor `system`. Audit event immutable dan bisa dibaca lewat `GET /v1/audit-events` dengan filter `entity_type`, `entity_id`, `actor_id`, `action`, `from`, `to`.

### Registrasi mandiri dan onboarding

Self-registration tersedia di `/register` (atau API). Dua mode:

- `POST /v1/auth/register` membuat organisasi baru + user Admin + sesi login dalam satu transaksi. `seed_demo_data: true` mengisi workspace dengan dataset sintetis yang sama dengan seed `nus`.
- `POST /v1/auth/join-requests` membuat permintaan bergabung pending ke organisasi yang sudah ada. Admin menyetujui lewat tab **Pengguna** di Settings (`GET /v1/join-requests`, `POST /v1/join-requests/{id}/approve` dengan role, atau `/reject`). Sebelum disetujui, login dengan password yang benar mendapat `403 ACCOUNT_PENDING`.

```bash
curl -i -c /tmp/forsetti-new.cookies \
  -H 'Content-Type: application/json' \
  -d '{"organization_name":"Nusantara Baru","organization_slug":"nusantara-baru","name":"Owner","email":"owner@example.test","password":"rahasia-panjang","seed_demo_data":true}' \
  localhost:8080/v1/auth/register
```

Onboarding pertama login disimpan di server: user baru mendapat `onboarding.completed=false` pada response login/`/v1/me` dan menandai selesai lewat `POST /v1/me/onboarding/complete`. User yang sudah ada sebelum migrasi 000034 dianggap selesai. Pendaftaran publik dibatasi rate limit per IP dan bisa ditutup dengan `REGISTRATION_ENABLED=false`. Tidak ada verifikasi email.

## Konfigurasi

| Env                           | Default                                 | Nilai                                     |
| ----------------------------- | --------------------------------------- | ----------------------------------------- |
| `APP_ENV`                     | `development`                           | `development`, `test`, `production`       |
| `PORT`                        | `8080`                                  | 1–65535                                   |
| `API_PORT`                    | —                                       | Fallback jika `PORT` kosong               |
| `RUN_WORKER`                  | `false`                                 | `true` = API + embedded worker (Render free profile) |
| `ALLOWED_ORIGINS`             | —                                       | Origin browser dipisah koma; wajib di `production` (CORS/CSRF) |
| `TRUSTED_PROXIES`             | —                                       | IP/CIDR proxy dipisah koma untuk forwarded headers |
| `API_RATE_LIMIT_PER_MINUTE`   | `600`                                   | Rate limit request terautentikasi per user/API key; `0` nonaktif |
| `REGISTRATION_ENABLED`        | `true`                                  | `false` = tutup pendaftaran mandiri (buat workspace & join request) |
| `LOG_LEVEL`                   | `info`                                  | `debug`, `info`, `warn`, `error`          |
| `SHUTDOWN_TIMEOUT`            | `10s`                                   | Duration > 0                              |
| `SESSION_TTL`                 | `24h`                                   | Duration > 0                              |
| `DATABASE_URL`                | DSN lokal `forsetti` di `localhost:5432` | Wajib diisi saat `APP_ENV=production`     |
| `MIGRATE_DATABASE_URL`        | fallback ke `DATABASE_URL`              | URL Postgres untuk `cmd/migrate`          |
| `DB_MAX_CONNS`                | `10`                                    | Integer > 0                               |
| `IMPORT_MAX_BYTES`            | `104857600`                             | Integer > 0; batas upload file import     |
| `WORKER_METRICS_ADDR`         | `:9091`                                 | Alamat metrics/health worker              |
| `RABBITMQ_URL`                | —                                       | URL `amqp://` atau `amqps://`             |
| `S3_ENDPOINT`                 | —                                       | URL S3-compatible                         |
| `S3_BUCKET`                   | —                                       | Nama bucket                               |
| `S3_REGION`                   | —                                       | `us-east-1` untuk S3Mock, `auto` untuk R2 |
| `S3_ACCESS_KEY`               | —                                       | Access key                                |
| `S3_SECRET_KEY`               | —                                       | Secret key                                |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | —                                       | URL OTLP HTTP collector                   |
| `OTEL_EXPORTER_OTLP_HEADERS`  | —                                       | Header OTLP, mis. Grafana Cloud           |

`S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY`, dan `S3_SECRET_KEY` harus diisi bersama. Contoh ada di [`.env.example`](.env.example). File `.env` tidak dimuat otomatis; gunakan shell atau Compose.

Jika port `5432` sudah dipakai PostgreSQL native, set `POSTGRES_PORT=5433` dan sesuaikan port di `DATABASE_URL`/`TEST_DATABASE_URL`. Port host Compose tidak mengubah port internal container, jadi API dan worker tetap memakai `postgres:5432`.

## Observability

- Log JSON ke stdout dengan `request_id`, `service`, dan `env`.
- Metric Prometheus di `GET /metrics`.
- Trace OTel dikirim ke collector HTTP `localhost:4318`.
- Readiness `GET /readyz` mencakup `database`, `queue`, dan `storage`.

Trace HTTP API dan query database tersedia; propagasi konteks trace lewat RabbitMQ belum diimplementasikan (batasan v1). Worker menyediakan metrics dan health di `WORKER_METRICS_ADDR` (default `:9091`).

| Tool       | URL                     | Catatan             |
| ---------- | ----------------------- | ------------------- |
| Prometheus | `http://localhost:9090` | Scrape API tiap 15s |
| Grafana    | `http://localhost:3001` | `admin` / `admin`   |
| OTel       | `localhost:4318`        | OTLP HTTP           |

Cek trace di collector:

```bash
docker compose logs -f otel-collector
```

Di Render, isi `RABBITMQ_URL` dan `S3_*` agar readiness hijau. OTel ke Grafana Cloud opsional lewat `OTEL_EXPORTER_OTLP_ENDPOINT` dan `OTEL_EXPORTER_OTLP_HEADERS`.

## Error dan request ID

Semua error memakai format:

```json
{
  "error": {
    "code": "NOT_FOUND",
    "message": "route not found",
    "request_id": "req_..."
  }
}
```

`X-Request-ID` dari client dipakai ulang jika valid; jika tidak, sistem membuat baru.

```bash
curl -i -H 'X-Request-ID: demo-123' localhost:8080/healthz
curl -i localhost:8080/tidak-ada
curl -i -X POST localhost:8080/healthz
```

## Perintah

```bash
make build
make test
make test-integration
make vet
make fmt
make fmt-check
make install-golangci-lint
make golangci-lint
make install-gitleaks
make gitleaks
make install-gosec
make gosec
make openapi-lint
make lint
make security
make ci
make test-e2e
make load-test
make load-data
make demo
make sqlc
make start
make migrate-up
make migrate-status
make seed-demo
make run-api
make run-worker
make hooks
```

`make lint` memeriksa format, vet, golangci-lint, dan unit test tanpa mengubah file. `make security` menjalankan gitleaks, gosec, dan govulncheck. `make test-e2e` menjalankan harness ingestion RabbitMQ/S3Mock. Gunakan `make fmt` untuk merapikan kode. `make ci` menjalankan gate lokal yang sama plus build, tanpa Postgres; integration test tetap lewat `make test-integration` dengan `TEST_DATABASE_URL`.

## CI

Workflow ada di [`.github/workflows/ci.yml`](.github/workflows/ci.yml) dan berjalan untuk PR/push ke `main`:

- **Lint** — `gofmt` check, `go vet`, `golangci-lint`.
- **SQLC** — `sqlc generate` dan gagal jika generated code berubah.
- **Unit tests** — `go test -race` plus artifact coverage.
- **Integration tests** — Postgres 16 service, migration up/down, test repository.
- **Build** — binary API/worker/migrate, artifact build, dan validasi image dari satu Dockerfile multi-target.

Setelah workflow pertama berjalan, aktifkan branch protection `main` dan jadikan job `Lint`, `Security scan`, `SQLC`, `Unit tests`, `Integration tests`, dan `Build` sebagai required status checks. GitHub tidak menegakkan branch protection pada repo private di plan Free; opsi yang tersedia adalah menjadikan repo public atau upgrade ke GitHub Team.

## Struktur

```text
cmd/api                    # HTTP API
cmd/worker                 # background worker
cmd/migrate                # migration up/down/status
cmd/seed                   # seed identity + dataset demo
cmd/loadgen                # generator dataset load test 100k
internal/app               # wiring API/worker
internal/domain            # shared domain primitives
internal/platform/config   # env config dan validasi
internal/platform/database # connection pool, migration, DB tracing
internal/platform/health   # readiness checker DB/queue/storage
internal/platform/observability # logger, metrics, tracing
internal/platform/password # bcrypt hash/verify
internal/repository        # repository dan query sqlc
internal/seed              # seed identity + dataset demo
internal/loadgen           # generator dataset sintetis deterministik
internal/transport/http    # router, handler, error, request ID
migrations/                # SQL migration + embed
dashboard/                 # Next.js dashboard + Playwright/axe E2E
deploy/docker              # Dockerfile multi-target (API/worker/migrate)
deploy/observability       # OTel collector, Prometheus, Grafana
test/e2e                   # E2E API + worker
test/load                  # load test 100k (build tag load)
scripts/demo.sh            # demo flow API via curl+jq
scripts/loadtest.sh        # harness load test
docker-compose.yml         # stack lokal
docs/                      # dokumentasi proyek
```

Module boundaries mengikuti [`docs/11-architecture.md`](docs/11-architecture.md). Jangan menambah `pkg/` atau `utils/` tanpa kebutuhan nyata.

## Git hooks

Aktifkan sekali per clone:

```bash
make hooks
```

Hook yang aktif:

- `pre-commit` — gofmt, `git diff --cached --check`, `go vet`, `go test`.
- `commit-msg` — format `type(FST-123): subject`.
- `pre-push` — `go build`, `go test`, `go vet`.

Contoh commit:

```text
feat(FST-17): scaffold Go repo and module structure
```

Hook lokal bisa dilewati dengan `--no-verify`; CI tetap menjadi gate final.
