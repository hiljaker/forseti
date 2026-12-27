---
name: FORSETTI Dashboard
description: Sistem visual Operate untuk rekonsiliasi tiga lapis yang editorial, tegas, dan mudah dipindai.
colors:
  surface-0: "#F2F1EC"
  surface-1: "#FFFFFF"
  surface-2: "#EAE8E0"
  surface-3: "#DCD9CE"
  ink: "#121512"
  ink-soft: "#2A2E29"
  ink-muted: "#5A615A"
  ink-faint: "#8C928B"
  line: "#DCD9CF"
  line-strong: "#B9B7AC"
  dark-raised: "#1E231E"
  dark-line: "#343A33"
  on-dark: "#F7F5ED"
  on-dark-muted: "#A6ADA5"
  accent: "#1D3CC9"
  accent-hover: "#152DA3"
  accent-soft: "#E9EDFC"
  accent-on-dark: "#A9B8FF"
  tie-accent: "#177A55"
  tie-deep: "#0F5C3E"
  tie-soft: "#E8F4EE"
  success-on-dark: "#7AD9AE"
  danger: "#B42318"
  danger-soft: "#FBEAE8"
  danger-on-dark: "#FF9B8C"
  warning: "#976000"
  warning-soft: "#FBF0DD"
  info: "#59636E"
typography:
  display:
    fontFamily: "Host Grotesk, Helvetica Neue, Arial, sans-serif"
    fontSize: "3rem"
    fontWeight: 600
    lineHeight: 1.02
    letterSpacing: "-0.04em"
  headline:
    fontFamily: "Host Grotesk, Helvetica Neue, Arial, sans-serif"
    fontSize: "2.375rem"
    fontWeight: 600
    lineHeight: 1.1
    letterSpacing: "-0.03em"
  title:
    fontFamily: "Host Grotesk, Helvetica Neue, Arial, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 600
    lineHeight: 1.25
    letterSpacing: "-0.015em"
  body:
    fontFamily: "Host Grotesk, Helvetica Neue, Arial, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.55
    letterSpacing: "0em"
  body-dense:
    fontFamily: "Host Grotesk, Helvetica Neue, Arial, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.5
    letterSpacing: "0em"
  caption:
    fontFamily: "Host Grotesk, Helvetica Neue, Arial, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.4
    letterSpacing: "0em"
  label:
    fontFamily: "Host Grotesk, Helvetica Neue, Arial, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 600
    lineHeight: 1.3
    letterSpacing: "0em"
  data:
    fontFamily: "Geist Mono, SFMono-Regular, Consolas, monospace"
    fontSize: "0.9375rem"
    fontWeight: 500
    lineHeight: 1.4
    letterSpacing: "0em"
  metric:
    fontFamily: "Geist Mono, SFMono-Regular, Consolas, monospace"
    fontSize: "1.5rem"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  ratio:
    fontFamily: "Host Grotesk, Helvetica Neue, Arial, sans-serif"
    fontSize: "5rem"
    fontWeight: 600
    lineHeight: 0.95
    letterSpacing: "-0.05em"
rounded:
  small: "2px"
  control: "4px"
  panel: "8px"
  pill: "999px"
spacing:
  1: "4px"
  2: "8px"
  3: "12px"
  4: "16px"
  5: "20px"
  6: "24px"
  8: "32px"
  10: "40px"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.on-dark}"
    rounded: "{rounded.control}"
    padding: "9px 16px"
    height: "36px"
  button-secondary:
    backgroundColor: "{colors.surface-1}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "9px 16px"
    height: "36px"
  input:
    backgroundColor: "{colors.surface-1}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "9px 12px"
    height: "38px"
  panel:
    backgroundColor: "{colors.surface-1}"
    textColor: "{colors.ink}"
    rounded: "{rounded.panel}"
    padding: "24px"
  panel-ink:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.on-dark}"
    rounded: "{rounded.panel}"
    padding: "28px"
  table-header:
    backgroundColor: "{colors.surface-0}"
    textColor: "{colors.ink-muted}"
    padding: "10px 14px"
---

# Design System: FORSETTI Dashboard

## Overview

**Creative North Star: "The Clearing Sheet"**

