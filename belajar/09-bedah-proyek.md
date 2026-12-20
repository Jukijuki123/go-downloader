# Modul 9 — Bedah proyek `downloader` (capstone)

> Prasyarat: Modul 0–8. Estimasi: 150–240 menit (bisa 2–3 sesi).
> Contoh: `go run ./belajar/contoh/bedah`
> File proyek: semuanya — `main.go`, `report.go`, `download/filename.go`,
> `download/download.go`, `download/pool.go`, dua file tes.

## Tujuan

- Membaca proyek Go utuh dengan urutan yang efisien: dari data → logika → concurrency → UI → CLI.
- Menjelaskan **kenapa** setiap keputusan desain diambil, bukan cuma apa yang terjadi.
- Bisa menjawab 7 pertanyaan pemandu di `README.md` proyek tanpa melihat kunci.
- Punya peta konkret untuk latihan pengembangan (Lv 1–Lv 6 README).

## 9.1 Gambaran besar

Program: `downloader [flag] <url>...` mengunduh banyak URL secara paralel dengan
worker pool, menulis tiap file secara atomik (temp → rename), menampilkan progress,
lalu mencetak ringkasan dan exit code.

| File | Baris | Tanggung jawab | Boleh menyentuh stdout? |
|---|---|---|---|
| `download/filename.go` | 151 | `Job`, `Plan` (validasi URL + nama file unik & aman) | tidak |
| `download/download.go` | 115 | `Options`, `fetch` (satu file: HTTP → temp → rename), `progressWriter` | tidak |
| `download/pool.go` | 119 | `Event`, `EventKind`, `Run` (feeder, worker, closer), `runJob` | tidak |
| `report.go` | 236 | merender `Event` ke `io.Writer`, baris status live, ringkasan, exit code | ya (lewat `r.out`) |
| `main.go` | 125 | flag, validasi input, signal, rangkai `Plan` + `Run` + `report` | ya |

Alur data singkat:

```
args ─► flag.Parse ─► urls ─► Plan(urls, outDir) ─► []Job (Path & Err sudah final)
                                                     │
                         signal.NotifyContext ──► ctx
                                                     ▼
                                  download.Run(ctx, jobs, Options)
                                     │ feeder → jobsCh → workers → events
                                     ▼
                        main: for ev := range events { rep.Update(ev) }
                                     ▼
                               rep.Finish() → exit code 0/1/130
```

## 9.2 Urutan membaca yang disarankan

| # | Baca | Fokus | Setelah membaca, harus bisa menjawab |
|---|---|---|---|
| 1 | `filename.go:19-68` | data & validasi | Kenapa `Plan` mengembalikan `[]Job` tanpa `error` global? |
| 2 | `filename.go:70-151` | string, map, dedupe | Bagaimana nama `CON.txt` dan `file.txt` yang bentrok ditangani? |
| 3 | `download.go:13-93` | I/O, error, cleanup | Kenapa temp file dibuat di folder tujuan dan harus di-`Close` sebelum `Rename`? |
| 4 | `download.go:95-115` | interface | Kenapa `progressWriter` bisa mengirim event padahal ia hanya `io.Writer`? |
| 5 | `pool.go` | concurrency | Siapa memiliki tiap channel, siapa menutupnya, dan di mana `wg.Wait()` dipanggil? |
| 6 | `report.go:18-150` | state UI & ownership | Kenapa tidak ada mutex? Bagaimana exit code 130 dihasilkan? |
| 7 | `report.go:152-236` | detail UI | Kenapa baris status hanya muncul di TTY dan tanpa ANSI escape? |
| 8 | `main.go:39-125` | orkestrasi CLI | Kapan program mengembalikan 0, 1, atau 130? |
| 9 | `download_test.go`, `report_test.go` | kontrak perilaku | Tes mana yang membuktikan tidak ada file temp tersisa saat cancel? |

## 9.3 File demi file: tanggung jawab & keputusan desain

### 9.3.1 `download/filename.go` — perencana (151 baris)

