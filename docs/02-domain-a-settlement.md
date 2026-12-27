# Domain A — Settlement Accounting & Financial Entries

> Status: draft
> Depends on: project brief, glossary
> Feeds: Domain B, Domain C, Domain D, BRD, PRD, SRS

## A.0 Tujuan

Dokumen ini menjawab satu pertanyaan besar:

> **Saat uang bergerak dari pembeli ke provider ke toko ke bank, bagaimana cara mencatatnya supaya tidak salah, tidak dobel, dan bisa diaudit?**

Yang dibahas:

- urutan uang dari pembayaran sampai masuk bank,
- biaya dan pajak,
- refund dan chargeback,
- reserve (uang jaminan),
- payout (transfer dari provider ke bank),
- aturan anti double counting.

Dokumen ini belum berisi desain database final. Ia berisi aturan domain dan contoh angka yang nanti dipakai untuk desain.

## A.1 Batasan

- Currency v1: IDR. Semua nominal disimpan sebagai rupiah bulat (integer).
- Angka dan tarif di dokumen ini adalah **contoh sintetis**, bukan tarif resmi.
- Tidak ada FX/multi-currency di v1.
- Tidak ada direct bank API di v1; bank statement diimpor.
- FORSETTI tidak memproses pembayaran dan tidak memindahkan uang.
- Authorization/capture/void dibahas di Domain B; dokumen ini fokus pada pencatatan uang.

## A.2 Dua provider contoh

|                  | **Alpha**                      | **Beta**                                         |
| ---------------- | ------------------------------ | ------------------------------------------------ |
| Gaya             | Batch-centric ("paket harian") | Ledger-centric ("catatan per transaksi")         |
| Settlement       | Per batch harian               | Per transaksi/periode                            |
| Fee/tax          | Dipotong saat settlement       | Dipotong saat payout (varian)                    |
| Reserve          | Tidak ada                      | Rolling reserve 5% dari gross, 90 hari           |
| Payout           | Satu batch → satu payout       | Payout dari saldo tersedia; bisa tanpa line-link |
| Tujuan di proyek | Menguji batch dan settlement   | Menguji reserve, fee timing, unlinked payout     |

Keduanya **sintetis**. Kemiripan dengan provider nyata hanya pada pola, bukan integrasi resmi.

## A.3 Aturan dasar pencatatan

1. **Rupiah bulat.** Tidak ada desimal. Selisih pembulatan masuk baris `rounding_adjustment`.
2. **Arah uang eksplisit.** Setiap entry punya arah `in` atau `out`; nominal selalu positif.
3. **Satu kejadian = satu entry.** Pembayaran, biaya, pajak, refund, chargeback, reserve, payout dicatat terpisah.
4. **Catatan asli tidak dihapus.** Koreksi adalah entry baru, bukan edit.
5. **Provenance.** Setiap entry bisa dilacak ke file/baris/webhook/provider reference.
6. **Report-first.** Laporan periodik adalah otoritas; webhook hanya pemicu.
7. **Jangan paksa satu-satu.** Satu payout bisa menutup banyak transaksi; satu transaksi bisa dibayar beberapa kali.
8. **Reserve bukan biaya.** Reserve adalah perpindahan tempat.
9. **Release reserve bukan inflow bank terpisah.** Release menambah payout berikutnya.
10. **Status terpisah.** Payment, settlement, payout, dan bank punya status sendiri.

## A.4 Jenis financial entry

