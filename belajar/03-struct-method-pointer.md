# Modul 3 — Struct, method, pointer

> Prasyarat: [Modul 2](02-tipe-data.md). Estimasi: 60–90 menit.
> Contoh: `go run ./belajar/contoh/structpointer`
> File proyek yang dibaca: `download/filename.go:19-24`, `download/download.go:13-18,25-29,97-115`, `download/pool.go:20-27`, `report.go:18-68`

## Tujuan

- Mendefinisikan struct, membuat nilainya, dan memakai `%v` / `%+v`.
- Menulis **method** dengan value receiver dan pointer receiver, serta tahu kapan pakai yang mana.
- Memahami salinan struct vs pointer ke struct.
- Mengenali pola "constructor" `NewXxx` (Go tidak punya `constructor` / `class`).

## 3.1 Struct

```go
type Job struct {
	ID   int
	URL  string
	Path string
}

j := Job{ID: 1, URL: "https://example.com/a.zip", Path: "downloads/a.zip"}
j.ID          // akses field
j.Path = "x"  // ubah field
```

- **Zero value struct**: `var j Job` → semua field bernilai nol (`0`, `""`, `nil`).
- Struct adalah **nilai**. `salinan := j` membuat salinan penuh; mengubah `salinan.URL`
  tidak menyentuh `j`.
- Urutan field penting untuk literal posisional (`Job{1, "u", "p"}`) — tapi itu rapuh;
  selalu pakai nama field (`Job{ID: 1, ...}`).
- Format print: `%v` menampilkan nilai, `%+v` menampilkan **nama field + nilai**,
  `%T` menampilkan tipe.

```go
fmt.Printf("%v\n",  j) // {1 https://example.com/a.zip downloads/a.zip}
fmt.Printf("%+v\n", j) // {ID:1 URL:https://example.com/a.zip Path:downloads/a.zip}
```

## 3.2 Method & receiver

Method = fungsi yang terikat ke tipe. Ditulis dengan **receiver** di antara `func` dan nama method.

```go
// Value receiver: menerima SALINAN. Untuk baca saja.
func (j Job) Label() string {
	return fmt.Sprintf("#%d %s", j.ID, j.URL)
}

// Pointer receiver: menerima ALAMAT struct asli. Untuk mengubah.
func (j *Job) GantiPath(p string) {
	j.Path = p
}
```

| | Value receiver `(c T)` | Pointer receiver `(c *T)` |
|---|---|---|
| Yang diterima | salinan | alamat asli |
| Bisa mengubah struct | tidak (perubahan hilang) | ya |
| Cocok untuk | tipe kecil, read-only, tipe seperti `time.Time` | hampir semua struct yang punya state / besar |

```go
type Counter struct{ n int }

func (c Counter) IncSalah() { c.n++ } // c adalah salinan → n asli tetap
func (c *Counter) Inc()     { c.n++ } // c menunjuk struct asli → n bertambah
```

**Pointer receiver otomatis**: kalau `c` bertipe `Counter` (bukan pointer) dan kamu
memanggil `c.Inc()`, Go otomatis mengirim `&c`. Sebaliknya `(*c).n` otomatis ditulis `c.n`.
Itu sebabnya kode bisa terlihat "tidak pakai pointer" padahal method-nya pointer receiver.

**Konvensi:** untuk satu tipe, pilih satu gaya receiver secara konsisten
(kalau ada satu method pointer receiver, biasanya semua method pointer receiver).

## 3.3 Constructor (pola `NewXxx`)

Go tidak punya `class`/`constructor`. Konvensinya fungsi `NewTipe(...) *Tipe`:

```go
func NewCounter(start int) *Counter { return &Counter{n: start} }
```

Proyek memakai pola ini di `newReport` (`report.go:40`):

```go
func newReport(out io.Writer, live bool, jobs []download.Job, outDir string, workers int, timeout time.Duration) *report
```

`report` punya banyak field internal yang harus diinisialisasi (map!) — `newReport`
mengisi semuanya sehingga pemanggil tidak perlu tahu detailnya.

## 3.4 Pointer dasar

```go
x := 10
p := &x     // p bertipe *int, berisi alamat x
*p = 20     // dereference: mengubah x lewat p
fmt.Println(x) // 20

var q *int  // nil pointer
fmt.Println(q == nil) // true — aman dibandingkan...
// fmt.Println(*q)     // ...tapi dereference nil PANIC
```

