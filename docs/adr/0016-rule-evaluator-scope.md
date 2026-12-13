# ADR-0016 — Scope rule evaluator dan rule set hash

- Status: accepted
- Date: 2026-12-13
- Deciders: owner, implementation agent
- Related: [ADR-0008](0008-idempotency-dedup.md)

## Context

FST-49 meminta evaluator rule dengan priority, version, conditions, dan tolerance. `matching_rules` sudah versioned dan API config sudah memvalidasi operator, tetapi belum ada evaluator, belum ada hasil rule, dan tabel `reconciliation_runs`/`run_rule_versions` belum dibuat.

FST-49 juga meminta rule set hash. Jika hash dan versi run dipaksakan sekarang, implementasi harus membuat tabel run yang belum dibutuhkan sampai alur rekonsiliasi ada. Scope perlu dipisahkan antara evaluator murni dan orkestrasi run.

## Decision

### Evaluator murni

- Evaluator ditempatkan di `internal/matching` dan tidak menulis database.
- Input: daftar rule aktif yang sudah diurutkan, plus context `map[string]any` yang dibangun caller. Output: hasil rule yang cocok, atau tidak ada match.
- Semua kondisi dalam satu rule bersifat **AND**.
- Operator yang didukung sama dengan validasi config: `eq`, `neq`, `in`, `contains`, `starts_with`, `gte`, `lte`, `abs_diff_lte`.
- Rule dievaluasi berdasarkan `priority` menaik. Rule pertama yang cocok menang; rule berikutnya tidak dievaluasi. Partial unique index `(organization_id, layer, priority)` menjaga agar tidak ada dua rule aktif dengan priority sama.
- `match_type` hanya menentukan bentuk hasil (`exact`, `group`, `candidate`), bukan auto-match. Candidate tetap masuk review manual.
- `tolerance_minor` hanya berlaku untuk perbandingan nominal. Jika context membawa `amount_diff_minor`, evaluator menolak match saat selisih melebihi tolerance. Tolerance tidak mengubah perbandingan string/reference.
- Rule yang malformed saat evaluasi menghasilkan error, bukan match diam-diam. Validasi config tetap gate utama.
- Evidence hasil minimal memuat `rule_id`, `rule_version`, `priority`, `match_type`, kondisi yang dievaluasi, nilai aktual, dan selisih nominal jika ada.

### Rule set hash

- Helper `RuleSetHash` menghitung SHA-256 dari representasi kanonik rule aktif: `rule_id`, `version`, `layer`, `priority`, `match_type`, `tolerance_minor`, dan `conditions` yang sudah dinormalisasi. Urutan berdasarkan `priority` lalu `rule_id`.
- Hash belum dipersist ke `reconciliation_runs` di FST-49 karena tabel run belum ada. Helper dan test disiapkan agar Sprint 6 tinggal menyimpan hash saat run dibuat.
- `run_rule_versions` ditunda ke Sprint 6 bersama `reconciliation_runs`. FST-49 tidak membuat tabel run.
- `rule_id` dan `rule_version` sudah tersedia di hasil alokasi/candidate; evaluator mengembalikannya untuk disalin caller.

### Non-retroaktif

- Perubahan conditions, priority, tolerance, atau match type membuat versi baru dan menonaktifkan versi lama. Hasil lama tidak diubah.
- Run baru memakai set rule aktif saat run dimulai.
- FST-49 tidak melakukan recompute hasil historis.

### Di luar scope FST-49

- Orkestrasi reconciliation run.
- Persistensi run, input snapshot, dan `run_rule_versions`.
- Auto-match candidate.
- UI konfigurasi rule.
- Perhitungan settlement atau alokasi nominal.

## Consequences

### Positif

- Evaluator dapat diuji tanpa database dan tanpa queue.
- Prioritas dan konflik deterministik.
- Rule set hash siap dipakai saat run table dibuat.
- Scope FST-49 tidak menyeret desain run yang belum final.

### Negatif

- Hasil evaluator belum bisa direkonstruksi dari database sampai Sprint 6.
- `tolerance_minor` bergantung pada caller yang menyediakan `amount_diff_minor`.
- First-match-wins berarti rule yang lebih rendah tidak memberi evidence pembanding.

### Risiko

- Context field tidak konsisten antar-layer. Mitigasi: test per-layer dan dokumentasi field.
- Rule aktif berubah saat evaluasi. Mitigasi: caller mengambil snapshot rule dalam satu transaksi/read.
- Hash berubah karena normalisasi conditions. Mitigasi: canonical JSON dan test fixture.

## Alternatif

- **Membuat run table sekarang**: memenuhi persistensi lebih awal, tetapi menambah scope yang belum punya konsumen.
- **Evaluasi semua rule lalu pilih skor tertinggi**: lebih fleksibel, tetapi tidak sesuai prioritas eksplisit dan lebih sulit dijelaskan.
- **Menyimpan rule version di setiap evaluator call**: perlu DB write di jalur baca; caller yang menyimpan hasil lebih tepat.
- **Tolerance diabaikan**: melanggar perilaku matching yang sudah ditetapkan.

## Referensi

- [Domain B — Matching rule](../03-domain-b-payment.md)
- [Data model — matching_rules](../12-data-model.md#matching_rules)
- [SRS MAT-009](../10-srs.md)
- [API rules](../13-api.md)
