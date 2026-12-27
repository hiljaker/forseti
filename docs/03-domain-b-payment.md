# Domain B — Payment Identity & Lifecycle

> Status: draft
> Depends on: Domain A, glossary
> Feeds: Domain C, Domain D, Domain E, BRD, PRD, SRS

## B.0 Tujuan

Dokumen ini menjawab satu pertanyaan besar:

> **Siapa siapa di dunia pembayaran, dan bagaimana membedakan retry yang sah dari pembayaran dobel?**

Yang dibahas:

- objek dan hubungan,
- identitas dan kunci unik,
- status multi-sumbu,
- retry vs duplicate vs partial,
- sumber kebenaran dan versioning,
- aturan matching.

## B.1 Masalah yang diselesaikan

Tanpa model identitas yang jelas:

- Retry yang wajar terlihat seperti pembayaran dobel.
- Pembayaran sebagian terlihat seperti selisih nominal.
- Webhook yang datang berkali-kali terlihat seperti banyak pembayaran.
- Refund terlihat seperti edit pada pembayaran asal.
- Status provider yang berubah-ubah sulit diaudit.

## B.2 Objek dan hubungan

### Prinsip

FORSETTI tidak menyimpan isi pesanan. Ia hanya menyimpan **referensi** ke pesanan, lalu fokus pada uang.

```
Order reference (hanya teks, bukan tabel)
        │ 1—N (v1: 1—1)
        ▼
Expected Payment
        │ 1—N
        ├── Payment Attempt
        │        provider_intent_ref (pi_ / pr_ / psp_)
        │        │ 0..1
        │        └── Provider Transaction
        │                 provider_transaction_id (ch_ / py_ / psp_)
        │                 status: auth | capture | settlement
        │                 │ 1—N
        │                 ├── Provider Event
        │                 └── Modification
        │                      (capture/refund/cancel/reversal/chargeback)
        └── Allocation (N—N ke Provider Transaction)
```

### Objek

| Objek                    | Arti                                    | Yang disimpan                                            |
| ------------------------ | --------------------------------------- | -------------------------------------------------------- |
| **Order reference**      | Nomor pesanan dari merchant             | Hanya teks; bukan item/customer                          |
| **Expected Payment**     | Tagihan yang harus diterima             | Nominal, currency, provider account, due date, referensi |
| **Payment Attempt**      | Satu kali percobaan bayar               | `attempt_ref`, `provider_intent_ref`, status, retry link |
| **Provider Transaction** | Catatan finansial provider              | ID provider, nominal, status axes, waktu                 |
| **Modification**         | Perubahan setelah pembayaran            | ID provider sendiri, tipe, nominal, status               |
| **Provider Event**       | Notifikasi mentah                       | Payload, event ID, waktu terima, signature               |
| **Allocation**           | Berapa banyak transaksi menutup tagihan | Amount applied, rule, evidence, actor                    |

### Hubungan

| Dari                 | Ke                   | Aturan                |
| -------------------- | -------------------- | --------------------- |
| Order reference      | Expected Payment     | 1—N; v1 policy 1—1    |
| Expected Payment     | Payment Attempt      | 1—N                   |
| Payment Attempt      | Provider Transaction | 0..1 di v1            |
| Provider Transaction | Provider Event       | 1—N                   |
| Provider Transaction | Modification         | 1—N                   |
| Expected Payment     | Provider Transaction | N—N lewat Allocation  |
| Modification         | Provider Transaction | N—1 ke transaksi asal |

### Aturan penting

