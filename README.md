# FORSETI

Payment reconciliation platform untuk proyek portofolio. Dokumentasi domain, requirements, arsitektur, dan backlog ada di [`docs/`](docs/).

## Status

FST-27 selesai: CI GitHub Actions untuk lint, unit test, integration Postgres, sqlc drift, build binary, dan Docker image. Branch protection belum bisa ditegakkan pada repo private Free. Observability menyusul di FST-28.

## Prasyarat

- Go 1.26+
- Make
- Git
- Docker + Docker Compose

## Cepat mulai

```bash
cp .env.example .env
make up
```

Atau jalankan service dari host:

```bash
docker compose up -d postgres
make migrate-up
go run ./cmd/api
go run ./cmd/worker
```

Health endpoint:

```bash
curl localhost:8080/healthz
curl localhost:8080/readyz
```

`/readyz` mengembalikan `503` jika database tidak dapat dijangkau.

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
| MinIO API           |    `9000` |
| MinIO console       |    `9001` |

`make up` membangun image API/worker/migrate, menjalankan migration, lalu menyalakan API dan worker setelah dependency sehat. Seed demo belum tersedia.

## Database dan migration

```bash
make migrate-up       # terapkan semua migration
make migrate-down     # rollback satu migration
make migrate-status   # versi dan status dirty
```

Migration ada di [`migrations/`](migrations/) dan ditanam ke binary `cmd/migrate` lewat `embed`. Schema awal mencakup organizations, users, roles, user_roles, provider_accounts, dan bank_accounts.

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
docker compose exec postgres createdb -U forseti forseti_test
TEST_DATABASE_URL='postgres://forseti:forseti@localhost:5432/forseti_test?sslmode=disable' make test-integration
```

Tanpa `TEST_DATABASE_URL`, test integrasi di-skip.

## Konfigurasi

| Env                | Default                                                           | Nilai                               |
| ------------------ | ----------------------------------------------------------------- | ----------------------------------- |
| `APP_ENV`          | `development`                                                     | `development`, `test`, `production` |
| `PORT`             | `8080`                                                            | 1–65535                             |
| `API_PORT`         | —                                                                 | Fallback jika `PORT` kosong         |
| `LOG_LEVEL`        | `info`                                                            | `debug`, `info`, `warn`, `error`    |
| `SHUTDOWN_TIMEOUT` | `10s`                                                             | Duration > 0                        |
| `DATABASE_URL`     | DSN lokal `forseti` di `localhost:5432`                           | Wajib diisi saat `APP_ENV=production` |
| `DB_MAX_CONNS`     | `10`                                                              | Integer > 0                         |

Contoh ada di [`.env.example`](.env.example). File `.env` tidak dimuat otomatis; gunakan shell atau Compose.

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
make lint
make ci
make sqlc
make migrate-up
make migrate-status
make run-api
make run-worker
make hooks
```

`make lint` memeriksa format tanpa mengubah file. Gunakan `make fmt` untuk merapikan kode. `make ci` menjalankan gate lokal tanpa Postgres; integration test tetap lewat `make test-integration` dengan `TEST_DATABASE_URL`.

## CI

Workflow ada di [`.github/workflows/ci.yml`](.github/workflows/ci.yml) dan berjalan untuk PR/push ke `main`:

- **Lint** — `gofmt` check, `go vet`, `golangci-lint`.
- **SQLC** — `sqlc generate` dan gagal jika generated code berubah.
- **Unit tests** — `go test -race` plus artifact coverage.
- **Integration tests** — Postgres 16 service, migration up/down, test repository.
- **Build** — binary API/worker/migrate, artifact build, dan validasi tiga Dockerfile.

Setelah workflow pertama berjalan, aktifkan branch protection `main` dan jadikan job `Lint`, `SQLC`, `Unit tests`, `Integration tests`, dan `Build` sebagai required status checks. GitHub tidak menegakkan branch protection pada repo private di plan Free; opsi yang tersedia adalah menjadikan repo public atau upgrade ke GitHub Team.

## Struktur

```text
cmd/api                    # HTTP API
cmd/worker                 # background worker
cmd/migrate                # migration up/down/status
internal/app               # wiring API/worker
internal/domain            # shared domain primitives
internal/platform/config   # env config dan validasi
internal/platform/database # connection pool dan migration runner
internal/repository        # repository dan query sqlc
internal/transport/http    # router, handler, error, request ID
migrations/                # SQL migration + embed
deploy/docker              # Dockerfile API/worker/migrate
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