| Entry type                   | Arah   | Arti                                       |
| ---------------------------- | ------ | ------------------------------------------ |
| `payment_credit`             | in     | Pembayaran yang menjadi hak merchant       |
| `fee_debit`                  | out    | Biaya provider                             |
| `tax_debit`                  | out    | Pajak: `vat_on_fee` atau `withholding_tax` |
| `refund_debit`               | out    | Refund ke pembeli, terkait transaksi asal  |
| `chargeback_debit`           | out    | Chargeback, terkait transaksi asal         |
| `chargeback_reversal_credit` | in     | Chargeback dibatalkan/dimenangkan merchant |
| `adjustment_debit`           | out    | Koreksi debit dari provider                |
| `adjustment_credit`          | in     | Koreksi kredit dari provider               |
| `reserve_hold`               | out    | Uang pindah dari tersedia ke jaminan       |
| `reserve_release`            | in     | Uang pindah dari jaminan ke tersedia       |
| `reserve_application`        | in     | Jaminan dipakai menutup chargeback/refund  |
| `reserve_adjustment`         | in/out | Koreksi manual saldo jaminan               |
| `payout_debit`               | out    | Uang keluar dari saldo provider ke bank    |
| `rounding_adjustment`        | in/out | Selisih pembulatan                         |
| `bank_credit`                | in     | Dana masuk rekening (bank_entries)         |
| `bank_fee_debit`             | out    | Biaya bank (bank_entries)                  |
| `bank_return_debit`          | out    | Payout dikembalikan bank (bank_entries)    |
| `bank_adjustment_credit`     | in     | Koreksi kredit bank (bank_entries)         |
| `bank_adjustment_debit`      | out    | Koreksi debit bank (bank_entries)          |

Catatan:

- `reserve_hold`, `reserve_release`, dan `reserve_application` **tidak** masuk perhitungan net settlement. Mereka mengubah komposisi payout.
- `payout_debit` bukan biaya; ia memindahkan saldo provider ke bank.
- `bank_credit`, `bank_fee_debit`, `bank_return_debit`, dan `bank_adjustment_*` berada di `bank_entries` (lapisan bank), bukan `financial_entries` provider.
- `bank_credit` adalah kredit bruto/baris kredit yang dilaporkan. `net_bank_credit = bank_credit - bank_fee_debit - bank_return_debit + bank_adjustment_credit - bank_adjustment_debit`.
- Jika statement hanya melaporkan net dan tidak memisahkan fee, catat `bank_credit = net` dan jangan membuat fee entry palsu.

## A.5 Alur uang

```
Pembeli bayar
    ↓
Provider mencatat transaksi
    ↓
Gross payment
    ↓
Dikurangi refund, chargeback, fee, tax, adjustment
    ↓
Net settlement
    ↓
Dikurangi reserve hold, ditambah reserve release/application
    ↓
Payout
    ↓
Dikurangi biaya bank (jika ada)
    ↓
Bank credit
```

Rumus:

```text
net_settlement = payment_credits
               - refunds
               - chargebacks
               + chargeback_reversals
               - fees
               - taxes
               + adjustment_credits
               - adjustment_debits
               + rounding_adjustment_credits
               - rounding_adjustment_debits

payout = net_settlement
       - reserve_holds
       + reserve_releases
       + reserve_applications
       + carry_forward

bank_credit = kredit yang dilaporkan bank
              (gross jika statement memisahkan fee; net jika tidak)

net_bank_credit = bank_credit
                - bank_fee_debits
                - bank_return_debits
                + bank_adjustment_credits
                - bank_adjustment_debits
```

Catatan tanda: `reserve_application` memindahkan uang dari jaminan ke saldo tersedia, jadi ia **menambah** payout. Chargeback yang ditutup reserve sudah mengurangi net settlement; application menetralkannya. Jangan mengurangkan application lagi.

Catatan bank: payout dibandingkan dengan `bank_credit`. Jika bank memotong fee dan statement memisahkannya, selisih payout vs `net_bank_credit` dijelaskan oleh `bank_fee_debit`. Jangan mengurangi fee dua kali.

Catatan carry-forward: `carry_forward` di formula adalah `carry_forward_minor` bertanda — positif menambah payout, negatif mengurangi payout. Jangan membuat entry `carry_forward` terpisah.

Catatan penting:

- **Net settlement** mengukur hak merchant dari transaksi.
- **Payout** mengukur uang yang benar-benar dikirim provider.
- **Bank credit** mengukur uang yang benar-benar diterima bank.
- Ketiganya bisa berbeda. Jangan memakai satu angka untuk semuanya.

## A.6 Contoh lengkap: Beta (reserve, fee at payout)

### Data

- Pembeli membayar **Rp1.000.000** lewat Beta.
- Fee provider: 2,5% = **Rp25.000**.
- Pajak atas fee: 11% = **Rp2.750** (contoh).
- Reserve: 5% dari gross = **Rp50.000**, ditahan 90 hari, dilepas bulanan.
- Fee dan pajak dipotong saat payout.

### Perhitungan

