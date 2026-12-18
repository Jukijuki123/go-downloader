package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"downloader/download"
)

// report merender Event menjadi output terminal dan menyimpan hasil akhir.
// Hanya dipanggil dari goroutine main → tidak perlu mutex.
type report struct {
	out       io.Writer
	live      bool // true kalau out terminal → boleh pakai \r untuk baris status
	total     int
	nameWidth int
	timeout   time.Duration
	started   time.Time

	active     int
	finished   int
	ok         int
	failed     int
	canceled   int
	startedIDs map[int]bool
	bytesByID  map[int]int64
	bytesOK    int64
	results    map[int]bool // ID yang sudah mengirim EventDone

	lastRender  time.Time
	lastLineLen int
}

func newReport(out io.Writer, live bool, jobs []download.Job, outDir string, workers int, timeout time.Duration) *report {
	r := &report{
		out:        out,
		live:       live,
		total:      len(jobs),
		timeout:    timeout,
		started:    time.Now(),
		startedIDs: make(map[int]bool),
		bytesByID:  make(map[int]int64),
		results:    make(map[int]bool),
	}

	// Lebar kolom nama buat alignment output (maks 36 biar tidak kepanjangan).
	for _, j := range jobs {
		if w := utf8.RuneCountInString(displayName(j)); w > r.nameWidth {
			r.nameWidth = w
		}
	}
	if r.nameWidth > 36 {
		r.nameWidth = 36
	}

	timeoutText := "tanpa timeout"
	if timeout > 0 {
		timeoutText = "timeout " + timeout.String() + " per file"
	}
	fmt.Fprintf(out, "Mengunduh %d URL → %s (%d worker, %s)\n\n", len(jobs), outDir, workers, timeoutText)
	return r
}

func displayName(j download.Job) string {
	if j.Path == "" {
		return j.URL
	}
	return filepath.Base(j.Path)
}

// Update menerima satu Event dan memperbarui tampilan/ringkasan.
func (r *report) Update(ev download.Event) {
	switch ev.Kind {
	case download.EventStart:
		r.startedIDs[ev.Job.ID] = true
		r.active++
	case download.EventProgress:
		r.bytesByID[ev.Job.ID] = ev.Bytes
		r.maybeRender()
	case download.EventDone:
		r.finished++
		if r.startedIDs[ev.Job.ID] {
			r.active--
			delete(r.startedIDs, ev.Job.ID)
		}
		r.recordDone(ev)
	}
}

func (r *report) recordDone(ev download.Event) {
	r.results[ev.Job.ID] = true
	name := displayName(ev.Job)

	r.clearLine() // bersihkan baris status sebelum cetak baris permanen
	switch {
	case ev.Err == nil:
		r.ok++
		r.bytesByID[ev.Job.ID] = ev.Bytes
		r.bytesOK += ev.Bytes
		fmt.Fprintf(r.out, "  ✓ %-*s  %10s  %8s  %12s\n",
			r.nameWidth, name, formatBytes(ev.Bytes), formatDuration(ev.Duration), formatSpeed(ev.Bytes, ev.Duration))
	case errors.Is(ev.Err, context.Canceled):
		r.canceled++
		r.bytesByID[ev.Job.ID] = 0
		fmt.Fprintf(r.out, "  - %-*s  dibatalkan\n", r.nameWidth, name)
	default:
		r.failed++
		r.bytesByID[ev.Job.ID] = 0
		fmt.Fprintf(r.out, "  ✗ %-*s  %s\n", r.nameWidth, name, r.describeErr(ev.Err))
	}
	r.renderStatus() // gambar ulang baris status (kalau live)
}

func (r *report) describeErr(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		if r.timeout > 0 {
			return fmt.Sprintf("timeout setelah %s", r.timeout)
		}
		return "timeout"
	}
	return err.Error()
}

// Finish membersihkan baris status, mencetak ringkasan, dan mengembalikan
// exit code: 0 semua sukses, 1 ada yang gagal, 130 dibatalkan (Ctrl+C).
func (r *report) Finish() int {
	r.clearLine()

	neverStarted := r.total - len(r.results)
	canceled := r.canceled + neverStarted
	elapsed := time.Since(r.started)

	fmt.Fprintf(r.out, "\nRingkasan: %d berhasil, %d gagal, %d dibatalkan — %s dalam %s\n",
		r.ok, r.failed, canceled, formatBytes(r.bytesOK), formatDuration(elapsed))

	switch {
	case canceled > 0:
		return 130
	case r.failed > 0:
		return 1
	default:
		return 0
	}
}

// --- baris status live (hanya kalau output TTY) ---

// clearLine menimpa baris status dengan spasi. Sengaja tidak pakai ANSI
// escape supaya aman di terminal Windows tanpa perlu mengaktifkan VT mode.
func (r *report) clearLine() {
	if !r.live || r.lastLineLen == 0 {
		return
	}
	fmt.Fprint(r.out, "\r"+strings.Repeat(" ", r.lastLineLen)+"\r")
	r.lastLineLen = 0
}

func (r *report) maybeRender() {
	if !r.live {
		return
	}
	if time.Since(r.lastRender) < 80*time.Millisecond {
		return
	}
	r.lastRender = time.Now()
	r.renderStatus()
}

func (r *report) renderStatus() {
	if !r.live {
		return
	}
	line := r.statusLine()
	width := utf8.RuneCountInString(line)
	if r.lastLineLen > width {
		line += strings.Repeat(" ", r.lastLineLen-width)
		width = r.lastLineLen
	}
	fmt.Fprint(r.out, "\r"+line)
	r.lastLineLen = width
}

func (r *report) statusLine() string {
	const barWidth = 10
	filled := 0
	if r.total > 0 {
		filled = barWidth * r.finished / r.total
	}
	return fmt.Sprintf("  [%s%s] %d/%d selesai | %s terunduh | %d aktif | %d gagal",
		strings.Repeat("#", filled),
		strings.Repeat("-", barWidth-filled),
		r.finished, r.total, formatBytes(r.bytesSoFar()), r.active, r.failed)
}

func (r *report) bytesSoFar() int64 {
	var sum int64
	for _, b := range r.bytesByID {
		sum += b
	}
	return sum
}

// --- formatting ---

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

func formatDuration(d time.Duration) string {
	if d < time.Millisecond {
		return "<1ms"
	}
	return d.Round(time.Millisecond).String()
}

func formatSpeed(bytes int64, d time.Duration) string {
	if bytes <= 0 || d <= 0 {
		return "-"
	}
	return formatBytes(int64(float64(bytes)/d.Seconds())) + "/s"
}
