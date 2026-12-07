# ADR-0007 — Observability

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent

## Context

Rekonsiliasi punya banyak langkah async:

- ingestion,
- matching,
- settlement,
- reserve,
- payout,
- bank,
- exception.

Saat gagal, harus bisa dilacak per `request_id`, `run_id`, `import_id`, `event_id`.

## Decision

- Structured log JSON.
- OpenTelemetry untuk trace.
- Prometheus untuk metric.
- Grafana untuk dashboard.
- Health endpoint liveness/readiness.
- Correlation ID di semua log.
- Local: OTel + Prometheus + Grafana di Compose.
- Production free: Render logs + metrics; OTel opsional ke **Grafana Cloud Free**; Prometheus/Grafana tidak di-deploy.
- Production paid: Grafana Cloud atau stack observability terkelola.

## Consequences

### Positif

- Debug lebih cepat.
- Bisa melihat bottleneck.
- Standar industri.
- Demo observability.

### Negatif

- Tambahan service.
- Overhead konfigurasi.
- Perlu disiplin instrumentasi.

### Risiko

- Log terlalu banyak.
- Metric tidak actionable.
- Trace sampling salah.

## Alternatif

- Log saja: cukup untuk v1, tetapi kurang untuk demo.
- APM komersial: biaya.
- Tanpa observability: tidak sesuai tujuan portofolio.

## Referensi

- [Architecture](../11-architecture.md)
- [Runbook](../16-runbook.md)
- [ADR-0012 — Deployment profiles](0012-deployment-profiles.md)
