# Lampiran — Cheat sheet, peta stdlib, jebakan, glosarium

## A. Cheat sheet sintaks

```go
// === Deklarasi ===
var x int = 5          // tipe eksplisit
y := 5                 // tipe disimpulkan (hanya di dalam fungsi)
const Pi = 3.14
const ( A = iota; B; C ) // 0, 1, 2

// === Tipe dasar ===
bool, string
int, int8/16/32/64, uint*, float32/64, byte (= uint8), rune (= int32)
error // interface{ Error() string }
any   // alias interface{}

// === Koleksi ===
var arr [3]int            // array (panjang tetap, bagian dari tipe)
s := []string{"a", "b"}   // slice
s = append(s, "c")        // WAJIB ditampung
n := len(s); c := cap(s)
copy(dst, src)
m := map[string]int{"a": 1}
m["b"] = 2
v, ok := m["a"]           // comma-ok
delete(m, "a")
for k, v := range m { }   // urutan acak

// === Kontrol ===
if v, ok := m["a"]; ok { } else { }
for i := 0; i < n; i++ { }
for cond { }
for i, v := range s { }
switch x := f(); {
case x > 0:
default:
}

// === Fungsi ===
func f(a int, b ...string) (int, error) { return 0, nil }
func g() (n int) { return }               // named result
defer f()                                 // dijalankan LIFO saat return
go worker(id)                             // goroutine
fn := func(x int) int { return x * 2 }    // closure

// === Struct & method ===
type Job struct { ID int; URL string }
j := Job{ID: 1, URL: "u"}
func (j Job) Label() string  { return j.URL } // value receiver
func (j *Job) SetURL(u string) { j.URL = u }  // pointer receiver

// === Interface (implisit) ===
type Writer interface { Write(p []byte) (int, error) }
// cukup punya method Write → otomatis memenuhi Writer

// === Error ===
var ErrX = errors.New("x")
return fmt.Errorf("konteks: %w", err)   // bungkus
errors.Is(err, ErrX)                    // cek sentinel di rantai
errors.As(err, &target)                 // ambil tipe error tertentu

// === Goroutine & channel ===
var wg sync.WaitGroup
wg.Add(1); go func() { defer wg.Done() }(); wg.Wait()
ch := make(chan int, 2)                 // buffered; tanpa 2 = unbuffered
ch <- 1; v := <-ch; close(ch)
for v := range ch { }
select {
case v := <-ch:
case ch <- v:
case <-ctx.Done():
default:
}

// === Context ===
ctx := context.Background()
ctx, cancel := context.WithTimeout(ctx, time.Second); defer cancel()
<-ctx.Done(); ctx.Err() // Canceled / DeadlineExceeded

// === Testing ===
func TestX(t *testing.T) {
	t.Helper()
	t.Run("sub", func(t *testing.T) { t.Fatalf("gagal: %v", got) })
	dir := t.TempDir()
	srv := httptest.NewServer(handler); defer srv.Close()
}
```

## B. Peta package stdlib yang dipakai proyek

