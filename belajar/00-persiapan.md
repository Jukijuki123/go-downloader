# Modul 0 — Persiapan & alat

> Prasyarat: tidak ada. Estimasi: 45–60 menit.
> Tujuan: bisa menjalankan, menguji, dan memeriksa proyek ini dari terminal.

## Tujuan

- Memahami cara Go mengorganisasi kode: **module → package → file → fungsi**.
- Hafal perintah harian: `go run`, `go build`, `go test`, `go vet`, `gofmt`, `go doc`.
- Bisa membaca dan mengikuti pesan error compiler.
- Menjalankan proyek `downloader` dan tesnya tanpa mengubah apa pun.

## 0.1 Cek instalasi

```bash
go version
go env GOPATH GOMODCACHE CGO_ENABLED
```

Kalau `go` belum ada, install dari <https://go.dev/dl/>. Proyek ini dikembangkan dengan
Go 1.27.1 di Windows; Linux/macOS juga jalan (kecuali beberapa perilaku fs yang dijelaskan
di Modul 9).

## 0.2 Module, package, dan import path

Di Go tidak ada file project/solution seperti di IDE lain. Struktur dasarnya:

```
downloader/                 ← folder module (ada go.mod di dalamnya)
├── go.mod                  ← nama module + versi Go
├── main.go                 ← package main   (program yang dijalankan)
├── report.go               ← package main   (file lain di package yang sama)
├── download/
│   ├── filename.go         ← package download
│   ├── download.go         ← package download
│   └── pool.go             ← package download
```

Isi `go.mod` proyek ini:

```go
module downloader

go 1.27.1
```

Artinya:

- **Nama module** adalah `downloader`. Package di dalam subfolder punya import path
  `<module>/<folder>` → `downloader/download`.
- Semua file `.go` dalam **satu folder** harus berisi `package` yang sama. Karena itu
  `main.go` dan `report.go` sama-sama `package main` dan bisa saling memanggil fungsi
  tanpa `import`.
- `main.go` meng-import package internal miliknya sendiri:

```go
import "downloader/download"
```

- File `*_test.go` juga bagian dari package itu. `report_test.go` memakai
  `package main` (bisa mengakses fungsi privat seperti `newReport`), dan
  `download_test.go` memakai `package download`.

Konsep yang perlu dihafal: **identifikasi exported dimulai dari huruf kapital**.
`download.Plan`, `download.Run`, `download.Job` bisa dipanggil dari `main`; `fetch`,
`uniqueName`, `runJob` (huruf kecil) hanya bisa dipakai di dalam package-nya.

## 0.3 Perintah harian

Semua dijalankan dari folder `downloader/`:

| Perintah | Gunanya |
|---|---|
| `go run .` | Compile lalu jalankan package main di folder ini (`.`) |
| `go run ./belajar/contoh/fondasi` | Jalankan contoh di subfolder tertentu |
| `go build -o downloader.exe .` | Hasilkan biner tanpa menjalankannya |
| `go test ./...` | Jalankan semua tes di folder ini dan semua subfolder |
| `go test ./download -run TestPlanNames -v` | Tes tertentu saja, verbose |
| `go vet ./...` | Cari bug yang biasanya luput (format string salah, dll) |
| `gofmt -l .` | Tampilkan file yang formatnya belum standar |
| `gofmt -w .` | Format ulang semua file (aman, tidak mengubah arti) |
| `go doc ./download Job` | Lihat dokumentasi tipe `Job` dari terminal |
| `go mod tidy` | Rapikan `go.mod`/`go.sum` sesuai import yang benar-benar dipakai |

Perhatikan `...` (tiga titik) artinya "folder ini dan semua turunannya", sedangkan `.`
artinya "folder ini saja".

## 0.4 Langkah pertama: jalankan proyek apa adanya

Copy-paste ke terminal:

```bash
go test ./... -count=1            # harus lulus semua
go vet ./...                      # harus tidak ada output
gofmt -l .                        # harus tidak ada output
go run . -h                       # lihat bantuan CLI
```

Output `go run . -h` yang diharapkan:

