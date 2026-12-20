# Modul 1 — Fondasi: package, fungsi, variabel, kontrol

> Prasyarat: [Modul 0](00-persiapan.md). Estimasi: 60–90 menit.
> Contoh: `go run ./belajar/contoh/fondasi`
> File proyek yang dibaca: `main.go:33-39`, `main.go:39-116`, `report.go:211-229`, `download/download.go:72-77,107-109`

## Tujuan

- Menulis program `package main` dengan fungsi `main` dan `import` yang benar.
- Memakai `var`, `:=`, konstanta, dan memahami **zero value**.
- Menguasai `if` (dengan init statement), `for` (tiga gaya), `switch`, `defer`.
- Menulis fungsi dengan banyak nilai kembali, parameter variadic, dan **fungsi sebagai nilai (callback)**.

## 1.1 Package, import, dan `main`

```go
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println("halo")
}
```

- `package main` + `func main()` = program yang bisa dijalankan.
- `import` ditulis dalam tanda kurung dan **tidak boleh ada yang tidak terpakai** (Go menolak compile).
- Program Go selalu mulai dari `main()` di package `main`.

Di proyek ini `main` sengaja dibuat sangat tipis (`main.go:33-35`):

```go
func main() {
	os.Exit(run(os.Args[1:]))
}
```

`run(args []string) int` (`main.go:39`) mengembalikan **exit code**. `os.Exit(code)`
menghentikan program dengan kode itu. Kenapa tidak semua logika ditulis di `main`?
Karena `main` tidak bisa dipanggil dari tes — `run(args)` bisa.

## 1.2 Variabel, zero value, konstanta

```go
var nama string = "downloader" // var dengan tipe eksplisit
workers := 4                   // := hanya boleh di DALAM fungsi; tipe disimpulkan (int)
var timeout int                // tanpa nilai → ZERO VALUE: 0 (bukan nil!)
var err error                  // zero value error = nil
```

Zero value penting di Go karena Go **tidak punya nilai "undefined"**:

| Tipe | Zero value |
|---|---|
| `int`, `int64`, `float64` | `0` |
| `string` | `""` |
| `bool` | `false` |
| pointer, slice, map, func, interface, channel | `nil` |
| `struct` | semua field-nya zero value |

```go
const MaxWorker = 8 // konstanta

const (
	LevelDasar = iota // 0
	LevelMenengah     // 1
	LevelLanjut       // 2
)
```

`iota` diulang otomatis per baris di dalam blok `const` — dipakai proyek untuk
`EventKind` (kamu lihat di Modul 2).

## 1.3 Kontrol alur

### `if` dengan init statement

```go
if n := len(os.Args); n > 1 {
	fmt.Println("ada", n-1, "argumen")
} else {
	fmt.Println("tidak ada argumen")
}
// n tidak terlihat di luar if
```

Ini idiomatik banget di Go, terutama untuk error:

```go
if err := os.MkdirAll(*outDir, 0o755); err != nil {
	fmt.Fprintln(os.Stderr, "error: membuat folder output:", err)
	return 1
}
```

### `for` — satu-satunya loop

```go
for i := 1; i <= 3; i++ { }   // klasik
for total > 3 { total-- }      // gaya "while"
for i, v := range slice { }    // index + nilai
for _, v := range slice { }    // nilai saja (_ = buang)
for i := range slice { }       // index saja
for { break }                  // loop tak terbatas
```

### `switch`

```go
switch {
case workers > 8:
	fmt.Println("terlalu banyak")
case workers >= 2:
	fmt.Println("paralel")
default:
	fmt.Println("berurutan")
}
```

- Tidak perlu `break` di akhir `case` (Go tidak fall-through otomatis).
- `switch x := ...; x { ... }` dan `switch` dengan banyak ekspresi `case a, b:` juga ada.

### `defer`

`defer` menjadwalkan pemanggilan saat fungsi **selesai** (atau saat `panic`), dengan
urutan **LIFO** (terakhir didaftarkan, pertama dijalankan).

```go
func() {
	for i := 1; i <= 3; i++ {
		defer fmt.Println(i)
	}
	fmt.Println("badan selesai")
}()
// output: badan selesai, 3, 2, 1
```

Dipakai proyek di `download/download.go:72-77` — perhatikan bahwa `defer` berupa
**closure** (fungsi tanpa nama) karena isinya butuh variabel `renamed`/`tmpName`:

```go
renamed := false
defer func() {
	if !renamed {
		tmp.Close() // tutup dulu baru hapus (wajib di Windows)
		os.Remove(tmpName)
	}
}()
```

> Catatan: argumen fungsi yang di-`defer` dievaluasi **saat baris `defer` dieksekusi**,
> bukan saat dijalankan. Karena itu `defer tmp.Close()` setelah `tmp` diisi nilai benar,
> sedangkan `defer` closure mengambil nilai terbaru ketika closure jalan.

