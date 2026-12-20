# downloader

Concurrent file downloader pakai **worker pool** + goroutine + channel + context —
Level 3 dari jalur belajar. Stdlib saja, tanpa dependency.

## Jalanin

Dari folder `downloader`:

```bash
go run . -j 4 -o downloads https://example.com/a.zip https://example.com/b.pdf
go run . -j 2 -timeout 10s https://example.com/a.zip https://example.com/404.zip
go run . https://example.com/a.zip          # pakai default: 4 worker, folder downloads, timeout 30s
```

| Flag | Default | Keterangan |
|---|---|---|
| `-j int` | `4` | Jumlah worker paralel. `< 1` dianggap `1`; otomatis dibatasi jumlah URL |
| `-o string` | `downloads` | Folder output (dibuat otomatis) |
| `-timeout duration` | `30s` | Timeout **per file**; `0` = tanpa timeout |

```bash
go build -o downloader.exe .    # kalau mau biner
./downloader.exe -h             # bantuan
```

Mau berhenti di tengah jalan? `Ctrl+C` — unduhan dibatalkan dengan rapi
(temp file dihapus, tidak ada file setengah jadi, ringkasan tetap dicetak).

## Contoh output

```
Mengunduh 5 URL → downloads (3 worker, timeout 2s per file)

  ✗ missing.zip              HTTP 404 Not Found
  ✓ ok.txt                         23 B     401ms        57 B/s
  ✗ ftp://example.com/a.zip  skema "ftp" tidak didukung (pakai http atau https)
  ✓ big.bin                      2.0 MB     525ms      3.8 MB/s
  ✗ slow.bin                 timeout setelah 2s

Ringkasan: 2 berhasil, 3 gagal, 0 dibatalkan — 2.0 MB dalam 2.261s
```

- Baris `✓` = sukses (ukuran, durasi, kecepatan). `✗` = gagal (alasannya).
  `-` = dibatalkan. Baris hasil dicetak dalam urutan selesai (bukan urutan URL).
- **Exit code:** `0` semua sukses · `1` ada yang gagal / argumen salah · `130` dibatalkan Ctrl+C.
- Kalau stdout itu terminal (TTY), saat berjalan ada satu baris status live yang
  di-update dengan `\r`:

  ```
    [####------] 2/5 selesai | 41.2 MB terunduh | 2 aktif | 0 gagal
  ```

  Kalau output di-pipe/redirect (bukan TTY), baris status dilewati — cuma baris
  hasil + ringkasan (biar log bersih). Sengaja tanpa ANSI escape, jadi aman di
  terminal Windows.
- Nama file diambil dari path URL. Kalau nama sudah dipakai URL lain atau sudah
  ada di folder output → diberi suffix `-1`, `-2`, ... (`file.txt` → `file-1.txt`).
  **File lama tidak pernah ditimpa.**
- Hanya HTTP `200 OK` yang dianggap sukses. URL invalid (bukan http/https) dihitung
  gagal, URL lain tetap jalan.

## Konsep yang dipakai (ringkas)

| Konsep | Di proyek ini |
|---|---|
| **Goroutine** | 1 feeder + N worker (N = `-j`) + 1 closer. Download itu I/O-bound: nunggu jaringan, jadi paralel bikin total waktu ≈ file paling lambat |
| **Worker pool** | Worker membaca dari `jobsCh` yang sama; tiap job diambil tepat satu worker. Batas `-j` mencegah 1000 koneksi sekaligus |
| **Channel** | `jobsCh` (unbuffered, antrean Job) dan `events` (buffered `workers*4+1`, laporan Event buat main) |
| **`sync.WaitGroup`** | `wg.Add(1)` per worker, `defer wg.Done()`, lalu closer `wg.Wait()` → `close(events)` |
| **Context** | `signal.NotifyContext` (Ctrl+C) + `context.WithTimeout` per file ke `http.NewRequestWithContext` |
| **Ownership, bukan mutex** | `main` satu-satunya konsumen `events` → satu-satunya pemilik state UI/ringkasan. Worker tidak pernah print langsung, cuma kirim Event |
| **Tulis atomik** | Unduh ke temp file di folder output → `Close` → `os.Rename` ke nama final. Gagal/cancel → temp dihapus, file final tidak pernah setengah jadi |

