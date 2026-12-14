# ADR-0019 — Fee timing dan payout-side bank matching

- Status: accepted
- Date: 2026-12-14
- Deciders: owner, implementation agent
- Related: [ADR-0018](0018-matching-run-scope.md)

## Context

Sprint 7 membutuhkan fee timing `at_settlement`/`at_payout`, settlement batch,
dan bank matching payout ↔ bank entry. Tabel `payouts` baru dibuat di T9.1.
Membuat payout penuh sekarang akan menduplikasi scope Sprint 9.

## Decision

- `fee_schedules` menyimpan `fee_timing` dan `fee_tolerance_minor`. Default
  `at_settlement` dan toleransi `0`.
- Fee at settlement dipicu saat provider transaction bertransisi ke `settled`.
  Fee at payout dipanggil saat `payout_debit` financial entry dicatat.
- Pencatatan fee/tax idempotent lewat `source_key`.
- Untuk bank matching Sprint 7, sisi payout memakai `financial_entries` tipe
  `payout_debit`. `bank_matches` menyimpan `financial_entry_id`; `payout_id`
  nullable sampai T9.1 menautkan payout record sebenarnya.
- Settlement matching Sprint 7 adalah batch-line consistency: `settlement_lines`
  menautkan financial entry dan batch, lalu T6.5 memverifikasi invariant.
- Reserve effect dan payout carry penuh tetap Sprint 8/9. Sprint 7 hanya menguji
  arithmetic carry di level batch.

## Consequences

- Sprint 7 tidak bergantung pada tabel payout yang belum ada.
- T9.1 wajib menambahkan relasi payout ke bank match tanpa mengubah histori.
- Fee at payout tidak memiliki trigger otomatis sampai payout service dibuat;
  test memakai service entrypoint.