FORSETTI adalah lembar kliring hidup untuk tim finance: bidang chalk yang tenang, kertas kerja putih, masthead ink-hitam di atas, dan satu tinta cobalt untuk semua yang bisa diklik. Warna hanya muncul untuk tiga hal: aksi (cobalt), kecocokan (emerald), dan exception (merah/amber). Tidak ada gradient, glow, glassmorphism, atau bayangan pada panel yang diam.

Tanda mereknya adalah **tiga garis yang bertemu ke satu tepi**: tiga lapis (payment, settlement, bank) yang bermuara pada satu posisi. Tanda ini muncul di masthead, login, dan ikon aplikasi. Momen yang diingat setelah satu viewport adalah **papan posisi ink** di atas dashboard: match rate besar di kiri, bar pembagian expected di kanan, dan lima sel angka utama yang menyatu di bawahnya seperti buku besar.

Arah ini menggantikan "The Exact Instrument" sepenuhnya: bukan lagi panel putih bulat dengan aksen olive, melainkan sistem editorial-operasional dengan sudut tajam, tipografi lebih besar, navigasi atas, dan formula warna ink + cobalt + emerald.

**Key Characteristics:**

- Chalk `#F2F1EC` sebagai canvas, putih untuk panel kerja, ink-hitam untuk masthead dan papan posisi.
- Satu aksen interaktif cobalt `#1D3CC9`; emerald `#177A55` hanya untuk cocok/terverifikasi.
- Host Grotesk untuk seluruh UI (base 16px) dan Geist Mono untuk angka, nominal, ID, kode, dan timestamp.
- Radius panel 8px, kontrol 4px, kecil 2px; border 1px; bayangan hanya untuk overlay (menu, dialog, drawer).
- Label sentence case, tanpa eyebrow/uppercase tracking; angka tabular; nominal rata kanan.
- Semua state (loading, empty, error, forbidden, sibuk) tampil dalam bahasa visual yang sama.

## Colors

### Primary
- **Ink** (`ink`): masthead, papan posisi, teks utama, tombol outline; satu-satunya warna gelap besar di surface terang.
- **Cobalt** (`accent`): tombol primary, link, tab aktif, focus ring, indikator progress. Hover memakai `accentHover`.

### Secondary
- **Emerald** (`tieAccent` / `tieDeep`): state matched/verified, bar rasio match, titik status sukses. Di atas ink memakai `successOnDark` untuk kontras.
- **Cobalt on dark** (`accentOnDark`): underline nav aktif di masthead dan ikon nav aktif di drawer.
- **Soft tints** (`accentSoft`, `tieSoft`): latar terpilih atau penanda state yang butuh bidang, tidak untuk panel besar.

### Neutral
- **Surface 0** (`surface0`): canvas chalk dan latar header tabel.
- **Surface 1** (`surface1`): panel, tabel, input, dialog.
- **Surface 2** (`surface2`): hover baris/ikon, isian tenang, skeleton ringan.
- **Surface 3** (`surface3`): skeleton, track progress, state disabled.
- **Ink Muted** (`inkMuted`): teks sekunder, caption, label tabel, helper; semua teks bermakna minimal warna ini.
- **Ink Faint** (`inkFaint`): hanya ikon dekoratif atau teks disabled.
- **Line** (`line`) / **Line Strong** (`lineStrong`): hairline panel/divider dan border kontrol.
- **On-dark Muted** (`onDarkMuted`): teks sekunder di atas ink; **Dark Raised** dan **Dark Line** untuk permukaan/divider di dalam ink.

### Tertiary (state)
- **Danger** (`danger` / `dangerSoft`): exception kritikal, SLA terlambat, error, aksi destruktif. Di atas ink pakai `dangerOnDark`.
- **Warning** (`warning` / `warningSoft`): severity high, approval menunggu, bank awaiting.
- **Info** (`info`): state informatif netral, tanpa biru muda.

**The Neutral Ground Rule.** Minimal 90% layar adalah neutral chalk/putih/ink. Warna hanya untuk aksi, state, data, dan seleksi; tidak ada gradient, glow, atau color wash.

**The One Interactive Ink Rule.** Cobalt hanya untuk elemen yang bisa diklik/difokuskan atau progress (tombol primary, link, tab aktif, focus ring). Jangan memakai cobalt sebagai dekorasi atau latar panel besar.

**The Meaning-Only Rule.** Merah, amber, dan emerald hanya muncul saat membawa arti state. Jangan memakai warna untuk emphasis dekoratif.

## Typography