| Item               |     Nominal |
| ------------------ | ----------: |
| Gross payment      |   1.000.000 |
| Fee                |     -25.000 |
| Pajak              |      -2.750 |
| **Net settlement** | **972.250** |
| Reserve hold       |     -50.000 |
| **Payout**         | **922.250** |
| **Saldo reserve**  |  **50.000** |

### Ledger

| Tanggal |            Kejadian |   Tersedia | Jaminan | Catatan         |
| ------- | ------------------: | ---------: | ------: | --------------- |
| 1 Dec   |    Pembayaran masuk | +1.000.000 |       0 | Dari pembeli    |
| 1 Dec   |        Reserve hold |    -50.000 | +50.000 | Pindah tempat   |
| 2 Dec   |                 Fee |    -25.000 |  50.000 |                 |
| 2 Dec   |               Pajak |     -2.750 |  50.000 |                 |
| 2 Dec   |              Payout |   -922.250 |  50.000 | Ke bank         |
| 20 Dec  |          Chargeback |    -20.000 |  50.000 | Uang ditarik    |
| 20 Dec  | Reserve application |    +20.000 |  30.000 | Jaminan menutup |
| 1 Mar   |     Reserve release |    +30.000 |       0 | Pindah tempat   |
| 1 Mar   |              Payout |    -30.000 |       0 | Ke bank         |

### Hasil

- Masuk bank: Rp922.250 + Rp30.000 = **Rp952.250**.
- Yang hilang: fee Rp25.000 + pajak Rp2.750 + chargeback Rp20.000 = **Rp47.750**.
- Rp1.000.000 - Rp47.750 = Rp952.250. Cocok.
- Reserve Rp50.000 tidak hilang; ia dikembalikan, dikurangi chargeback.

### Pelajaran

Catatan: untuk Beta, fee dan pajak dicatat saat payout. Angka net settlement 972.250 adalah nilai ekonomis setelah fee; sebelum payout, ledger bisa menunjukkan gross.

- Reserve bukan biaya.
- Chargeback yang ditutup reserve punya dua sisi: chargeback debit dan reserve application.
- Release reserve bukan inflow bank terpisah; ia menambah payout.
- Saldo reserve harus bisa dicocokkan dengan laporan provider.

## A.7 Contoh pembanding: Alpha (fee at settlement, no reserve)

| Item               |     Nominal |
| ------------------ | ----------: |
| Gross payment      |   1.000.000 |
| Fee                |     -25.000 |
| Pajak              |      -2.750 |
| **Net settlement** | **972.250** |
| Reserve            |           0 |
| **Payout**         | **972.250** |
| Bank credit        |     972.250 |

Perbedaan dengan Beta:

|                | Alpha           | Beta                      |
| -------------- | --------------- | ------------------------- |
| Fee dipotong   | Saat settlement | Saat payout               |
| Reserve        | Tidak ada       | 5% / 90 hari              |
| Payout pertama | 972.250         | 922.250                   |
| Payout susulan | -               | 30.000 setelah chargeback |

## A.8 Reserve

### Policy

| Field                     | Nilai contoh      | Arti                                   |
| ------------------------- | ----------------- | -------------------------------------- |
| `reserve_basis`           | `gross`           | Dihitung dari penjualan kotor          |
| `reserve_rate`            | 5%                | Persentase yang ditahan                |
| `release_delay_days`      | 90                | Umur hold sebelum boleh dilepas        |
| `release_frequency`       | monthly           | Frekuensi pelepasan                    |
| `minimum_balance`         | 0                 | Saldo minimum yang harus tetap ditahan |
| `early_release_on_refund` | false             | Refund tidak mempercepat release di v1 |
| `coverage`                | chargeback/refund | Jaminan boleh dipakai menutup          |

### Saldo reserve

```text
reserve_balance = total_holds
                - total_releases
                - total_applications
                + total_adjustments
```

### Aturan

1. Setiap hold punya `release_eligible_at`.
2. Release menjumlahkan hold yang eligible dan membuat entry `reserve_release`.
3. Release dialokasikan ke payout berikutnya; alokasi dicatat.
4. Application dipakai saat chargeback/refund ditutup dari reserve.
5. Application tidak boleh membuat saldo negatif tanpa flag exception.
6. Saldo negatif dibawa ke periode berikutnya (carry-forward) dan ditandai.
7. Saldo reserve dihitung ulang dan dibandingkan dengan laporan provider.
8. Mismatch saldo reserve adalah exception.
9. Reserve tidak masuk net settlement.
10. Release reserve tidak dicatat sebagai bank credit terpisah.

