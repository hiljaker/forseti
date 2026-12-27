# Test Strategy — FORSETTI v1

> Status: draft
> Depends on: SRS, Domain A–E
> Feeds: implementation, CI

## 1. Tujuan

Membuktikan bahwa:

- aturan finansial benar,
- data dobel tidak menggandakan uang,
- allocation tidak melebihi nominal,
- tenant terisolasi,
- periode/rerun berperilaku benar,
- sistem cukup cepat untuk dataset demo.

## 2. Prinsip

1. **Invariant finansial diuji lebih dulu.**
2. **Test deterministik**; waktu dan random di-inject.
3. **Test data sintetis**; tidak ada PII.
4. **Test konkurensi** untuk allocation dan ingestion.
5. **Test kontrak** untuk adapter provider.
6. **Test end-to-end** untuk alur utama.
7. **Load test** untuk skala demo.

## 3. Level test

| Level       | Fokus                                               | Tool                                      |
| ----------- | --------------------------------------------------- | ----------------------------------------- |
| Unit        | Domain logic, matching, settlement, reserve, period | `go test`                                 |
| Integration | Repository, transaction, queue, storage             | `go test` + PostgreSQL service container  |
| Contract    | Adapter Alpha/Beta, parsing, mapping status         | `go test` + fixtures                      |
| End-to-end  | API + worker + DB + queue                           | Go test + Compose harness (`make test-e2e`) |
| Load        | 100k record, API latency                            | k6                                        |
| Security    | Auth, RBAC, tenant, injection                       | `go test`, gosec, gitleaks, govulncheck   |

## 4. Unit test

Prioritas:

- gross-to-net,
- fee/tax/rounding,
- reserve hold/release/application,
- allocation constraints,
- retry vs duplicate,
- status transition,
- exception lifecycle,
- period close/reopen,
- rerun versioning.

Target coverage:

- `internal/domain` ≥ 85%,
- `internal/matching`, `settlement`, `reserve` ≥ 80%,
- overall ≥ 70%.

Coverage bukan tujuan akhir; invariant harus 100% teruji.

## 5. Integration test

- Repository CRUD + unique constraint.
- Transaction rollback.
- Row lock allocation.
- Outbox publish.
- Raw storage upload/download.
- Queue retry/DLQ.
- Migration up/down.
- Provenance bank statement (`raw_source_id`, `import_batch_id`, `raw_row_id`).
- `run_rule_versions` dan `rule_set_hash` per run.
- Approval pending untuk manual match/period reopen.

Gunakan PostgreSQL dan RabbitMQ testcontainer atau Docker Compose test.

## 6. Contract test

Untuk setiap adapter:

- Parse file/report.
- Map status provider → status kanonik.
- Map identifier.
- Handle field hilang/aneh.
- Handle duplikat.
- Handle event tanpa ID.

Fixture:

```
testdata/providers/alpha/
testdata/providers/beta/
testdata/bank/
```

## 7. End-to-end

Alur minimum:

1. Admin membuat provider/bank/fee schedule.
2. Analyst membuat expected payment.
3. Import provider report.
4. Webhook masuk.
5. Jalankan rekonsiliasi.
6. Lihat matched/exception.
7. Resolve exception.
8. Approve.
9. Close period.
10. Lihat laporan.

Harness saat ini ada di [`test/e2e/ingestion_test.go`](../test/e2e/ingestion_test.go) dan [`scripts/e2e.sh`](../scripts/e2e.sh). Harness menyalakan PostgreSQL, RabbitMQ, dan S3Mock, menjalankan migration/seed, lalu membuktikan upload API, outbox, worker, dan hasil normalisasi. Jalankan dengan `make test-e2e`; jangan mengandalkan database atau queue lokal yang sedang dipakai API/worker.

## 8. Concurrency test

Wajib:

- Dua worker mengalokasikan transaksi yang sama → satu menang, satu retry/exception.
- Dua webhook identik bersamaan → satu event diproses.
- Dua import file sama bersamaan → satu import.
- Rerun saat ingestion berjalan → tidak double entry.
- Close period bersamaan → idempotent.
- Reserve application bersamaan → saldo tidak negatif tanpa flag.
- Approval manual match/reopen bersamaan → effect hanya sekali.