| Package | Dipakai di | Untuk apa |
|---|---|---|
| `context` | `main.go`, `download.go`, `pool.go` | signal ctx, timeout per file, `ctx.Done()` di feeder |
| `errors` | `filename.go`, `report.go` | `errors.New`, `errors.Is` (Canceled, DeadlineExceeded) |
| `flag` | `main.go` | `NewFlagSet`, `Int`, `String`, `Duration`, `Parse`, `ErrHelp` |
| `fmt` | hampir semua | `Printf`, `Fprintf`, `Fprintln`, `Errorf`, `Sprintf` |
| `io` | `download.go` | `Copy`, `Writer`, `ReadCloser` |
| `net/http` | `download.go`, `main.go` | `Client`, `NewRequestWithContext`, `StatusOK` |
| `net/url` | `filename.go` | `url.Parse`, `u.Path`, `u.Scheme`, `u.Host` |
| `os` | `main.go`, `download.go`, `filename.go` | `Args`, `Exit`, `Stderr`, `Stdout`, `MkdirAll`, `CreateTemp`, `Rename`, `Remove`, `Stat`, `ReadFile`, `WriteFile`, `ReadDir`, `Interrupt` |
| `os/signal` | `main.go` | `NotifyContext` |
| `path` | `filename.go` | `path.Base` untuk path URL (selalu `/`) |
| `path/filepath` | `filename.go`, `download.go`, `report.go` | `Join`, `Base`, `Ext`, `Dir` untuk path OS |
| `strings` | `filename.go`, `report.go` | `Builder`, `TrimSpace`, `TrimRight`, `TrimSuffix`, `ToLower`, `ToUpper`, `ContainsRune`, `Contains`, `Repeat`, `HasSuffix`, `IndexByte` |
| `sync` | `pool.go`, `download_test.go` | `WaitGroup` (tes: juga `Mutex`), `sync/atomic` |
| `time` | semua | `Duration`, `Time`, `Since`, `Now`, `After`, `Sleep`, `Round` |
| `unicode/utf8` | `report.go` | `RuneCountInString`, `RuneLen` (di contoh) |
| `testing` | `*_test.go` | `T`, `t.Fatalf`, `t.Helper`, `t.TempDir`, `t.Run` |
| `net/http/httptest` | `download_test.go`, contoh | `NewServer`, `HandlerFunc` |
| `bytes` | `download_test.go`, `report_test.go` | `Buffer`, `Equal`, `Repeat` |
| `strconv` | `download_test.go` | `Itoa` (header Content-Length) |
| `crypto/sha256` | contoh Modul 5 (fitur Lv 4 nanti) | hash streaming |

> Tips: `go doc <package>.<Simbol>` untuk melihat dokumentasi; `go list -m all` untuk
> daftar module; `go list ./...` untuk daftar package.

## C. Jebakan umum Go (yang sering kena pemula)

1. **Import/variabel tidak terpakai = error compile**, bukan warning. Hapus atau pakai `_`.
2. **`append` tidak ditampung**: `append(s, x)` membuang hasil kalau tidak di-assign.
3. **Slice itu view**: `b := a[1:3]` berbagi array; ubah `b` → ubah `a`. Pakai `copy` untuk salinan.
4. **Map nil**: membaca aman, menulis panic. Buat dulu dengan `make`/literal.
5. **Urutan iterasi map acak**; jangan andalkan urutan di output atau tes.
6. **`for _, v := range sliceOfStruct`** → `v` salinan; ubah `slice[i].Field`, bukan `v.Field`.
7. **Shadowing `err`**: `if err := f(); err != nil { ... }` lalu di luar blok `err` masih yang lama.
   Di Go 1.22+, variabel loop punya scope per iterasi (tidak ada lagi bug closure loop lama).
8. **`defer` di dalam loop** menumpuk sampai fungsi selesai — bukan sampai iterasi selesai.
   Bungkus loop body dalam fungsi/closure kalau ingin dieksekusi per iterasi.
9. **Goroutine leak**: goroutine yang memblokir di `ch <-` / `<-ch` tanpa penerima/pengirim selamanya.
   Pastikan ada consumer atau `select` dengan `ctx.Done()`.
10. **Menutup channel dari sisi penerima** atau menutup dua kali → panic. Hanya pengirim yang menutup.
11. **`wg.Add(1)` di dalam goroutine** → `Wait` bisa lolos sebelum `Add`; selalu sebelum `go`.
12. **`panic` untuk error biasa** (404, file tak ada) — salah. Error = nilai yang dikembalikan.
    `panic` hanya untuk bug/invariant.