**Display / Body Font:** Host Grotesk (fallback Helvetica Neue, Arial, sans-serif)
**Data / Mono Font:** Geist Mono (fallback SFMono-Regular, Consolas, monospace)

Keduanya di-host lewat `next/font` (`--font-host-grotesk`, `--font-geist-mono`). Skala dasar 16px; label sekunder minimal 14px; caption 14px; teks tabel 15px.

### Hierarchy
- **Display** (600, `display`): headline login; maksimal dua baris di desktop.
- **Headline** (600, `headline`): judul halaman (`h2`), misalnya "Ringkasan operasional", "Queue exception", "Periods".
- **Title** (600, `title`): judul panel dan seksi (`h3`), misalnya "Perlu perhatian", "Run terakhir", "Payment".
- **Body** (400, `body` 1rem / `body-dense` 0.9375rem): paragraf penjelas, isi form, sel tabel. Teks panjang dibatasi 65–75ch.
- **Caption** (400, `caption`, 0.875rem): catatan, tanggal sekunder, helper.
- **Label** (600, `label`, 0.875rem): label metrik, header tabel, label field. Sentence case, tanpa uppercase tracking.
- **Data** (500, `data`, tabular): nominal, ID, kode alasan, tanggal/waktu, hash, payload JSON. Nominal selalu rata kanan.
- **Metric** (600, `metric`, tabular): nilai utama pada metric strip dan fakta ringkasan.
- **Ratio** (600, `ratio` 5rem, tabular): angka match rate besar di papan posisi ink.

### Named Rules
**The Mono-for-Measure Rule.** Geist Mono hanya untuk angka, nominal, ID, kode, tanggal/waktu, hash, JSON, dan data terukur. Jangan memakai mono untuk body copy, judul, atau label tombol.

**The No-Kicker Rule.** Tidak ada eyebrow, kicker, atau label uppercase kecil di atas judul. Judul langsung memulai hierarki.

**The Tabular Rule.** Semua angka finansial, persentase, jumlah, dan tanggal di kolom/tabel memakai numeral tabular dan perataan konsisten. Nominal rata kanan; teks rata kiri.

## Layout

### Shell
- **Masthead (semua ukuran):** bar ink-hitam 64px, sticky, tanpa shadow; max-width konten 1440px. Kiri: menu mobile + wordmark FORSETTI dengan brand mark tiga garis. Tengah (≥1200px): 9 tautan navigasi putih redup; item aktif putih penuh dengan underline 2px `accentOnDark`. Kanan: organisasi + slug + GMT+7 dan tombol user (avatar inisial, nama, role) yang tersembunyi sebagian di layar sempit.
- **Konten:** max-width 1440px, padding horizontal 16px (mobile), 24px (sm), 32px (lg); padding vertikal 20–32px.
- **Drawer mobile:** panel ink 296px dari kiri, brand + tombol tutup, nav 46px touch target dengan ikon, item aktif memakai `darkRaised` dan ikon `accentOnDark`; footer konteks organisasi.
- **Skip link:** "Lewati ke konten utama" muncul saat difokus dengan border cobalt dan latar putih.
- **Tidak ada rail kiri.** Navigasi utama pindah ke atas agar tabel lebar mendapat ruang penuh.

### Page Patterns
- **Header halaman:** `h2` + satu kalimat penjelas (maks 65ch) + aksi utama di kanan. Tanpa eyebrow. Aksi utama memakai tombol cobalt; aksi sekunder outlined hairline.
- **Dashboard:** header → **papan posisi ink** (ratio besar + bar pembagian expected + lima sel angka utama) → panel tiga lapis full-width → grid "Perlu perhatian" dan "Run terakhir" → "Exception terbaru" → "Ingestion terbaru".
- **List pages** (Exceptions, Approvals, Ingestion, Runs, Periods, Audit): header → filter bar dalam panel putih → tabel/daftar dalam panel putih → footer jumlah data dan pagination.
- **Detail pages** (Exception detail, Import detail, Run summary): tautan kembali → judul + status + nominal → fact strip putih → panel konten. Dua kolom hanya bila panel samping benar-benar independen; di mobile satu kolom.
- **Reports:** header + aksi export → tab seksi → filter bar → ringkasan angka/panel → tabel/chart per seksi.
- **Settings:** header → tab seksi → panel form per grup; aksi simpan di akhir form; aksi sensitif memakai dialog konfirmasi.
- **Login:** pita ink lebar di atas dengan brand mark, headline "Setiap angka punya sumber.", dan satu paragraf; kartu form putih menumpang di tepi bawah pita (overlap negatif), sementara daftar tiga lapis mengisi kolom kiri di atas chalk. Di mobile, kartu form tampil lebih dulu, daftar lapis di bawahnya.
- **Error / 404:** panel putih terpusat di atas chalk, brand lockup, judul jelas, penjelasan pemulihan, aksi "Coba lagi" / "Kembali ke dashboard".

