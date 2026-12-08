# FORSETI

Payment reconciliation platform untuk proyek portofolio. Dokumentasi domain, requirements, arsitektur, dan backlog ada di [`docs/`](docs/).

## Status

FST-20 selesai: config, error model, dan request ID. Database, Compose, CI, dan observability menyusul di FST-18/19/27/28.

## Prasyarat

- Go 1.26+
- Make
- Git

## Cepat mulai

```bash
go build ./...
go run ./cmd/api
go run ./cmd/worker
```

Health endpoint:

```bash
curl localhost:8080/healthz
curl localhost:8080/readyz
```

## Konfigurasi

| Env | Default | Nilai |
|---|---|---|
| `APP_ENV` | `development` | `development`, `test`, `production` |
| `PORT` | `8080` | 1–65535 |
| `API_PORT` | — | Fallback jika `PORT` kosong |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `SHUTDOWN_TIMEOUT` | `10s` | Duration > 0 |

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
make vet
make lint
make run-api
make run-worker
make hooks
```

## Struktur

```text
cmd/api                    # HTTP API
cmd/worker                 # background worker
internal/app               # wiring API/worker
internal/domain            # shared domain primitives
internal/platform/config   # env config dan validasi
internal/transport/http    # router, handler, error, request ID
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
