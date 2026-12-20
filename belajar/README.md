# Materi Belajar Go — dari dasar sampai membedah proyek `downloader`

> **Jawaban singkat:** ya, proyek ini bisa dipakai belajar Go — tapi **jangan dijadikan
> materi pertama**. Proyek ini sudah "Level 3": concurrency + HTTP + context + interface
> dalam satu paket. Materi ini menyusun jalur bertahap: konsep dasar dulu, lalu kode
> proyek dipakai sebagai contoh nyata di tiap modul, dan modul terakhir membedah
> seluruh proyek sebagai capstone.

## Untuk siapa materi ini

- Kamu **belum pernah** menulis Go (atau baru tahu `hello world`).
- Kamu bisa memakai komputer & terminal; tidak perlu pengalaman bahasa lain.
- Kamu ingin belajar **dengan membaca kode sungguhan**, bukan cuma potongan snippet.

## Kenapa proyek ini cocok sebagai bahan belajar (tetapi di urutan akhir)

Kekuatan proyek untuk belajar:

- **Kecil** (±750 baris kode produksi di 5 file, belum termasuk tes) — bisa dibaca habis dalam beberapa sesi.
- **Stdlib saja** — semua yang dipakai adalah package standar Go yang wajib dikenal.
- **Terpisah rapi** — `download/` tidak pernah mencetak ke stdout; `main.go` + `report.go`
  mengurus CLI & tampilan. Ini contoh nyata pemisahan tanggung jawab.
- **Ada tesnya** — 18 tes, coverage 93.5% untuk logika inti, bisa dijalankan offline.
- **README-nya akurat** — klaim di README bisa diverifikasi dengan `go test`.

Kenapa **bukan** materi pertama: untuk bisa membaca `pool.go` atau `download.go` saja,
kamu butuh minimal: variabel, slice/map, struct, method, pointer, error, interface,
`io`, goroutine, channel, `sync.WaitGroup`, `context`, dan `net/http`. Modul 1–8
membangun semua prasyarat itu.

## Peta jalan

```
Modul 0  Persiapan & alat ──────────────────── go run, build, test, vet, gofmt, go doc
   │
Modul 1  Fondasi sintaks ───────────────────── main.go, report.go (formatBytes)
   │
Modul 2  Slice, map, string/rune ───────────── filename.go (Plan, reservedNames, sanitize)
   │
Modul 3  Struct, method, pointer ───────────── Job, Options, Event, report
   │
Modul 4  Error handling ────────────────────── fetch(), Plan(), describeErr(), exit code
   │
Modul 5  Interface & io ────────────────────── progressWriter, io.Copy, io.Writer → bytes.Buffer
   │
Modul 6  Goroutine, channel, worker pool ───── pool.go (feeder, worker, closer, ownership)
   │
Modul 7  Context ───────────────────────────── signal.NotifyContext, WithTimeout, select
   │
Modul 8  Testing ───────────────────────────── download_test.go, report_test.go
   │
Modul 9  Bedah proyek (capstone) ───────────── semua file + kunci jawaban + jalur upgrade
   │
Lampiran ───────────────────────────────────── cheat sheet, stdlib map, jebakan, glosarium
```

