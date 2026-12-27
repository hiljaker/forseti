# Domain E — Ingestion Policy

> Status: draft
> Depends on: Domain A, Domain B
> Feeds: BRD, PRD, SRS

## E.0 Tujuan

Dokumen ini menjawab:

> **Bagaimana data masuk ke FORSETTI dengan aman: file, API, dan webhook; apa yang terjadi kalau data dobel, rusak, atau datang terlambat?**

## E.1 Sumber data

| Sumber            | Data                               | Kanal v1                         |
| ----------------- | ---------------------------------- | -------------------------------- |
| Internal merchant | Expected payments                  | REST API, CSV                    |
| Provider Alpha    | Transaksi, settlement report       | File, API sync simulasi          |
| Provider Beta     | Transaksi, refund, reserve, payout | Webhook, API sync simulasi, file |
| Bank              | Mutasi rekening                    | CSV/XLSX                         |
| Direct bank API   | Mutasi real-time                   | Future                           |

## E.2 Alur ingestion

```
Terima file / API request / webhook
        ↓
Autentikasi dan validasi awal
        ↓
Simpan raw source (immutable)
        ↓
Verifikasi signature / dedup
        ↓
Parse dan validasi struktur
        ↓
Normalisasi ke model kanonik
        ↓
Simpan normalized record
        ↓
Trigger rekonsiliasi / enqueue
```

## E.3 File ingestion

### Format

- CSV dan XLSX.
- CSV diprioritaskan untuk implementasi awal.
- Encoding default UTF-8.
- Delimiter dan format tanggal dikonfigurasi per sumber.
- File besar diproses streaming/batch.

### Status import

```
received → parsing → validating → completed
                                → completed_with_errors
                                → failed
```

| Status                  | Arti                                      |
| ----------------------- | ----------------------------------------- |
| `received`              | File diterima                             |
| `parsing`               | Sedang dibaca                             |
| `validating`            | Sedang validasi baris                     |
| `completed`             | Semua baris valid                         |
| `completed_with_errors` | Sebagian baris valid, sebagian quarantine |
| `failed`                | File tidak bisa diproses                  |

### Partial acceptance

Keputusan v1: **partial acceptance per baris**.

- Baris valid diterima.
- Baris invalid masuk quarantine dengan error.
- Import tetap `completed_with_errors`.
- User bisa melihat baris error dan memperbaiki file.
- Baris valid tidak menunggu seluruh file valid.

Alasan: finance butuh data yang bisa dipakai, dan error satu baris tidak seharusnya memblokir semua.

### File versioning

- Checksum file adalah kunci dedup.
- Checksum sama → duplicate; tidak diproses ulang.
- Isi berbeda → versi baru.
- File koreksi menyimpan `supersedes_import_id`.
- Nama file tidak cukup untuk dedup.
- File lama tidak dihapus.

### Row-level error

Setiap error menyimpan:

- `import_id`,
- `row_number`,
- `field`,
- `raw_value`,
- `error_code`,
- `error_message`,
- `row_hash`.

Error bisa dilihat dan diekspor.

### Batasan file

- Ukuran maksimum (contoh 100 MB) configurable.
- Jumlah baris maksimum (contoh 1 juta) configurable.
- File kosong/header salah → `failed`.
- Encoding tidak valid → `failed`.
- Baris duplikat dalam file → ditandai/quarantine.

## E.4 Webhook

### Alur

1. Terima request.
2. Verifikasi signature/token.
3. Simpan raw payload.
4. Dedup event ID.
5. Respons 2xx cepat.
6. Proses async.
7. Update status/normalized record.
8. Catat hasil.

### Aturan

- Signature diverifikasi jika mekanisme tersedia.
- Event ID unik per provider account.
- Jika tidak ada event ID, `dedup_key` = hash deterministik `(object_id, event_type, occurred_at)`; unique constraint `(provider_account_id, dedup_key)`.
- Duplikat tidak diproses ulang; delivery count dicatat.
- Urutan tidak dijamin; event lama tidak menimpa state baru.
- Event yang bertentangan di-quarantine.
- Retry/backoff untuk pemrosesan internal.
- Jangan memblokir respons webhook karena proses berat.

### Provider sintetis

- Alpha: event ID `alpha_evt_...`.
- Beta: event ID `beta_evt_...`.
- Signature scheme disimulasikan; tetap diverifikasi di kode.
- Event tanpa ID memakai hash `(payment_id, event_type, occurred_at)`.

## E.5 API

