# ADR-0017 — Retry, failed attempt, dan modification

- Status: accepted
- Date: 2026-12-13
- Deciders: owner, implementation agent
- Related: [ADR-0008](0008-idempotency-dedup.md), [ADR-0015](0015-webhook-signature-dedup.md)

## Context

FST-41 harus membedakan transport retry, business retry, duplicate, dan modification. Tabel `payment_attempts` dan `modifications` sudah ada, tetapi belum ada service yang menegakkan lifecycle attempt, belum ada jalur pencatatan modification, dan laporan provider CSV Sprint 4 hanya berisi transaksi.

Menambahkan HTTP endpoint baru untuk attempt/modification akan memperluas API sebelum ada kebutuhan dashboard. Sebaliknya, menunda seluruh logika sampai sprint settlement akan membuat webhook dan report tidak konsisten.

## Decision

### Attempt dan retry

- FST-41 menambahkan service aplikasi untuk membuat dan menyelesaikan payment attempt, bukan endpoint HTTP baru.
- `retry_of_attempt_id` hanya boleh menunjuk attempt dari expected payment yang sama. Retry hanya boleh dibuat dari attempt berstatus `failed`, `canceled`, atau `expired`; retry dari attempt `succeeded` ditolak.
- `attempt_ref` tetap unik per organisasi.
- Transisi status attempt divalidasi: `initiated`/`pending` dapat menjadi `succeeded`, `failed`, `canceled`, atau `expired`. Status terminal tidak berubah lagi; koreksi memakai attempt atau modification baru.
- Failed attempt disimpan dengan `completed_at`. Failed attempt tidak membuat financial entry.
- Transaksi provider dengan `provider_transaction_id` yang sama adalah duplicate/transport retry: tidak ada attempt baru. Business retry memakai `provider_transaction_id` baru dan attempt baru dengan `retry_of_attempt_id`.

### Modification

- Modification dicatat lewat service yang sama, source-agnostic. Webhook dan provider sync memanggil service ini; report adapter dapat memakainya saat format report diperluas.
- Unique constraint `(provider_account_id, provider_modification_id)` adalah otoritas dedup. Duplikat mengembalikan modification yang sudah ada, bukan membuat baris baru.
- Modification wajib terhubung ke `provider_transactions` pada organisasi dan provider account yang sama. `original_reference` menyimpan referensi transaksi asal dari provider.
- Tipe yang diterima: `capture`, `refund`, `cancel`, `reversal`, `chargeback`. Status dinormalisasi ke `pending`, `succeeded`, `failed`, atau `reversed`.
- Modification tidak mengubah nominal atau identitas transaksi asal. Perubahan status sumbu transaksi tetap lewat event service.
- FST-41 tidak membuat financial entry refund/chargeback dan tidak menjalankan reserve application. Itu bagian settlement/exception berikutnya.
- Capture tetap immediate di v1; partial capture tetap ditunda.

### Sumber data di Sprint 5

- Webhook dan provider sync adalah caller pertama untuk modification.
- Provider report CSV tetap transaksi-only di Sprint 5. Menambahkan kolom modification ke format report akan mengubah kontrak parser dan ditunda sampai ada kebutuhan report koreksi yang jelas.
- Service dan test tetap disiapkan agar report adapter berikutnya tidak menduplikasi logika.

### Overpayment

- Dua transaksi sukses untuk satu expected payment tidak diselesaikan oleh identity service.
- Allocation service tetap otoritas: alokasi pertama berhasil, alokasi kedua yang melebihi nominal menghasilkan `OVERPAYMENT` exception dan tidak membuat allocation.
- FST-41 menambah test integrasi untuk skenario ini, bukan logika overpayment baru.

## Consequences

### Positif

- Retry, duplicate, dan modification punya aturan yang bisa diuji tanpa API baru.
- Webhook dan sync memakai jalur identity yang sama.
- Tidak ada financial entry ganda dari modification.
- Overpayment tetap satu sumber kebenaran di allocation.

### Negatif

- Belum ada endpoint HTTP untuk attempt/modification.
- Report CSV belum bisa menjadi sumber modification.
- Status attempt terminal tidak bisa dikoreksi in-place.

### Risiko

- Caller lupa memvalidasi provider account. Mitigasi: validasi di service, bukan hanya handler.
- Modification datang sebelum transaksi asal. Mitigasi: simpan di quarantine/outbox retry, bukan membuat transaksi placeholder.
- `provider_modification_id` tidak stabil. Mitigasi: raw payload disimpan dan dedup fallback dipertimbangkan saat adapter report dibuat.

## Alternatif

- **Endpoint HTTP attempt/modification sekarang**: memperluas API tanpa konsumen dashboard.
- **Modification sebagai edit transaksi**: melanggar D-020 dan menghilangkan audit.
- **Report CSV modification di Sprint 5**: menambah kontrak parser dan fixture baru; ditunda.
- **Overpayment di identity service**: menduplikasi invariant allocation dan berisiko double count.

## Referensi

- [Domain B — Retry dan modification](../03-domain-b-payment.md)
- [Data model — payment_attempts/modifications](../12-data-model.md#payment_attempts)
- [API expected payments](../13-api.md)
- [ADR-0008 — Idempotency dan dedup](0008-idempotency-dedup.md)
