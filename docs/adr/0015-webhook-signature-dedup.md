# ADR-0015 — Webhook signature, dedup, dan provider sync

- Status: accepted
- Date: 2026-12-13
- Deciders: owner, implementation agent
- Refines: [ADR-0004](0004-minio-raw-storage.md), [ADR-0008](0008-idempotency-dedup.md)
- Related: [ADR-0003](0003-rabbitmq-outbox.md), [ADR-0006](0006-auth-rbac-tenancy.md)

## Context

FST-31 membutuhkan endpoint webhook, verifikasi signature, dedup event, pemrosesan async, dan simulasi provider sync. Tabel `provider_events` dan service event sudah ada, tetapi belum ada route webhook, skema signature, atau worker route selain `import.received`.

Provider Alpha/Beta bersifat sintetis. Signature tetap harus diverifikasi di kode dan diuji, bukan dilewati karena provider tidak nyata.

## Decision

### Endpoint dan signature

- Route: `POST /v1/webhooks/{provider_code}/{provider_account_id}`.
- Endpoint tidak memakai session cookie atau API key. Autentikasi memakai HMAC.
- Secret per provider code dibaca dari environment: `WEBHOOK_SECRET_<PROVIDER_CODE>` dengan kode di-uppercase, contoh `WEBHOOK_SECRET_ALPHA` dan `WEBHOOK_SECRET_BETA`. Secret minimal 32 karakter. Secret tidak disimpan di database atau repo.
- Jika secret belum dikonfigurasi, endpoint mengembalikan `503` dan tidak menerima event.
- Header:
  - `X-Forsetti-Timestamp`: Unix timestamp detik UTC.
  - `X-Forsetti-Signature`: `sha256=<hex>`.
- String yang ditandatangani:

```text
provider_code + "\n" + provider_account_id + "\n" + timestamp + "\n" + rawBody
```

- Signature dihitung dengan HMAC-SHA256 dan dibandingkan memakai perbandingan constant-time.
- Timestamp harus berada dalam toleransi 300 detik. Timestamp di luar toleransi ditolak.
- Body maksimum 1 MiB, dikonfigurasi lewat `WEBHOOK_MAX_BYTES`. Body harus JSON object.
- Signature invalid mengembalikan `401`, dicatat sebagai metric dan audit, dan payload tidak disimpan.

### Dedup dan pemrosesan

- Payload webhook disimpan di `provider_events.payload` JSONB. Payload ini immutable dan tidak memakai object storage terpisah karena ukurannya dibatasi 1 MiB. Object storage tetap dipakai untuk file.
- `dedup_key` memakai `provider_event_id` jika ada. Jika tidak ada, hash deterministik `(provider_transaction_id atau provider_event_id atau payload, event_type, occurred_at)`.
- Unique constraint `(provider_account_id, dedup_key)` adalah otoritas dedup.
- Event baru dan outbox event `webhook.received` ditulis dalam satu transaksi database. Handler mengembalikan `202` dengan `event_id`, `status=received`, dan `duplicate=false`.
- Duplikat tidak membuat event atau outbox baru. `delivery_count` dinaikkan dan handler mengembalikan `202` dengan `duplicate=true`.
- Worker menerima routing key, lalu memproses event lewat service yang sama dengan report. Proses berat tidak dijalankan di handler.
- Retry dan DLQ memakai mekanisme queue yang sudah ada. Consumer harus idempotent; event yang sudah `processed` tidak diterapkan ulang.
- Event service dipecah menjadi dua tanggung jawab: **accept** (validasi, dedup, simpan event + outbox) dan **process** (terapkan perubahan transaksi, quarantine, atau tandai processed).

### Provider sync simulasi

- `POST /v1/provider-sync` memakai autentikasi normal dan role analyst/supervisor.
- Request minimal membawa `provider_account_id`. Endpoint menulis outbox `provider.sync.requested` dan mengembalikan `202`.
- Worker menjalankan adapter sintetis deterministik. Tidak ada network call ke provider nyata.
- Event hasil sync memakai ID deterministik dan masuk lewat jalur **accept** yang sama, sehingga sync berulang idempotent.
- Karena sync internal adalah sumber tepercaya, `signature_valid=true` dan raw payload tetap disimpan sebagai event. Ini tidak melewati verifikasi signature untuk request HTTP eksternal.

## Consequences

### Positif

- Webhook duplikat aman dan dapat diukur lewat `delivery_count`.
- Signature mengikat provider code, provider account, timestamp, dan body sehingga replay lintas akun tertahan.
- Payload webhook tidak membebani object storage.
- Provider sync menguji jalur yang sama dengan webhook tanpa mengklaim integrasi resmi.

### Negatif

- Satu secret dipakai untuk semua provider account dengan provider code yang sama.
- Rotasi secret memerlukan perubahan environment dan restart.
- Dedup fallback bergantung pada normalisasi payload.
- Handler tetap harus menyentuh database sebelum merespons.

### Risiko

- Secret bocor. Mitigasi: environment saja, rotation, dan secret scan.
- Clock drift antar-service. Mitigasi: toleransi 300 detik dan timestamp UTC.
- Dua request identik bersamaan. Mitigasi: unique constraint dan `ON CONFLICT`.
- Sync deterministik berubah saat generator berubah. Mitigasi: versioning generator dan fixture.

## Alternatif

- **Tanpa signature**: ditolak karena ING-005 dan D-065.
- **JWT provider**: lebih berat dan tidak menggambarkan skema sintetis.
- **Secret per provider account di database**: lebih fleksibel, tetapi butuh enkripsi, rotasi, dan pengelolaan secret tambahan.
- **Sinkron di handler**: lebih sederhana, tetapi melanggar respons cepat dan retry async.
- **Object storage untuk payload webhook**: memberi raw source terpisah, tetapi menambah orphan risk dan tidak diperlukan untuk payload kecil.

## Referensi

- [Domain E — Webhook](../06-domain-e-ingestion.md)
- [API webhook](../13-api.md)
- [ADR-0004 — Raw storage](0004-minio-raw-storage.md)
- [ADR-0008 — Idempotency dan dedup](0008-idempotency-dedup.md)