13. **`%v` memutus rantai error**; pakai `%w` kalau ingin `errors.Is/As` tetap bekerja.
14. **`fmt.Println` dengan teks berisi `%`** (mis. `fmt.Println("100%")` aman, tapi
    `fmt.Println("%v", x)` salah — itu tugas `Printf`; `go vet` menangkap ini).
15. **Variabel bernama huruf kecil = privat ke package**; huruf kapital = exported.
16. **`context.Context` jangan disimpan di struct** atau dijadikan field; oper sebagai parameter pertama.

## D. Alur kerja harian & debugging

```bash
gofmt -w .                       # format dulu, selalu
go build ./...                   # pastikan semua package compile
go test ./... -count=1           # tes tanpa cache
go test ./... -run TestTimeout -v
go vet ./...                     # sebelum commit
go test ./... -coverprofile=cover.out && go tool cover -func=cover.out | tail -5
```

- **Error compile**: baca dari baris pertama; buka `file:baris`, bukan menebak.
- **Panic**: baris pertama menyebut alasan (`nil pointer dereference`, `index out of range`),
  lalu stack trace: cari file proyekmu (bukan stdlib) paling atas.
- **Tes gagal**: pesan `got ..., want ...` buatan sendiri adalah teman; buat pesan error
  yang menyebut input dan hasil yang diharapkan.
- **Program menggantung**: curigai goroutine/channel (`for range ch` menunggu yang tidak
  pernah mengirim/menutup), atau `sync.WaitGroup` yang `Add`/`Done`-nya tidak balance.
  `go test -timeout 30s` dan stack trace panic bisa menunjukkan goroutine yang tertahan.
- **Hasil tidak konsisten**: curigai urutan goroutine/map, atau data race (jalankan
  `go test -race` di mesin yang mendukung).

## E. Glosarium

| Istilah | Arti singkat |
|---|---|
| **goroutine** | Unit eksekusi ringan yang dijadwalkan runtime Go; `go f()` menjalankannya asinkron |
| **channel** | Antrean bertipe untuk komunikasi & sinkronisasi antar goroutine; `chan T` |
| **unbuffered / buffered** | Tanpa buffer (kirim menunggu penerima) / dengan kapasitas antrean n |
| **backpressure** | Pengirim terhambat saat penerima/antrean lambat atau penuh — alami dengan channel unbuffered |
| **worker pool** | Sejumlah N worker tetap mengambil tugas dari satu antrean (di sini `jobsCh`) |
| **ownership** | Prinsip: satu goroutine memiliki satu state; yang lain berkomunikasi lewat pesan |
| **data race** | Dua goroutine mengakses memori sama, minimal satu menulis, tanpa sinkronisasi |
| **zero value** | Nilai default tipe (`0`, `""`, `false`, `nil`) untuk variabel tanpa inisialisasi |
| **sentinel error** | Nilai error global sebagai pembanding, mis. `context.Canceled` |
| **wrap error** | Membungkus error lain dengan `fmt.Errorf("...: %w", err)` agar rantai `Unwrap` bisa ditelusuri |
| **interface implisit** | Tipe memenuhi interface tanpa deklarasi, cukup punya method-nya |
| **io.Writer / io.Reader** | Interface standar untuk menulis/membaca byte; dasar `io.Copy` dan semua I/O Go |
| **decorator / wrapper** | Tipe yang membungkus `io.Writer` lain untuk menambah perilaku (`progressWriter`) |
| **context** | Pembawa batas waktu, sinyal batal, dan nilai request-scoped lintas pemanggilan |
| **atomik (`os.Rename`)** | Rename dalam satu operasi filesystem: file final tidak pernah setengah jadi |
| **TTY** | Terminal interaktif; proyek memakai `ModeCharDevice` untuk mendeteksi ini |
| **table-driven test** | Tes dengan tabel kasus `[]struct{ in, want }` yang di-loop |
| **coverage** | Persentase baris kode yang dieksekusi saat tes; indikator, bukan jaminan benar |