Catatan implementasi Sprint 8:

- Hold dibuat otomatis saat settlement batch dibuat, dalam transaksi yang sama,
  memakai policy yang berlaku pada `occurred_at`.
- Release berjalan di worker. Tanggal release adalah boundary daily/weekly/monthly
  pertama pada atau setelah `release_eligible_at`. Release bersifat penuh per
  hold; jika `minimum_balance_minor` belum mengizinkan, hold dilewati dan dicoba
  lagi pada scheduler berikutnya.
- Release tidak membuat bank entry. Ia menambah komponen release pada formula
  payout dan saldo tersedia.
- Aplikasi ke chargeback/refund memakai hold secara FIFO. Kelebihan aplikasi
  dicatat sebagai saldo negatif dan menjadi exception.
- Saldo negatif selalu menjadi exception. Jika melewati `allowed_negative_minor`,
  severity menjadi high; jika masih di dalam batas, medium. Carry-forward negatif
  dibawa sebagai `carry_forward_minor` bertanda pada saldo, bukan entry baru.

### Kapan reserve dipakai?

- Chargeback/refund yang terjadi setelah payout.
- Merchant tidak punya saldo tersedia yang cukup.
- Provider memilih menarik dari jaminan, bukan dari payout berikutnya.

## A.9 Fee dan pajak

### Fee schedule

FORSETTI punya daftar biaya per provider account:

| Field                  | Contoh                              |
| ---------------------- | ----------------------------------- |
| `percentage`           | 2,5%                                |
| `fixed_fee`            | 0                                   |
| `vat_rate`             | 11% (contoh)                        |
| `withholding_tax_rate` | 0% (base scenario; bisa diaktifkan) |
| `withholding_basis`    | gross                               |
| `rounding`             | half-up                             |
| `effective_from`       | tanggal berlaku                     |
| `version`              | versi                               |

Aturan:

- Fee schedule berlaku untuk periode baru; tidak mengubah histori.
- Fee dihitung dari gross payment.
- VAT dihitung dari fee.
- PPh dihitung dari `withholding_basis` (default gross). Base scenario memakai PPh 0%; skenario terpisah bisa mengaktifkan.
- Fee dan pajak disimpan sebagai entry terpisah.
- Jika provider hanya melaporkan net, fee/tax ditandai `components_unavailable`; jangan difabrikasi.
- Fee discrepancy dibandingkan dengan fee schedule.
- Toleransi fee kecil bisa diatur; di atas toleransi menjadi exception.

### Fee discrepancy

Contoh:

| Item     |  Expected |  Reported |
| -------- | --------: | --------: |
| Gross    | 1.000.000 | 1.000.000 |
| Fee      |    25.000 |    27.500 |
| Pajak    |     2.750 |     3.025 |
| Net      |   972.250 |   969.475 |
| Variance |         - | **2.775** |

Hasil: `Exception — Fee discrepancy`.

## A.10 Refund

- Refund adalah entry baru `refund_debit`, terkait transaksi asal.
- Payment asal tidak diubah.
- Fee biasanya tidak kembali; jika provider mengembalikan fee, catat sebagai `adjustment_credit` terpisah.
- Refund mengurangi settlement/payout periode saat refund terjadi, bukan periode transaksi asal.
- Jika refund terjadi setelah payout, ia mengurangi payout berikutnya atau saldo tersedia.
- Jika reserve masih ditahan, provider bisa melepas reserve lebih awal; di v1 policy `early_release_on_refund = false`, tetapi model mendukung flag.
- Refund parsial dicatat dengan nominal refund; tidak mengubah nominal payment asal.

## A.11 Chargeback dan reversal

- Chargeback adalah entry `chargeback_debit`, terkait transaksi asal.
- Chargeback fee adalah entry terpisah `fee_debit` atau `chargeback_fee_debit`.
- Jika merchant menang, reversal adalah entry `chargeback_reversal_credit`.
- Fee chargeback tidak otomatis kembali; jika provider mengembalikan, catat entry terpisah.
- Chargeback bisa terjadi setelah settlement/payout; ia masuk periode saat terjadi.
- Jika ditutup reserve, tambahkan `reserve_application`; jangan hitung dua kali.
- Status chargeback punya lifecycle sendiri (open, under review, won/lost).