### Responsive
- **Breakpoint:** xs < 600px, sm 600–899px, md 900–1199px, lg ≥ 1200px, xl ≥ 1536px.
- **Papan posisi:** dua kolom di desktop (rasio | pembagian expected), bertumpuk dengan divider horizontal di mobile; lima sel angka menjadi 2 kolom + sel terakhir full-width di bawah md.
- **Panel tiga lapis:** 3 kolom di desktop; 1 kolom bertumpuk dengan divider horizontal di bawah md.
- **Grid dua kolom** (attention/runs, detail/side): turun menjadi satu kolom di bawah lg.
- **Tabel:** scroll horizontal di layar sempit; jangan menyembunyikan kolom data. Aksi baris selalu terlihat, bukan hover-only.
- **Form/filter:** grid 2–6 kolom di desktop, 2 kolom di tablet, 1 kolom di mobile; tombol aksi full-width di mobile bila barisnya sempit.
- **Touch:** target minimal 44×44px untuk tombol/tautan/ikon pada mobile; dialog memakai lebar `calc(100% - 32px)` dan padding 20px.

### Surface Map
- **Login (`/login`):** slug organisasi, email, password; error 401/429 spesifik; fokus keyboard jelas.
- **Shell (`(app)`):** masthead + drawer + menu user + logout; role hanya menampilkan navigasi yang diizinkan.
- **Dashboard (`/dashboard`):** papan posisi, tiga lapis, aging, run, exception terbaru, ingestion terbaru, state error/skeleton per seksi.
- **Queue exception (`/exceptions`):** filter layer/severity/status/tipe/assignee/sort di URL, cursor pagination, empty state dengan reset filter.
- **Detail exception (`/exceptions/[id]`):** ringkasan fakta, tiga sumber (Merchant/Provider/Bank), assign, form resolusi/approval, reopen, evidence history; state read-only untuk role terbatas.
- **Approvals (`/approvals`):** filter entity/status, kartu approval dengan payload JSON, catatan keputusan, approve/reject.
- **Ingestion (`/ingestion`):** upload CSV/XLSX, filter status/source, tabel import, detail import + error rows, polling status in-progress.
- **Runs (`/runs`):** buat run (payment/settlement/bank), filter status/layer, tabel run, ringkasan run, rerun.
- **Periods (`/periods`):** buat periode, filter status, tabel periode, dialog tutup periode dan minta reopen dengan gate/approval.
- **Reports (`/reports`):** tab summary/settlement variance/bank status/exception aging, filter periode/provider/layer, export, chart dan tabel.
- **Audit (`/audit`):** filter entity/actor/action/tanggal, tabel audit immutable, cursor pagination.
- **Settings (`/settings`):** tab provider & bank, fee & reserve, rules & windows, API keys, organisasi; form per grup dengan izin role.
- **Error/404 (`/error`, `/not-found`):** halaman gagal muat dan halaman tidak ditemukan.

**The One Surface Rule.** Panel putih berada langsung di atas chalk; jangan menumpuk kartu di dalam kartu. Pemisahan di dalam panel memakai hairline divider atau subjudul.

**The No-Side-Stripe Rule.** Jangan pernah menaruh bar berwarna di satu sisi rounded box sebagai penanda state. Pakai titik status, label, border penuh, atau latar tint lembut.

## Elevation & Depth

Sistem ini datar saat diam. Kedalaman datang dari kontras permukaan (chalk vs putih vs ink) dan border hairline 1px. Tidak ada shadow pada panel, tabel, tombol, atau input. Satu-satunya bayangan adalah lift overlay: `0 12px 32px rgba(18, 21, 18, 0.12)` untuk menu dan `0 24px 64px rgba(18, 21, 18, 0.18)` untuk dialog. Backdrop dialog `rgba(18, 21, 18, 0.50)` tanpa blur.

