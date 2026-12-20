# Modul 6 — Goroutine, channel, dan worker pool

> Prasyarat: Modul 1–5 (terutama [error](04-error-handling.md) & interface).
> Estimasi: 90–120 menit. **Ini modul inti proyek.**
> Contoh: `go run ./belajar/contoh/concurrency`
> File proyek yang dibaca: `download/pool.go` (seluruh 119 baris), `download/download.go:41-93`, `main.go:105-115`, `report.go:17,78-94`

## Tujuan

- Menjalankan pekerjaan paralel dengan `go` + `sync.WaitGroup`.
- Memahami channel: unbuffered vs buffered, `close`, `range`, arah channel.
- Memakai `select` (termasuk `default`) dan tahu kapan ia memblokir.
- Membedah **worker pool**: feeder → workers → closer → consumer, dan siapa menutup channel.
- Mengerti **data race**, kenapa proyek ini tidak memakai `sync.Mutex` (ownership lewat channel),
  dan kapan mutex/atomic tetap diperlukan.
- Mengenali jebakan: goroutine leak, `Add` di tempat salah, menutup channel dari penerima.

## 6.1 Goroutine

```go
go func() {
	fmt.Println("jalan di goroutine lain")
}()
fmt.Println("jalan di goroutine utama")
```

- `go` di depan pemanggilan fungsi = jalankan **secara asinkron** (di goroutine baru).
- Goroutine ringan (stack awal beberapa KB, dikelola runtime Go). Ribuan aman.
- **`main` tidak menunggu goroutine.** Kalau `main` selesai, semua goroutine ikut mati.
- Urutan eksekusi antar goroutine tidak dijamin — output bisa berbeda tiap run.

```go
var wg sync.WaitGroup

for i := 1; i <= 3; i++ {
	wg.Add(1)                 // HARUS sebelum `go`, bukan di dalam goroutine
	go func(id int) {         // kirim id sebagai PARAMETER (salinan per goroutine)
		defer wg.Done()       // tanda selesai walau ada panic/return
		// ... kerja ...
	}(i)
}
wg.Wait()                     // blok sampai counter kembali 0
```

> Sejak Go 1.22, variabel loop (`i`) dibuat ulang per iterasi, jadi menangkap `i`
> langsung di closure juga aman. Mengirim sebagai parameter tetap praktik bagus dan
> membuat kode kompatibel dengan versi lama (materi ini bisa jalan di Go 1.20+).

## 6.2 Channel

Channel = pipa antrean bertipe, aman dipakai banyak goroutine tanpa mutex.

```go
ch := make(chan int)        // unbuffered
ch <- 42                    // kirim (BLOCOK sampai ada yang menerima)
v := <-ch                   // terima (BLOCOK sampai ada yang mengirim)
close(ch)                   // hanya pengirim yang boleh menutup
for v := range ch { ... }   // berhenti saat channel ditutup & kosong
```

| | Unbuffered `make(chan T)` | Buffered `make(chan T, n)` |
|---|---|---|
| Kirim | menunggu penerima siap (sinkron) | masuk antrean kalau masih muat |
| Penuh | — | kirim memblokir |
| Kapan dipakai | handoff & backpressure | meredam burst / decoupling |
| `len`/`cap` | 0 / 0 | jumlah antrean / n |

- **Arah channel** didokumentasikan di tipe parameter:
  `chan<- Event` (hanya kirim), `<-chan Event` (hanya terima). Proyek memakainya
  di `runJob(... events chan<- Event)` (`pool.go:97`) dan `Run(...) <-chan Event` (`pool.go:45`).
- Channel `nil` akan memblokir selamanya. Channel yang sudah ditutup: kirim → **panic**,
  terima → nilai zero langsung (dengan `, ok` kedua `false`).
- **Aturan kepemilikan:** hanya goroutine pengirim yang menutup channel; penerima jangan
  pernah menutup. Kalau banyak pengirim, pakai `WaitGroup` + satu goroutine "closer".

## 6.3 `select`

```go
select {
case v := <-ch1:   // salah satu case yang siap dijalankan
case ch2 <- x:
case <-ctx.Done(): // pembatalan (Modul 7)
default:           // kalau TIDAK ADA case yang siap → tidak memblokir
}
```

Tanpa `default`, `select` menunggu sampai ada satu case siap. Dengan `default`, ia
jadi "coba non-blocking".

