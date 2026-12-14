# ADR-0020 — Reserve ledger, hold trigger, dan release scheduler

- Status: accepted
- Date: 2026-12-14
- Deciders: owner, implementation agent
- Related: [ADR-0019](0019-fee-timing-and-bank-matching.md)

## Context

Sprint 8 membutuhkan reserve policy engine, hold/release/application, saldo,
rekonsiliasi, dan negative reserve. `reserve_policies` sudah ada sejak Sprint 3,
tetapi belum ada ledger movement, trigger hold, atau scheduler release. Tabel
`payouts` baru dibuat di Sprint 9.

## Decision

- Ledger reserve adalah `reserve_movements`, terpisah dari `financial_entries`.
  Setiap movement membuat satu financial entry reserve secara atomik.
- `movement_type` adalah hold/release/application/adjustment. Amount selalu
  positif; `direction` mengikuti arus kas sisi saldo tersedia.
- Hold otomatis dibuat saat settlement batch dibuat, di transaksi repository
  yang sama. Hold payout memakai service entrypoint sampai T9.1.
- Lookup policy memakai versi dengan `effective_from` terbaru yang
  `<= effective_date` event, bukan hanya policy yang active saat ini. Policy
  baru tidak retroaktif dan histori tetap stabil.
- Saldo reserve bersifat kumulatif: holds - releases - applications + signed
  adjustments, dengan cutoff `effective_date <= as_of`.
- `minimum_balance_minor` adalah floor untuk release, bukan target top-up.
  Release bersifat penuh per hold. Jika floor belum mengizinkan, hold dilewati
  dan dicoba lagi pada scheduler berikutnya.
- Tanggal release adalah boundary daily/weekly/monthly pertama pada atau setelah
  `release_eligible_at`. Worker menjalankan scheduler secara periodik dan
  idempotent lewat unique release per hold serta advisory lock per provider
  account + currency.
- Application memakai hold secara FIFO. Kelebihan aplikasi dicatat sebagai
  movement tanpa `source_movement_id` dan menghasilkan saldo negatif.
- Negative balance selalu menjadi exception. Severity high jika melewati
  `allowed_negative_minor`, medium jika masih di dalam batas.
- Carry-forward negatif bersifat implisit: `carry_forward_minor = min(balance, 0)`
  pada saldo. Tidak ada movement atau financial entry carry-forward terpisah.
- Rekonsiliasi saldo provider memakai service/endpoint dan membuat exception
  `reserve_mismatch`. Exception open yang sama tidak dibuat ulang.
- `financial_entries.source` tidak diubah. Provenance sistem dicatat lewat
  `reserve_movements.actor_type`/`actor_id` dan audit event.

## Consequences

- Sprint 9 dapat memakai `reserve_movements` untuk payout dan menautkan
  `payout_id` tanpa mengubah histori.
- Settlement batch dengan policy reserve akan membuat hold; jika hold gagal,
  seluruh batch dibatalkan.
- Release yang tertahan floor tidak hilang; scheduler akan mencoba lagi.
- Negative reserve tidak memblokir application, tetapi selalu terlihat sebagai
  exception dan carry-forward negatif.
- Rekonsiliasi otomatis penuh menunggu ingestion laporan reserve provider;
  endpoint manual sudah tersedia.
