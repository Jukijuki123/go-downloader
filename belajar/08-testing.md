# Modul 8 — Testing

> Prasyarat: Modul 1–7. Estimasi: 75–120 menit.
> Contoh: tidak ada folder khusus — materi ini memakai tes proyek sendiri:
> `download/download_test.go` (12 tes) dan `report_test.go` (6 tes).
> File proyek yang dibaca: keduanya, baris demi baris.

## Tujuan

- Menulis dan menjalankan tes Go: `TestXxx(t *testing.T)`, table-driven, `t.Run`.
- Menguji kode yang memakai HTTP & filesystem tanpa internet: `httptest`, `t.TempDir`.
- Menguji kode konkuren: `sync/atomic`, channel sebagai sinkronisasi, menghindari tes flaky.
- Memakai coverage untuk menemukan bagian yang belum dites (tapi tahu batasnya).
- Membaca tes sebagai dokumentasi perilaku.

## 8.1 Aturan dasar `go test`

- File tes dinamai `*_test.go`, di package yang sama dengan kode yang dites
  (white-box: boleh mengakses fungsi privat seperti `fetch`, `newReport`).
- Fungsi tes: `func TestNama(t *testing.T)`.
- `go test ./...` otomatis meng-compile dan menjalankan semua `TestXxx`.
- Tidak ada `assert` library — cukup `if` + `t.Errorf` (lanjut) / `t.Fatalf` (berhenti).

```go
func TestJumlah(t *testing.T) {
	got := tambah(2, 3)
	if got != 5 {
		t.Fatalf("tambah(2, 3) = %d, mau 5", got) // berhenti di sini
	}
}
```

| Helper | Gunanya |
|---|---|
| `t.Errorf` / `t.Fatalf` | gagal; `Errorf` lanjut, `Fatalf` menghentikan tes ini (tetap menjalankan tes lain) |
| `t.Helper()` | tandai fungsi pembantu supaya baris error menunjuk ke pemanggil, bukan ke helper |
| `t.TempDir()` | folder sementara unik yang otomatis dihapus setelah tes |
| `t.Run("nama", fn)` | subtes: bisa difilter `-run TestX/sub` |
| `t.Parallel()` | jalankan beberapa tes/subtes bersamaan (tidak dipakai proyek ini) |

## 8.2 Table-driven test

Pola paling umum di Go: tabel `[]struct{ nama, input, want }` + loop `t.Run`.

Dari `download_test.go:432-451` (`TestSanitizeName`):

```go
func TestSanitizeName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{`a<b>c:d"e\f|g?h*i.txt`, `a_b_c_d_e_f_g_h_i.txt`},
		{"  laporan akhir. . ", "laporan akhir"},
		{"CON", "_CON"},
		{"nul.txt", "_nul.txt"},
		{"..", ""},
		...
	}
	for _, tt := range tests {
		if got := sanitizeName(tt.in); got != tt.want {
			t.Errorf("sanitizeName(%q) = %q, mau %q", tt.in, got, tt.want)
		}
	}
}
```

`TestPlanNames` (`download_test.go:356-404`) memakai dua slice sejajar (`urls` dan
`want`) plus cek tambahan: semua job tidak error, `filepath.Base(job.Path)` sesuai,
path tidak keluar folder, dan tidak ada nama duplikat (case-insensitive).

## 8.3 Helper di file tes

`download_test.go:20-53` punya dua helper penting:

```go
// collectEvents menghabiskan channel event lalu mengumpulkan EventDone per ID.
func collectEvents(t *testing.T, ctx context.Context, jobs []Job, opts Options) ([]Event, map[int]Event) {
	t.Helper()

	var all []Event
	for ev := range Run(ctx, jobs, opts) {
		all = append(all, ev)
	}
	// ... pastikan tiap ID hanya dapat satu EventDone ...
	return all, dones
}
```

- `t.Helper()` membuat baris error menunjuk ke tes yang memanggil `collectEvents`.
- Semua event dikumpulkan dulu → tes bisa memeriksa urutan (`TestRunSuccess`:
  event pertama `EventStart`, terakhir `EventDone`, ada progress di antaranya).
- `dirNames(t, dir)` (`download_test.go:42-53`) membaca isi folder untuk memastikan
  **tidak ada file temp tersisa** — pemeriksaan ini muncul di banyak tes.

## 8.4 Menguji HTTP tanpa internet: `httptest`

```go
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/file.txt" {
		http.NotFound(w, r)
		return
	}
	w.Write(payload)
}))
defer srv.Close()