## 1.4 Fungsi

```go
// banyak nilai kembali
func minMax(nilai ...int) (int, int) { ... }   // nilai ...int = variadic (0..n argumen)

// named result (berguna + bisa diubah di defer)
func hitung() (n int) {
	defer func() { n++ }()
	return 5 // hasil akhirnya 6
}
```

**Fungsi adalah nilai (first-class).** Kamu bisa menyimpan fungsi di variabel,
mengirimnya sebagai parameter, dan mengembalikannya. Fungsi tanpa nama = **closure**
(bisa menangkap variabel di sekitarnya).

Di proyek, `fetch` menerima callback progress (`download.go:41`):

```go
func fetch(ctx context.Context, client *http.Client, job Job, timeout time.Duration, progress func(bytes, total int64)) fetchResult
```

dan worker mengisinya dengan closure (`pool.go:107-109`):

```go
res := fetch(ctx, client, job, timeout, func(bytes, total int64) {
	events <- Event{Kind: EventProgress, Job: job, Bytes: bytes, Total: total}
})
```

Ini yang membuat `fetch` tetap "tidak tahu apa-apa soal UI": ia hanya memanggil
callback yang diberikan.

## 1.5 Di proyek ini

- `main.go:33-35` — `main` cuma memanggil `run` dan meneruskan exit code.
- `report.go:211-222` — `formatBytes`: `if` + `for` + indexing string (`"KMGTPE"[exp]`):

  ```go
  func formatBytes(n int64) string {
  	const unit = 1024
  	if n < unit {
  		return fmt.Sprintf("%d B", n)
  	}
  	div, exp := int64(unit), 0
  	for v := n / unit; v >= unit; v /= unit {
  		div *= unit
  		exp++
  	}
  	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
  }
  ```

- `report.go:224-229` — `formatDuration`: `if` sederhana + method `time.Duration`.
- `main.go:39-116` — `run()`: satu fungsi panjang berisi flag, validasi, `MkdirAll`,
  `signal.NotifyContext`, lalu loop `for ev := range events` (kamu akan paham
  seluruhnya setelah Modul 6–7).

## 1.6 Jalankan contohnya

```bash
go run ./belajar/contoh/fondasi
```

Output yang sudah diverifikasi:

```
1) var: nama="downloader" workers=4 timeout=0 level=1
2) if init: tidak ada argumen tambahan (normal kalau dijalankan tanpa flag)
3) for/range: index=0 nilai=a
3) for: total akhir = 3
4) switch: paralel, worker = 4
5) minMax: min=1 max=9
6) defer: badan fungsi selesai dulu
6) defer urutan: 3
6) defer urutan: 2
6) defer urutan: 1
7) sanitize: laporan_final_.pdf
```

## Latihan

1. **Tanpa copy-paste**, tulis ulang fungsi `formatBytes` dari ingatan di file baru.
   Uji dengan nilai: `0`, `1023`, `1024`, `1536`, `1048576`, `1073741824`. Hasil yang
   diharapkan ada di `report_test.go:130-146` (`0 B`, `1023 B`, `1.0 KB`, `1.5 KB`,
   `1.0 MB`, `1.0 GB`).
2. Di contoh `fondasi`, tulis ulang blok `for total > 3 { total-- }` memakai gaya `for`
   klasik (mulai, kondisi, post) tanpa mengubah hasil.
3. Ganti `switch` di contoh dengan `if/else if/else` (output harus sama), lalu
   kembalikan lagi ke `switch`. Versi mana yang lebih jelas untuk 3 kondisi?
4. Baca `main.go:63-93`. Tulis ulang alurnya dalam 5 bullet: apa yang terjadi setelah
   `fs.Parse(args)`? Kapan program mengembalikan `1`?
5. Baca `download/download.go:70-92` dan jawab: (a) kenapa cleanup-nya memakai `defer`
   closure, bukan `defer os.Remove(tmpName)`? (b) kenapa `tmp.Close()` dipanggil
   eksplisit sebelum `os.Rename`, padahal nanti tetap ditutup lagi?
6. Tantangan: tambahkan fungsi `func terbesar(nilai ...int) int` ke contoh `fondasi`
   yang mengembalikan nilai terbesar; kalau tanpa argumen, kembalikan `0`.

## Checklist

- [ ] Saya bisa membuat program `package main` dan tahu aturan `import`.
- [ ] Saya paham zero value dan kenapa `var total int` adalah `0`.
- [ ] Saya bisa menulis `if` dengan init statement, ketiga gaya `for`, dan `switch`.
- [ ] Saya bisa menjelaskan urutan eksekusi `defer`.
- [ ] Saya paham fungsi bisa dikirim sebagai parameter (callback) dan tahu di mana proyek melakukannya.