## A.12 Payout

### Alpha

- Satu batch → satu payout.
- Payout terkait batch.
- Payout amount = net settlement batch.
- Payout status: expected → initiated → paid_out → awaiting_bank_credit → bank_credited; cabang `returned`/`mismatch`.

### Beta

- Payout dari saldo tersedia.
- Tidak ada batch; payout bisa mencakup banyak transaksi.
- Payout bisa datang tanpa line-level linkage.
- Payout dibuat dengan `allocation_status = unallocated`; alokasi dilakukan belakangan.
- `allocated_amount_minor` dan `unallocated_amount_minor` dicatat.
- Jika tidak bisa dialokasikan, menjadi exception.

### Payout return

- Payout yang dikembalikan bank dicatat sebagai reversal entry.
- Payout asal tidak dihapus.
- Status payout menjadi `returned`.
- Bank reconciliation dibuka kembali.

### Negative payable

- Jika net settlement negatif, provider bisa:
  - carry-forward ke batch berikutnya,
  - menarik reserve,
  - mendebit rekening bank (future scope).
- v1 mendukung carry-forward dan reserve draw; bank debit ditunda.
- Jangan membuat bank credit negatif.

Catatan implementasi Sprint 9: carry-forward disimpan sebagai ledger movement
signed `payout_carry_forwards`. Payout return menambah saldo positif; negative
payable menambah saldo negatif. Payout berikutnya menyerap saldo secara atomik.
Reserve draw otomatis ditunda karena release reserve Sprint 8 penuh per hold dan
dibatasi `release_eligible_at`.

## A.13 Bank reconciliation

- Bank statement entry punya tanggal, nominal, arah, referensi, dan saldo (jika ada).
- Matching payout ↔ bank credit:
  - exact amount + reference + date window,
  - many-to-one: satu bank credit menutup beberapa payout,
  - one-to-many: satu payout dipecah beberapa bank credit.
- Payout dibandingkan dengan `bank_credit`; `bank_fee_debit`, `bank_return_debit`, dan adjustment menjelaskan selisih ke `net_bank_credit`.
- Jika statement hanya melaporkan net, `bank_credit = net`; jangan membuat fee entry palsu.
- Bank fee adalah entry bank-side; jangan dicampur dengan fee provider.
- Payout return/reversal dicatat sebagai `bank_return_debit`; terkait payout asal.
- `value_date` dan `booking_date` disimpan; `effective_date` = value date, fallback booking date; periode memakai `effective_date`.
- Bank credit yang belum match menjadi `awaiting`/`exception` setelah window.

## A.14 Anti double counting

1. Reserve hold/release/application tidak masuk net settlement.
2. Chargeback + reserve application: efek payout nol. Chargeback mengurangi net settlement; application menambah saldo tersedia. Jangan kurangi dua kali.
3. Refund + reserve early release: efek net adalah refund; jangan kurangi dua kali.
4. Payout bukan biaya; jangan masukkan payout ke net settlement.
5. Bank credit bukan pendapatan kedua; ia penyelesaian payout.
6. Satu provider transaction hanya boleh dialokasikan sampai nominalnya.
7. Satu expected payment hanya boleh dialokasikan sampai nominalnya, kecuali overpayment exception.
8. Jangan dedup berdasarkan nominal/tanggal; gunakan ID provider.
9. Jangan mengubah entry asal; koreksi adalah entry baru.
10. Jangan menghapus raw source.
11. Carry-forward tidak dicatat sebagai entry terpisah; gunakan `carry_forward_minor` bertanda.

## A.15 Invariants

1. Satu financial entry tidak boleh dialokasikan melebihi nominalnya.
2. Duplicate ingestion tidak boleh menggandakan financial movement.
3. Payment match tidak otomatis menyelesaikan settlement atau bank.
4. Manual correction tidak boleh menghapus raw source dan audit trail.
5. Setiap reconciliation result bisa dilacak ke input, rule, versi rule, dan run.
6. Saldo reserve = holds - releases - applications + adjustments.
7. Net settlement tidak dipengaruhi reserve.
8. Payout = net settlement - reserve hold + reserve release + reserve application + carry-forward.
9. net_bank_credit = bank_credit - bank fee debits - bank return debits + bank adjustment credits - bank adjustment debits.
10. Payout dibandingkan dengan bank_credit; fee/return/adjustment menjelaskan selisih ke net_bank_credit.
11. Tidak ada payout allocation yang melebihi nominal payout.