Kenapa tidak ada `sync.Mutex` di sini padahal `todo-api` pakai? Karena tidak ada
state bersama yang diubah banyak goroutine: nama file sudah ditentukan sebelum
worker mulai, dan semua komunikasi lewat channel. Bandingkan dengan `store/store.go`
di `todo-api`.

## Alur lengkap

```
main.go
  │ 1. flag.Parse → urls, -j, -o, -timeout  (tanpa URL → usage, exit 1)
  │ 2. ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
  │ 3. os.MkdirAll(outDir)                       gagal → exit 1
  │ 4. jobs := download.Plan(urls, outDir)       validasi URL + nama unik (1 goroutine)
  │ 5. events := download.Run(ctx, jobs, opts)
  │           │
  │           ├─ feeder goroutine
  │           │    for _, job := range jobs {
  │           │        select {
  │           │        case jobsCh <- job:        // tunggu worker siap (backpressure)
  │           │        case <-ctx.Done(): return  // cancel → berhenti
  │           │        }
  │           │    }
  │           │    close(jobsCh)
  │           │
  │           ├─ worker × N: for job := range jobsCh → runJob(...)
  │           │      EventStart
  │           │      fetch(): ctx+timeout → GET → cek 200
  │           │              → CreateTemp di outDir → io.Copy (progressWriter)
  │           │              → Close → Rename(temp, job.Path)
  │           │              → error? Remove(temp), EventDone{Err}
  │           │      EventDone{Bytes, Duration, Err}
  │           │
  │           └─ closer goroutine: wg.Wait(); close(events)
  │
  └─ 6. for ev := range events → report.Update(ev)   ← satu-satunya yang menyentuh state UI
     7. report.Finish() → ringkasan → exit code (0 / 1 / 130)
```

Pembatalan: Ctrl+C → `ctx` cancel → feeder berhenti & menutup `jobsCh`; request
in-flight dihentikan lewat context → `context.Canceled` → temp dihapus; job yang
belum sempat mulai tidak mengirim event dan dihitung "dibatalkan" oleh report.

Timeout: hanya `reqCtx` file itu yang kena `DeadlineExceeded`; worker lain dan
file lain tidak terpengaruh.

## Struktur proyek

```
downloader/
├── go.mod
├── README.md
├── main.go               CLI: flag, signal ctx, MkdirAll, Plan, Run, report, exit code
├── report.go             render Event → terminal + baris status live + ringkasan + formatBytes
├── report_test.go        tes exit code 0/1/130, ringkasan, pesan timeout, mode live, formatBytes
└── download/
    ├── filename.go       Job + Plan(): validasi URL, nama aman (Windows), dedupe case-insensitive
    ├── download.go       Options + fetch(): GET → 200 → temp → io.Copy → close → rename + progressWriter
    ├── pool.go           Event/EventKind + Run(): feeder, worker pool, closer + runJob
    └── download_test.go  httptest: sukses, progress, 404, timeout, cancel (2x), batas worker, nama file
```

Pemisahan tanggung jawab:
- `download/` = logika + concurrency; **tidak pernah print ke stdout**, cuma kirim `Event` → gampang dites.
- `main.go` + `report.go` = CLI & tampilan.
- Persis pola dua proyek sebelumnya: logika inti terpisah dari front-end.

## Belajar dulu yang ini (baca code-nya!)

1. `download/pool.go` — kenapa `jobsCh` unbuffered tapi `events` buffered `workers*4+1`?
   Apa efeknya kalau `events` juga unbuffered?
2. `download/pool.go` — kenapa `close(events)` dikerjakan di goroutine closer setelah
   `wg.Wait()`, bukan langsung di `Run`? (Petunjuk: `Run` harus langsung return
   channel-nya; kalau `Run` menunggu `wg.Wait()`, worker bisa deadlock karena
   tidak ada yang membaca `events`.)
3. `download/download.go` — kenapa file temp dibuat di folder output
   (`filepath.Dir(job.Path)`), bukan di `os.TempDir()`? Kenapa `tmp.Close()` wajib
   sebelum `os.Rename` (terutama di Windows)?
4. `download/download.go` — kenapa timeout pakai `context.WithTimeout` per request,
   bukan `http.Client.Timeout`?
