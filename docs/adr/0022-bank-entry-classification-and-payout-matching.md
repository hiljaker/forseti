# ADR-0022 — Bank entry classification dan payout matching

- Status: accepted
- Date: 2026-12-14
- Deciders: owner, implementation agent
- Related: [ADR-0014](0014-bank-statement-import.md), [ADR-0019](0019-fee-timing-and-bank-matching.md), [ADR-0021](0021-payout-record-allocation-and-carry-forward.md)

## Context

Import bank memetakan mutasi masuk ke `bank_credit` dan semua mutasi keluar ke
`bank_adjustment_debit` netral. Sprint 9 membutuhkan `bank_fee_debit` dan
`bank_return_debit`, matching payout ↔ bank entry, dan `net_bank_credit`.
Sprint 7 sudah menyimpan bank match ke `financial_entries` tipe `payout_debit`
karena tabel `payouts` belum ada.

## Decision

- Klasifikasi bank entry memakai endpoint manual `PATCH /v1/bank-entries/{id}`.
  Tidak ada heuristic kata kunci saat import. Setiap perubahan tipe divalidasi
  terhadap arah dan dicatat di audit.
- `bank_credit` wajib arah `in`; `bank_fee_debit` dan `bank_return_debit` wajib
  arah `out`; adjustment mengikuti arah entry.
- Reklasifikasi menjadi `bank_return_debit` yang membawa `payout_id` memanggil
  service payout return, sehingga status payout dan bank match ikut diperbarui.
- `net_bank_credit = bank_credit - bank_fee_debit - bank_return_debit +
  bank_adjustment_credit - bank_adjustment_debit`. Fee bank tidak dicampur
  dengan fee provider.
- Match baru menulis `bank_matches.payout_id`. Repository mencari payout dari
  `financial_entry_id`; jika ada, target match adalah payout. Jika tidak ada,
  match lama tetap memakai `financial_entry_id` untuk kompatibilitas histori.
- Sisa payout dihitung dari match `payout_id` dan match legacy
  `financial_entry_id` agar satu match tidak dihitung dua kali.
- Invariant: total match aktif tidak boleh melebihi bank entry maupun payout.
- `effective_date` tetap memakai `value_date`, fallback `booking_date`.
- Sanity check saldo berjalan otomatis setelah import jika statement menyediakan
  `balance_minor` berurutan. Mismatch membuat exception
  `bank_balance_mismatch`; data statement tidak diubah.

## Consequences

- Klasifikasi fee/return adalah langkah operator yang eksplisit dan auditable.
- Payout yang sudah returned tidak dapat dimatch lagi.
- `bank_statements` dan `bank_statement_entries` tetap immutable; perubahan
  hanya pada status matching dan klasifikasi `bank_entries`.
- Rekonsiliasi otomatis penuh menunggu ingestion laporan bank yang membawa
  klasifikasi eksplisit.
