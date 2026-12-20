# Modul 5 — Interface & `io`

> Prasyarat: [Modul 4](04-error-handling.md). Estimasi: 60–90 menit.
> Contoh: `go run ./belajar/contoh/interfaceio`
> File proyek yang dibaca: `download/download.go:53-92,97-115`, `report.go:18-20,40-68,106-107`, `report_test.go:24-47`

## Tujuan

- Memahami interface di Go: **implisit**, cukup punya method-nya.
- Mengenal interface terpenting di stdlib: `error`, `fmt.Stringer`, `io.Reader`, `io.Writer`.
- Memakai `io.Copy`, `io.MultiWriter`, `io.LimitReader`, `io.Discard`.
- Memahami pola **decorator/wrapper**: membungkus `io.Writer` untuk menambah perilaku
  (`progressWriter`).
- Kenapa menerima `io.Writer` (bukan `*os.File`) membuat kode bisa dites.

## 5.1 Interface = kontrak method (implisit)

```go
type Writer interface {
	Write(p []byte) (n int, err error)
}
```

Tidak ada kata kunci `implements`. Tipe apa pun yang punya **semua method** dengan
signature yang cocok **otomatis** memenuhi interface itu.

```go
type hitungWriter struct { w io.Writer; n int64 }

func (h *hitungWriter) Write(p []byte) (int, error) {
	n, err := h.w.Write(p)
	h.n += int64(n)
	return n, err
}

// *hitungWriter otomatis adalah io.Writer — tanpa deklarasi apa pun.
var _ io.Writer = (*hitungWriter)(nil) // cek saat compile (opsional tapi berguna)
```

Interface kecil & banyak dipakai di Go:

| Interface | Method | Dipenuhi oleh |
|---|---|---|
| `error` | `Error() string` | `errors.New(...)`, error custom (Modul 4) |
| `fmt.Stringer` | `String() string` | method `String()` pada tipe apa pun → dipakai `%v`/`%s` |
| `io.Reader` | `Read(p []byte) (int, error)` | `os.File`, `strings.Reader`, `resp.Body`, `bytes.Buffer` |
| `io.Writer` | `Write(p []byte) (int, error)` | `os.File`, `bytes.Buffer`, `strings.Builder`, `sha256` hash, `io.Discard` |
| `io.Closer` | `Close() error` | `os.File`, `resp.Body` |

> `any` (alias `interface{}`) = "tipe apa pun". Hindari memakainya kalau ada interface
> yang lebih spesifik. Untuk mengambil nilai asli dari `any`/interface lain, pakai
> **type assertion** `x.(*bytes.Buffer)` atau **type switch** `switch v := x.(type)`.

## 5.2 `io.Reader` dan `io.Writer` — satu pasangan untuk semuanya

```go
r := strings.NewReader("belajar go\n") // io.Reader
var buf bytes.Buffer                   // io.Writer (juga Reader)

n, err := io.Copy(&buf, r)             // salin semua isi Reader → Writer
```

`io.Copy` membaca potongan (default 32 KB) dari `Reader` lalu memanggil `Writer.Write`
untuk tiap potongan. Karena semua I/O (file, jaringan, buffer, kompresi, hash)
memakai pasangan interface yang sama, semuanya bisa dirangkai:

```go
io.MultiWriter(&buf, sha256.New())   // satu tulisan → banyak tujuan
io.LimitReader(r, 4)                 // batasi byte yang dibaca
io.Discard                           // Writer yang membuang data (untuk tes/benchmark)
io.TeeReader(r, &buf)                // baca sambil menyalin ke Writer lain
```

## 5.3 Decorator: `io.Writer` yang membungkus `io.Writer`

Inilah trik di `download/download.go:97-115`:

```go
type progressWriter struct {
	w        io.Writer
	n        int64
	total    int64
	last     time.Time
	progress func(bytes, total int64)
}

func (pw *progressWriter) Write(p []byte) (int, error) {
	n, err := pw.w.Write(p)
	pw.n += int64(n)

	if pw.progress != nil && time.Since(pw.last) >= progressInterval {
		pw.last = time.Now()
		pw.progress(pw.n, pw.total)
	}
	return n, err
}
```

- `progressWriter` **adalah** `io.Writer` (punya `Write`) dan **punya** `io.Writer` (`pw.w`).
- Dipakai di `download.go:79-82`:

```go
pw := &progressWriter{w: tmp, total: total, progress: progress}
if _, err := io.Copy(pw, resp.Body); err != nil {
	return fetchResult{bytes: pw.n, total: total, err: err}
}
```

`io.Copy` tidak tahu (dan tidak peduli) bahwa `Writer`-nya sedang menghitung progress.
Itu **separation of concerns** lewat interface.

