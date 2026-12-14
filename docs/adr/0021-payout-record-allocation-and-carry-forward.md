# ADR-0021 — Payout record, allocation, dan carry-forward

- Status: accepted
- Date: 2026-12-14
- Deciders: owner, implementation agent
- Related: [ADR-0019](0019-fee-timing-and-bank-matching.md), [ADR-0020](0020-reserve-ledger-and-release-scheduler.md)

## Context

Sprint 7 memakai `financial_entries` tipe `payout_debit` sebagai pengganti
payout record karena tabel `payouts` belum ada. Sprint 8 sudah membuat hold
reserve saat settlement batch dibuat dan menyiapkan `reserve_movements.payout_id`
yang masih nullable. Sprint 9 membutuhkan payout Alpha per batch, payout Beta
tanpa batch, alokasi, suspense, return, dan negative payable.

## Decision

- Payout Alpha dan Beta dibuat lewat `POST /v1/payouts` dengan `Idempotency-Key`.
  Alpha wajib membawa `settlement_batch_id`; amount diturunkan dari net
  settlement, hold, release, application, dan carry-forward. Beta wajib membawa
  `amount_minor` eksplisit.
- Setiap payout membuat satu `financial_entries` tipe `payout_debit` secara
  atomik. `payouts.financial_entry_id` unik menjadi penghubung ledger provider
  dan payout record. Payout tidak mengubah net settlement.
- Payout Alpha menautkan hold reserve batch beserta release/application
  turunannya ke `payout_id` dalam transaksi yang sama. Satu batch hanya boleh
  memiliki satu payout.
- `payout_allocations` menautkan payout ke provider transaction atau settlement
  batch. Total alokasi aktif tidak boleh melebihi nominal payout. Alpha
  dialokasikan penuh ke batch; Beta dimulai `unallocated` dan membuka exception
  `unallocated_payout` sampai alokasi penuh.
- Payout return dicatat sebagai `bank_return_debit` dan `payout_returns`, bukan
  dengan menghapus payout asal. Match bank payout di-reverse dan statement entry
  dibuka kembali. Return menambah carry-forward positif karena provider masih
  berutang kepada merchant.
- Negative payable tidak membuat payout bernominal negatif dan tidak membuat
  bank credit negatif. Nilainya dicatat sebagai movement carry-forward negatif.
- Carry-forward disimpan sebagai ledger movement immutable
  `payout_carry_forwards` per provider account dan currency. Saldo adalah jumlah
  movement. Payout berikutnya menyerap saldo tersebut dan mencatat movement
  konsumsi, sehingga tidak ada double count.
- Reserve draw otomatis ditunda. Release reserve Sprint 8 penuh per hold dan
  dibatasi `release_eligible_at`; draw otomatis membutuhkan aturan produk baru.
  AC-039 dipenuhi lewat carry-forward.

## Consequences

- Parser laporan payout provider belum ada; jalur v1 adalah API/report manual
  dengan idempotency key. Ini batasan eksplisit, bukan klaim otomatis.
- `bank_matches.payout_id` mulai dipakai untuk match baru. Match lama berbasis
  `financial_entry_id` tetap dihitung dalam sisa payout agar tidak double match.
- Payout return parsial memakai exception `payout_partial_return`; status
  `returned` baru dipakai saat akumulasi return sama dengan nominal payout.
- Carry-forward multi-currency aman karena key ledger memuat currency.
- Semua operasi payout memakai advisory lock per provider account + currency
  dan unique source untuk menjaga concurrency serta idempotensi.
