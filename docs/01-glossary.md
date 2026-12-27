# Glossary — FORSETTI

Satu istilah, satu arti. Dokumen lain merujuk ke sini, bukan mendefinisikan ulang.

## Organisasi dan akun

| Istilah              | Arti                                                                                                                             |
| -------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| **Organization**     | Perusahaan/tenant yang memakai FORSETTI. v1 hanya satu organisasi, tetapi model mendukung banyak.                                 |
| **Provider account** | Akun merchant di satu payment provider. Satu organisasi bisa punya beberapa provider account.                                    |
| **Bank account**     | Rekening merchant yang menerima payout.                                                                                          |
| **Provider**         | Layanan pembayaran yang memproses transaksi, misalnya Alpha atau Beta. FORSETTI memakai istilah generik, bukan nama vendor nyata. |

## Objek pembayaran

| Istilah                  | Arti                                                                                                                                      |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------- |
| **Order reference**      | Nomor pesanan dari sistem merchant. FORSETTI hanya menyimpan referensinya, bukan isi pesanan.                                              |
| **Expected Payment**     | Tagihan yang seharusnya diterima toko. Unit yang dicocokkan pada lapisan payment. Bisa terkait order, invoice, atau payment intent.       |
| **Payment Attempt**      | Satu kali percobaan membayar sebuah Expected Payment. Retry membuat attempt baru. Duplikat tidak.                                         |
| **Provider Transaction** | Catatan finansial dari provider untuk satu pembayaran. Contoh: Charge, Payment, Transaction.                                              |
| **Modification**         | Perubahan setelah pembayaran: capture, refund, cancel, reversal, chargeback. Punya ID provider sendiri.                                   |
| **Provider Event**       | Notifikasi mentah dari provider, misalnya webhook. Banyak event bisa menunjuk ke satu transaksi.                                          |
| **Financial Entry**      | Satu pergerakan uang dalam catatan kanonik FORSETTI: pembayaran masuk, biaya keluar, refund keluar, reserve ditahan, dan seterusnya.       |
| **Allocation**           | Jumlah dari satu Provider Transaction yang dipakai untuk menutup satu Expected Payment. Mendukung pembayaran sebagian dan group matching. |

## Settlement dan payout

| Istilah                           | Arti                                                                                                            |
| --------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| **Settlement**                    | Proses provider mengumpulkan transaksi, memotong biaya/pajak, dan menghitung nilai bersih yang akan dibayarkan. |
| **Settlement batch**              | Pengelompokan transaksi/financial entry untuk settlement. Tidak semua provider punya objek batch.               |
| **Net settlement**                | Nilai setelah pembayaran, refund, chargeback, biaya, pajak, dan adjustment.                                     |
| **Payout**                        | Transfer uang dari provider ke rekening merchant. Payout bukan settlement; payout adalah pengiriman uangnya.    |
| **Payout allocation**             | Proses menghubungkan payout ke transaksi, batch, atau financial entry. Bisa many-to-many.                       |
| **Unallocated payout / suspense** | Payout yang sudah masuk tetapi belum jelas transaksi mana yang ditutup.                                         |
| **Bank statement**                | Dokumen mutasi rekening bank yang diimpor.                                                                      |
| **Bank statement entry**          | Satu baris mutasi bank: tanggal, nominal, arah, referensi.                                                      |
| **Bank credit**                   | Dana yang benar-benar masuk ke rekening merchant.                                                               |
| **Carry-forward**                 | Nilai negatif yang dibawa ke periode/payout berikutnya, bukan dibayar sebagai transfer negatif.                 |

## Biaya, pajak, reserve

