package download

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Options mengatur perilaku Run.
type Options struct {
	Workers int           // jumlah worker paralel; < 1 dianggap 1
	Timeout time.Duration // timeout per file; <= 0 = tanpa timeout
	Client  *http.Client  // nil → &http.Client{}
}

// progressInterval membatasi seberapa sering EventProgress dikirim per file,
// supaya file besar tidak membanjiri channel.
const progressInterval = 100 * time.Millisecond

// fetchResult adalah hasil internal satu file.
type fetchResult struct {
	bytes int64
	total int64
	err   error
}

// fetch mengunduh satu job ke job.Path.
//
// Alur:
//  1. beri timeout per file lewat context (kalau timeout > 0)
//  2. GET dengan context → hormati timeout & Ctrl+C
//  3. hanya 200 OK yang dianggap sukses
//  4. tulis ke file sementara di folder output, sambil lapor progress
//  5. Close → Rename ke path final (atomik, satu folder)
//  6. kalau ada error di tengah jalan → temp ditutup & dihapus
//     (file final tidak pernah setengah jadi)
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
	if err != nil {
		return fetchResult{total: -1, err: err}
	}
	defer resp.Body.Close()

	total := resp.ContentLength // -1 kalau server tidak mengirim Content-Length
	if resp.StatusCode != http.StatusOK {
		return fetchResult{total: total, err: fmt.Errorf("HTTP %s", resp.Status)}
	}

	// Temp dibuat di folder yang sama dengan tujuan supaya os.Rename
	// dijamin satu filesystem (di Windows rename beda drive gagal).
	tmp, err := os.CreateTemp(filepath.Dir(job.Path), ".download-*")
	if err != nil {
		return fetchResult{total: total, err: fmt.Errorf("membuat file sementara: %w", err)}
	}
	tmpName := tmp.Name()
	renamed := false
	defer func() {
		if !renamed {
			tmp.Close() // tutup dulu baru hapus (wajib di Windows)
			os.Remove(tmpName)
		}
	}()

	pw := &progressWriter{w: tmp, total: total, progress: progress}
	if _, err := io.Copy(pw, resp.Body); err != nil {
		return fetchResult{bytes: pw.n, total: total, err: err}
	}

	// Close wajib sukses sebelum rename (terutama di Windows).
	if err := tmp.Close(); err != nil {
		return fetchResult{bytes: pw.n, total: total, err: fmt.Errorf("menutup file: %w", err)}
	}
	if err := os.Rename(tmpName, job.Path); err != nil {
		return fetchResult{bytes: pw.n, total: total, err: fmt.Errorf("memindahkan file: %w", err)}
	}
	renamed = true
	return fetchResult{bytes: pw.n, total: total}
}

// progressWriter membungkus file tujuan: tiap Write dihitung lalu
// sesekali memanggil progress (di-throttle progressInterval).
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

	// last awalnya zero value → Write pertama selalu langsung lapor.
	if pw.progress != nil && time.Since(pw.last) >= progressInterval {
		pw.last = time.Now()
		pw.progress(pw.n, pw.total)
	}
	return n, err
}
