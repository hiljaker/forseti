# ADR-0010 — CI dan load test

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent

## Context

Proyek portofolio perlu menunjukkan kualitas engineering:

- lint,
- test,
- build,
- load test,
- dokumentasi.

## Decision

- **GitHub Actions** untuk CI.
- Step: lint → unit → integration → build.
- `golangci-lint`, `go vet`, `gofmt`.
- Integration test dengan service container.
- Load test **k6** manual/nightly.
- Artefak build dan laporan test disimpan.

## Consequences

### Positif

- Quality gate otomatis.
- Reproducible.
- Menunjukkan praktik engineering.

### Negatif

- CI time.
- Biaya runner (jika private).
- Service container bisa flaky.

### Risiko

- Test flaky.
- Secret bocor di CI.
- Load test tidak representatif.

## Alternatif

- Manual test: tidak cukup.
- GitLab CI: valid, tetapi GitHub lebih umum untuk portofolio.
- Tanpa load test: kurang menunjukkan performa.

## Referensi

- [Test strategy](../14-test-strategy.md)
- [Runbook](../16-runbook.md)