Isi: `Job` (19-24), `Plan` (39-68), `filenameFromURL` (70-82), `invalidNameChars` (85),
`reservedNames` (89-95), `sanitizeName` (99-125), `uniqueName` (129-151).

Keputusan penting:

1. **Validasi tanpa jaringan.** `url.Parse` + cek scheme `http`/`https` + host tidak
   kosong. URL invalid tidak membatalkan batch: error disimpan di `job.Err`, `job.Path`
   dibiarkan kosong.
2. **Nama dari URL, bukan dari header.** `path.Base(u.Path)` (setelah `url.Parse`
   men-decode `%20` dsb.). Path kosong / berakhiran `/` → `index.html`.
3. **Aman di Windows.** Karakter kontrol, `<>:"/\|?*` diganti `_`; spasi/titik di akhir
   dipangkas; nama device reserved (`CON`, `NUL`, `COM1`…) diberi prefix `_`; dicek
   berdasarkan bagian sebelum titik pertama supaya `CON.txt` juga tertangkap. Karena
   `\` termasuk karakter ilegal, URL dengan `%5C` tidak bisa jadi path traversal.
4. **Unik & tidak menimpa.** `used` map (key lowercase, karena Windows case-insensitive)
   + `os.Stat` untuk file yang sudah ada di disk. Bentrok → suffix `-1`, `-2`, … sebelum
   ekstensi. File tersembunyi ala Unix (`.gitignore`) tidak dianggap punya ekstensi.
5. **Dikerjakan di satu goroutine sebelum worker jalan** → tidak ada shared state saat
   pengunduhan, urutan nama deterministik, bisa dites tanpa concurrency.
6. **Path traversal** `../../etc/passwd` → `passwd` (diuji di `TestPlanNames`).

Batasan yang perlu disadari (bukan bug untuk skala ini, tapi bahan diskusi):

- `os.Stat` dilakukan saat `Plan`, lalu file ditulis nanti — ada jendela TOCTOU. Di
  Windows `os.Rename` gagal kalau tujuan sudah ada (aman); di Unix `os.Rename` menimpa
  (perbedaan perilaku OS).
- Panjang nama tidak dibatasi; nama > 255 byte baru gagal saat `Rename`/`CreateTemp`.
- Cek reserved name hanya melihat sebelum titik pertama.

### 9.3.2 `download/download.go` — satu file (115 baris)

Isi: `Options` (13-18), `progressInterval` (22), `fetchResult` (25-29), `fetch` (41-93),
`progressWriter` (97-115).

Alur `fetch`:

```
timeout>0 ? WithTimeout(ctx) : ctx
  → NewRequestWithContext(GET, job.URL)
  → client.Do(req) ── error? return total:-1
  → status != 200? return err "HTTP <status>"
  → CreateTemp(filepath.Dir(job.Path), ".download-*")
  → pw := &progressWriter{w: tmp, total, progress}
  → io.Copy(pw, resp.Body) ── error? return bytes, err  (defer menghapus temp)
  → tmp.Close() ── error? return err
  → os.Rename(tmpName, job.Path) ── error? return err
  → renamed = true; return bytes, nil