- Fungsi yang menerima `*T` bisa mengubah struct asli; `T` hanya menerima salinan.
- Slice, map, dan channel sudah berisi "pointer internal" — memodifikasi elemennya
  lewat salinan tetap mengubah data yang sama (itu kenapa map tidak perlu dikirim `*map`).

## 3.5 Di proyek ini

Semua "model data" di proyek adalah struct:

| Struct | Lokasi | Catatan |
|---|---|---|
| `Job` | `filename.go:19-24` | `ID`, `URL`, `Path`, `Err`; dikirim **by value** ke worker & event (tanpa pointer) |
| `Options` | `download.go:13-18` | konfigurasi `Run` |
| `fetchResult` | `download.go:25-29` | hasil internal satu file; **tidak exported** (huruf kecil) |
| `Event` | `pool.go:20-27` | pesan worker → main |
| `report` | `report.go:18-38` | state UI; **semua method-nya pointer receiver** (`func (r *report) Update(...)`, `Finish`, dst) |
| `progressWriter` | `download.go:97-103` | method `Write` pointer receiver (menambah `n`) |

Kenapa `report` memakai pointer receiver? Karena `Update` mengubah `r.finished`,
`r.bytesByID`, dst. Kalau receiver-nya value, semua perubahan hilang dan report tidak
akan pernah menghitung apa-apa.

Kenapa `Job` dikirim sebagai nilai (bukan `*Job`) di `Event`? Karena setelah
`Plan`, `Job` tidak pernah diubah lagi — aman dibagikan sebagai salinan, dan tidak ada
risiko dua goroutine mengubah struct yang sama.

## 3.6 Jalankan contohnya

```bash
go run ./belajar/contoh/structpointer
```

Output terverifikasi:

```
1) %v : {1 https://example.com/a.zip downloads/a.zip}
1) %+v: {ID:1 URL:https://example.com/a.zip Path:downloads/a.zip}
1) label: #1 https://example.com/a.zip
2) asli: https://example.com/a.zip
2) salinan: https://example.com/lain.zip
3) setelah GantiPath: downloads/baru.zip
4) counter: 2 (IncSalah tidak menambah)
5) slice of struct: [{ID:1 URL:a Path:out/a.bin} {ID:2 URL:b Path:out/b.bin}]
6) download.Job: ID=1 URL=https://example.com/laporan.pdf file=laporan.pdf err=<nil>
```

## Latihan

1. Sebelum menjalankan contoh, **prediksi** outputnya baris per baris. Lalu jalankan
   dan bandingkan. Bagian mana yang salah dugaan?
2. Tambahkan method `func (j Job) NamaFile() string` ke contoh: kembalikan
   `filepath.Base(j.Path)` kalau `Path != ""`, selain itu `"-"`. Uji pada `Job` dari
   `download.Plan` yang valid dan yang error (`ftp://...`).
3. Ubah `Inc()` di contoh menjadi value receiver. Berapa nilai `counter` sekarang?
   Jelaskan kenapa.
4. Di contoh bagian 5, ganti `for i := range jobs { jobs[i].Path = ... }` dengan
   `for _, j := range jobs { j.Path = ... }`. Bandingkan outputnya dan jelaskan.
5. Kenapa `report` di proyek tidak dibuat dengan `var r report` lalu field-nya diisi satu
   per satu? Baca `report.go:40-68`.
6. Tambahkan method `func (j Job) String() string` ke contoh yang mengembalikan
   `j.Label()`. Bagaimana output `%v` dan `%+v` berubah? (Ini jembatan ke Modul 5:
   `String()` adalah method dari interface `fmt.Stringer`.)
7. Tantangan: buat `type Downloadable struct { URL string; Size int64 }` dengan method
   `AddSize(n int64)` (pointer receiver) dan `Human() string` (value receiver). Tunjukkan
   bahwa `AddSize` mengubah, `Human` tidak.

## Checklist

- [ ] Saya bisa mendefinisikan struct dan membuatnya dengan named fields.
- [ ] Saya bisa menjelaskan beda `%v` dan `%+v`.
- [ ] Saya tahu beda value vs pointer receiver dan kapan masing-masing dipakai.
- [ ] Saya paham struct itu nilai (disalin) dan pointer itu alamat.
- [ ] Saya bisa mengenali pola `NewXxx` di proyek (`newReport`) dan menjelaskan kenapa pakai `*report`.
- [ ] Saya tahu kenapa `for _, j := range jobs` tidak bisa mengubah elemen slice asli.
