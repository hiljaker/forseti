# Domain D — Period Management & Rerun

> Status: draft
> Depends on: Domain A, Domain B, Domain C
> Feeds: BRD, PRD, SRS

## D.0 Tujuan

Dokumen ini menjawab:

> **Periode rekonsiliasi dihitung dari tanggal apa, kapan boleh ditutup, bagaimana data terlambat, dan bagaimana pemeriksaan ulang dilakukan tanpa merusak histori?**

## D.1 Definisi periode

| Istilah                   | Arti                                                        |
| ------------------------- | ----------------------------------------------------------- |
| **Reconciliation period** | Rentang tanggal yang dipakai untuk satu proses rekonsiliasi |
| **Reporting period**      | Rentang tanggal untuk laporan, biasanya bulanan             |
| **Business date**         | Tanggal transaksi terjadi menurut merchant/provider         |
| **Settlement date**       | Tanggal provider menyatakan transaksi settle                |
| **Bank value date**       | Tanggal nilai transaksi di bank                             |
| **Cut-off**               | Batas waktu data dianggap lengkap untuk periode             |

Aturan:

- Periode memakai tanggal lokal **GMT+7** untuk contoh IDR.
- Timestamp tetap disimpan dalam UTC.
- Setiap financial entry menyimpan tanggal efektif yang relevan.
- Satu entry bisa punya business date dan settlement date yang berbeda.
- Jangan memakai satu tanggal untuk semua lapisan.

### Rekomendasi v1

- Reconciliation period default: **harian** (00:00–23:59 GMT+7).
- Reporting period: **bulanan** (agregasi harian).
- Periode bisa diubah menjadi mingguan/bulanan lewat konfigurasi.
- Cut-off default: 06:00 GMT+7 hari berikutnya (contoh), configurable.

### Tanggal efektif per lapisan

| Lapisan           | Tanggal efektif                                                                     | Fallback                                                    |
| ----------------- | ----------------------------------------------------------------------------------- | ----------------------------------------------------------- |
| Payment           | `occurred_at` Provider Transaction dalam GMT+7                                      | Tanggal baris report; jika tidak ada, quarantine            |
| Settlement        | `settlement_date` atau periode batch provider                                       | Jika tidak ada, tetap `pending`; jangan masukkan ke periode |
| Bank              | `effective_date` = `value_date`, fallback `booking_date`                            | Simpan kedua tanggal asli; minimal salah satu tidak null    |
| Refund/chargeback | `occurred_at` Modification dalam GMT+7                                              | Tanggal report                                              |
| Fee/tax           | Tanggal settlement jika `fee_timing=at_settlement`; tanggal payout jika `at_payout` | Tanggal report                                              |

Aturan: satu transaksi bisa muncul di lapisan berbeda pada periode berbeda. Jangan memaksa satu tanggal untuk semua.

Catatan implementasi Sprint 10: `periods` disimpan sebagai rentang tanggal
inklusif `[start_date, end_date]` dengan timezone `GMT+7`. Periode harian memakai
`start_date = end_date`; periode bulanan memakai tanggal pertama dan terakhir
bulan. Overlap parsial dicegah di database dengan exclusion constraint
`btree_gist`; pelanggaran dipetakan ke `409`. Periode baru selalu berstatus
`open` dengan `version = 1`; status yang dikenal: `open`, `closing`, `closed`,
`pending_reopen`, `reopened`. Pembuatan periode hanya oleh admin dan tercatat di
audit `period.create`.

## D.2 Status periode

```
open → closing → closed → pending_reopen → reopened → open
```

| Status           | Arti                                              |
| ---------------- | ------------------------------------------------- |
| `open`           | Masih menerima data dan run                       |
| `closing`        | Sedang proses tutup; data baru ditahan/quarantine |
| `closed`         | Hasil dikunci; koreksi masuk periode berikutnya   |
| `pending_reopen` | Menunggu approval reopen                          |
| `reopened`       | Transien setelah approval; kembali ke `open`      |

## D.3 Proses tutup periode

1. Pastikan semua ingestion selesai atau ditandai.
2. Jalankan rekonsiliasi final.
3. Periksa exception:
   - critical/high harus resolved atau accepted dengan approval,
   - medium/low boleh dibawa dengan catatan.
4. Pastikan saldo reserve dan payout sudah direkonsiliasi.
5. Supervisor menyetujui close.
6. Periode menjadi `closed`.
7. Hasil, rule version, dan input snapshot dikunci.

Aturan:

- Periode tidak boleh ditutup diam-diam saat ada exception critical.
- Close harus idempotent: request close berulang tidak menutup dua kali.
- Close mencatat actor, waktu, dan ringkasan.
- Close tidak menghapus exception; exception tetap bisa dilihat.

