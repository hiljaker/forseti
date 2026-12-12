# ADR-0013 — Local object storage memakai S3Mock

- Status: accepted
- Date: 2026-12-11
- Deciders: owner, implementation agent
- Refines: [ADR-0004](0004-minio-raw-storage.md)
- Related: [ADR-0012](0012-deployment-profiles.md)

## Context

ADR-0004 menetapkan object storage S3-compatible, dengan MinIO untuk local dan Cloudflare R2 untuk production.

Pada 2026 kondisi berubah:

- repo `minio/minio` diarsipkan pada 25 April 2026;
- image Docker resmi `minio/minio` dan `minio/mc` tidak lagi tersedia di Docker Hub;
- Quay meminta autentikasi, dan GHCR tidak menyediakan image resmi.

Akibatnya `docker compose up` gagal sebelum API berjalan. Production tidak terpengaruh karena memakai R2.

## Decision

- Local dev memakai **S3Mock** (`adobe/s3mock`): satu service, bucket dibuat lewat environment, tanpa init container.
- Production tetap **Cloudflare R2**.
- Kontrak aplikasi tetap S3-compatible; `minio-go` tidak berubah.
- S3Mock bukan pengganti jangka panjang untuk kebutuhan object store nyata. Jika nanti butuh validasi presigned, multipart realistis, atau persistence, evaluasi `versity/versitygw` atau R2 langsung.

## Consequences

### Positif

- Tidak ada dependensi pada proyek/image yang sudah diarsipkan.
- Satu service, tanpa container init.
- Operasi yang dipakai sekarang (`HeadBucket`, put/get, multipart) didukung.

### Negatif

- S3Mock adalah mock; presigned URL diterima tanpa validasi signature/expiry.
- Tidak ada console UI.
- Data ephemeral secara default.
- Perbedaan perilaku dengan R2 bisa menyembunyikan bug sampai staging.

### Risiko

- Presigned URL rusak lolos di lokal. Mitigasi: uji ke R2 sebelum rilis.
- Data lokal hilang saat restart. Mitigasi: re-seed atau aktifkan volume persistence.
- S3Mock berhenti dirawat. Mitigasi: evaluasi versitygw/R2 saat kebutuhan meningkat.

## Alternatif

- `elestio/minio`: image MinIO beku dengan console, tetapi pihak ketiga dan tidak diperbarui.
- `versity/versitygw`: S3 nyata dan maintained, tetapi butuh init bucket dan konfigurasi backend.
- `localstack`: emulator AWS, lebih berat.
- R2 langsung untuk lokal: parity production, tetapi butuh network dan berisiko mencampur data.

## Referensi

- [ADR-0004 — MinIO raw storage](0004-minio-raw-storage.md)
- [Architecture](../11-architecture.md)
- [Runbook](../16-runbook.md)