- Autentikasi per organisasi/service.
- `Idempotency-Key` untuk request create/update yang relevan.
- Key sama + payload sama → respons pertama.
- Key sama + payload berbeda → `409`.
- Validasi input: amount, currency, provider account, reference.
- Rate limit per client.
- Pagination untuk sync.
- Error response konsisten: code, message, field errors.
- API tidak menerima data yang tidak bisa dilacak sumbernya.

## E.6 Dedup

| Sumber               | Kunci                                      |
| -------------------- | ------------------------------------------ |
| File                 | `(organization_id, source_type, checksum)` |
| Baris file           | `import_id + row_hash`                     |
| Webhook              | provider event ID                          |
| Provider transaction | provider transaction ID                    |
| API request          | idempotency key                            |
| Bank statement       | statement ID + row hash                    |

Aturan:

- Dedup dilakukan sebelum efek samping.
- Unique constraint di database.
- Duplikat dicatat, bukan dihapus diam-diam.
- Jangan dedup berdasarkan nominal/tanggal saja.
- Jangan dedup berdasarkan nama file.

## E.7 Raw source dan provenance

- Raw file/payload disimpan immutable.
- Metadata: sumber, provider account, waktu terima, checksum, ukuran.
- Normalized record menyimpan `raw_source_id` dan `raw_row_id`.
- Setiap record bisa dilacak ke file/baris/webhook asal.
- Koreksi tidak menghapus raw source.
- Retensi raw: 1 tahun (contoh), configurable.
- PII diredaksi; data sintetis tanpa PII nyata. Pada webhook, field PII diredaksi menjadi `[REDACTED]` sebelum `provider_events.payload` disimpan; field processing (`event_id`, `provider_transaction_id`, `status`, `modification`) dipertahankan.

## E.8 Ingestion error

| Kejadian                  | Perilaku                                     |
| ------------------------- | -------------------------------------------- |
| File sama di-upload ulang | Tidak menggandakan record                    |
| Webhook dobel             | Satu logical event                           |
| Webhook sebelum report    | Event disimpan; data dilengkapi kemudian     |
| Report memperbarui status | Simpan history, jangan hapus provenance      |
| Sebagian baris invalid    | Partial acceptance + row error               |
| Provider API timeout      | Retry backoff + observability                |
| Worker crash              | Job bisa dilanjutkan tanpa double processing |
| Signature invalid         | Ditolak, dicatat                             |
| File terlalu besar        | Ditolak dengan pesan jelas                   |

## E.9 Acceptance scenarios

|  No | Skenario                     | Hasil                              |
| --: | ---------------------------- | ---------------------------------- |
|   1 | File sama di-upload dua kali | Tidak ada duplikasi                |
|   2 | Sebagian baris invalid       | Valid diterima, invalid quarantine |
|   3 | File koreksi                 | Versi baru, link ke file lama      |
|   4 | Webhook duplikat             | Diproses sekali                    |
|   5 | Signature invalid            | Ditolak                            |
|   6 | Event datang tidak berurutan | Disimpan, tidak regress state      |
|   7 | API request dobel            | Idempotent                         |
|   8 | API key sama, payload beda   | 409                                |
|   9 | Raw source bisa dilacak      | Ya                                 |
|  10 | Cross-org import             | Ditolak                            |
|  11 | File terlalu besar           | Ditolak                            |
|  12 | Encoding salah               | Failed dengan pesan                |
|  13 | Baris duplikat dalam file    | Quarantine/flag                    |
|  14 | Webhook sebelum report       | Event disimpan                     |
|  15 | Report memperbarui status    | History tersimpan                  |
|  16 | Worker crash saat import     | Retry tanpa double                 |
|  17 | File kosong                  | Failed                             |
|  18 | Header tidak dikenal         | Failed/konfigurasi                 |
|  19 | PII di payload               | Diredaksi                          |
|  20 | Retensi raw lewat batas      | Dibersihkan sesuai policy          |

## E.10 Keputusan

| Keputusan                             | Status   |
| ------------------------------------- | -------- |
| Partial acceptance per baris          | Accepted |
| File dedup by checksum                | Accepted |
| Row-level error + quarantine          | Accepted |
| File correction versioned             | Accepted |
| Webhook signature verification        | Accepted |
| Event ID dedup + fallback hash        | Accepted |
| API idempotency key                   | Accepted |
| Raw retention 1 tahun + PII redaction | Accepted |
| Provenance wajib                      | Accepted |
| Report-first, webhook trigger         | Accepted |

## E.11 Open items

- Ukuran file maksimum final → SRS.
- Format XLSX detail → SRS.
- Signature scheme provider sintetis → SRS.
- Kebijakan retensi final → BRD/security.
- Notifikasi error ke user → PRD.
- Rate limit angka final → SRS.
- File correction workflow UI → PRD.
