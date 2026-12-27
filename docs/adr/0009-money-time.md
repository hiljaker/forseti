# ADR-0009 — Money dan time representation

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent

## Context

FORSETTI menangani uang dan waktu dari banyak sumber. Floating point dan timezone yang salah bisa merusak rekonsiliasi.

## Decision

### Money

- Simpan `BIGINT` dalam rupiah (minor unit exponent 0 untuk IDR).
- Simpan `currency` ISO 4217 di setiap record.
- Tidak memakai float.
- Pembulatan: half-up (contoh), selisih masuk `rounding_adjustment`.
- Fee dihitung dari gross; VAT dihitung dari fee; PPh dihitung dari basis yang dikonfigurasi (default gross). Semua disimpan sebagai entry terpisah.

### Time

- Simpan `TIMESTAMPTZ` UTC.
- Simpan tanggal efektif lokal (`effective_date`) GMT+7. `local_date` adalah konsep, bukan kolom wajib di semua tabel.
- Cut-off IDR memakai tanggal lokal.
- Simpan `occurred_at` (provider) dan `received_at` (FORSETTI).
- Jangan memakai `created_at` presisi detik sebagai urutan.

## Consequences

### Positif

- Tidak ada error floating point.
- Perhitungan bisa diaudit.
- Timezone cut-off benar.

### Negatif

- Perlu konversi di boundary.
- Perlu disiplin di adapter.
- Currency exponent harus diingat.

### Risiko

- Provider mengirim desimal.
- Timezone provider berbeda.
- Rounding tidak konsisten.

## Alternatif

- DECIMAL/NUMERIC: juga valid, tetapi integer lebih sederhana untuk IDR.
- Float: ditolak.
- UTC saja: cut-off lokal bisa salah.

## Referensi

- [Domain A](../02-domain-a-settlement.md)
- [Data model](../12-data-model.md)