**The Hairline Rule.** Di permukaan terang, kedalaman = hairline + kontras permukaan. Jangan menambah border dan shadow sekaligus pada elemen yang sama.

**The Overlay-Only Lift Rule.** Shadow hanya untuk elemen yang benar-benar mengambang di atas konten (menu, dialog, drawer).

## Shapes

Panel `8px`, kontrol `4px`, badge kecil `2px`; lingkaran penuh hanya untuk avatar dan titik status. Tombol dan input tidak berbentuk pill. Border selalu 1px dan penuh; tidak ada sudut terpotong, decorative clip-path, atau garis aksen satu sisi.

Focus ring adalah outline 2px solid `accent` dengan offset 2px di surface terang; di atas ink memakai `onDark`. Focus ring tidak boleh dihapus atau dikalahkan shadow.

**The Shape Hierarchy Rule.** Radius mencerminkan skala: panel lebih bulat daripada kontrol, kontrol lebih bulat daripada badge.

**The Visible Focus Rule.** Setiap elemen interaktif yang dapat dicapai keyboard harus menampilkan focus ring 2px dengan offset.

## Components

### Page Header
- **Struktur:** judul `h2`, satu kalimat penjelas `ink-muted`, dan area aksi di kanan. Di mobile, aksi turun ke bawah judul.
- **Aturan:** tanpa eyebrow/kicker; jarak bawah 24px sebelum konten.

### Buttons & Links
- **Shape:** radius 4px, tinggi minimal 36px di desktop (44px di mobile), padding horizontal 16px, `text-transform: none`.
- **Primary:** latar `accent`, teks putih; hover `accentHover`; disabled `surface3` dengan teks `inkMuted`.
- **Secondary:** latar `surface1`, border 1px `lineStrong`, teks `ink`; hover border `ink` + latar `surface2`.
- **Text/Ghost:** tanpa border/latar, teks `ink`; hover `surface2`.
- **Destructive:** outlined `danger` untuk reject/reopen; aksi destruktif yang perlu penekanan boleh contained `danger`.
- **Loading:** tombol menampilkan spinner kecil dan mempertahankan lebar; label busy tetap deskriptif ("Memeriksa kredensial...", "Menyimpan...").
- **Icon button:** 36×36px (44×44px mobile), radius 4px, hover `surface2`.
- **Links:** tautan tabel memakai `.link-accent` (cobalt, underline tipis yang menguat saat hover); di atas ink memakai `.link-on-dark` (putih).

### Inputs, Selects & Forms
- **Shape:** radius 4px, tinggi 38–40px di desktop (44px di mobile), latar `surface1`, border 1px `lineStrong`.
- **Focus:** border 2px `accent`, label `accent`.
- **Label & helper:** label 15px `inkMuted`; helper/error 14px; error memakai `danger` dan pesan yang menyebut masalah + pemulihan.
- **Select/Menu:** menu radius 6px, border `line`, shadow overlay menu; item 40px (44px mobile), hover `surface2`.
- **Form layout:** grid 2 kolom di desktop, 1 kolom di mobile; jarak antar-field 16px; grup field dalam panel putih; tombol submit di akhir.

### Panels & The Position Board
- **Panel putih:** radius 8px, latar `surface1`, border 1px `line`, padding 20–28px. Tanpa shadow.
- **Papan posisi (signature):** latar `ink`, teks `onDark`, radius 8px, padding 28px; dua kolom (rasio | pembagian expected). Kiri memuat judul "Posisi rekonsiliasi", link "Lihat laporan", angka ratio besar, dan penjelasan denominator. Kanan memuat bar pembagian (track `darkLine`, isi `successOnDark`), dua share stat (cocok/belum), dan kalimat exception terbuka. Di bawahnya menyatu **lima sel angka utama** (Expected, Matched, Pending, Exception, Bank awaiting) dengan divider `darkLine`; nilai exception memakai `dangerOnDark`.
- **Panel tiga lapis:** satu panel putih berisi tiga blok (Payment, Settlement, Bank), dipisahkan hairline vertikal di desktop dan horizontal di mobile; header tiap blok memuat judul + status dot; baris metrik label kiri dan nominal mono kanan; bar rasio match di blok Payment; tautan footer selalu di dasar blok.
- **Nested content:** jangan membuat panel di dalam panel; gunakan divider, subjudul, atau latar `surface0` untuk blok kode/JSON.

