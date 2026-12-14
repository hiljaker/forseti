# ADR-0018 — Scope reconciliation run Sprint 6

- Status: accepted
- Date: 2026-12-14
- Deciders: owner, implementation agent
- Related: [ADR-0016](0016-rule-evaluator-scope.md)

## Context

FST-46 membutuhkan deterministic dan group matching, sementara `match_groups`
dan `candidate_matches` memakai `run_id`. Period dan rerun snapshot baru
tersedia di Sprint 10/11. Membuat run penuh sekarang akan mencampur scope
period, snapshot, dan bank matching.

## Decision

- Sprint 6 membuat `reconciliation_runs` minimal: provider account, rentang
  tanggal, layer, status, `rule_set_hash`, `expected_total_minor`, dan count.
  `period_id` nullable sampai Domain D tersedia.
- Trigger run adalah `POST /v1/reconciliation-runs` dengan
  `provider_account_id`, `from`, `to`. Run ditulis bersama `run_rule_versions`
  dan outbox `matching.run.requested` dalam satu transaksi.
- Worker mengeksekusi run secara idempotent: transisi `queued -> running`
  bersifat kondisional; pesan yang terkirim ulang tidak mengeksekusi ulang.
- `run_number`, `input_snapshot_hash`, `run_inputs`, dan rerun tetap menjadi
  scope T11.5. `rule_set_hash` dan `run_rule_versions` dibuat sekarang karena
  hasil matching harus dapat dijelaskan ulang.
- Setiap cluster expected payment dalam satu run membuat satu `match_group`,
  termasuk match tunggal. Semua allocation hasil run membawa `run_id` lewat
  group.
- Rule context adalah field turunan yang didokumentasikan di `engine.go`.
  Contoh: `reference_match`, `amount_diff_minor`, `transaction_count`,
  `days_diff`. Rule wajib aktif; run tanpa rule mengembalikan `422`.
- Deterministic match memakai rule `exact`; group match memakai rule `group`
  dan hanya untuk transaksi yang berbagi reference. Candidate rule tidak
  melakukan auto-match.
- Tolerance diterapkan oleh evaluator pada `amount_diff_minor`. Allocation
  tetap dibatasi remaining expected dan remaining transaksi.

## Consequences

### Positif

- Matching run dapat diuji dan diaudit tanpa menunggu period.
- Group/allocation membawa traceability run dan rule version.
- Bank matching di T6.5 dapat memakai run table yang sama.

### Negatif

- `period_id` dan rerun snapshot belum lengkap sampai T11.5.
- Setiap cluster membuat group, termasuk match tunggal, sehingga volume
  `match_groups` lebih tinggi.

## Alternatif

- **Event-driven incremental tanpa run**: cepat, tetapi tidak punya snapshot
  dan hasil group bergantung urutan kedatangan event.
- **Run penuh dengan period sekarang**: menambah scope period yang belum ada.
