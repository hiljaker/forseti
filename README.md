# FORSETI

Payment reconciliation platform untuk proyek portofolio. Dokumentasi domain, requirements, arsitektur, dan backlog ada di [`docs/`](docs/).

## Status

FST-17 selesai: API/worker skeleton dengan health endpoint. Config, database, queue, storage, dan observability menyusul di FST-18/19/20/27/28.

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
internal/transport/http    # router dan handler HTTP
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