```
downloader - unduh banyak file secara paralel

Pemakaian:
  downloader [flag] <url>...

Flag:
  -j int
    	jumlah worker paralel (minimal 1) (default 4)
  -o string
    	folder output (default "downloads")
  -timeout duration
    	timeout per file; 0 = tanpa timeout (default 30s)

Contoh:
  downloader -j 4 -o downloads https://example.com/a.zip https://example.com/b.pdf
  downloader -j 2 -timeout 10s https://example.com/a.zip https://example.com/404.zip
```

Proyek tanpa argumen memberi error dan exit code 1:

```bash
go run . ; echo "exit=$?"
# error: minimal satu URL harus dikasih
# ... usage ...
# exit=1
```

> `go run` membungkus exit code program jadi 1 untuk dirinya sendiri; kalau mau melihat
> exit code asli (mis. 130 untuk Ctrl+C), build dulu: `go build -o downloader.exe .` lalu
> jalankan `./downloader.exe ...`.

## 0.5 Membaca pesan error compiler

Go sangat literal. Formatnya selalu `file:baris:kolom: pesan`. Contoh kalau kita salah
ketik `fmt.Printfln`:

```
# downloader/download
download\download.go:80:23: undefined: fmt.Printfln
```

Artinya: di `download\download.go`, baris 80, kolom 23 ada nama yang tidak dikenal.
Yang perlu dilakukan: buka file itu di baris tersebut, baca pesannya, perbaiki.

Dua error khas pemula:

| Pesan | Arti |
|---|---|
| `imported and not used: "os"` | Ada import yang tidak dipakai. Go melarang import/var tak terpakai. Hapus. |
| `declared and not used: x` | Variabel lokal `x` tidak pernah dipakai. Go ketat soal ini. |
| `syntax error: unexpected newline` | Biasanya kurung kurawal `{` tidak boleh ditaruh di baris terpisah (di Go `func f()` lalu `{` di baris baru = salah). |
| `cannot use ... as type ...` | Tipe tidak cocok; baca jenis kiri dan kanan. |

## 0.6 `go doc` — dokumentasi di terminal

Daripada membuka browser, coba:

```bash
go doc ./download              # ringkasan package download
go doc ./download Job          # struct Job
go doc ./download Options      # struct Options
go doc net/http.Client.Do
go doc context.WithTimeout
```

Ini kebiasaan yang bagus: sebelum menebak signature fungsi stdlib, `go doc` dulu.

## 0.7 File `.gitignore` dan kebersihan

Proyek ini mengabaikan folder `downloads/` dan `*.exe`. Jadi hasil eksperimen download
tidak mengotori `git status`. Jangan lupa: kalau kamu mengubah kode proyek untuk
eksperimen, kembalikan dengan `git restore .` (atau `git checkout -- <file>`).

## Latihan

1. Jalankan `go test ./... -v` dan catat nama package yang lulus (`downloader` dan
   `downloader/download`). Berapa tes yang ada di masing-masing package?
2. Jalankan `go doc ./download`, lalu cari: mana saja fungsi yang exported (huruf kapital)?
3. Jalankan `go run . -j 0 -o downloads ftp://example.com/a.zip` (tidak butuh internet
   karena URL-nya ditolak sebelum koneksi). Berapa worker yang dilaporkan di baris
   pertama? Kenapa tidak error? Petunjuk: `main.go:86-93`.
4. Buat file sementara `coba.go` di folder proyek dengan `package main`, `import "os"`,
   dan fungsi kosong `func coba() {}` yang tidak memakai `os`. Apa pesan compiler? Lalu
   hapus file itu. (Fungsinya jangan dinamai `main` supaya tidak bentrok dengan `main.go`.)
5. Jalankan `go test ./download -run TestPlanNames -v`. Baris paling bawah menyebut
   apa? Coba juga `go test ./download -run TestPlanNames -cover`.

## Checklist

- [ ] Saya bisa menjelaskan beda *module*, *package*, dan *folder*.
- [ ] Saya tahu kenapa `Plan` bisa dipanggil dari `main` tetapi `fetch` tidak.
- [ ] Saya bisa menjalankan `go run . -h`, `go test ./...`, `go vet ./...`, `gofmt -l .`.
- [ ] Saya bisa memakai `go doc` untuk mencari signature fungsi.
- [ ] Saya paham arti 3 pesan error compiler di tabel 0.5.
