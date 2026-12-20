// Contoh Modul 9 — memakai package download seperti aplikasi lain
// memakainya: server lokal, Plan, Run, lalu render Event sendiri.
//
//	go run ./belajar/contoh/bedah
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"time"

	"downloader/download"
)

func main() {
	// Server lokal: dua file ada, sisanya 404. Tidak butuh internet.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a.txt":
			fmt.Fprint(w, "isi a\n")
		case "/b.txt":
			fmt.Fprint(w, "isi b\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir, err := os.MkdirTemp("", "bedah-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)

	urls := []string{
		srv.URL + "/a.txt",
		srv.URL + "/b.txt",
		srv.URL + "/hilang.zip",
		"ftp://example.com/x.zip", // gagal validasi, tidak menyentuh jaringan
		srv.URL + "/a.txt",        // nama bentrok → a-1.txt
	}

	// 1) Plan: validasi URL + tentukan nama file. Tanpa jaringan, tanpa file.
	jobs := download.Plan(urls, dir)
	fmt.Println("1) rencana:")
	for _, j := range jobs {
		nama := "(tidak ada file)"
		if j.Path != "" {
			nama = filepath.Base(j.Path)
		}
		fmt.Printf("   #%d %-36s → %-15s err=%v\n", j.ID, j.URL, nama, j.Err)
	}

	// 2) Run: worker pool mengirim Event; KITA yang merender.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	events := download.Run(ctx, jobs, download.Options{
		Workers: 2,
		Timeout: 3 * time.Second,
		Client:  srv.Client(),
	})

	var dones []download.Event
	progress := 0
	for ev := range events {
		// EventStart dan EventProgress tidak dicetak di sini; cuma dihitung.
		if ev.Kind == download.EventProgress {
			progress++
			continue
		}
		if ev.Kind == download.EventDone {
			dones = append(dones, ev)
		}
	}
	// Event datang dalam urutan selesai; urutkan lagi per ID biar stabil.
	sort.Slice(dones, func(i, j int) bool { return dones[i].Job.ID < dones[j].Job.ID })

	// 3) Ringkasan ala report.go, versi 10 baris.
	fmt.Printf("2) EventProgress diterima: %d\n", progress)
	fmt.Println("3) hasil:")
	ok, gagal := 0, 0
	for _, d := range dones {
		label := d.Job.URL
		if d.Job.Path != "" {
			label = filepath.Base(d.Job.Path)
		}
		if d.Err != nil {
			gagal++
			fmt.Printf("   ✗ %-15s %v\n", label, d.Err)
			continue
		}
		ok++
		fmt.Printf("   ✓ %-15s %d byte dalam %s\n", label, d.Bytes, d.Duration.Round(time.Millisecond))
	}
	fmt.Printf("   ringkas: %d berhasil, %d gagal\n", ok, gagal)

	// 4) Bukti di disk: tidak ada temp file tersisa.
	entries, _ := os.ReadDir(dir)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	fmt.Println("4) isi folder:", names)
}