| Modul | Konsep utama | File proyek yang dibaca | Contoh bisa dijalankan |
|---|---|---|---|
| [00](00-persiapan.md) | Toolchain Go, module, perintah harian | `go.mod`, proyek utuh | — |
| [01](01-fondasi.md) | package, fungsi, variabel, `if`/`for`/`switch`, `defer` | `main.go:33-39`, `report.go:211-229` | `go run ./belajar/contoh/fondasi` |
| [02](02-tipe-data.md) | slice, map, string/byte/rune, tipe bernama | `filename.go:39-151` | `go run ./belajar/contoh/tipedata` |
| [03](03-struct-method-pointer.md) | struct, method, value vs pointer receiver | `filename.go:19-24`, `pool.go:20-27`, `report.go:18-38` | `go run ./belajar/contoh/structpointer` |
| [04](04-error-handling.md) | `error`, wrapping `%w`, `errors.Is/As`, error as value | `download.go:41-93`, `report.go:108-128` | `go run ./belajar/contoh/error` |
| [05](05-interface-io.md) | interface implisit, `io.Reader/Writer`, `io.Copy` | `download.go:79-82,97-115`, `report.go:40` | `go run ./belajar/contoh/interfaceio` |
| [06](06-concurrency.md) | goroutine, channel, `select`, `WaitGroup`, worker pool, ownership | `pool.go:45-119` | `go run ./belajar/contoh/concurrency` |
| [07](07-context.md) | `WithCancel`, `WithTimeout`, propagasi ke HTTP, `NotifyContext` | `main.go:97-109`, `download.go:42-57`, `pool.go:65-74` | `go run ./belajar/contoh/context` |
| [08](08-testing.md) | table test, `httptest`, `t.TempDir`, `atomic`, race detector | `download_test.go`, `report_test.go` | — (baca & jalankan tes proyek) |
| [09](09-bedah-proyek.md) | Membaca arsitektur utuh + keputusan desain | semua file | `go run ./belajar/contoh/bedah` |
| [Lampiran](lampiran.md) | Cheat sheet, peta stdlib, jebakan umum, glosarium | — | — |

## Jadwal yang disarankan

| Minggu | Isi | Target akhir minggu |
|---|---|---|
| 1 | Modul 0–2 | Bisa menulis program Go kecil dengan slice/map/string, paham `go test ./...` |
| 2 | Modul 3–4 | Bisa mendefinisikan struct + method; menangani & membungkus error dengan `errors.Is/As` |
| 3 | Modul 5 | Bisa memakai/membuat `io.Writer` dan interface kecil; paham kenapa `report` menerima `io.Writer` |
| 4 | Modul 6 | Bisa menjelaskan `pool.go` baris demi baris dan menulis worker pool sendiri dari nol |
| 5 | Modul 7–8 | Bisa membatalkan pekerjaan dengan `context`; bisa menulis tes table-driven + `httptest` |
| 6 | Modul 9 + 1 latihan Lv1–Lv4 | Bisa menjawab 7 pertanyaan di README proyek dan menambah fitur kecil dengan tes |

Kalau intensif (2–3 jam/hari), 6 minggu itu bisa dipadatkan jadi ±2 minggu.

## Cara memakai materi ini

Untuk setiap modul, ikuti siklus 5 langkah:

1. **Baca konsepnya** di file modul, jangan langsung ke kode proyek.
2. **Jalankan contohnya**: `go run ./belajar/contoh/<nama>` dari folder `downloader`.
   Cocokkan output dengan yang tertulis di modul. Ubah-ubah kodenya, lihat apa yang berubah.
3. **Baca bagian "Di proyek ini"** — buka file proyek yang dirujuk (nomor baris ikut ditulis)
   dan coba pahami kenapa ditulis begitu.
4. **Kerjakan latihan** tanpa copy-paste. Ketik ulang kodenya.
5. **Centang checklist** di akhir modul. Kalau ada yang belum bisa kamu jelaskan dengan
   kata sendiri, ulangi langkah 1–3 untuk bagian itu.

### Aturan emas

- **Ketik ulang**, jangan copy-paste. Otot mengetik + error yang muncul adalah bagian belajar.
- **Prediksi dulu sebelum menjalankan**: "menurut saya outputnya apa?" Lalu jalankan.
- Setiap selesai menulis kode: `gofmt -w .` lalu `go vet ./...`.
- Kalau ada error kompilasi, baca dari baris paling atas: `file:baris:kolom: pesan`.
- Jangan panik melihat `goroutine` panic: baca baris pertama, lalu cari file proyekmu di stack.
- Boleh (dan disarankan) mengubah kode proyek untuk eksperimen — git sudah ada untuk
  mengembalikan: `git checkout -- <file>` atau `git restore .`.

