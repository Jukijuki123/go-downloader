# Modul 7 — `context`: timeout, pembatalan, dan propagasi

> Prasyarat: [Modul 6](06-concurrency.md) + Modul 4 (error). Estimasi: 60–90 menit.
> Contoh: `go run ./belajar/contoh/context`
> File proyek yang dibaca: `main.go:95-115`, `download/download.go:41-57`, `download/pool.go:65-74`, `report.go:108-128`

## Tujuan

- Memahami kenapa butuh `context`: membawa **batas waktu**, **pembatalan**, dan
  (secara terbatas) nilai lintas fungsi/goroutine/request.
- Memakai `context.WithTimeout`, `WithCancel`, dan mengecek `ctx.Done()` di goroutine.
- Meneruskan context ke `http.NewRequestWithContext` — sehingga pembatalan benar-benar
  memutus I/O jaringan, bukan hanya menghentikan goroutine kita.
- Memakai `signal.NotifyContext` dan memahami `defer stop()`.
- Membedakan `context.Canceled` vs `context.DeadlineExceeded` lewat `errors.Is`.

## 7.1 Kenapa `context`?

Bayangkan `main` sudah memanggil worker yang sedang menunggu server lambat. Lalu
pengguna menekan Ctrl+C, atau batas waktu file tercapai. Bagaimana `main` memberi tahu
**semua** fungsi di bawahnya (termasuk `net/http`) supaya berhenti?

Jawaban Go: satu nilai `context.Context` yang dioper sebagai **parameter pertama**
(`ctx context.Context`) ke semua fungsi yang melakukan I/O.

```go
type Context interface {
	Deadline() (deadline time.Time, ok bool) // kapan batas waktunya (kalau ada)
	Done() <-chan struct{}                  // ditutup saat ctx dibatalkan/timeout
	Err() error                             // nil, context.Canceled, atau context.DeadlineExceeded
	Value(key any) any                      // data request-scoped
}
```

`Done()` adalah **channel** — idiomatiknya dicek dengan `select`:

```go
select {
case <-ctx.Done():
	return ctx.Err() // Canceled atau DeadlineExceeded
case <-selesai:
	// lanjut
}
```

## 7.2 Membuat context turunan

```go
ctx := context.Background()                     // akar, untuk main/server (jangan nil!)

ctx1, cancel1 := context.WithCancel(ctx)       // batal manual: panggil cancel1()
defer cancel1()

ctx2, cancel2 := context.WithTimeout(ctx, 50*time.Millisecond) // batas waktu
defer cancel2()

ctx3, cancel3 := context.WithDeadline(ctx, time.Now().Add(time.Second))
defer cancel3()
```

- **Context turunan dibatalkan kalau parent-nya dibatalkan.** Karena itu satu Ctrl+C
  di `main` merambat ke semua `fetch` → `http.Client.Do`.
- **Selalu `defer cancel()`** (bahkan untuk `WithTimeout` yang akan timeout sendiri).
  Kalau tidak, timer/resources tertahan sampai parent selesai — dan `go vet` akan
  memperingatkan.
- Context **tidak boleh disimpan di struct**; oper sebagai parameter.
- `context.TODO()` hanya placeholder saat belum yakin context mana yang dipakai.

## 7.3 Timeout per panggilan HTTP — kenapa bukan `http.Client.Timeout`?

Di `download/download.go:41-57`:

```go
func fetch(ctx context.Context, client *http.Client, job Job, timeout time.Duration, progress func(bytes, total int64)) fetchResult {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, job.URL, nil)
	if err != nil {
		return fetchResult{total: -1, err: err}
	}

	resp, err := client.Do(req)
	...
```

Bandingkan dengan `http.Client.Timeout`:

| | `context.WithTimeout` (dipakai proyek) | `http.Client.Timeout` |
|---|---|---|
| Cakupan | per request, bisa beda-beda (`-timeout`) | satu nilai untuk semua request client itu |
| Bisa digabung dengan pembatalan lain | ya (turunan dari ctx Ctrl+C) | tidak |
| Error yang dihasilkan | `context.DeadlineExceeded` (bisa dicek `errors.Is`) | error `*url.Error` dengan `Timeout() == true` (kurang spesifik) |
| Menghentikan baca body | ya | ya |

Karena `client` dipakai bersama semua worker (`main.go:108`), `Client.Timeout` tidak
bisa memberi batas berbeda per file — dan `WithTimeout` yang diturunkan dari
`ctx` milik `main` membuat **dua sumber pembatalan bekerja bersamaan**: Ctrl+C atau
timeout per file, mana yang lebih dulu.

`-timeout 0` berarti **tidak ada `WithTimeout`** (`timeout > 0` salah) — hanya Ctrl+C
yang bisa membatalkan. (Di `report.go:120-128`, `r.timeout > 0` dipakai supaya pesan
"timeout setelah 5s" hanya muncul saat timeout memang diaktifkan.)

## 7.4 Pembatalan dari sinyal OS (Ctrl+C)