Kontrak yang harus dijaga saat mengimplementasikan `Write`: kembalikan jumlah byte
yang benar-benar tertulis dan error dari underlying writer — karena `io.Copy` memakai
nilai kembalian itu untuk tahu berapa yang sudah ditulis dan kapan berhenti.

## 5.4 `io.Writer` membuat kode bisa dites tanpa terminal

Proyek menerima `out io.Writer` di `newReport` (`report.go:40`), menyimpannya di
`report.out` (`report.go:19`), dan **tidak pernah** memanggil `fmt.Print` langsung ke
stdout — selalu `fmt.Fprintf(r.out, ...)`:

```go
// report.go:106-107
fmt.Fprintf(r.out, "  ✓ %-*s  %10s  %8s  %12s\n",
	r.nameWidth, name, formatBytes(ev.Bytes), formatDuration(ev.Duration), formatSpeed(ev.Bytes, ev.Duration))
```

Akibatnya:

| Pemanggil | `out` yang dikirim |
|---|---|
| `main.go:103` | `os.Stdout` (terminal asli) |
| `report_test.go:26-27` | `&buf` (`bytes.Buffer`) → tes bisa membaca & memeriksa teksnya |

Kalau `report` langsung memanggil `fmt.Println`, tes di `report_test.go` tidak mungkin
ada. Ini contoh nyata "terima interface, bukan tipe konkret".

## 5.5 Jalankan contohnya

```bash
go run ./belajar/contoh/interfaceio
```

Output terverifikasi:

```
   progress: 11
1) io.Copy: n=11 err=<nil> isi="belajar go\n" hitung=11 byte
2) MultiWriter: isi="belajar go\n" sha256=3395efc798c239776058613151a6697a5701b9ab19a8dc5f10ffb263d685e89c
3) Fprintf ke buffer: "  ✓ file.txt       12 B\n"
4) LimitReader: "0123"
5) writer 0 tipe: *bytes.Buffer
5) writer 1 tipe: io.discard
   progress: 12
5) writer 2 tipe: *main.hitungWriter
```

(Perhatikan baris `progress: 11` muncul **sebelum** baris `1)` karena callback
dipanggil di dalam `io.Copy` — persis seperti `EventProgress` dikirim di dalam `fetch`.)

## Latihan

1. Tulis writer `gantiA` yang membungkus `io.Writer` dan mengubah semua huruf `a`
   menjadi `A` saat menulis. Uji dengan `io.Copy(w, strings.NewReader("banana"))`.
   Berapa byte yang harus dikembalikan `Write`? (Petunjuk: jumlah byte **output**.)
2. Tulis writer yang menghitung jumlah baris (`\n`) lalu cetak setelah `io.Copy`.
   Bandingkan dengan `hitungWriter`.
3. Di contoh, bagian 2 memakai `io.MultiWriter(&buf2, h)` dengan `h := sha256.New()`.
   Ubah supaya memakai `io.TeeReader` saat membaca, lalu buktikan hasil hash-nya sama.
   Ini persis pola untuk fitur checksum (Lv 4 di README proyek).
4. Jelaskan dengan kata sendiri kenapa `newReport` menerima `io.Writer` alih-alih
   `*os.File`. Apa yang hilang kalau signature-nya `*os.File`?
5. Di `progressWriter.Write` (`download.go:105-115`), kenapa harus `return n, err`
   dari `pw.w.Write(p)`? Apa yang terjadi pada `io.Copy` kalau kita selalu
   `return len(p), nil`?
6. Coba `var _ io.Writer = (*hitungWriter)(nil)` — lalu hapus sementara method
   `Write` dan jalankan `go build ./belajar/contoh/interfaceio`. Apa pesan errornya?
   Kembalikan setelah selesai.
7. Tantangan: buat `type lineWriter struct { w io.Writer; lines int }` dengan method
   `Write` yang menambah `lines` tiap `\n`, lalu buat `String()` untuknya. Pakai
   `fmt.Fprintln(lw, "a")` dua kali dan tunjukkan `fmt.Sprintf("%v", lw)` mencetak
   `"2 baris"` (bukti `fmt.Stringer`).

## Checklist

- [ ] Saya paham interface di Go implisit — cukup punya method yang cocok.
- [ ] Saya bisa membuat tipe sendiri yang memenuhi `io.Writer` / `fmt.Stringer`.
- [ ] Saya paham alur `io.Copy(writer, reader)` dan kenapa decorator writer bekerja.
- [ ] Saya tahu fungsi `io.MultiWriter`, `io.TeeReader`, `io.LimitReader`, `io.Discard`.
- [ ] Saya bisa menjelaskan kenapa `newReport(out io.Writer, ...)` penting untuk tes.
- [ ] Saya bisa membaca `progressWriter` dan tahu kenapa nilainya tidak tercampur antar file.