1. **Order bukan tabel.** Cukup `merchant_order_ref` di Expected Payment.
2. **Expected Payment bukan Order.** Satu order bisa punya beberapa tagihan, tetapi v1 memakai 1—1.
3. **Payment Attempt adalah satuan "satu kali coba".** Retry membuat attempt baru; duplicate tidak.
4. **Provider Transaction adalah eksekusi finansial.** Satu attempt biasanya punya 0 atau 1 transaksi sukses.
5. **Modification punya ID sendiri.** Refund/capture/cancel/reversal bukan edit pada transaksi asal.
6. **Provider Event adalah bukti mentah.** Banyak event bisa menunjuk satu transaksi.
7. **Failed attempt disimpan.** Tidak menghasilkan financial entry, tetapi penting untuk audit.
8. **Authorization/capture/void bukan objek terpisah di v1.** Cukup status.
9. **Partial capture ditunda.** Partial payment didukung lewat Allocation.
10. **Satu tagihan dan satu transaksi tidak dipasangkan dengan foreign key langsung.** Gunakan Allocation.

## B.3 Identitas dan kunci unik

### Empat jenis identitas

| Jenis                 | Contoh          | Fungsi                  | Unik?                    |
| --------------------- | --------------- | ----------------------- | ------------------------ |
| ID internal           | `exp_01H...`    | Kunci database          | Ya                       |
| ID eksternal provider | `py_beta_7001`  | Menunjuk objek provider | Ya, per provider account |
| Referensi merchant    | `ORD-1001`      | Korelasi bisnis         | Belum tentu              |
| Idempotency key       | `idem_abc123`   | Mencegah request dobel  | Ya, per organisasi       |
| Dedup key             | event ID / hash | Mencegah proses dobel   | Ya, per sumber           |

**Jangan** memakai `order_id` atau `reference_id` sebagai idempotency key. Midtrans bisa memakai ulang `order_id` setelah transaksi gagal; Xendit hanya mewajibkan `reference_id` unik untuk kartu.

### Aturan unik

| Objek                | Kunci unik                                                  |
| -------------------- | ----------------------------------------------------------- |
| Provider Transaction | `(provider_account_id, provider_transaction_id)`            |
| Modification         | `(provider_account_id, provider_modification_id)`           |
| Provider Event       | `(provider_account_id, provider_event_id)`                  |
| Expected Payment     | `(organization_id, merchant_expected_payment_ref)` jika ada |
| Payment Attempt      | `(organization_id, attempt_ref)`                            |
| Allocation           | `(expected_payment_id, provider_transaction_id)`            |
| File import          | `(organization_id, source_type, checksum)`                  |
| API idempotency      | `(organization_id, idempotency_key)`                        |

### Idempotency vs external ID

- **Idempotency key** melindungi API FORSETTI dari request dobel.
- **External ID** menunjuk objek provider; bukan pengganti idempotency key.
- Key sama + payload sama → respons pertama.
- Key sama + payload berbeda → tolak (`409`).
- External ID sama → duplicate ingestion, bukan objek baru.

### Dedup per provider

| Provider                  | Kunci utama               | Fallback                                                             |
| ------------------------- | ------------------------- | -------------------------------------------------------------------- |
| Alpha (Adyen-like)        | `alpha_evt_...`           | hash `(pspReference, eventCode, occurredAt)`                         |
| Beta (Xendit/Stripe-like) | `beta_evt_...`            | hash `(payment_id, event_type, occurred_at)`                         |
| Midtrans-like (future)    | tidak ada event ID        | hash `(order_id, transaction_status, status_code, transaction_time)` |
| Bank statement            | `statement_id + row_hash` | -                                                                    |
| File import               | checksum file             | -                                                                    |

### ID internal

- Gunakan UUIDv7 atau ULID: time-ordered, aman di-index.
- `attempt_ref` dibuat FORSETTI, bukan berasal dari merchant.
- `provider_intent_ref` disimpan di Payment Attempt.
- `provider_transaction_id` disimpan di Provider Transaction.

## B.4 Status multi-sumbu

Jangan memakai satu kolom status untuk semuanya. Status provider mencampur fase, hasil, dan kecocokan.

### Sumbu status