Di `main.go:95-98`:

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
defer stop()
```

- `signal.NotifyContext` membuat ctx yang otomatis dibatalkan saat `os.Interrupt` (Ctrl+C) diterima.
- `defer stop()` **wajib**: melepas handler sinyal (mengembalikan perilaku default)
  supaya tidak bocor, terutama kalau kode ini dipakai di dalam tes / library.
- Ctrl+C **tidak** langsung membunuh proses. Sinyal ditangkap → `ctx` dibatalkan:
  1. feeder melihat `<-ctx.Done()` dan berhenti, lalu `close(jobsCh)` (`pool.go:68-72`);
  2. worker yang sedang `fetch` → `client.Do` mengembalikan error `context.Canceled`;
  3. `defer` di `fetch` menutup dan menghapus temp file (`download.go:72-77`);
  4. worker mengirim `EventDone{Err: context.Canceled}` → `report` mencetak `-` dan menghitung "dibatalkan";
  5. job yang belum sempat diambil tidak mengirim event; `report.Finish` menghitung
     `neverStarted` sebagai dibatalkan dan mengembalikan exit code **130** (`report.go:135-149`).

> Detail lanjutan: kalau Ctrl+C ditekan **dua kali** dan `stop()` belum dipanggil, sinyal
> kedua tetap "tertelan" oleh channel internal `NotifyContext` (buffered 1, tidak ada
> pembaca lagi). Kalau ingin sinyal kedua memaksa keluar, panggil `stop()` begitu
> `ctx.Done()` tertutup — misalnya lewat goroutine `go func() { <-ctx.Done(); stop() }()`
> di `main`. Eksperimen ini bagus setelah kamu paham alur di atas.

## 7.5 `context.WithValue` — hati-hati

```go
type kunci string // tipe khusus supaya key tidak bentrok dengan package lain

ctx := context.WithValue(parent, kunci("request-id"), "abc-123")
id, _ := ctx.Value(kunci("request-id")).(string)
```

Aturan main:

- **Boleh** untuk data request-scoped: request ID, trace ID, auth principal, logger.
- **Jangan** dipakai untuk mengoper dependensi/parameter opsional (mis. timeout,
  client, config) — itu tugas parameter fungsi biasa. `Value` mengembalikan `any`
  sehingga kehilangan type-safety.
- Key harus tipe yang tidak diekspor (atau tipe khusus), bukan string polos yang bisa bentrok.

## 7.6 Di proyek ini: peta pembatalan

```
Ctrl+C ──► signal.NotifyContext ──► ctx (main)
                                     │
Plan & Run(ctx, ...)                 ├─► feeder: select { jobsCh <- job | <-ctx.Done() }
                                     │
                                     ├─► worker ──► runJob(ctx, ...) ──► fetch(ctx, ...)
                                     │                                      │
                                     │                           WithTimeout(ctx, -timeout)
                                     │                                      │
                                     │                           http.NewRequestWithContext
                                     │
                                     └─► (timeout 0) tidak ada turunan kedua
```

## 7.7 Jalankan contohnya

```bash
go run ./belajar/contoh/context
```

Output terverifikasi:

```
1) timeout: context deadline exceeded | errors.Is DeadlineExceeded: true
2) cancel : context canceled | errors.Is Canceled: true
3) http  : true | errors.Is DeadlineExceeded: true
4) value : abc-123
5) lihat main.go:97-98 dan download/download.go:42-48
```

## Latihan

1. Jalankan `go run . -timeout 0 -o downloads ftp://example.com/a.zip` — tidak ada
   timeout; job gagal di validasi (bukan timeout). Jelaskan kenapa `fetch` tidak
   pernah dipanggil untuk job ini.
2. Baca `download.go:42-46`. Kenapa `defer cancel()` tetap dipanggil padahal timeout
   akan membatalkan ctx sendiri? Apa yang terjadi kalau baris itu dihapus? Jalankan
   `go vet ./...` setelah menghapusnya (vet punya pemeriksaan `lostcancel`), lalu
   kembalikan barisnya.
3. Tulis tes (di `download/zz_latihan_test.go`, hapus setelah selesai) dengan
   `httptest`: dua URL `/cepat` (langsung 200) dan `/lambat` (tidur 1 detik),
   `Options{Workers: 2, Timeout: 100 * time.Millisecond}`. Pastikan hanya job lambat
   yang error `context.DeadlineExceeded` dan job cepat sukses. Ini membuktikan
   timeout **per file**, bukan global.
4. Jawab pertanyaan README proyek #4: kenapa timeout pakai `context.WithTimeout`
   per request, bukan `http.Client.Timeout`? (Bandingkan tabel 7.3 dengan kata-katamu sendiri.)
5. Kenapa `select` di feeder (`pool.go:68-72`) memakai `case <-ctx.Done()` tetapi
   `events <- ...` di `runJob` tidak? Apakah itu berbahaya? (Petunjuk: `main` selalu
   membaca `events` sampai channel ditutup; coba pikirkan apa yang terjadi kalau
   konsumen berhenti membaca.)
6. Lv 5 README (`-fail-fast`): tulis rencana perubahan sebelum coding — di fungsi mana
   `context.WithCancel` dibuat, di mana `cancel()` dipanggil saat error pertama, dan
   bagaimana job antre dihitung. Implementasikan setelah rencanamu jelas.
7. Tantangan: ubah `main.go` agar Ctrl+C kedua memaksa keluar (lihat catatan 7.4
   tentang `stop()`). Uji dengan `go run . -j 1 -o downloads <url-lambat>`.

## Checklist

- [ ] Saya tahu 4 method `context.Context` dan kapan `Done()`/`Err()` dipakai.
- [ ] Saya bisa membuat `WithCancel`/`WithTimeout` turunan dan selalu `defer cancel()`.
- [ ] Saya paham context turunan ikut batal saat parent batal.
- [ ] Saya bisa meneruskan ctx ke HTTP lewat `NewRequestWithContext` dan menjelaskan hasilnya.
- [ ] Saya bisa membedakan `Canceled` vs `DeadlineExceeded` dengan `errors.Is`.
- [ ] Saya paham alur Ctrl+C di proyek dari sinyal → exit code 130.
- [ ] Saya tahu kapan `WithValue` boleh dan tidak boleh dipakai.
