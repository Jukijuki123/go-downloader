# Modul 4 — Error handling

> Prasyarat: [Modul 3](03-struct-method-pointer.md). Estimasi: 60–90 menit.
> Contoh: `go run ./belajar/contoh/error`
> File proyek yang dibaca: `download/filename.go:46-61`, `download/download.go:25-29,41-93`, `download/pool.go:97-118`, `report.go:104-150`

## Tujuan

- Memahami `error` sebagai **nilai biasa** (interface), bukan exception.
- Menerapkan pola `if err != nil { return ..., err }` dan `%w` untuk membungkus error.
- Memakai `errors.Is`, `errors.As`, sentinel error, dan custom error type.
- Membedakan "error yang diharapkan" (dibungkus & dicek) vs bug (panic).
- Melihat bagaimana error diteruskan lewat struct (`Job.Err`, `fetchResult.err`, `Event.Err`).

## 4.1 `error` itu interface

Definisi di package `builtin`/`errors` sangat sederhana:

```go
type error interface {
	Error() string
}
```

Artinya **apa saja yang punya method `Error() string` adalah error** — tidak perlu
mendeklarasikan "implements". Karena itu:

```go
errors.New("url kosong")            // error sederhana (nilai teks)
fmt.Errorf("unduh %s: %w", url, err) // error dengan format + bungkus error lain
```

**Tidak ada `try/catch`.** Error dikembalikan sebagai nilai ke-2 (konvensinya: error
selalu nilai **terakhir**):

```go
f, err := os.Open(name)
if err != nil {
	return err // atau: return fmt.Errorf("buka %s: %w", name, err)
}
defer f.Close()
```

Aturan praktis:

1. Cek error **segera** setelah dipanggil.
2. Tambahkan konteks saat membungkus (`"buka config: %w"`), jangan cuma `return err`
   berulang-ulang tanpa informasi.
3. Jangan `panic` untuk error yang wajar (file tidak ada, HTTP 404, input salah).
   `panic` hanya untuk bug programmer (index di luar batas, invariant rusak).
4. Jangan `log.Fatal` di dalam package/library — biarkan pemanggil (di proyek: `main`)
   yang memutuskan exit code.

## 4.2 Membungkus error: `%w` vs `%v` dan `errors.Is`

```go
var ErrKosong = errors.New("url kosong") // sentinel error (nilai pembanding)

err := fmt.Errorf("unduh: %w", ErrKosong) // %w = WRAP
errors.Is(err, ErrKosong) // true  → menelusuri rantai bungkus
err == ErrKosong          // FALSE → error sudah dibungkus, ini objek berbeda
```

Kalau pakai `%v` (bukan `%w`), pesannya sama tetapi **rantainya putus**:

```go
fmt.Errorf("pakai %v: %v", ErrKosong) // errors.Is(...) → false
fmt.Errorf("pakai %w: %w", ErrKosong) // errors.Is(...) → true
```

Kenapa `errors.Is` dan bukan `==`? Karena error sering dibungkus berkali-kali oleh
layer berbeda (`http.Client.Do` membungkus `context.DeadlineExceeded` dalam `*url.Error`,
lalu proyek membungkus lagi). `errors.Is` membandingkan sepanjang rantai `Unwrap()`.

## 4.3 `errors.As` — ambil tipe error tertentu

```go
type HTTPError struct {
	Code   int
	Status string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("HTTP %d %s", e.Code, e.Status) }

var he *HTTPError
if errors.As(err, &he) { // he sekarang menunjuk error bertipe *HTTPError di rantai
	fmt.Println(he.Code)
}
```

- `errors.Is` → untuk **sentinel value** (membandingkan nilai).
- `errors.As` → untuk **tipe error** (mengambil detail terstruktur seperti `Code`).
- Jangan membandingkan `err.Error() == "..."` — teks bisa berubah, dan tidak aman lintas bahasa/versi.

## 4.4 Error sebagai nilai yang ikut mengalir

Karena error hanyalah nilai, ia bisa disimpan di field struct. Proyek ini melakukan
itu **di mana-mana**:

```go
// download.go:25-29
type fetchResult struct {
	bytes int64
	total int64
	err   error
}
```

```go
// filename.go:19-24
type Job struct {
	ID   int
	URL  string
	Path string
	Err  error // error validasi
}
```

```go
// pool.go:20-27
type Event struct {
	...
	Err error // EventDone: nil = sukses
}
```

Keuntungan: kegagalan satu job **tidak menghentikan** job lain, dan `main` bisa
menghitung semuanya di akhir. (Bandingkan dengan panic yang akan mematikan semuanya.)

## 4.5 Di proyek ini: perjalanan sebuah error

### (a) Validasi URL — `filename.go:46-61`

```go
u, err := url.Parse(job.URL)
if err != nil {
	job.Err = fmt.Errorf("URL tidak valid: %w", err)
	...
}
if u.Scheme != "http" && u.Scheme != "https" {
	job.Err = fmt.Errorf("skema %q tidak didukung (pakai http atau https)", u.Scheme)
	...
}
if u.Host == "" {
	job.Err = errors.New("URL tidak punya host")
	...
}
```

`Plan` tidak mengembalikan `([]Job, error)` global — error disimpan **per job**
(`job.Err`), karena satu URL salah tidak boleh membatalkan URL lain.

### (b) Pengunduhan — `download.go`