| Sumbu                   | Nilai                                                                                            |
| ----------------------- | ------------------------------------------------------------------------------------------------ |
| `authorization_status`  | `not_required`, `pending`, `authorized`, `partially_authorized`, `failed`, `canceled`, `expired` |
| `capture_status`        | `not_captured`, `pending`, `partially_captured`, `captured`, `failed`, `reversed`                |
| `settlement_status`     | `not_settled`, `pending`, `settled`, `reversed`                                                  |
| `reconciliation_status` | `unmatched`, `partially_matched`, `matched`, `exception`                                         |

Catatan penempatan:

- `reconciliation_status` melekat pada **Expected Payment**, **Provider Transaction**, atau **Match Group**; bukan pada Payment Attempt.
- Payment Attempt memakai status lifecycle sendiri: `initiated`, `pending`, `succeeded`, `failed`, `canceled`, `expired`.
- Expected Payment memakai lifecycle: `open`, `partially_paid`, `paid`, `overpaid`, `void`.
- `succeeded` adalah status attempt/transaksi, bukan status reconciliation.
- `paid` adalah status lifecycle Expected Payment, bukan nilai `reconciliation_status`.

### Status modification

```
pending → succeeded
        → failed
        → reversed
```

### Aturan

1. Status mentah provider selalu disimpan.
2. Status kanonik diturunkan dari status mentah + event.
3. `settled` berarti provider sudah menerima dana, bukan bank credit.
4. `succeeded` pada payment bukan berarti settlement selesai.
5. Status bisa mundur lewat reversal/koreksi.
6. Capture asinkron bisa gagal setelah awalnya sukses.
7. Attempt gagal bisa berubah karena proses asinkron; jangan hapus.
8. Status tidak boleh dianggap monoton tanpa tabel transisi.
9. Event lama tidak menimpa state baru kecuali reversal/koreksi.
10. Setiap perubahan status menyimpan sumber dan waktu.

## B.5 Retry vs duplicate vs partial

### Definisi

| Istilah             | Arti                                        | Contoh                         |
| ------------------- | ------------------------------------------- | ------------------------------ |
| **Transport retry** | Kirim ulang request karena jaringan/timeout | Timeout, ulang dengan key sama |
| **Business retry**  | Pelanggan benar-benar mencoba lagi          | VA gagal, coba QRIS            |
| **Duplicate**       | Event/transaksi yang sama datang lagi       | Webhook 3x                     |
| **Overpayment**     | Dua pembayaran sukses untuk satu tagihan    | Rp1.000.000 dibayar dua kali   |
| **Partial payment** | Pembayaran kurang, tetapi dilunasi          | Rp400.000 + Rp600.000          |
| **Underpayment**    | Pembayaran kurang dan tidak dilunasi        | Rp400.000 dari Rp1.000.000     |
| **Partial capture** | Capture kurang dari authorization           | Ditunda                        |

### Tabel keputusan

| Situasi                      | Tagihan sama? | ID transaksi | Attempt baru?  | Hasil                                 |
| ---------------------------- | ------------- | ------------ | -------------- | ------------------------------------- |
| Transport retry              | Ya            | Sama         | Tidak          | Idempotent; tidak ada pembayaran baru |
| Business retry setelah gagal | Ya            | Baru         | Ya, `retry_of` | Dua attempt; satu sukses              |
| Duplicate webhook            | Ya            | Sama         | Tidak          | Event duplikat; tidak diproses ulang  |
| Dua sukses                   | Ya            | Beda         | Ya             | Overpayment; exception                |
| Partial payment              | Ya            | Beda         | Ya             | Allocation; partially matched/paid    |
| Nominal sama, order beda     | Tidak         | Beda         | Ya             | Dua match terpisah                    |

### Contoh

**A. Normal**

- Tagihan Rp1.000.000.
- Percobaan 1 sukses Rp1.000.000.
- Allocation Rp1.000.000 → `matched`.

**B. Retry**