## A.16 Acceptance scenarios

|  No | Skenario                           | Hasil yang diharapkan                           |
| --: | ---------------------------------- | ----------------------------------------------- |
|   1 | Pembayaran normal                  | Deterministic match                             |
|   2 | Webhook duplikat                   | Tidak ada duplicate processing                  |
|   3 | File CSV duplikat                  | Tidak ada duplikasi record                      |
|   4 | Provider tidak mencatat pembayaran | Pending, lalu exception setelah window          |
|   5 | Internal tidak mencatat pembayaran | Exception missing internal                      |
|   6 | Nominal berbeda                    | Tidak auto-match; exception/kandidat            |
|   7 | Refund parsial                     | Entry refund baru, linked                       |
|   8 | Chargeback                         | Debit chargeback, linked                        |
|   9 | Chargeback reversal                | Credit reversal, linked                         |
|  10 | Fee discrepancy                    | Exception variance                              |
|  11 | Settlement terlambat               | Pending lalu exception                          |
|  12 | Banyak payment → satu entry        | Group matching + allocation                     |
|  13 | Worker crash                       | Bisa lanjut tanpa double processing             |
|  14 | Concurrent matching                | Tidak double allocation                         |
|  15 | Payout tidak masuk bank            | Awaiting bank credit → exception                |
|  16 | Nominal bank berbeda               | Bank exception                                  |
|  17 | Late financial entry               | Reprocess tanpa merusak histori                 |
|  18 | Manual resolution                  | Actor, reason, evidence, approval, audit        |
|  19 | Cross-organization access          | Ditolak                                         |
|  20 | Reconciliation rerun               | Run baru, histori aman                          |
|  21 | Reserve hold                       | Payout berkurang, saldo reserve naik            |
|  22 | Reserve release                    | Payout berikutnya bertambah                     |
|  23 | Chargeback ditutup reserve         | Reserve application, tidak double count         |
|  24 | Fee at settlement vs fee at payout | Net settlement dan payout berbeda sesuai timing |
|  25 | Fee overcharge                     | Exception fee discrepancy                       |
|  26 | Unlinked payout                    | Suspense lalu alokasi/exception                 |
|  27 | Payout return                      | Reversal, bank reopen                           |
|  28 | Bank fee                           | Variance bank-side                              |
|  29 | Negative payable                   | Carry-forward/reserve draw                      |
|  30 | Late adjustment setelah close      | Prior-period adjustment, bukan edit histori     |

## A.17 Keputusan

| Keputusan                                              | Status            | Keyakinan     |
| ------------------------------------------------------ | ----------------- | ------------- |
| IDR integer, rounding adjustment                       | Accepted          | Tinggi        |
| Entry terpisah untuk fee/tax/refund/chargeback/reserve | Accepted          | Tinggi        |
| Reserve ledger terpisah, bukan expense                 | Accepted          | Tinggi        |
| Rolling reserve 5% gross / 90 hari / bulanan           | Accepted (contoh) | Sedang        |
| Alpha fee at settlement; Beta fee at payout            | Accepted          | Sedang-tinggi |
| Report-first                                           | Accepted          | Tinggi        |
| Payout allocation many-to-many + suspense              | Accepted          | Tinggi        |
| Bank fee terpisah dari provider fee                    | Accepted          | Tinggi        |
| Partial capture ditunda                                | Accepted          | Sedang        |
| Multi-currency/FX ditunda                              | Accepted          | Tinggi        |

## A.18 Open items

- Definisi periode dan cut-off final → Domain D.
- Kebijakan late adjustment setelah close → Domain D.
- Reason code dan approval matrix → Domain C.
- Partial capture/multicapture → future scope.
- PPh didukung; base scenario 0%, skenario terpisah bisa diaktifkan.
- Bank API → future scope.
- PII/retensi raw payload → Domain E/security.
- Matching rule detail → Domain B.