## Perintah yang akan sering dipakai

```bash
# semuanya dijalankan dari folder downloader/

go run . -h                     # jalankan CLI proyek
go run ./belajar/contoh/fondasi # jalankan contoh modul 1

go test ./... -v                # jalankan semua tes proyek (verbose)
go test ./... -count=1          # tanpa cache
go test ./download -run TestPlanNames -v
go test ./... -cover            # laporan coverage per package

go vet ./...                    # analisis statis (bug yang sering luput)
gofmt -l .                      # daftar file yang belum ter-format
gofmt -w .                      # format semua file

go build -o downloader.exe .    # biner
go doc ./download Job           # dokumentasi tipe dari terminal
go doc net/http.Client
```

> Catatan versi: `go.mod` menulis `go 1.27.1`. Kalau Go di komputermu lebih lama, ubah
> baris itu ke versi yang kamu punya (minimal `go 1.20`, karena contoh error memakai
> `errors.Join`; kode proyek sendiri cukup `go 1.19`+).

## Yang TIDAK dicakup proyek ini

Proyek ini sengaja kecil, jadi beberapa topik Go modern tidak akan kamu temukan di sini.
Bukan masalah untuk tahap awal, tapi jangan mengira ini sudah semua isi Go:

- **Generics** (type parameter) — tidak dipakai sama sekali. Bisa dipelajari di `tour of Go`/latihan lanjutan.
- **Reflection & `encoding/json`** — tidak ada.
- **Database, web framework/router, middleware** — tidak ada.
- **`embed`, build tags, cgo** — tidak ada.
- **Context value, `errgroup`/`semaphore` dari `golang.org/x/sync`** — hanya disebut sebagai latihan.
- **`testing` lanjutan**: benchmark, fuzz, `t.Parallel` — tidak dipakai (disebut sekilas di Modul 8).
- **Performance profiling** (`pprof`) — tidak ada.

Semua itu akan mudah setelah fondasi di modul 1–8 kuat.

## Struktur folder materi

```
belajar/
├── README.md                 ← kamu di sini (peta jalan)
├── 00-persiapan.md
├── 01-fondasi.md
├── 02-tipe-data.md
├── 03-struct-method-pointer.md
├── 04-error-handling.md
├── 05-interface-io.md
├── 06-concurrency.md
├── 07-context.md
├── 08-testing.md
├── 09-bedah-proyek.md
├── lampiran.md
└── contoh/                   ← program kecil yang bisa langsung dijalankan
    ├── fondasi/              (Modul 1)
    ├── tipedata/             (Modul 2)
    ├── structpointer/        (Modul 3)
    ├── error/                (Modul 4)
    ├── interfaceio/          (Modul 5)
    ├── concurrency/          (Modul 6)
    ├── context/              (Modul 7)
    └── bedah/                (Modul 9 — memakai package download proyek ini)
```

Contoh di folder `contoh/` sengaja dibuat sesingkat mungkin dan **tidak** dites otomatis;
fungsinya alat bantu belajar. Tes proyek yang sesungguhnya ada di `download/download_test.go`
dan `report_test.go`.

## Setelah selesai

1. Kerjakan **7 pertanyaan pemandu** di `README.md` proyek (kunci ada di Modul 9, tapi
   coba jawab sendiri dulu).
2. Ambil 1–2 latihan di README proyek (Lv 1 `-f urls.txt`, Lv 4 `-sha256`, Lv 5 `-fail-fast`
   paling bagus untuk mengulang Modul 4–7) dan kerjakan di proyek ini.
3. Lanjut ke proyek berikutnya: **Simple Web Scraper** (worker pool yang sama, ganti
   "unduh file" jadi "ambil halaman + ekstrak link"), lalu proyek dengan database
   seperti **URL shortener / todo API**.