| Istilah                 | Arti                                                                                                             |
| ----------------------- | ---------------------------------------------------------------------------------------------------------------- |
| **Fee**                 | Biaya layanan provider.                                                                                          |
| **VAT**                 | Pajak atas biaya layanan. Angka di contoh adalah simulasi, bukan tarif resmi.                                    |
| **PPh**                 | Pajak potong atas penghasilan. Model mendukung sebagai tipe pajak terpisah; simulasi opsional.                   |
| **Gross**               | Nilai sebelum potongan.                                                                                          |
| **Net**                 | Nilai setelah potongan.                                                                                          |
| **Fee timing**          | Kapan biaya dipotong: saat settlement atau saat payout.                                                          |
| **Reserve**             | Uang jaminan yang ditahan provider untuk risiko refund/chargeback. Bukan biaya.                                  |
| **Reserve hold**        | Perpindahan uang dari saldo tersedia ke saldo jaminan.                                                           |
| **Reserve release**     | Perpindahan uang dari saldo jaminan kembali ke saldo tersedia.                                                   |
| **Reserve application** | Penggunaan saldo jaminan untuk menutup chargeback/refund.                                                        |
| **Rolling reserve**     | Reserve dengan persentase per transaksi/periode dan jadwal pelepasan bergulir.                                   |
| **Negative reserve**    | Saldo jaminan yang minus karena application melebihi saldo. Dibawa ke periode berikutnya dan ditandai exception. |

## Matching dan exception

| Istilah                    | Arti                                                                                            |
| -------------------------- | ----------------------------------------------------------------------------------------------- |
| **Matching**               | Proses mencocokkan dua catatan atau lebih.                                                      |
| **Deterministic matching** | Match otomatis karena referensi dan nominal kuat.                                               |
| **Group matching**         | Match satu-ke-banyak atau banyak-ke-satu dengan alokasi.                                        |
| **Candidate matching**     | Kandidat yang ditampilkan untuk review manual; tidak auto-match di v1.                          |
| **Match group**            | Kumpulan record yang dicocokkan.                                                                |
| **Partially matched**      | Sebagian nominal sudah teralokasi, sisanya belum.                                               |
| **Overpaid**               | Total pembayaran melebihi tagihan. Menjadi exception.                                           |
| **Exception**              | Selisih atau kondisi yang membutuhkan keputusan manusia.                                        |
| **Pending**                | Belum waktunya diperiksa; bukan exception.                                                      |
| **Tolerance**              | Batas selisih yang boleh diterima. Bukan alat untuk menghapus kekurangan bayar.                 |
| **Resolution**             | Keputusan analyst/supervisor: match manual, terima variance, refund, write-off, dan sebagainya. |
| **Reconciliation run**     | Satu eksekusi proses rekonsiliasi. Hasilnya versioned dan bisa diperiksa ulang.                 |

## Status

| Istilah                   | Arti                                                                                                 |
| ------------------------- | ---------------------------------------------------------------------------------------------------- |
| **Status mentah**         | Status asli dari provider, disimpan apa adanya.                                                      |
| **Authorization status**  | Status otorisasi: belum perlu, pending, authorized, partially authorized, gagal, batal, kedaluwarsa. |
| **Capture status**        | Status capture: belum, pending, partial, captured, gagal, reversed.                                  |
| **Settlement status**     | Status settlement: belum, pending, settled, reversed.                                                |
| **Reconciliation status** | Status kecocokan: unmatched, partially matched, matched, exception.                                  |
| **Modification status**   | Status perubahan: pending, succeeded, failed, reversed.                                              |

## Data dan ingestion

| Istilah             | Arti                                                                                       |
| ------------------- | ------------------------------------------------------------------------------------------ |
| **Raw source**      | Data mentah yang disimpan immutable: file, baris, payload webhook.                         |
| **Provenance**      | Asal-usul data: dari file/row/webhook/provider reference mana.                             |
| **Report-first**    | Laporan periodik adalah otoritas; webhook hanya pemicu/indikasi awal.                      |
| **Idempotency key** | Kunci request agar request yang sama tidak diproses dua kali. Bukan pengganti external ID. |
| **External ID**     | ID objek dari provider, unik per provider account.                                         |
| **Dedup key**       | Kunci untuk mendeteksi data dobel: event ID, transaction ID, checksum file, row hash.      |
| **Quarantine**      | Data/event yang disimpan tetapi tidak diterapkan karena bertentangan dengan state baru.    |
| **Timezone**        | Simpan UTC + tanggal lokal provider (GMT+7 untuk contoh IDR).                              |