### Data Table
- **Container:** panel putih radius 8px, border `line`, overflow horizontal; header latar `surface0`; header label 14px sentence case `inkMuted` dengan sort label yang jelas.
- **Rows:** padding 11px vertikal (dense 9px) / 14px horizontal; hairline bawah `line`; hover `surface0`; tanpa zebra.
- **Cells:** teks 15px; nominal rata kanan memakai `data` mono; ID/kode/timestamp memakai mono; status memakai `StatusDot`; aksi baris selalu terlihat.
- **Empty/loading/error:** skeleton mengikuti kolom tabel; empty state menjelaskan penyebab (filter aktif vs belum ada data) dan memberi aksi reset; error state dengan tombol "Coba lagi".
- **Pagination:** footer hairline dengan teks jumlah data di kiri dan tombol Sebelumnya/Berikutnya di kanan; state disabled jelas.

### Filter Bar
- **Struktur:** panel putih dengan grid field responsif: input teks, select, sort, lalu tombol "Terapkan" (primary) dan "Reset" (text).
- **Perilaku:** filter yang diterapkan tercermin di URL; draft tidak mengubah data sampai Terapkan; label dan placeholder spesifik.

### Status & Alerts
- **StatusDot:** titik 7px + label 14px; tone netral `inkFaint`, sukses emerald, warning `warning`, danger `danger`, info `info`. Jangan mengandalkan warna saja; label selalu ada.
- **Alerts/notice:** panel radius 4px dengan border 1px tone, latar `dangerSoft`, `warningSoft`, `surface2`, atau `tieSoft`; ikon kecil + teks; tombol pemulihan bila relevan.
- **Forbidden notice:** panel putih dengan pesan role yang jelas, tanpa menyembunyikan alasan.

### Tabs, Dialog & Menu
- **Tabs:** garis bawah hairline, indikator 2px `accent`, label tab 15px `inkMuted`; tab aktif `ink` semibold. Scrollable di mobile.
- **Dialog:** radius 10px, border `line`, shadow overlay, title 22px, body `inkMuted`, aksi kanan bawah. Dipakai hanya untuk tugas yang butuh fokus terlindungi: konfirmasi tutup periode, reopen, hapus/rotasi API key, atau konfirmasi destruktif lain.
- **Menu:** radius 6px, border `line`, shadow overlay; item 40–44px; item user menampilkan nama, email, organisasi, role.

### Navigation
- **Masthead:** wordmark "FORSETTI" Host Grotesk 700 20px, tracking -0.045em, dengan brand mark tiga garis 22px. Tautan nav 15px; item aktif putih + underline 2px `accentOnDark`; item non-aktif putih 70%.
- **Konteks organisasi:** di masthead (≥lg) tampil sebagai teks "Organisasi nus · GMT+7" dengan divider kanan; di drawer tampil sebagai blok footer.
- **User menu:** tombol avatar 30px lingkaran outline + nama/role (≥lg) + chevron; menu menampilkan info user dan aksi Keluar.
- **Drawer:** permukaan ink yang sama; focus trap dan Escape berfungsi.

### Signature: Brand Mark & Position Bar
- **Brand mark:** tiga bar horizontal yang bertemu di tepi kanan, disusun bertingkat (svg 28×24), diwarisi dari `currentColor`; muncul di masthead, login, error/404, dan ikon aplikasi.
- **Progress pencocokan:** di papan posisi memakai track `darkLine` dan isi `successOnDark`, tinggi 10px, `role="progressbar"` dengan `aria-valuenow`; animasi mengisi sekali dari 0 ke nilai saat mount (240ms), langsung tampil penuh bila `prefers-reduced-motion: reduce`.
- **Angka match rate** memakai `ratio` dengan `font-variant-numeric: tabular-nums`; tidak dibungkus kartu lain.

### Charts & Mini Bars
- Horizontal bar chart accessible: label kiri, track netral, isi memakai emerald untuk sukses/completed, `warning` untuk completed_with_errors, `danger` untuk failed, `info`/netral untuk state lain; nilai mono di kanan; `role="img"` + `aria-label` per bar.
- Tidak ada sparkline dekoratif, progress ring, atau chart tanpa data nyata.