5. `download/filename.go` — kenapa `Plan` dijalankan sebelum worker? Apa yang bisa
   terjadi kalau tiap worker memilih nama file sendiri?
6. `report.go` — kenapa report tidak perlu mutex? Siapa yang memanggil `Update`?
7. `download/download.go` — kenapa `progressWriter` langsung lapor di Write pertama
   (liat inisialisasi `last`), lalu di-throttle `100ms`?

## Coba sendiri (bukti konsep)

1. **Paralel vs berurutan**: unduh beberapa file besar dengan `-j 1` lalu `-j 4`,
   bandingkan waktu total di ringkasan.
2. **Gagal satu, jalan semua**: campur URL valid + URL 404 → yang valid tetap
   sukses, exit code 1.
3. **Timeout per file**: tambah `-timeout 100ms` ke file lambat → hanya file itu
   yang timeout; file lain normal.
4. **Tidak menimpa**: jalankan perintah yang sama dua kali → run kedua menghasilkan
   `nama-1.ext`; file pertama isinya tidak berubah.
5. **Tes**: `go test ./... -v` — baca nama-nama tesnya; itu dokumentasi perilaku
   yang dijamin.
6. **Ctrl+C**: unduh file besar, tekan `Ctrl+C` → cek folder output tidak berisi
   file setengah jadi atau temp `.download-*`; exit code 130.

## Tes

```bash
go test ./...
go vet ./...
gofmt -l .
```

Soal **race detector** (`-race`): di mesin ini `CGO_ENABLED=0` dan `gcc` tidak
terpasang, jadi `go test -race` belum bisa jalan (butuh cgo + C compiler). Sebagai
gantinya, keamanan concurrency diuji fungsional: `TestWorkerLimit` menghitung
jumlah request in-flight maksimum pakai `atomic` dan memastikan tidak pernah
melebihi `-j`. Kalau nanti mau coba `-race`: install mingw-w64 (atau jalankan di
WSL/Linux), lalu `CGO_ENABLED=1 go test -race ./...`.

## Latihan (increasing difficulty)

- [ ] **Lv 1** — Flag `-f urls.txt`: baca daftar URL dari file (satu per baris, skip
      baris kosong dan komentar `#`), gabung dengan URL posisi.
- [ ] **Lv 2** — Flag `-retries N` dengan exponential backoff: retry hanya untuk
      error transient (error jaringan, HTTP 429, 5xx); **jangan** retry 404/400;
      tetap Hormati ctx (jangan retry kalau dibatalkan/timeout user).
- [ ] **Lv 3** — Tampilkan kecepatan/ETA real-time per file, atau progress bar
      multi-baris (hati-hati Windows: tetap tanpa ANSI, atau deteksi dukungan).
- [ ] **Lv 4** — Flag `-sha256 <hex>`: verifikasi checksum sambil mengunduh
      (`io.TeeReader` / `io.MultiWriter` ke `crypto/sha256`), hapus file kalau tidak cocok.
- [ ] **Lv 5** — Flag `-fail-fast`: error pertama membatalkan semua job lewat
      `context.WithCancel` turunan; pastikan job antre dihitung dibatalkan.
- [ ] **Lv 6** — Ganti worker pool manual (`pool.go`) dengan
      `golang.org/x/sync/errgroup` + `SetLimit`, lalu bandingkan mana yang lebih
      gampang dibaca dan apa yang hilang/bertambah.

## Materi belajar terstruktur (dari nol sampai paham proyek ini)

Proyek ini Level 3 — cocok sebagai proyek capstone, bukan materi pertama. Materi
belajar bertahap yang memakai proyek ini sebagai contoh (Modul 0–9 + lampiran, plus
contoh yang bisa dijalankan di `belajar/contoh/`) ada di:

**[belajar/README.md](belajar/README.md)** — peta jalan, jadwal 6 minggu, cara pakai.

Ringkas: Modul 0 alat → 1 fondasi → 2 slice/map/string → 3 struct/method/pointer →
4 error → 5 interface/io → 6 concurrency → 7 context → 8 testing → 9 bedah proyek ini.

## Lanjut setelah ini

Masih Level 3: **Simple Web Scraper** — pola worker pool yang sama, tinggal ganti
"unduh file" jadi "ambil halaman + ekstrak link". Atau lanjut Level 4: project
dengan database (SQLite), mis. URL shortener atau blog API.