- Tagihan Rp1.000.000.
- Percobaan 1 VA gagal.
- Percobaan 2 QRIS sukses Rp1.000.000.
- Allocation Rp1.000.000 → `matched`.
- Dua attempt tersimpan.

**C. Partial payment**

- Tagihan Rp1.000.000.
- Percobaan 1 sukses Rp400.000.
- Percobaan 2 sukses Rp600.000.
- Allocation Rp400.000 + Rp600.000 → `paid`.

**D. Underpayment**

- Tagihan Rp1.000.000.
- Percobaan 1 sukses Rp400.000.
- Tidak ada percobaan lagi.
- Setelah window → `partially_matched` + exception sisa Rp600.000.

**E. Overpayment**

- Tagihan Rp1.000.000.
- Percobaan 1 sukses Rp1.000.000.
- Percobaan 2 sukses Rp1.000.000.
- Allocation total Rp2.000.000 → `overpaid` + exception.
- Refund menjadi kandidat resolusi.

**F. Duplicate**

- Webhook `evt_beta_501` tiga kali untuk satu transaksi.
- Satu transaksi, satu allocation; event kedua/ketiga diabaikan.

**G. Nominal sama, order beda**

- Dua tagihan Rp100.000; dua transaksi Rp100.000.
- Dicocokkan berdasarkan referensi, bukan nominal.

### Aturan allocation

1. Amount allocation > 0.
2. Total allocation per transaksi ≤ nominal transaksi.
3. Total allocation per tagihan ≤ nominal tagihan, kecuali overpayment (exception).
4. Pakai database transaction + row lock untuk mencegah double allocation.
5. Kalau allocation melebihi sisa, tolak atau buat exception.
6. Setiap allocation menyimpan rule, evidence, dan actor (auto/manual).

### Toleransi

- `|tagihan - teralokasi| ≤ toleransi` → boleh `matched` dengan variance.
- `teralokasi < tagihan - toleransi` → `partially_matched`; exception setelah window.
- `teralokasi > tagihan + toleransi` → `overpaid`; exception.
- Toleransi **bukan** alat untuk menghapus kekurangan bayar.

### Attempt finality

- Attempt final setelah provider menyatakan final (`succeeded`/`failed`/`expired`/`canceled`).
- Kalau tidak ada update selama batas waktu (contoh 7 hari), tandai `stale` untuk exception.
- Jangan hapus attempt; koreksi datang sebagai event baru.
- FORSETTI tidak melakukan retry pembayaran; ia hanya mencatat retry dari merchant/provider.

## B.6 Sumber kebenaran dan versioning

### Report-first

- Laporan periodik adalah otoritas.
- Webhook adalah pemicu/indikasi awal.
- Webhook bisa dobel, terlambat, atau hilang.
- Provider sendiri menyatakan urutan tidak dijamin.

### Penyimpanan

- `Provider Event` append-only; payload mentah immutable.
- `Provider Transaction` menyimpan current state + history.
- Setiap update menyimpan sumber, versi, `occurred_at`, `received_at`.
- Jangan menimpa raw event.
- Simpan delivery count untuk duplikat.

### Waktu

- Simpan UTC.
- Simpan tanggal lokal provider (contoh GMT+7).
- Cut-off settlement IDR memakai tanggal lokal.
- Jangan memakai `created_at` presisi detik sebagai penentu urutan.

### Event terlambat/out-of-order

1. Simpan semua event.
2. Terapkan jika event lebih baru atau merupakan reversal/koreksi.
3. Jika event lama bertentangan dengan state baru, simpan dan tandai `quarantine`.
4. Jangan regress status tanpa bukti.
5. Refetch objek provider atau gunakan laporan sebagai otoritas.
6. Setiap konflik masuk exception/audit.

### Retensi

- Raw payload disimpan 1 tahun (contoh).
- PII diredaksi.
- Data sintetis tidak mengandung PII nyata.

## B.7 Matching rule dan hasil

### Rule model

