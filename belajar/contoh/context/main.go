// Contoh Modul 7 — context: timeout, cancel, dan meneruskannya ke HTTP.
//
//	go run ./belajar/contoh/context
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"
)

// kerja meniru fetch: pekerjaan yang menghormati ctx.
func kerja(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err() // context.Canceled atau context.DeadlineExceeded
	}
}

func main() {
	// 1) WithTimeout: batas waktu untuk satu pekerjaan.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel() // selalu panggil: membebaskan timer & resource
	err := kerja(ctx, 2*time.Second)
	fmt.Println("1) timeout:", err, "| errors.Is DeadlineExceeded:", errors.Is(err, context.DeadlineExceeded))

	// 2) WithCancel: pembatalan manual. (Di proyek, Ctrl+C memanggil cancel
	//    ini lewat signal.NotifyContext.)
	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel2()
	}()
	err = kerja(ctx2, 2*time.Second)
	fmt.Println("2) cancel :", err, "| errors.Is Canceled:", errors.Is(err, context.Canceled))

	// 3) Context menembus http.Client: request ikut berhenti, tidak cuma
	//    goroutine kita. Handler di bawah menunggu 2 detik.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done(): // client pergi
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()

	ctx3, cancel3 := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel3()
	req, _ := http.NewRequestWithContext(ctx3, http.MethodGet, srv.URL, nil)
	_, err = http.DefaultClient.Do(req)
	fmt.Println("3) http  :", err != nil, "| errors.Is DeadlineExceeded:", errors.Is(err, context.DeadlineExceeded))

	// 4) Nilai di context: hanya untuk data lintas-API (request ID, trace),
	//    BUKAN pengganti parameter fungsi.
	type kunci string
	ctx4 := context.WithValue(context.Background(), kunci("request-id"), "abc-123")
	fmt.Println("4) value :", ctx4.Value(kunci("request-id")))

	// 5) Di proyek: ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	//    → ctx dibatalkan saat Ctrl+C; stop() dipanggil di defer (main.go:97).
	fmt.Println("5) lihat main.go:97-98 dan download/download.go:42-48")
}
