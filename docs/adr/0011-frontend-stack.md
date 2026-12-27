# ADR-0011 — Frontend stack

- Status: accepted
- Date: 2026-12-07
- Deciders: owner, implementation agent
- Refines: [ADR-0005](0005-nextjs-dashboard.md)

## Context

Dashboard FORSETTI adalah surface **Operate**: pengguna menyelesaikan tugas finance, bukan menjelajah landing page. Kebutuhannya:

- data padat: exception, transaksi, payout, bank entry;
- filter/pagination server-side;
- form operasional: login, resolusi exception, settings;
- server state yang sering berubah;
- tampilan yang tidak terasa seperti template admin;
- aksesibilitas dan performa bundle.

Backend Go tetap sumber kebenaran. Frontend tidak menghitung net settlement, payout, atau reserve.

## Decision

### Framework dan UI

- **Next.js App Router + TypeScript**.
- **MUI v7 + custom theme** untuk komponen, aksesibilitas, dan perilaku.
- MUI dipakai sebagai primitif perilaku, **bukan** identitas visual default.
- `AppRouterCacheProvider`, `ThemeProvider`, `CssBaseline`, `cssVariables`.
- Font via `next/font`: Host Grotesk untuk UI, Geist Mono untuk nominal/ID/periode (diganti dari IBM Plex oleh ADR-0023 lalu dari Manrope/Azeret Mono oleh ADR-0024).

### Data dan HTTP

- **TanStack Query** untuk server state.
- **Axios** untuk HTTP:
  - server instance membaca cookie dari `next/headers`;
  - client instance memanggil `/api/proxy` same-origin.
- Server Component melakukan prefetch paralel, `dehydrate`, lalu `HydrationBoundary`.
- QueryClient dibuat per request di server (tidak dibagi antar request).
- `staleTime`: reference data 5 menit, exception 15 detik, financial data 0–30 detik.
- Filter/pagination/sort disimpan di URL search params.

### Form

- **React Hook Form + Zod**.
- `zodResolver`; MUI input lewat `Controller`.
- Validasi server tetap otoritatif; error server dipetakan ke field error.

### Tabel dan chart

- **TanStack Table + MUI Table** untuk tabel data; server-side pagination/filter/sort.
- MUI X DataGrid tidak dipakai di v1 karena bundle dan default look.
- Chart memakai SVG/CSS kecil; MUI X Charts hanya jika butuh interaksi, dimuat dinamis.

### State global

- **Tidak ada Redux**.
- Server state di TanStack Query.
- Filter di URL.
- Session dari server.
- Zustand hanya untuk UI state lintas komponen (sidebar, density, command palette), dan hanya jika benar-benar dibutuhkan.

### Auth

- Login melalui proxy Next.js ke Go API.
- Cookie `forsetti_session` same-origin.
- Route guard di layout/middleware; RBAC tetap ditegakkan API.
- UI hanya menyembunyikan aksi yang tidak diizinkan.

### Design direction

> Arah visual di bagian ini digantikan oleh **ADR-0023** dan [`DESIGN.md`](../../DESIGN.md) (2026-12-18). Keputusan stack, data, form, tabel, auth, dan testing di atas tetap berlaku.

Mode **Operate** dengan arah **"ledger room"** (historis):

- kertas hangat, ink, accent deep green, rust untuk exception;
- hairline rules, bukan shadow;
- nominal rata kanan, angka tabular;
- status dot + label, bukan pill di semua tempat;
- exception detail sebagai tiga kolom evidence;
- motion 120–160ms, tanpa page transition dekoratif.

### Testing

- **Playwright** untuk alur kritis.
- **axe** untuk aksesibilitas.
- Vitest untuk schema/format.
- Tidak ada Storybook di v1.

### Contract

- `docs/13-api.md` menjadi kontrak perilaku.
- `api/openapi.yaml` dibekukan sebelum UI.
- Generate types/client dengan Orval atau `openapi-typescript` setelah spec stabil.
- Jangan menulis ulang tipe API manual setelah generator aktif.

## Consequences

### Positif

- Server rendering + prefetch mengurangi waterfall.
- TanStack Query memberi cache, dedup, mutation, dan hydration.
- MUI memberi aksesibilitas dan komponen matang.
- Custom theme + TanStack Table menghindari look admin generik.
- RHF + Zod membuat form konsisten dan type-safe.
- Axios memudahkan error normalization dan interceptor.

### Negatif

- MUI menambah bundle; perlu direct import dan `optimizePackageImports`.
- Hydration dan QueryClient per request menambah kompleksitas.
- Custom theme harus disiplin; default MUI tidak boleh bocor.
- Generated client bisa berubah saat OpenAPI berubah.
- Dua axios instance (server/client) harus dijaga.

### Risiko

- Default MUI look (Roboto, blue, elevation) muncul tanpa override.
- Double fetch jika HydrationBoundary salah.
- Zustand dipakai untuk server state.
- Cookie/CORS salah konfigurasi.
- OpenAPI drift antara backend dan frontend.
- Bundle membengkak karena chart/table/date picker.

## Alternatif

- **shadcn/ui + Tailwind**: kontrol visual tinggi, tetapi lebih banyak komponen yang harus dirawat.
- **Ant Design**: cepat, tetapi look default lebih kuat dan sulit dibuat khas.
- **SWR**: lebih ringan, tetapi TanStack Query lebih lengkap untuk mutation/invalidation.
- **Redux Toolkit**: overkill; server state sudah di TanStack Query.
- **MUI X DataGrid**: fitur banyak, tetapi bundle dan default look lebih berat.
- **Go templates/HTMX**: satu stack, tetapi UI terbatas untuk dashboard data padat.

## Referensi

- [Architecture](../11-architecture.md)
- [API](../13-api.md)
- [Test strategy](../14-test-strategy.md)
- [ADR-0005 — Next.js dashboard](0005-nextjs-dashboard.md)
- Skill `@vercel-react-best-practices`
- Skill `@impeccable` (mode Operate)
