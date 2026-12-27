# ADR-0012 — Deployment profiles (local, free, paid)

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent
- Refines: [ADR-0001](0001-modular-monolith-worker.md), [ADR-0003](0003-rabbitmq-outbox.md), [ADR-0004](0004-minio-raw-storage.md), [ADR-0006](0006-auth-rbac-tenancy.md), [ADR-0007](0007-observability.md)
- Related: [ADR-0011](0011-frontend-stack.md), [ADR-0013](0013-local-object-storage.md)

> Update 2026-12-11: raw storage lokal memakai S3Mock, bukan MinIO. Lihat [ADR-0013](0013-local-object-storage.md).

## Context

FORSETTI perlu bisa dijalankan dalam tiga konteks:

1. **Local** — Docker Compose untuk development dan demo.
2. **Free** — deployment portofolio dengan biaya $0.
3. **Paid** — deployment yang lebih stabil jika free tier tidak cukup.

Keputusan user:

- frontend di **Vercel**;
- backend di **Render**.

Kendala yang muncul:

- Render tidak menyediakan RabbitMQ managed.
- Render tidak menyediakan object storage S3-compatible.
- Render free web service spin-down dan punya kuota jam.
- Render free Postgres punya masa berlaku/limit.
- Vercel Function punya limit body/durasi.
- `vercel.app` dan `onrender.com` cross-site, sehingga cookie session rentan diblokir browser.
- Free tier bisa berubah; angka limit harus dicek ulang saat implementasi.

## Decision

### Profil deployment

| Komponen      | Local                       | Free                                           | Paid                              |
| ------------- | --------------------------- | ---------------------------------------------- | --------------------------------- |
| Frontend      | Next.js dev                 | **Vercel Hobby**                               | Vercel (Hobby/Pro)                |
| API           | `cmd/api`                   | **Render free web**                            | Render Starter web                |
| Worker        | `cmd/worker`                | **satu proses dengan API** (`RUN_WORKER=true`) | Render Background Worker terpisah |
| Database      | Postgres container          | **Neon Free Postgres**                         | Render Postgres                   |
| Queue         | RabbitMQ container          | **CloudAMQP Free**                             | CloudAMQP paid                    |
| Raw storage   | MinIO                       | **Cloudflare R2 Free**                         | R2/S3                             |
| Observability | OTel + Prometheus + Grafana | Render logs + Grafana Cloud opsional           | Grafana Cloud                     |
| Keep-warm     | tidak perlu                 | **UptimeRobot/cron ping**                      | tidak perlu                       |
| Region        | lokal                       | Singapore (jika tersedia)                      | Singapore                         |

### Aturan cross-profile

- **Frontend** di Vercel dengan root directory `dashboard`.
- Browser memakai **`/api/proxy` same-origin**; cookie tidak cross-site.
- Backend tidak set `Domain` pada cookie; proxy meneruskan `Set-Cookie`.
- Cookie: `HttpOnly`, `Secure`, `SameSite=Lax`.
- Mutasi memeriksa `Origin`.
- Backend membaca `PORT` dari Render dan bind `0.0.0.0`.
- Health check liveness: `/healthz`; readiness: `/readyz`.
- Migration lewat `cmd/migrate` dan pre-deploy/one-off job.
- Upload kecil lewat proxy; upload besar memakai **presigned R2**.
- Secret hanya di environment Vercel/Render, tidak di repo.
- Free profile memakai data sintetis; tidak ada PII nyata.

### Free profile

- Render free web service menjalankan API + worker dalam satu proses.
- Keep-warm ping tiap 5–10 menit untuk mengurangi cold start.
- Neon Free Postgres, bukan free Postgres Render, untuk menghindari masa berlaku.
- CloudAMQP Free untuk RabbitMQ (`amqps`).
- R2 Free untuk raw file.
- Grafana Cloud Free opsional; Prometheus/Grafana tidak di-deploy.
- Upload besar langsung ke R2 via presigned URL.

### Paid profile

- Render web + background worker terpisah.
- Render Postgres atau Neon paid.
- CloudAMQP paid.
- R2/S3.
- Grafana Cloud.
- Tidak ada keep-warm hack.

## Consequences

### Positif

- Biaya $0 untuk demo.
- Tidak mengubah domain code; profile hanya config.
- Local tetap merepresentasikan arsitektur target.
- Free profile tetap memakai RabbitMQ, S3-compatible storage, dan Postgres.
- Paid upgrade path jelas.

### Negatif

- Free profile menggabungkan API+worker; tidak identik dengan local.
- Cold start dan keep-warm menambah kerumitan operasional.
- Vercel proxy menambah hop latency.
- Upload besar butuh presigned R2, bukan multipart proxy.
- Free tier punya limit yang bisa berubah.

### Risiko

- Render spin-down sebelum ping berikutnya.
- Neon autosuspend/connection limit.
- CloudAMQP free quota habis.
- Vercel function timeout saat Render cold start.
- Cookie/proxy salah konfigurasi.
- Free Postgres Render tidak dipakai, tetapi provider lain bisa berubah kebijakan.
- R2 CORS/presigned URL salah.

## Alternatif

- **Render Postgres free**: ditolak karena masa berlaku/limit.
- **MinIO private service di Render**: ditolak karena operasional dan persistence.
- **Postgres-backed queue (River)**: mengurangi satu service, tetapi mengubah ADR-0003 dan worker.
- **Direct cross-site API**: cookie `SameSite=None` rentan diblokir; proxy lebih aman.
- **Cloud Run/Fly.io untuk worker**: menambah provider; tidak dipilih untuk v1.

## Referensi

- [Architecture](../11-architecture.md)
- [Runbook](../16-runbook.md)
- [ADR-0003 — RabbitMQ](0003-rabbitmq-outbox.md)
- [ADR-0004 — MinIO](0004-minio-raw-storage.md)
- [ADR-0006 — Auth](0006-auth-rbac-tenancy.md)
- [ADR-0007 — Observability](0007-observability.md)
- [ADR-0011 — Frontend stack](0011-frontend-stack.md)