| Field        | Arti                    |
| ------------ | ----------------------- |
| `rule_id`    | ID rule                 |
| `layer`      | payment/settlement/bank |
| `priority`   | Urutan evaluasi         |
| `version`    | Versi rule              |
| `conditions` | Field, operator, value  |
| `match_type` | exact/group/candidate   |
| `tolerance`  | Batas selisih           |
| `status`     | active/inactive         |

### Result model

| Field                      | Arti                                |
| -------------------------- | ----------------------------------- |
| `match_group_id`           | Kelompok match                      |
| `allocation`               | Berapa amount yang dialokasikan     |
| `rule_id` + `rule_version` | Rule yang dipakai                   |
| `evidence`                 | Field yang cocok, selisih, skor     |
| `actor_type` + `actor_id`  | system/user                         |
| `status`                   | matched/partially_matched/exception |

### Aturan

1. Rule dievaluasi berdasarkan prioritas.
2. Rule version disimpan di hasil.
3. Hasil matching harus bisa dijelaskan ulang.
4. Deterministic match untuk kasus kuat.
5. Group match untuk one-to-many/many-to-one.
6. Candidate match untuk review manual; tidak auto-match di v1.
7. Amount range hanya untuk lapisan bank, bukan payment.
8. Manual match boleh, tetapi menyimpan alasan dan approval jika diperlukan.
9. Jangan ada `force match` yang mengubah nilai asli.
10. Perubahan rule tidak mengubah hasil historis; run baru memakai versi baru.

## B.8 Provider sintetis

### Alpha (batch-centric)

- Payment ID: `psp_alpha_...`.
- Capture/refund: Modification dengan ID sendiri + `original_reference`.
- Capture di v1 dianggap immediate; tidak ada partial capture.
- Settlement batch dan payout di Domain A.

### Beta (ledger-centric)

- Payment request ID: `pr_beta_...` → `provider_intent_ref`.
- Payment ID: `py_beta_...` → `provider_transaction_id`.
- Refund: Modification `rf_beta_...`.
- Failed attempt disimpan.
- Reserve dan payout mengikuti Domain A.

### Midtrans-like (future)

- Tidak ada event ID; dedup memakai hash.
- Status mutable; simpan snapshot/history.
- `order_id` bisa dipakai ulang; jangan dedup berdasarkan `order_id`.

## B.9 Acceptance scenarios

|  No | Skenario                                   | Hasil                                       |
| --: | ------------------------------------------ | ------------------------------------------- |
|   1 | Satu tagihan, satu attempt, satu transaksi | Match                                       |
|   2 | Retry setelah gagal                        | Attempt baru, `retry_of` terisi             |
|   3 | Webhook duplikat                           | Tidak ada attempt/transaksi baru            |
|   4 | Transport retry                            | Idempotent, tidak ada attempt baru          |
|   5 | Failed attempt                             | Tersimpan, tidak ada financial entry        |
|   6 | Transaksi provider datang sebelum tagihan  | Disimpan, match belakangan                  |
|   7 | Partial payment                            | Allocation, paid/partially                  |
|   8 | Overpayment                                | Exception, refund candidate                 |
|   9 | Underpayment                               | Partially matched, exception setelah window |
|  10 | `order_id` dipakai ulang                   | Tidak dedup by order_id                     |
|  11 | Refund                                     | Modification linked ke transaksi asal       |
|  12 | Event lama datang                          | Tidak regress state                         |
|  13 | Reversal                                   | Status/entry baru, linked                   |
|  14 | Idempotency key sama, payload beda         | Ditolak 409                                 |
|  15 | Cross-organization access                  | Ditolak                                     |
|  16 | Status axes independen                     | Auth/capture/settlement terpisah            |
|  17 | Nominal sama, order beda                   | Dua match terpisah                          |
|  18 | Event tanpa ID                             | Hash dedup                                  |
|  19 | Manual match                               | Evidence + actor + approval                 |
|  20 | Rule version berubah                       | Hasil lama tetap, run baru pakai versi baru |