```go
// download.go:60-62 — HTTP status bukan 200
if resp.StatusCode != http.StatusOK {
	return fetchResult{total: total, err: fmt.Errorf("HTTP %s", resp.Status)}
}
```

```go
// download.go:66-69 — gagal bikin file sementara, error asli dibungkus %w
tmp, err := os.CreateTemp(filepath.Dir(job.Path), ".download-*")
if err != nil {
	return fetchResult{total: total, err: fmt.Errorf("membuat file sementara: %w", err)}
}
```

```go
// download.go:85-90 — close & rename juga dibungkus %w
if err := tmp.Close(); err != nil {
	return fetchResult{bytes: pw.n, total: total, err: fmt.Errorf("menutup file: %w", err)}
}
if err := os.Rename(tmpName, job.Path); err != nil {
	return fetchResult{bytes: pw.n, total: total, err: fmt.Errorf("memindahkan file: %w", err)}
}
```

Perhatikan pola `return fetchResult{..., err: fmt.Errorf("...: %w", err)}`: hasil
sebagian (`bytes`, `total`) tetap dibawa supaya `report` bisa menampilkan info walau gagal.

### (c) Klasifikasi di UI — `report.go:96-128`

```go
switch {
case ev.Err == nil:
	r.ok++
	...
case errors.Is(ev.Err, context.Canceled):
	r.canceled++
	fmt.Fprintf(r.out, "  - %-*s  dibatalkan\n", r.nameWidth, name)
default:
	r.failed++
	fmt.Fprintf(r.out, "  ✗ %-*s  %s\n", r.nameWidth, name, r.describeErr(ev.Err))
}
```

```go
func (r *report) describeErr(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		if r.timeout > 0 {
			return fmt.Sprintf("timeout setelah %s", r.timeout)
		}
		return "timeout"
	}
	return err.Error()
}
```

Inilah kenapa `errors.Is` penting: `context.Canceled` / `DeadlineExceeded` yang
dikembalikan `http.Client.Do` sudah **dibungkus** oleh `net/http` (`*url.Error`).
Kalau `report` memakai `err == context.Canceled`, pembatalan tidak akan pernah terdeteksi.

### (d) Exit code — `report.go:132-150`

```go
switch {
case canceled > 0:
	return 130
case r.failed > 0:
	return 1
default:
	return 0
}
```

Exit code adalah "error" yang dikembalikan ke sistem operasi; `main` meneruskannya
lewat `os.Exit`.

## 4.6 Jalankan contohnya

```bash
go run ./belajar/contoh/error
```

Output terverifikasi:

```
1) err: unduh: url kosong
1) errors.Is(err, ErrKosong): true
1) err == ErrKosong: false ← gagal karena err sudah dibungkus
2) errors.As: code=404 status="Not Found"
3) hasil: bytes = 0 | err = HTTP 404 Not Found
4) pakai %v → errors.Is: false | pakai %w → errors.Is: true
5) Join: url kosong
HTTP 500 Internal
5) Join errors.Is: true
6) sukses: err == nil
```

## Latihan

1. Di contoh `error`, bungkus `ErrKosong` **dua lapis** (`fmt.Errorf("a: %w", fmt.Errorf("b: %w", ErrKosong))`).
   Apakah `errors.Is` masih `true`? Bagaimana dengan `err == ErrKosong`?
2. Buat tipe `ValidationError{Field, Value string}` dengan `Error() string`, lalu
   gunakan `errors.As` untuk mengambil `Field`-nya. Kapan kamu memilih `errors.As`
   dibanding `errors.Is`?
3. Jalankan `go test ./download -run 'TestTimeout|TestHTTPError|TestCancelInFlight' -v`.
   Untuk `TestTimeout`, telusuri bagaimana `context.DeadlineExceeded` sampai ke
   `report.describeErr` — sebutkan 4 langkah (fungsi/tipe yang dilalui).
4. Kenapa `report.describeErr` mengecek `r.timeout > 0` sebelum menulis
   `"timeout setelah %s"`? Lihat `report.go:120-128` dan `main.go:45`.
5. Di `download.go:60-62`, error HTTP dibuat dengan `fmt.Errorf("HTTP %s", resp.Status)`
   tanpa `%w`. Apakah itu masalah? Kapan kamu perlu mengubahnya menjadi custom type
   (mis. `HTTPError{Code}` supaya bisa dicek `errors.As`)?
6. Kenapa proyek tidak memakai `panic` saat URL tidak valid atau HTTP 404? Tulis
   jawabanmu dalam 2 kalimat.
7. Tantangan: di contoh, tambahkan sentinel `ErrTerlaluBesar` dan fungsi
   `cekUkuran(n int64) error` yang membungkusnya; buat tes kecil di file `_test.go`
   dengan `errors.Is` (kamu akan belajar `go test` di Modul 8).

## Checklist

- [ ] Saya paham `error` adalah interface dengan satu method `Error() string`.
- [ ] Saya selalu mengecek `if err != nil` tepat setelah pemanggilan.
- [ ] Saya bisa membungkus error dengan `%w` dan membedakannya dari `%v`.
- [ ] Saya tahu kapan pakai `errors.Is` dan kapan `errors.As`.
- [ ] Saya paham kenapa `err == context.Canceled` tidak cukup untuk error yang dibungkus.
- [ ] Saya bisa menemukan 4 tempat error direpresentasikan sebagai nilai (`Job.Err`, `fetchResult.err`, `Event.Err`, exit code dari `report.Finish`).
