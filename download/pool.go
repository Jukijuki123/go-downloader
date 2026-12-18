package download

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// EventKind adalah jenis Event yang dikirim worker ke main.
type EventKind int

const (
	EventStart    EventKind = iota // job mulai dikerjakan
	EventProgress                  // bytes bertambah (di-throttle per file)
	EventDone                      // event terakhir untuk job yang selesai
)

// Event adalah pesan dari worker untuk main (UI/ringkasan).
type Event struct {
	Kind     EventKind
	Job      Job
	Bytes    int64         // EventProgress: kumulatif; EventDone: total byte tersimpan
	Total    int64         // Content-Length; -1 kalau tidak diketahui
	Err      error         // EventDone: nil = sukses
	Duration time.Duration // EventDone: lama pengunduhan
}

// Run menjalankan worker pool untuk semua job dan mengembalikan channel event.
//
// Yang terjadi di dalamnya:
//   - feeder goroutine mengirim job satu per satu ke jobsCh (unbuffered).
//     Kalau semua worker sibuk, feeder menunggu → backpressure alami.
//     Kalau ctx dibatalkan, feeder berhenti dan menutup jobsCh.
//   - sejumlah opts.Workers worker membaca dari jobsCh yang sama; tiap job
//     diproses tepat satu worker. Tiap worker mengirim EventStart,
//     EventProgress (dari fetch), lalu EventDone ke events.
//   - goroutine closer menunggu wg.Wait(), baru close(events). Karena hanya
//     pengirim yang boleh menutup channel, for-range di main berhenti
//     otomatis setelah semua event habis.
//
// Job yang belum sempat mulai karena ctx dibatalkan TIDAK mengirim event;
// pemanggil bisa menghitungnya sebagai "dibatalkan" (jumlah job - jumlah
// EventDone).
func Run(ctx context.Context, jobs []Job, opts Options) <-chan Event {
	workers := opts.Workers
	if workers < 1 {
		workers = 1
	}
	if workers > len(jobs) {
		workers = len(jobs)
	}

	client := opts.Client
	if client == nil {
		client = &http.Client{}
	}

	events := make(chan Event, workers*4+1)
	jobsCh := make(chan Job)

	var wg sync.WaitGroup

	// Feeder (producer): kirim job ke worker, hormati pembatalan.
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

	// Worker (consumer): berbagi jobsCh; berhenti saat jobsCh ditutup.
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobsCh {
				runJob(ctx, client, job, opts.Timeout, events)
			}
		}()
	}

	// Closer: tutup events setelah semua worker selesai.
	go func() {
		wg.Wait()
		close(events)
	}()

	return events
}

// runJob memproses satu job dan melaporkan seluruh siklusnya lewat events.
func runJob(ctx context.Context, client *http.Client, job Job, timeout time.Duration, events chan<- Event) {
	// URL tidak valid: gagal cepat tanpa pernah menyentuh jaringan.
	if job.Err != nil {
		events <- Event{Kind: EventDone, Job: job, Total: -1, Err: job.Err}
		return
	}

	start := time.Now()
	events <- Event{Kind: EventStart, Job: job, Total: -1}

	res := fetch(ctx, client, job, timeout, func(bytes, total int64) {
		events <- Event{Kind: EventProgress, Job: job, Bytes: bytes, Total: total}
	})

	events <- Event{
		Kind:     EventDone,
		Job:      job,
		Bytes:    res.bytes,
		Total:    res.total,
		Err:      res.err,
		Duration: time.Since(start),
	}
}