url := srv.URL + "/file.txt" // mis. http://127.0.0.1:43210/file.txt
```

Variasi yang dipakai proyek:

| Tes | Handler-nya |
|---|---|
| `TestTimeout` (191-211) | menunggu `r.Context().Done()` atau 2 detik — tidak pernah menjawab cepat |
| `TestCancelInFlight` (213-258) | memberi sinyal `inHandler` lalu menunggu `r.Context().Done()` |
| `TestCancelMidBodyCleansTemp` (260-304) | kirim header `Content-Length: 1048576` + 4 KB data, flush, lalu tunggu |
| `TestWorkerLimit` (306-354) | `inFlight.Add(1)` di awal handler, `defer inFlight.Add(-1)`, tidur 30ms |
| `TestNoOverwriteExistingFile` (482-519) | selalu mengembalikan payload baru untuk menguji dedupe nama |

`TestProgressCumulativeAndThrottled` (115-170) menguji dua hal sekaligus: `Bytes`
kumulatif & tidak melebihi total, dan jumlah `EventProgress` dibatasi throttle
(≤ 8 event untuk 8 chunk × 64 KB dengan jeda 25ms).

## 8.5 Menguji konkurensi

- **Jangan** mengandalkan `time.Sleep` untuk menunggu goroutine siap — pakai channel
  (`inHandler`, `inBody`) seperti `TestCancelInFlight` dan `TestCancelMidBodyCleansTemp`.
- Untuk memastikan **batas paralel**, `TestWorkerLimit` memakai `atomic.Int64` di
  handler server: ia mencatat `maxInFlight` dengan loop Compare-And-Swap, lalu tes
  memastikan `maxInFlight <= workers` **dan** `>= 2` (membuktikan pekerjaan memang paralel).
- Setelah `cancel()`, tes tetap `for range events` sampai channel ditutup, lalu
  memeriksa `errors.Is(done.Err, context.Canceled)` dan folder kosong.
- **Flaky warning:** tes yang bergantung timing (seperti batas `progressCount > chunks`)
  bisa gagal di mesin sangat lambat. Kalau menulis tes timing, buat batasnya longgar
  atau uji properti (mis. "ada minimal 2 progress", "tidak pernah mundur") daripada
  angka pasti.

## 8.6 Menguji output UI: `bytes.Buffer`

`report_test.go` tidak memakai terminal asli sama sekali:

```go
var buf bytes.Buffer
r := newReport(&buf, false, jobs, "out", 2, 5*time.Second) // live = false
r.Update(download.Event{Kind: download.EventStart, Job: jobs[0]})
...
if code := r.Finish(); code != 0 { ... }
out := buf.String()
// cek berisi "✓ file-1.txt", "3.0 KB", dsb.
```

- `live=false` → tes bisa memastikan tidak ada `\r` di output (`report_test.go:44-46`).
- `live=true` → tes memastikan ada `\r` untuk baris status (`report_test.go:107-128`).
- Exit code diuji langsung: `TestReportAllSuccess` (0), `TestReportFailureExitCode` (1),
  `TestReportCanceledExitCode` (130), `TestReportTimeoutMessage` (pesan timeout, 1).
- `TestFormatBytes` (130-147) adalah table-driven test murni tanpa I/O.

Inilah buah dari `newReport(out io.Writer, ...)` di Modul 5.

## 8.7 Coverage — dan batasnya

```bash
go test . ./download -cover
# downloader           ... coverage: 56.9% of statements   (main.go + report.go)
# downloader/download  ... coverage: 93.5% of statements