```

Keputusan penting:

1. **Timeout per file lewat context** (`42-46`), bukan `Client.Timeout` (Modul 7.3).
2. **Hanya 200 OK** yang sukses (`60-62`); status lain → error, tanpa menyentuh file.
3. **Temp di folder tujuan** (`66`) → `os.Rename` dijamin satu filesystem (di Windows
   rename beda drive gagal: `EXDEV` di Unix).
4. **Cleanup lewat `defer` closure + flag `renamed`** (`71-77`): apa pun error setelah
   temp dibuat, temp ditutup lalu dihapus. File final tidak pernah setengah jadi.
5. **`tmp.Close()` wajib sebelum `Rename`** (`85-87`): di Windows file terbuka tidak bisa
   di-rename, dan `Close` juga melaporkan error flush yang tertunda.
6. **`progressWriter` menghitung byte di `Write`** (`105-115`) → tidak perlu tahu isi
   HTTP; `io.Copy` tidak berubah. Throttle `100ms` membatasi event; `last` zero-value
   membuat Write pertama selalu lapor (Modul 5–6).
7. **`fetchResult` membawa hasil parsial** (`bytes`, `total`) walau error, supaya UI
   tetap bisa melaporkan.

Batasan: belum ada retry, verifikasi checksum, batas ukuran, `User-Agent` kustom, atau
resume (`Range`).

### 9.3.3 `download/pool.go` — worker pool (119 baris)

Isi: `EventKind` (10-17), `Event` (20-27), `Run` (45-94), `runJob` (97-119).

Keputusan penting:

1. **`jobsCh` unbuffered, `events` buffered `workers*4+1`** (`59-60`) — backpressure di
   input, decoupling di output.
2. **Feeder sebagai goroutine** (`65-74`) dengan `select { jobsCh <- job | <-ctx.Done() }`
   → berhenti rapi saat cancel, dan `defer close(jobsCh)` menjamin worker berhenti.
3. **Worker = `for job := range jobsCh`** (`77-85`) → berhenti otomatis saat `jobsCh`
   ditutup; `wg.Add(1)` sebelum `go`, `defer wg.Done()`.
4. **Closer goroutine** (`88-91`): `wg.Wait()` lalu `close(events)`. `Run` langsung
   mengembalikan `<-chan Event` (Modul 6.4).
5. **Worker tidak pernah print** — semua lewat `Event`; `runJob` (`97-119`) bahkan
   mengirim `EventDone` untuk job invalid tanpa `EventStart`, sehingga hitungan "aktif"
   di UI tetap benar.
6. **`Event` membawa salinan `Job` + hasil** (`Bytes`, `Total`, `Err`, `Duration`) →
   tidak ada pointer yang dibagi antar goroutine.

### 9.3.4 `report.go` — UI & ringkasan (236 baris)

Isi: `report` (18-38), `newReport` (40-68), `displayName` (70-75), `Update` (78-94),
`recordDone` (96-118), `describeErr` (120-128), `Finish` (132-150), status live
(156-199), formatting (211-236).

Keputusan penting:

1. **Tanpa mutex** — hanya goroutine `main` yang memanggil `Update`/`Finish`. State
   `bytesByID`, `results`, `startedIDs` tidak pernah disentuh goroutine lain (Modul 6.5).
2. **`out io.Writer`** — bukan `*os.File`; tes menyuntikkan `bytes.Buffer` (Modul 5.4).
3. **Mode live hanya untuk TTY** (`live` dari `isTerminal`, `main.go:119-125`). Tanpa
   ANSI escape, cuma `\r` + spasi (aman di terminal Windows). Output di-pipe → bersih
   hanya berisi baris hasil.
4. **Nama file di-align dengan lebar rune** (`utf8.RuneCountInString`, `53-60`), maks 36.
   `fmt` menghitung lebar berdasarkan rune untuk `%s`, jadi nama Unicode tetap sejajar.
5. **Urutan baris = urutan selesai**, bukan urutan URL; `Finish` menghitung
   `neverStarted := total - len(results)` sebagai dibatalkan (`135-136`).
6. **Klasifikasi error** memakai `errors.Is` (Modul 4), bukan perbandingan string.
7. **Exit code** (`142-149`): `canceled > 0 → 130`, `failed > 0 → 1`, selain itu `0`.
8. **Format angka** di fungsi murni (`formatBytes`, `formatDuration`, `formatSpeed`) →
   gampang dites (`TestFormatBytes`).

Catatan kritis (bahan diskusi, bukan penghalang):

- `bytesByID` di-reset ke `0` saat job gagal/batal (`110`, `114`), padahal job itu
  sempat menyumbang byte di progress → angka "terunduh" di baris live bisa **turun**.
  `bytesOK` untuk ringkasan tidak terpengaruh.
- `Event.Total` belum dipakai UI (tidak ada persentase/ETA per file).

### 9.3.5 `main.go` — CLI (125 baris)

Isi: `main` (33-35), `run` (39-116), `isTerminal` (119-125).

Urutan di `run`:

1. `flag.NewFlagSet(..., ContinueOnError)` + output ke `os.Stderr`, definisi `-j`, `-o`,
   `-timeout`, lalu `Usage` kustom (`40-61`).
2. `fs.Parse(args)` (`63-68`): `flag.ErrHelp` → return `0`; error lain → `1` (flag sudah
   mencetak pesannya).
3. Validasi: minimal satu URL (`70-75`), `-o` tidak kosong (`76-79`).
4. `os.MkdirAll(outDir, 0o755)` (`81-84`).
5. Clamp worker: min 1, maks `len(urls)` (`86-93`) — sama dengan yang dilakukan `Run`.
6. `signal.NotifyContext(..., os.Interrupt)` (`97-98`).
7. `Plan` → `newReport` → `Run` → `for ev := range events { rep.Update(ev) }` →
   `rep.Finish()` (`101-115`).

Keputusan: `main` satu baris supaya `run(args []string) int` bisa dites tanpa
menjalankan proses; `Client` dibuat sekali dan aman dipakai bersama
(`http.Client` aman untuk concurrent); exit code murni berasal dari `Finish`.

## 9.4 Trace satu file dari URL ke disk

Ambil contoh `https://example.com/laporan.pdf`:

1. `Plan`: `url.Parse` valid → nama `laporan.pdf` → `uniqueName` cek `used` +
   `os.Stat` → `job.Path = downloads/laporan.pdf`.
2. Feeder mengirim job ke `jobsCh` (menunggu worker siap).
3. Worker `runJob`: `job.Err == nil` → kirim `EventStart`; `start := time.Now()`.
4. `fetch`: `WithTimeout(ctx, 30s)` → request GET → server balas 200 dengan
   `Content-Length: 51200`.
5. `os.CreateTemp("downloads", ".download-*")` → mis. `.download-1234`.
6. `io.Copy(progressWriter, resp.Body)`: `Write` pertama (32768 byte) → langsung lapor
   → callback mengirim `EventProgress{Bytes:32768}`; `Write` kedua (18432 byte) terjadi
   masih dalam 100ms → di-throttle, tidak mengirim `EventProgress`. Total akhir 51200
   dilaporkan di `EventDone`.
7. `tmp.Close()` → `os.Rename("downloads/.download-1234", "downloads/laporan.pdf")` →
   `renamed = true` (defer tidak menghapus apa pun).
8. `runJob` mengirim `EventDone{Bytes:51200, Total:51200, Duration: …}`.
9. `main` → `report.Update` → `recordDone` mencetak `✓ laporan.pdf  50.0 KB  401ms  125 KB/s`.
10. Setelah semua event habis dan channel ditutup, `Finish()` mencetak ringkasan dan
    mengembalikan `0`.

Kalau di langkah 6 koneksi putus/cancel: `io.Copy` error → `defer` menutup & menghapus
`.download-1234`; `EventDone{Err}` → baris `✗`/`-`; file final tidak pernah muncul.

## 9.5 Kunci jawaban 7 pertanyaan pemandu README

1. **Kenapa `jobsCh` unbuffered tapi `events` buffered `workers*4+1`? Efek kalau
   `events` unbuffered?**
   `jobsCh` unbuffered memberi backpressure: feeder tidak bisa mengantre semua job;
   ia hanya meneruskan saat worker siap. `events` buffered meredam burst event
   (`Start`/`Progress`/`Done`) sehingga worker tidak langsung terblokir sementara `main`
   sedang mencetak baris hasil. Kalau `events` unbuffered, tiap kirim harus berjabat
   tangan dengan `main`; secara kebenaran tetap jalan (karena `main` terus membaca sampai
   channel ditutup), tetapi throughput terikat ke kecepatan render UI dan risiko macet
   meningkat kalau konsumen berhenti sejenak.
2. **Kenapa `close(events)` di goroutine closer, bukan langsung di `Run`?**
   `Run` harus segera mengembalikan channel. Kalau `Run` menunggu `wg.Wait()` dulu,
   belum ada yang membaca `events`; buffer bisa penuh → worker terblokir di `events <-`
   → `wg.Done()` tidak pernah tercapai → deadlock.
