# Project Brief — FORSETTI

## Ringkasan

FORSETTI adalah platform rekonsiliasi pembayaran untuk merchant digital. Sistem ini membantu tim finance mencocokkan tiga hal:

1. Catatan pembayaran internal merchant.
2. Catatan transaksi dan financial entry dari payment provider.
3. Mutasi bank.

FORSETTI **tidak memproses pembayaran** dan **tidak memindahkan uang**. Ia menerima data, menormalisasi, mencocokkan, menemukan selisih, dan menyediakan alur investigasi.

## Masalah

Data pembayaran tersebar di beberapa pihak:

- Merchant punya catatan pesanan dan ekspektasi pembayaran.
- Provider punya catatan transaksi, biaya, refund, chargeback, reserve, dan payout.
- Bank punya mutasi rekening.

Ketiganya bisa berbeda karena:

- perbedaan status dan waktu,
- biaya dan pajak,
- refund dan chargeback,
- settlement batch dan payout,
- data terlambat atau duplikat.

## Tujuan

- Menjawab apakah pembayaran yang diharapkan merchant sesuai dengan catatan provider.
- Menjawab apakah settlement provider benar: biaya, pajak, refund, chargeback, reserve.
- Menjawab apakah payout provider benar-benar masuk ke bank.
- Menyediakan alur exception yang bisa diaudit.

## Prinsip

**Correctness lebih penting daripada automation rate.** Kalau bukti tidak cukup, kirim ke antrean investigasi daripada membuat match palsu.

## Pengguna

| Role                   | Kewenangan                                       |
| ---------------------- | ------------------------------------------------ |
| Reconciliation Analyst | Melihat hasil, investigasi, mengusulkan resolusi |
| Finance Supervisor     | Review/approval, tutup periode, override         |
| System Administrator   | User, role, provider account, konfigurasi        |

Finance adalah pengguna utama. Administrator adalah pengguna pendukung.

## Scope v1

- 1 organization, 2 provider account, 1 bank account.
- Currency: IDR.
- Metode simulasi: QRIS, VA, card.
- Dataset sintetis: puluhan hingga ratusan ribu record.
- Dua provider sintetis:
  - **Alpha**: batch-centric, fee/tax saat settlement, payout per batch, tanpa reserve.
  - **Beta**: ledger-centric, fee/tax saat payout (varian), reserve 5% gross/90 hari.
- File import dan API/webhook.
- Payment, settlement, dan bank reconciliation.
- Deterministic matching, group matching, candidate matching untuk review manual.
- Manual exception resolution dan approval.
- Audit trail.
- Reporting.

## Non-goals

- Payment gateway/processing.
- Menyimpan dana atau e-wallet.
- Transfer uang.
- Card issuing.
- General ledger/accounting system.
- Integrasi produksi/resmi dengan provider.
- Multi-currency/FX di v1.
- Direct bank API di v1.
- AI-assisted matching di v1.

## Success criteria

- 20 skenario handoff + skenario tambahan (reserve, fee timing, payout return).
- Match rate pada dataset sintetis minimal 90% untuk kasus deterministik.
- Tidak ada double allocation pada uji konkurensi.
- Setiap hasil rekonsiliasi bisa dilacak ke sumber, rule, dan run.
- Tidak ada data mentah yang hilang saat koreksi.
- Dokumentasi lengkap sebelum implementasi.
- Implementasi menunggu konfirmasi owner.

## Batasan

- Proyek solo, tujuan portofolio.
- Tidak ada akses produksi ke provider.
- Data sintetis, tanpa PII nyata.
- Fokus backend; UI sederhana.

## Keputusan awal

Lihat [decision log](07-decision-log.md). Keputusan utama:

- Tiga lapisan terpisah.
- Hybrid matching.
- IDR integer.
- Rolling reserve penuh.
- Dua provider archetype.
- Report-first.
