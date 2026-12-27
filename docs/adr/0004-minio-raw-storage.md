# ADR-0004 — MinIO untuk raw source

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent

> Update 2026-12-11: MinIO mengarsipkan repo dan berhenti menerbitkan image Docker. Keputusan S3-compatible tetap; implementasi lokal pindah ke S3Mock. Lihat [ADR-0013](0013-local-object-storage.md).
>
> Update 2026-12-13: payload webhook disimpan di `provider_events.payload` JSONB karena dibatasi 1 MiB; object storage dipakai untuk file. Lihat [ADR-0015](0015-webhook-signature-dedup.md).

## Context

FORSETTI harus menyimpan raw file/payload immutable:

- file provider/bank,
- webhook payload,
- bukti audit/reprocess.

Database bukan tempat ideal untuk file besar.

## Decision

Gunakan **MinIO (S3-compatible)** untuk raw source.

- Simpan checksum, content type, ukuran, sumber.
- Path: `org/{org_id}/{source_type}/{yyyy}/{mm}/{source_id}`.
- Raw tidak diubah; koreksi adalah file baru.
- Retensi 1 tahun (contoh).
- Local: MinIO. Production: **Cloudflare R2** atau S3-compatible, lewat konfigurasi endpoint yang sama.
- Upload besar di production memakai presigned URL ke R2; file kecil bisa lewat API proxy.

## Consequences

### Positif

- S3-compatible, mudah pindah ke cloud.
- Tidak membebani database.
- Bisa streaming.
- Checksum dan retensi jelas.

### Negatif

- Tambahan service.
- Perlu backup/retensi.
- Perlu akses terkontrol.

### Risiko

- Bucket salah konfigurasi.
- File yatim tanpa metadata.
- Biaya storage jika retensi salah.

## Alternatif

- Filesystem lokal: sederhana, kurang portabel.
- Cloud S3: produksi, tetapi dependency.
- Simpan di Postgres: buruk untuk file besar.

## Referensi

- [Architecture](../11-architecture.md)
- [Domain E](../06-domain-e-ingestion.md)
- [ADR-0012 — Deployment profiles](0012-deployment-profiles.md)