## 6.4 Anatomi worker pool proyek ini

```
                   jobsCh (unbuffered)
Plan() ──[]Job──► feeder ──job──► worker 1 ─┐
                    │                          ├──► events (buffered workers*4+1) ──► main (report)
                    │       ──job──► worker 2 ─┤           ▲
                    │       ──job──► worker N ─┘           │
                    │                                      │
                    └─ ctx.Done() → close(jobsCh)     closer: wg.Wait(); close(events)
```

Kode `download/pool.go:59-91` (inti):

```go
events := make(chan Event, workers*4+1)
jobsCh := make(chan Job)

var wg sync.WaitGroup

// 1) Feeder (producer): kirim job, hormati pembatalan.
go func() {
	defer close(jobsCh)
	for _, job := range jobs {
		select {
		case jobsCh <- job:
		case <-ctx.Done():
			return
		}
	}
}()

// 2) Worker (consumer): berbagi jobsCh.
for i := 0; i < workers; i++ {
	wg.Add(1)
	go func() {
		defer wg.Done()
		for job := range jobsCh {
			runJob(ctx, client, job, opts.Timeout, events)
		}
	}()
}

// 3) Closer: tutup events setelah semua worker selesai.
go func() {
	wg.Wait()
	close(events)
}()

return events
```

Lalu `main` adalah **satu-satunya konsumen** (`main.go:112-115`):

```go
for ev := range events {
	rep.Update(ev)
}
return rep.Finish()
```

Yang perlu dipahami dari desain ini:

1. **Tiap job diproses tepat satu worker** karena semua worker `range` dari `jobsCh` yang sama.
   Channel menjamin satu nilai dikirim ke satu penerima.
2. **Batas paralel = jumlah worker.** Kalau 1000 URL dan `-j 4`, hanya 4 koneksi aktif.
3. **`jobsCh` unbuffered** → feeder tidak bisa "menimbun" semua job duluan; ia hanya
   mengirim saat ada worker siap. Ini backpressure alami.
4. **`events` buffered `workers*4+1`** → worker tidak mudah terblokir saat `main` sedang
   mencetak baris hasil. Tapi kalau `main` berhenti membaca, worker akhirnya tetap blokir —
   pipeline tidak kehilangan event.
5. **`Run` langsung mengembalikan channel.** `close(events)` dikerjakan goroutine
   ketiga setelah `wg.Wait()`. Kalau `Run` menunggu `wg.Wait()` sebelum return, belum
   ada yang membaca `events`; buffer bisa penuh lalu worker blokir → **deadlock**.
6. **Hanya pengirim yang menutup:** feeder menutup `jobsCh`; closer menutup `events`.
7. **Tidak ada mutex** karena tidak ada state bersama yang ditulis banyak goroutine:
   `report` hanya disentuh `main`; `Job` sudah final sejak `Plan`; `progressWriter`
   milik satu job (satu worker).

## 6.5 Data race, mutex, atomic, ownership

**Data race** = dua goroutine mengakses variabel yang sama, minimal satu menulis,
tanpa sinkronisasi. Hasilnya bisa korup dan tidak deterministik.

```go
counter := 0
for i := 0; i < 100; i++ {
	go func() { counter++ }() // DATA RACE — jangan!
}
```

Tiga cara menangani state bersama:

| Cara | Kapan | Contoh |
|---|---|---|
| **Ownership lewat channel** (pilihan proyek) | State dimiliki satu goroutine; yang lain mengirim pesan | `events` → `report.Update` hanya di `main` |
| **`sync.Mutex`** | Banyak goroutine perlu baca/tulis struktur yang sama | `mu.Lock(); counter++; mu.Unlock()` |
| **`sync/atomic`** | Counter/flag sederhana tanpa lock | `var n atomic.Int64; n.Add(1)` |

Cek race dengan `go test -race ./...`. Di mesin ini **belum tersedia** (`CGO_ENABLED=0`,
tidak ada `gcc`); README menjelaskan substitusinya: `TestWorkerLimit` memakai `atomic`
untuk memastikan in-flight tidak pernah melebihi `-j`. Di Linux/WSL: install gcc lalu
`CGO_ENABLED=1 go test -race ./...`.

## 6.6 Jebakan yang harus dikenali