## 9. Invariant test

- Total allocation per transaksi ≤ nominal.
- Total allocation per expected payment ≤ nominal.
- Payout allocation ≤ payout.
- Bank match ≤ bank entry.
- Reserve balance = holds - releases - applications + adjustments.
- Satu provider event tidak menghasilkan dua financial entry.
- Satu provider transaction tidak menghasilkan dua payment credit.
- Tidak ada cross-org reference.

## 10. Load test

Skenario:

- 100k financial records.
- 100k provider events.
- 10k expected payments.
- 10k bank entries.
- Rekonsiliasi penuh ≤ 5 menit.
- API read p95 ≤ 300 ms.

Tools: k6 untuk API; Go benchmark untuk worker.

## 11. Security test

- Login gagal/berhasil.
- Login multi-org dengan `organization_slug`.
- RBAC per role.
- Cross-org access (IDOR) ditolak, termasuk tabel child bank/approval.
- Rate limit.
- Input validation/injection.
- Webhook signature invalid.
- Audit tidak bisa dihapus user biasa.
- PII redaction.
- Raw source immutable (update/delete ditolak).
- Retensi raw/audit berjalan sesuai policy.
- Enkripsi in transit (TLS) dan at-rest config.
- Admin superuser lolos otorisasi untuk aksi finansial dan approval.
- Analyst hanya melihat unassigned + assigned ke dirinya.

## 11.1 Frontend test

- Playwright: login, dashboard, exception resolution, approval, close period.
- axe scan halaman utama; tidak ada critical.
- Keyboard navigation dan focus ring.
- Vitest untuk format IDR/tanggal dan schema Zod.
- Kontrak API diuji lewat generated types/OpenAPI.
- CI job frontend: lint, typecheck, unit, E2E smoke.

## 12. CI pipeline

```text
lint (gofmt, go vet, golangci-lint)
  ↓
security (govulncheck, gitleaks, gosec)     sqlc drift
  ↓                                          ↓
unit test                                    |
  ↓                                          |
integration test                             |
  ↓                                          |
openapi lint                                 |
  ↘                                          ↓
    e2e ingestion (Compose harness) ←────────┘
                  ↓
                build (binary + image)
                  ↓
        load test (manual/nightly)
```

- `lint`, `security`, `sqlc`, `test`, `integration`, `openapi`, `e2e`, dan `build` adalah job terpisah di GitHub Actions.
- E2E berjalan otomatis untuk pull request dan push ke `main`, bukan manual.
- `make ci` menjalankan gate lokal setara lint/unit/build. `make security` menjalankan secret/dependency/SAST scan. `make openapi-lint` memvalidasi kontrak OpenAPI.
- Artefak log E2E diunggah saat gagal; artefak build disimpan untuk inspeksi.

## 13. Definition of done per fitur

- Unit test.
- Integration test jika menyentuh DB/queue.
- Acceptance scenario terkait lulus.
- Error path diuji.
- Audit/metric ditambahkan.
- Dokumentasi diperbarui.

## 14. Tools

- Go `testing`, `httptest`, `testing/fstest`.
- PostgreSQL service container dan Docker Compose untuk E2E; `testcontainers-go` opsional untuk test integrasi baru.
- `golangci-lint`, `gosec`, `gitleaks`, `govulncheck`.
- Redocly CLI untuk lint OpenAPI.
- k6.
- GitHub Actions.

## 15. Risiko

| Risiko                        | Mitigasi                                  |
| ----------------------------- | ----------------------------------------- |
| Test flaky                    | Waktu/random di-inject; retry terbatas    |
| Dataset tidak realistis       | Fixture dari skenario handoff + edge case |
| Integration lambat            | Parallel package; container reuse         |
| Coverage semu                 | Fokus invariant, bukan angka              |
| Konkurensi sulit direproduksi | Test dengan barrier/lock                  |