Catatan implementasi Sprint 11: `POST /v1/periods/{id}/close` (supervisor)
menolak close (`409`) jika masih ada exception open critical/high yang terkait
periode. Exception dianggap terkait bila run-nya memakai `period_id` periode,
atau (untuk exception tanpa run) `opened_at` berada dalam rentang tanggal lokal
GMT+7 periode. Exception medium/low open boleh dibawa dengan `note` wajib.
Close mengisi `closed_at`/`closed_by`, menaikkan `version`, menulis audit
`period.close` beserta ringkasan count exception dan run, serta tidak mengubah
exception. Close berulang pada periode `closed` mengembalikan periode yang sama
tanpa audit baru.

## D.4 Data terlambat

Data bisa datang setelah periode ditutup.

| Kondisi                    | Perlakuan                                                 |
| -------------------------- | --------------------------------------------------------- |
| Data kecil, tidak material | Catat sebagai prior-period adjustment di periode berjalan |
| Data material              | Reopen periode dengan approval supervisor                 |
| Koreksi provider           | Entry baru, link ke transaksi asal                        |
| File terlambat             | Import baru, bukan edit file lama                         |

Materialitas default (configurable):

- nominal ≥ Rp10.000.000, **atau**
- ≥ 1% dari gross periode, **atau**
- ≥ 10 record.

Jika salah satu terpenuhi → reopen. Di bawah ambang → prior-period adjustment.

Catatan implementasi Sprint 11: `POST /v1/periods/{id}/late-data` (periode asal
`closed`) menerima `original_financial_entry_id`, `amount_minor`, `direction`
(`in`/`out`), `record_count` opsional, `reason`, dan `evidence`. Threshold
dibaca dari `LATE_DATA_MATERIAL_AMOUNT_MINOR` (default `10000000`),
`LATE_DATA_MATERIAL_PERCENT_BPS` (default `100` = 1%), dan
`LATE_DATA_MATERIAL_RECORD_COUNT` (default `10`). Gross periode dihitung dari
`payment_credit` aktif pada currency entry asal. Data tidak material membuat
financial entry `adjustment_credit`/`adjustment_debit` baru di periode `open`
terbaru beserta record `prior_period_adjustments` yang menautkan periode asal,
periode target, entry asal, dan entry adjustment; data material memakai alur
`request-reopen` (`pending_reopen` + approval `period_reopen`) tanpa membuat
adjustment. Periode asal dan entry asli tidak diubah; setiap keputusan diaudit.

Aturan:

1. Jangan mengubah hasil periode closed secara diam-diam.
2. Prior-period adjustment harus tertaut ke transaksi/periode asal.
3. Laporan periode berjalan menampilkan adjustment sebagai item terpisah.
4. Reopen menghasilkan run baru; run lama tetap ada.
5. Semua perubahan punya audit trail.

## D.5 Reopen

Reopen diperlukan jika:

- ada data material yang mengubah hasil,
- ada kesalahan ingestion,
- ada koreksi provider yang signifikan,
- ada permintaan audit.

Syarat:

- approval supervisor,
- alasan tercatat,
- periode asal dan periode reopen tercatat,
- run baru dibuat,
- hasil lama tidak dihapus.

Request reopen membuat status `pending_reopen` + approval record `entity_type = period_reopen`; approve mengubah ke `open`, reject mengembalikan ke `closed`. Semua tercatat di audit.

Catatan implementasi Sprint 10: `POST /v1/periods/{id}/request-reopen` (analyst/
supervisor) mewajibkan `reason` dan hanya berlaku untuk periode `closed`; status
menjadi `pending_reopen` dengan `version + 1` dan approval pending. Approve
mengubah status ke `open`, mengisi `reopened_at`/`reopened_by`, dan menghapus
`closed_at`/`closed_by`; reject mengembalikan status ke `closed` tanpa
menghapus metadata close. Approval yang sudah diputuskan ditolak `409`.

## D.6 Rerun

Rerun adalah menjalankan ulang rekonsiliasi untuk periode yang sama.

| Field                        | Arti                            |
| ---------------------------- | ------------------------------- |
| `run_id`                     | ID unik run                     |
| `period_id`                  | Periode                         |
| `run_number`                 | Urutan run dalam periode        |
| `rule_version`               | Versi rule utama                |
| `rule_set_hash`              | Hash set rule yang dipakai      |
| `run_rule_versions`          | Daftar rule+versi per run       |
| `input_snapshot`             | Hash/daftar input yang dipakai  |
| `status`                     | queued/running/completed/failed |
| `match_rate`                 | Persentase match                |
| `exception_count`            | Jumlah exception                |
| `started_at` / `finished_at` | Waktu                           |

Aturan:

1. Rerun selalu membuat run baru; tidak menimpa run lama.
2. Run menyimpan snapshot input (file/event/transaksi yang dipakai).
3. Run menyimpan rule version per rule (`run_rule_versions`) + `rule_set_hash`.
4. Manual resolution dari run lama:
   - dibawa jika masih relevan, atau
   - ditandai untuk review jika input berubah.
5. Hasil run lama tetap bisa dilihat.
6. Rerun tidak boleh menggandakan financial entry.
7. Rerun harus idempotent terhadap input yang sama.

Catatan implementasi Sprint 11: migration `000033` menambah `run_number` dan
`input_snapshot_hash` pada `reconciliation_runs` serta tabel `run_inputs`
(`source_type`, `source_id`, `checksum`). `run_number` berurutan per
`(organization_id, provider_account_id, layer, period_id)` dengan unique index;
`input_snapshot_hash` adalah SHA-256 kanonik dari seluruh input yang dipakai
(expected payment/provider transaction untuk payment; bank entry/financial entry
payout debit untuk bank). `run_rule_versions` dan `rule_set_hash` sudah tersimpan
per run sehingga perubahan rule version tidak mengubah run lama.
`POST /v1/reconciliation-runs/{id}/rerun` membuat run baru untuk scope yang sama
dengan run_number berikutnya, snapshot input terkini, dan rule aktif terkini;
run lama beserta hasil, exception, dan manual resolution tidak diubah. Run
dengan `period_id` hanya boleh dibuat saat periode `open`/`reopened` dan rentang
run harus berada dalam periode. Exception `MISSING_PROVIDER_RECORD` yang sudah
pernah ada untuk entity yang sama tidak dibuat ulang sehingga manual resolution
tetap terjaga saat rerun.

## D.7 Perubahan rule

- Rule punya versi.
- Perubahan rule berlaku untuk run baru.
- Hasil historis tetap memakai versi rule saat itu.
- Rerun dengan rule baru harus eksplisit, bukan otomatis.
- Perbandingan hasil antar-versi bisa ditampilkan.
- Perubahan rule dicatat di audit dan decision log.

## D.8 Bank statement period

- Bank statement punya `statement_period_start` dan `statement_period_end`.
- Bank statement entry punya `value_date` dan `booking_date`; bank entry punya `effective_date`.
- v1 memakai `effective_date` (value date, fallback booking date) untuk rekonsiliasi bank.
- Entry di luar periode statement bisa diimpor, tetapi ditandai.
- Bank statement yang tumpang tindih harus dicegah/ditandai.
- Saldo akhir statement bisa dipakai untuk sanity check.

Catatan implementasi Sprint 9: sanity check membandingkan `balance_minor`
berurutan dengan signed amount. Mismatch membuat exception
`bank_balance_mismatch` sekali per statement + currency, tanpa mengubah data.

## D.9 Acceptance scenarios

|  No | Skenario                                | Hasil                                 |
| --: | --------------------------------------- | ------------------------------------- |
|   1 | Close dengan critical exception terbuka | Ditolak                               |
|   2 | Close dengan variance accepted          | Diizinkan dengan approval             |
|   3 | Close berulang                          | Idempotent                            |
|   4 | Data terlambat kecil                    | Prior-period adjustment               |
|   5 | Data terlambat material                 | Reopen dengan approval                |
|   6 | Reopen tanpa approval                   | Ditolak                               |
|   7 | Rerun                                   | Run baru, history aman                |
|   8 | Rule version berubah                    | Hasil lama tidak berubah              |
|   9 | Rerun dengan input sama                 | Tidak double entry                    |
|  10 | Bank value date beda dari booking date  | Memakai value date                    |
|  11 | Periode tumpang tindih                  | Ditolak/ditandai                      |
|  12 | Cross-org period access                 | Ditolak                               |
|  13 | Close tanpa ringkasan                   | Ditolak                               |
|  14 | Adjustment setelah close                | Tertaut ke periode asal               |
|  15 | Run gagal di tengah                     | Bisa di-retry tanpa double processing |

## D.10 Keputusan

| Keputusan                                          | Status   |
| -------------------------------------------------- | -------- |
| Periode harian + reporting bulanan                 | Accepted |
| GMT+7 untuk tanggal lokal, UTC untuk timestamp     | Accepted |
| Close butuh approval dan tidak menghapus exception | Accepted |
| Late data menjadi prior-period adjustment          | Accepted |
| Reopen butuh approval + run baru                   | Accepted |
| Rerun versioned + input snapshot + rule version    | Accepted |
| Rule change tidak mengubah histori                 | Accepted |
| Bank memakai value date                            | Accepted |
| Overlapping period dicegah                         | Accepted |

## D.11 Open items

- Cut-off final per provider → BRD/PRD.
- Angka threshold materialitas final → PRD (default sudah ditetapkan di §D.4).
- Format laporan periode → PRD.
- Retensi run/history → SRS.
- Zona waktu provider lain → future.