### Feedback States
- **Loading:** skeleton sesuai bentuk konten (papan posisi gelap memakai skeleton terang transparan), progress bar tipis 3px untuk refetch; tombol busy mempertahankan label.
- **Empty:** pesan singkat yang menjelaskan apa yang belum ada dan langkah berikutnya; aksi reset/upload/buat bila relevan.
- **Error:** `QueryErrorNotice` panel putih dengan pesan spesifik + tombol "Coba lagi"; error validasi inline di field; form-level alert di atas tombol submit.
- **Forbidden:** `ForbiddenNotice` menjelaskan role yang dibutuhkan tanpa jargon.
- **Read-only:** alert info untuk admin pada detail exception.

### Motion
- Durasi 140ms untuk hover/focus/state kecil, 220ms untuk buka/tutup overlay dan progress fill, easing `cubic-bezier(0.2, 0, 0, 1)`.
- Satu authored moment: pengisian bar posisi di papan gelap saat dashboard tampil; tidak ada entrance berulang di setiap seksi, tidak ada page transition, tidak ada parallax/glow.
- Hormati `prefers-reduced-motion: reduce`: matikan transisi progress/animation.

### Voice & Copy
- Bahasa Indonesia yang datar dan spesifik; istilah domain (payment, settlement, bank, exception, approval, period, run, ingestion) tetap dipakai konsisten.
- Judul dan label sentence case; tidak ada slogan berlebih atau eyebrow.
- Tombol menyebut aksi + objek ("Buka exception", "Tutup periode", "Kirim resolusi"), bukan "Submit"/"OK".
- Keadaan kosong/error menyebut penyebab dan langkah berikutnya; angka dan istilah tidak dikarang.
- Headline login: "Setiap angka punya sumber." Subcopy: "Cocokkan payment, settlement, dan mutasi bank. Telusuri selisih sampai buktinya, lalu putuskan resolusi dan tutup periode."

## Do's and Don'ts

### Do:
- **Do** mulai setiap halaman dengan judul dan satu kalimat penjelas yang spesifik; aksi utama di kanan sebagai tombol cobalt.
- **Do** gunakan panel putih di atas chalk dengan border 1px `line`; pakai divider hairline di dalam panel, bukan panel bersarang.
- **Do** gunakan `inkMuted` untuk teks sekunder dan label tabel; `inkFaint` hanya untuk ikon dekoratif atau disabled.
- **Do** pakai Geist Mono untuk nominal, persentase, ID, kode, timestamp, dan payload JSON; nominal rata kanan dan tabular.
- **Do** pakai cobalt hanya untuk aksi/link/state terpilih/progress, dan emerald hanya untuk matched/verified.
- **Do** tampilkan state loading (skeleton), empty (penyebab + aksi), error (pesan + Coba lagi), forbidden, dan read-only di semua alur.
- **Do** pertahankan label, URL/filter, RBAC, kontrak API, dan semantics/aria yang sudah diuji; jangan mengubah perilaku produk saat mengganti visual.
- **Do** pastikan tabel dapat di-scroll horizontal di mobile, aksi baris selalu terlihat, dan target sentuh minimal 44px.
- **Do** pakai focus ring 2px cobalt (atau onDark di ink) dengan offset 2px; hormati reduced motion.

### Don't:
- **Don't** memakai gradient, glow, glassmorphism, backdrop blur, noise texture, atau shadow di panel/tombol/input yang diam.
- **Don't** memakai cobalt sebagai dekorasi atau latar panel besar; jangan memakai emerald untuk hal yang belum cocok.
- **Don't** memakai bar berwarna di satu sisi rounded box, zebra stripe, atau border + shadow sekaligus pada elemen yang sama.
- **Don't** menaruh eyebrow/kicker di atas judul halaman, nomor seksi dekoratif, atau label uppercase yang hanya mengulang judul.
- **Don't** memakai pill untuk semua elemen; radius mengikuti hierarki (panel 8px, kontrol 4px, badge 2px).
- **Don't** membuat kartu di dalam kartu, KPI card mengambang dengan shadow, atau template admin biru.
- **Don't** memakai font selain Host Grotesk dan Geist Mono; jangan kembali ke Manrope, Azeret Mono, Roboto, atau default MUI blue.
- **Don't** mengarang angka, klaim, atau data demo; semua angka berasal dari API dan format yang sudah ada.
- **Don't** menghapus atau mengganti label/role/aria yang dipakai test atau pengguna tanpa alasan perilaku yang jelas.