3. **Kenapa temp di folder output, dan kenapa `Close` sebelum `Rename`?**
   Satu filesystem → rename atomik/gagal di beda drive (Windows) atau `EXDEV` (Unix).
   Di Windows file yang masih terbuka tidak bisa di-rename; `Close` juga memastikan
   data ter-flush dan error tulis terakhir tidak hilang.
4. **Kenapa timeout pakai `context.WithTimeout` per request, bukan `Client.Timeout`?**
   `Client.Timeout` berlaku global untuk semua request client yang sama, tidak bisa
   berbeda per file, dan tidak kompatibel dengan pembatalan parent (Ctrl+C). Context
   turunan memberi batas per file, tetap ikut batal saat Ctrl+C, serta menghasilkan
   `context.DeadlineExceeded` yang bisa dicek `errors.Is`.
5. **Kenapa `Plan` dijalankan sebelum worker? Apa yang terjadi kalau tiap worker memilih
   nama sendiri?**
   Alokasi nama adalah shared state (`used` + disk). Kalau dilakukan paralel, perlu
   sinkronisasi (mutex) dan tetap ada race antara cek `os.Stat` dan penulisan file —
   di Unix `rename` bisa menimpa file yang baru dibuat proses lain. Dikerjakan di satu
   goroutine lebih dulu: deterministik, tanpa shared state, mudah dites.
6. **Kenapa report tidak perlu mutex? Siapa yang memanggil `Update`?**
   Hanya goroutine `main` yang memanggil `Update`/`Finish`. Worker mengirim salinan
   `Event` lewat channel; penerimaan channel membangun *happens-before*, jadi tidak ada
   dua goroutine yang menyentuh state report bersamaan.
7. **Kenapa `progressWriter` langsung lapor di Write pertama, lalu di-throttle 100ms?**
   `last` bertipe `time.Time` zero value → `time.Since(last)` sangat besar → Write
   pertama selalu lulus cek `>= progressInterval`. Jadi file besar langsung menampilkan
   progress walau baru satu chunk, dan tes dijamin melihat minimal satu
   `EventProgress`. Setelah itu throttle mencegah channel/UI dibanjiri.

## 9.6 Checklist "saya paham proyek ini"

- [ ] Saya bisa menggambar alur `main → Plan → Run(feeder/worker/closer) → report` tanpa melihat catatan.
- [ ] Saya bisa menyebut siapa pemilik tiap state (`jobs`, `used`, `events`, `report.*`, `progressWriter`) dan kenapa aman.
- [ ] Saya bisa menjelaskan dua alasan temp file + `Close` + `Rename` (atomik & Windows).
- [ ] Saya bisa menjelaskan kenapa `errors.Is` penting di `report.go:108` dan `121`.
- [ ] Saya bisa menjelaskan kenapa `io.Writer` di `newReport` membuat `report_test.go` mungkin.
- [ ] Saya bisa menjelaskan kenapa Ctrl+C menghasilkan exit code 130 dan bukan 1.
- [ ] Saya bisa menjelaskan kenapa `-j 0` tidak error tapi jadi 1 worker.
- [ ] Saya bisa menunjukkan minimal 2 batasan proyek (TOCTOU nama, tanpa retry/checksum/UA, nama panjang).

## 9.7 Jalankan contoh `bedah`

Contoh ini memakai package `download` persis seperti `main.go` memakainya, tapi dengan
server lokal (tanpa internet) dan render sederhana miliknya sendiri:

```bash
go run ./belajar/contoh/bedah
```

Output (port, durasi, dan urutan baris bisa sedikit berbeda tiap run):

