// Command downloader mengunduh banyak file secara paralel dengan worker pool.
//
// Contoh (jalankan dari folder proyek ini):
//
//	go run . -j 4 -o downloads https://example.com/a.zip https://example.com/b.pdf
//	go run . -timeout 10s -j 2 https://example.com/a.zip https://example.com/404.zip
//
// Berhentikan paksa dengan Ctrl+C → semua unduhan dibatalkan dengan rapi
// (file setengah jadi dihapus, ringkasan tetap dicetak).
//
// Pembagian tugas main.go:
//   - main(): cuma memanggil run dan mengembalikan exit code
//   - run():  parse flag, siapkan context, panggil Plan + Run, rangkai report
//   - isTerminal(): deteksi apakah stdout terminal (untuk baris status live)
//
// Tampilan & ringkasan ada di report.go; logika unduh + concurrency ada di
// package download.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"time"

	"downloader/download"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

// run mengembalikan exit code: 0 sukses semua, 1 gagal/argumen salah,
// 130 dibatalkan lewat Ctrl+C.
func run(args []string) int {
	fs := flag.NewFlagSet("downloader", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	workers := fs.Int("j", 4, "jumlah worker paralel (minimal 1)")
	outDir := fs.String("o", "downloads", "folder output")
	timeout := fs.Duration("timeout", 30*time.Second, "timeout per file; 0 = tanpa timeout")

	fs.Usage = func() {
		fmt.Fprint(fs.Output(), `downloader - unduh banyak file secara paralel

Pemakaian:
  downloader [flag] <url>...

Flag:
`)
		fs.PrintDefaults()
		fmt.Fprint(fs.Output(), `
Contoh:
  downloader -j 4 -o downloads https://example.com/a.zip https://example.com/b.pdf
  downloader -j 2 -timeout 10s https://example.com/a.zip https://example.com/404.zip
`)
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1 // flag sudah mencetak pesan errornya sendiri
	}

	urls := fs.Args()
	if len(urls) == 0 {
		fmt.Fprintln(os.Stderr, "error: minimal satu URL harus dikasih")
		fs.Usage()
		return 1
	}
	if *outDir == "" {
		fmt.Fprintln(os.Stderr, "error: folder output (-o) tidak boleh kosong")
		return 1
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "error: membuat folder output:", err)
		return 1
	}

	// Batasi worker: minimal 1, dan tidak perlu lebih banyak dari jumlah URL.
	w := *workers
	if w < 1 {
		w = 1
	}
	if w > len(urls) {
		w = len(urls)
	}

	// Ctrl+C → ctx dibatalkan → feeder berhenti, request in-flight berhenti
	// dengan context.Canceled, dan worker tetap membersihkan temp file.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// Nama file ditentukan sekarang (1 goroutine) sebelum worker jalan.
	jobs := download.Plan(urls, *outDir)

	rep := newReport(os.Stdout, isTerminal(os.Stdout), jobs, *outDir, w, *timeout)

	events := download.Run(ctx, jobs, download.Options{
		Workers: w,
		Timeout: *timeout,
		Client:  &http.Client{}, // dipakai bersama semua worker (aman untuk concurrent)
	})

	// main satu-satunya konsumen events → satu-satunya pemilik state UI.
	for ev := range events {
		rep.Update(ev)
	}
	return rep.Finish()
}

// isTerminal true kalau f adalah terminal (bukan pipe/file).
func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