## B.10 Mapping status provider sintetis

Mapping v1 bersifat sintetis dan hanya menjadi kontrak adapter. Status mentah selalu disimpan di `provider_transactions.status_raw`; mapping menghasilkan patch per sumbu, bukan satu status tunggal.

### Alpha

| Raw status                   | Authorization     | Capture          | Settlement   |
| ---------------------------- | ----------------- | ---------------- | ------------ |
| `AUTHORISED`                 | authorized        | -                | -            |
| `AUTHORISED_PENDING_CAPTURE` | authorized        | pending          | -            |
| `AUTHORISATION_PENDING`      | pending           | -                | -            |
| `REFUSED`                    | failed            | -                | -            |
| `CANCELLED`                  | canceled          | -                | -            |
| `EXPIRED`                    | expired           | -                | -            |
| `CAPTURE_PENDING`            | -                 | pending          | -            |
| `CAPTURED`                   | -                 | captured         | -            |
| `CAPTURE_FAILED`             | -                 | failed           | -            |
| `SETTLEMENT_PENDING`         | -                 | -                | pending      |
| `SETTLED`                    | -                 | captured         | settled      |
| `SETTLEMENT_REVERSED`        | -                 | -                | reversed     |
| `REVERSED`                   | -                 | reversed         | reversed     |

### Beta

| Raw status          | Authorization | Capture  | Settlement |
| ------------------- | ------------- | -------- | ---------- |
| `PENDING`           | -             | pending  | -          |
| `AUTHORIZED`        | authorized    | -        | -          |
| `CAPTURE_PENDING`   | -             | pending  | -          |
| `SUCCEEDED`         | -             | captured | -          |
| `FAILED`            | -             | failed   | -          |
| `EXPIRED`           | expired       | -        | -          |
| `SETTLED`           | -             | captured | settled    |
| `SETTLEMENT_REVERSED` | -           | -        | reversed   |
| `REVERSED`          | -             | reversed | reversed   |

`REFUNDED` dan `CHARGEBACK` tidak mengubah sumbu transaksi karena merupakan Modification. Status modification dipetakan terpisah: `pending`, `succeeded`, `failed`, `reversed`. Status yang tidak dikenal menghasilkan error; raw status tetap disimpan dan dapat dikarantina.

Transisi yang tidak valid ditolak. Status lama tidak boleh menimpa status baru; reversal hanya boleh dari state yang sudah sesuai dan tidak mengembalikan state ke nilai sebelumnya.

## B.11 Keputusan

| Keputusan                                         | Status   | Keyakinan     |
| ------------------------------------------------- | -------- | ------------- |
| Payment Attempt objek terpisah                    | Accepted | Tinggi        |
| Tidak menyimpan isi order                         | Accepted | Tinggi        |
| v1: 1 order = 1 expected payment                  | Accepted | Sedang        |
| Partial payment didukung                          | Accepted | Tinggi        |
| Partial capture ditunda                           | Accepted | Sedang        |
| Multi-axis status                                 | Accepted | Tinggi        |
| Modification objek terpisah                       | Accepted | Tinggi        |
| Dedup by provider transaction/event ID            | Accepted | Tinggi        |
| Report-first                                      | Accepted | Tinggi        |
| UTC + local date                                  | Accepted | Sedang-tinggi |
| Event log + projection, bukan full event sourcing | Accepted | Tinggi        |
| Idempotency key ≠ external ID                     | Accepted | Tinggi        |
| Matching rule dengan evidence                     | Accepted | Tinggi        |
| Implementation waits for owner                    | Accepted | Tinggi        |

## B.12 Open items

- Exact matching tolerance final → Domain C.
- Midtrans synthesis → adapter future.
- Multicapture/split payment → future scope.

Resolved elsewhere: underpayment/overpayment (D-043), approval matrix (C.7), retensi raw/PII (E.7), attempt finality (D-044, stale 7 hari).