| Jebakan | Gejala | Perbaikan |
|---|---|---|
| `wg.Add(1)` di dalam goroutine | `Wait` bisa selesai sebelum goroutine sempat `Add` | `Add` sebelum `go` |
| Lupa `defer wg.Done()` | `Wait` menggantung selamanya | langsung `defer wg.Done()` di baris pertama goroutine |
| Menutup channel dari penerima | pengirim panic `send on closed channel` | hanya pengirim menutup; atau closer via `WaitGroup` |
| Goroutine leak: `events <- ev` tanpa konsumen | program menggantung, goroutine menumpuk | pastikan selalu ada consumer, atau `select` dengan `ctx.Done()` |
| `counter++` dari banyak goroutine | data race | mutex/atomic/channel |
| `for _, v := range s { go func(){ ... v ... }() }` (Go < 1.22) | semua goroutine melihat `v` terakhir | kirim `v` sebagai parameter (tetap aman di semua versi) |
| Mengira `go f()` selesai berurutan | urutan output acak | jangan andalkan urutan; kumpulkan hasil lalu sort |

## 6.7 Jalankan contohnya

```bash
go run ./belajar/contoh/concurrency
```

Output terverifikasi:

```
1) 3 goroutine selesai, hasil urut: [1 4 9]
2) unbuffered: tidak ada penerima → default yang jalan, tidak memblokir
3) buffered: len=2 cap=2
3) buffered: penuh → kiriman ke-3 akan memblokir
4) pool: 7 job, 3 worker → [10 20 30 40 50 60 70]
5) 100 goroutine: mutex=100 atomic=100 (proyek ini memilih ownership lewat channel)
```

## Latihan

1. Di contoh bagian 1: kenapa `close(hasil)` aman dilakukan setelah `wg.Wait()`?
   Apa yang terjadi kalau `close` dipindah sebelum `wg.Wait()`?
2. Di contoh bagian 4, ubah supaya hasil tercetak **sesuai urutan job** (1..7) tanpa
   `sort.Ints`: buat `hasilUrut := make([]int, 7)` lalu tiap worker menulis
   `hasilUrut[j-1]` (aman karena index berbeda per job). Diskusikan kenapa ini aman
   tanpa mutex.
3. Jawab pertanyaan README proyek #1: kenapa `jobsCh` unbuffered tapi `events` buffered
   `workers*4+1`? Apa efeknya kalau `events` juga unbuffered?
4. Jawab pertanyaan README proyek #2: kenapa `close(events)` di goroutine closer, bukan
   di `Run`? Trace skenario deadlock-nya kalau `Run` menunggu `wg.Wait()`.
5. Baca `runJob` (`pool.go:97-119`). Kenapa job dengan `job.Err != nil` mengirim
   `EventDone` **tanpa** `EventStart`? Apa efeknya pada `active` di `report.go:78-94`?
6. Baca `TestWorkerLimit` (`download_test.go:306-354`). Jelaskan peran `atomic.Int64`
   di sana dan kenapa tes itu dipakai sebagai pengganti `-race`.
7. Tantangan (Lv 5 README): tambahkan flag `-fail-fast`. Buat `ctxJob, cancel := context.WithCancel(ctx)`,
   panggil `cancel()` saat `runJob` mendapat `Err != nil` (selain `Canceled`), lalu
   pastikan job antre dihitung "dibatalkan" oleh `report.Finish()`. Kerjakan setelah Modul 7.
8. Tantangan (Lv 6 README): setelah paham, coba tulis ulang `Run` memakai
   `golang.org/x/sync/errgroup` + `SetLimit`. Bandingkan keterbacaan dan apa yang hilang
   (mis. `EventStart`/`EventDone` tidak lagi otomatis punya urutan yang sama).

## Checklist

- [ ] Saya bisa membuat goroutine + `WaitGroup` dengan `Add`/`Done`/`Wait` yang benar.
- [ ] Saya paham beda channel unbuffered dan buffered, serta arti `len`/`cap`.
- [ ] Saya tahu aturan: hanya pengirim menutup channel, dan `for range` berhenti saat channel ditutup.
- [ ] Saya bisa menjelaskan peran feeder, worker, dan closer di `pool.go`.
- [ ] Saya paham kenapa `Run` mengembalikan `<-chan Event` dan kenapa `close(events)` ada di goroutine terpisah.
- [ ] Saya bisa menyebut 3 cara aman berbagi state (channel ownership, mutex, atomic) dan contohnya.
- [ ] Saya bisa menemukan potensi goroutine leak dan data race di contoh kode sederhana.