go test . ./download -coverprofile=cover.out
go tool cover -func=cover.out | tail -5      # ringkasan per fungsi
go tool cover -html=cover.out                # buka di browser (hijau/merah)
```

> Kalau menjalankan `go test ./... -cover`, folder `belajar/contoh/*` ikut muncul sebagai
> `0.0%` (memang tidak punya tes) dan angka total jadi ikut turun. Untuk mengukur kode
> proyek, batasi package-nya ke `. ./download` seperti di atas.

- Coverage tinggi **bukan jaminan benar** — hanya bukti baris itu dieksekusi.
- Angka `main` rendah (56.9%) terutama karena `run()` di `main.go:39-116` dan
  `isTerminal` belum dites. Itu celah nyata → jadi latihan pertama di bawah.
- `download` 93.5% sangat baik untuk kode yang punya banyak cabang error.

## 8.8 Race detector

```bash
go test -race ./...   # butuh cgo + C compiler (gcc/clang)
```

Di mesin pengembang proyek ini `CGO_ENABLED=0` dan `gcc` tidak terpasang, jadi
`-race` belum bisa jalan (lihat README bagian "Tes"). Di Linux/WSL:

```bash
sudo apt install gcc          # sekali saja
CGO_ENABLED=1 go test -race ./...
```

Sampai itu tersedia, `TestWorkerLimit` + desain ownership adalah penggantinya.

## Latihan

1. **Tulis tes pertama untuk `main.go`**: buat `main_test.go` dengan tabel kasus:
   - `run([]string{})` → `1` (tanpa URL)
   - `run([]string{"-h"})` → `1`? atau `0`? (cek `main.go:63-68`; petunjuk: `flag.ErrHelp` → 0)
   - `run([]string{"-tidak-ada"})` → `1` (flag tidak dikenal)
   - `run([]string{"-o", t.TempDir(), "ftp://example.com/a.zip"})` → `1` (job invalid, tanpa jaringan)
   Jalankan `go test . -v -cover` sebelum & sesudah; coverage `main` naik berapa?
2. **Tes body terpotong**: tulis tes dengan handler `w.Header().Set("Content-Length", "1000")`
   lalu hanya menulis 100 byte. Pastikan `EventDone.Err` bukan nil (berisi
   `unexpected EOF`) dan folder kosong (tidak ada file rusak/temp tersisa).
3. Tambahkan kasus baru ke `TestSanitizeName` untuk: nama dengan spasi di akhir,
   nama sangat panjang (mis. 300 karakter), nama Unicode `"laporan 日本.txt"`.
   Apakah semua lolos? Catat temuanmu (mis. nama > 255 byte baru gagal saat `Rename`, bukan di `sanitizeName`).
4. Ubah `TestSanitizeName` dan `TestFormatBytes` memakai `t.Run(tt.in, ...)` (subtes).
   Lalu coba `go test ./download -run 'TestSanitizeName/CON' -v`.
5. Baca `TestWorkerLimit` lagi. Properti apa yang dijaga oleh `if got > workers`?
   Dan oleh `if got < 2`? Kenapa keduanya penting?
6. Tulis tes untuk `formatSpeed` (`report.go:231-236`) dan `describeErr` untuk kasus
   `timeout=0` + `DeadlineExceeded`.
7. Tantangan: tulis tes yang membuktikan `-timeout` bersifat **per file** (lihat
   Modul 7 latihan 3) dan jalankan berulang `go test ./download -run TestNamaKamu -count=20`
   untuk melihat apakah flaky.
8. Refleksi: `TestProgressCumulativeAndThrottled` mengandalkan angka `chunks` (8).
   Bagaimana kamu menulis ulang asersi itu supaya tahan mesin lambat tapi tetap
   membuktikan throttle bekerja?

## Checklist

- [ ] Saya bisa menulis tes table-driven dan menjalankannya dengan `-run`.
- [ ] Saya tahu beda `t.Errorf`/`t.Fatalf`, kegunaan `t.Helper` dan `t.TempDir`.
- [ ] Saya bisa membuat server palsu dengan `httptest.NewServer` dan memakai `srv.URL`.
- [ ] Saya paham kenapa `bytes.Buffer` bisa menggantikan `os.Stdout` di tes `report`.
- [ ] Saya bisa menulis tes konkurensi yang memakai channel/atomic, bukan tidur asal.
- [ ] Saya tahu cara membaca laporan coverage dan kenapa coverage bukan segalanya.
- [ ] Saya bisa menulis tes untuk `run()` yang menaikkan coverage package `main`.
