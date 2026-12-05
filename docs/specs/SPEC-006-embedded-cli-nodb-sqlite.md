# SPEC-006 — Dukungan embedded/CLI: dialector SQLite & mode no-DB

- Status    : **APPROVED** — disetujui pemilik 2026-12-05 (seluruh keputusan
              inti §7 ikut arah yang dipilih pemilik)
- Tanggal   : 2026-12-05
- Pengusul  : rolldone via issue [#18](https://github.com/rolldone/donisgo/issues/18)
              (kebutuhan pengembangan `donis-cli`)
- Target    : donisgo `v0.3.0` (additif, jalur v0.x)
- Ref       : SPEC-004 (library-ization & wiring injektable, `v0.1.0`),
              SPEC-005 (pure library split, `v0.2.0`), topic Historic
              `1796477140360`

## 1. Latar Belakang

donis-cli (modul terpisah) memakai donisgo sebagai framework untuk berjalan di
device user tanpa Postgres/KeyDB. Pola inject-handle (`app.Config.DB`)
memang bekerja — itu hasil desain SPEC-004 D3 dan **tetap pola resmi** —
tetapi dua celah upstream membuat use case embedded/CLI kurang first-class:

1. `db.Open` hanya menerima driver `postgres`/`mysql`; tidak ada dialector
   SQLite. Aplikasi yang ingin DB lokal (config/state berbasis file) harus
   membangun handle GORM sendiri di luar library.
2. `app.New` selalu memerlukan DB (inject atau env) — `resolveDB`
   (`app/bootstrap.go`) tidak punya jalur boot tanpa database sama sekali,
   padahal storage (default `local`), mail (default env kosong), dan KeyDB
   (non-fatal) semuanya sudah punya fallback aman.

Issue #18 mengusulkan dua fitur tersebut dan bertanya apakah inject-handle
adalah pola resmi. Keputusan pemilik 2026-12-05: **kedua fitur diterima**.

## 2. Tujuan

1. `db.Open` menerima driver `sqlite` (dialector pure-Go, CGO-free) —
   sejajar postgres/mysql, termasuk resolusi via `DB_TYPE` env.
2. `app.New` bisa boot **tanpa database** melalui opsi opt-in
   `app.Config.AllowNoDB` — perilaku default tidak berubah.
3. Kontrak plugin saat DB `nil` terdokumentasi dan teruji.

## 3. Non-Goals

- Tidak mengubah perilaku default `app.New` (DB tetap wajib tanpa flag).
- Tidak mengganti driver postgres/mysql yang ada.
- Tidak menjanjikan SQLite untuk beban prod multi-user — target embedded/
  CLI/dev saja (lihat D2).
- Tidak menambah abstraksi "driver baru" di luar switch yang sudah ada di
  `db.Open`.

## 4. Keputusan Desain (D1–D5)

### D1 — Scope: dua fitur, satu SPEC

Keduanya melayani use case yang sama (app embedded/CLI) dan direkomendasikan
bersama oleh issue #18. Pola inject-handle **tetap jalur resmi** dan tetap
didukung penuh — fitur baru melengkapinya, bukan menggantinya.

### D2 — SQLite: dialector `glebarez/sqlite`, langsung di `db.Open`

- Driver string: `"sqlite"`; dialector `github.com/glebarez/sqlite`
  (pure-Go, berbasis `modernc.org/sqlite`, **CGO-free**).
- Alternatif `mattn/go-sqlite3` (CGO) ditolak: butuh toolchain C — menyulitkan
  cross-compile CLI ke device user.
- **Konsekuensi yang disetujui pemilik**: dependensi `glebarez/sqlite` +
  `modernc.org/sqlite` ditanggung semua consumer donisgo (di `go.mod`
  library), termasuk yang tidak memakai SQLite.
- `DB_TYPE=sqlite` didukung di `ConfigFromEnv` dengan DSN passthrough
  (mis. `file:app.db?_pragma=busy_timeout(5000)`).
- In-memory (`file::memory:?cache=shared` atau `:memory:`) dan file biasa
  keduanya didukung lewat DSN — tanpa parameter khusus di `Config`.

### D3 — No-DB mode: opt-in `app.Config.AllowNoDB`

- Field baru `AllowNoDB bool` di `app.Config`, default `false` →
  **backward compatible 100%**; boot tanpa DB hanya jika flag diset.
- Saat `AllowNoDB=true` dan `cfg.DB == nil`: `resolveDB` mengembalikan
  `nil, nil` — `app.New` lanjut tanpa DB; `plugins.ServiceDeps.DB` = `nil`.
- Jika `cfg.DB != nil`, flag diabaikan (handle tetap dipakai).
- Komponen lain saat no-DB (tidak ada perubahan perilaku): storage tetap
  resolve ke default `local` (atau inject), mail default env-kosong, KeyDB
  tetap non-fatal.
- **Kontrak plugin**: plugin yang memakai `ServiceDeps.DB` wajib handle
  `nil` (cek di awal `RegisterServices`). Dokumentasi kontrak diperbarui;
  app-level test memverifikasi `ServiceDeps.DB == nil` sampai ke plugin.

### D4 — Kompatibilitas & versi

- Perubahan murni **additif** (driver baru + field baru) → bump **minor**
  `v0.3.0`, tanpa BREAKING, tanpa masa deprecated.
- `go.mod` donisgo bertambah dependensi (konsekuensi D2) — dicatat di
  CHANGELOG sebagai perubahan yang terlihat, bukan breaking.

### D5 — Urutan eksekusi (3 fase = 3 WO)

| Fase | WO | Isi | Risiko |
|---|---|---|---|
| 1 | WO-01 | `db`: dialector sqlite + env mapping + test (in-memory, file, `CGO_ENABLED=0`) | Sedang |
| 2 | WO-02 | `app`: `AllowNoDB` + kontrak nil + test regresi default | Rendah |
| 3 | WO-03 | Docs: README (driver table, contoh embedded/CLI), CHANGELOG `v0.3.0`, tag rilis | Rendah |

Gerbang kualitas tiap fase: `gofmt -l .` kosong, `go vet ./...`,
`go build ./...` (termasuk `CGO_ENABLED=0`), `go test ./...`, commit
pesan eksplisit.

## 5. Risiko & Mitigasi

| Risiko | Mitigasi |
|---|---|
| Berat dependensi `modernc.org/sqlite` untuk semua consumer | Diterima eksplisit (D2, keputusan pemilik); dicatat di CHANGELOG + README |
| Plugin crash saat `ServiceDeps.DB` nil | Kontrak D3 terdokumentasi di paket `plugins` + test app-level; penanganan nil jadi bagian DoD WO-02 |
| Perilaku SQLite berbeda dari postgres/mysql (locking, tipe) | Dokumentasi target pemakaian (embedded/CLI/dev, bukan prod multi-user); test WO-01 mencakup `WithTransaction` |
| Consumer lama terpengaruh flag baru | `AllowNoDB` default false + test regresi boot default di WO-02 |

## 6. Acceptance Criteria (SPEC ini)

- [x] `db.Open(Config{Driver: "sqlite", DSN: ...})` jalan untuk in-memory
      dan file; `DB_TYPE=sqlite` via `ConfigFromEnv` jalan.
- [x] Build sukses dengan `CGO_ENABLED=0` (bukti CGO-free).
- [x] `app.New(app.Config{AllowNoDB: true})` boot tanpa DB;
      `plugins.ServiceDeps.DB == nil` terverifikasi test.
- [x] Boot default (tanpa flag) tidak berubah — test regresi hijau.
- [x] README memuat tabel driver + contoh embedded/CLI (sqlite & no-DB);
      CHANGELOG entri `v0.3.0`.
- [x] Tag `v0.3.0` rilis — annotated tag dibuat setelah ACC owner (2026-12-05);
      issue #18 ditutup dengan komentar rilis.

## 7. Keputusan Open Questions (disetujui pemilik 2026-12-05)

Tidak ada OQ tersisa — tiga keputusan inti disetujui pemilik melalui sesi
manajemen 2026-12-05:

- **OQ-1** — Upstream menerima usulan #18 ✅ **ya, dua-duanya** (sqlite +
  no-DB) dalam SPEC ini.
- **OQ-2** — Bentuk integrasi SQLite ✅ **langsung di `db.Open`** (bukan
  subpackage terpisah).
- **OQ-3** — Bentuk API no-DB ✅ **opt-in `app.Config.AllowNoDB`** (bukan
  DB-opsional-by-default).