```
1) rencana:
   #1 http://127.0.0.1:58890/a.txt         → a.txt           err=<nil>
   #2 http://127.0.0.1:58890/b.txt         → b.txt           err=<nil>
   #3 http://127.0.0.1:58890/hilang.zip    → hilang.zip      err=<nil>
   #4 ftp://example.com/x.zip              → (tidak ada file) err=skema "ftp" tidak didukung (pakai http atau https)
   #5 http://127.0.0.1:58890/a.txt         → a-1.txt         err=<nil>
2) EventProgress diterima: 3
3) hasil:
   ✓ a.txt           6 byte dalam 8ms
   ✓ b.txt           6 byte dalam 54ms
   ✗ hilang.zip      HTTP 404 Not Found
   ✗ ftp://example.com/x.zip skema "ftp" tidak didukung (pakai http atau https)
   ✓ a-1.txt         6 byte dalam 46ms
   ringkas: 3 berhasil, 2 gagal
4) isi folder: [a-1.txt a.txt b.txt]
```

Yang bisa kamu amati: job #4 gagal validasi **tanpa** `EventStart`/`EventProgress`;
job #5 otomatis jadi `a-1.txt`; 404 menjadi baris `✗`; folder akhir hanya berisi file
sukses (tanpa temp). Itu semua perilaku yang sama dengan `report.go`, tapi dirender
oleh kode kita sendiri — bukti bahwa package `download` memang bisa dipakai ulang.

## 9.8 Jalur upgrade: latihan Lv 1–Lv 6 README

| Lv | Fitur | Modul terkait | Petunjuk awal | Jebakan |
|---|---|---|---|---|
| 1 | `-f urls.txt` | 1, 2 | `os.ReadFile` + `strings.Split`/`bufio.Scanner`; trim; skip kosong & baris `#`; gabung dengan `fs.Args()`; error baca file → exit 1 | urutan & duplikat; `Plan` tetap yang menangani nama |
| 2 | `-retries N` + backoff | 4, 6, 7 | retry hanya error transient (network, 429, 5xx); jangan retry 4xx; cek `ctx.Done()` di antara percobaan; `time.NewTimer` + `select` | jangan retry kalau parent ctx sudah batal; jangan konsumsi body 5xx tanpa menutupnya; `errors.Is(err, context.Canceled)` |
| 3 | kecepatan/ETA per file realtime | 5, 7 | `Event.Total` sudah tersedia; hitung laju dari `Bytes`/waktu di report; pertahankan mode non-live | Windows: tetap tanpa ANSI atau deteksi dukungan |
| 4 | `-sha256 <hex>` | 4, 5 | `io.TeeReader(resp.Body, hasher)` atau `io.MultiWriter(tmp, hasher)` di `fetch`; bandingkan sebelum `Rename`; hapus temp jika tidak cocok | validasi panjang hex (`hex.DecodeString`), bandingkan `hmac.Equal`/`bytes.Equal` |
| 5 | `-fail-fast` | 6, 7 | `ctxJob, cancel := context.WithCancel(ctx)`; panggil `cancel()` saat error non-cancel pertama; job antre dihitung "dibatalkan" oleh `neverStarted` | jangan meng-cancel untuk `context.Canceled` dari Ctrl+C; pastikan exit code |
| 6 | ganti pool dengan `errgroup` | 6 | `golang.org/x/sync/errgroup`, `SetLimit`; bandingkan keterbacaan & event | `errgroup` membatalkan ctx pada error pertama (mirip fail-fast); urutan/ownership event berubah |

## 9.9 Cara membaca proyek Go baru (generalisasi)

Checklist yang bisa dipakai di proyek berikutnya:

1. Baca `README` + `go.mod` (nama module, versi Go, dependency).
2. Lihat struktur folder & `package` tiap folder; temukan `main`.
3. Jalankan `go test ./...` dan `go run . -h` sebelum membaca kode.
4. Baca `main.go` dulu untuk melihat bagaimana komponen dirangkai.
5. Lihat API exported: `go doc ./...` atau `go doc <package>`.
6. Baca tes — sering lebih jelas dari dokumentasi tentang perilaku yang dijamin.
7. Trace satu happy path dan satu error path.
8. Catat: state bersama apa, siapa pemiliknya; goroutine apa yang hidup, siapa menutup channel;
   resource apa yang di-`defer`; exit code / error apa yang keluar.
9. Baru setelah itu baca detail algoritma.
