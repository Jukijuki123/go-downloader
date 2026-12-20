// Contoh Modul 3 — struct, method, pointer.
//
//	go run ./belajar/contoh/structpointer
package main

import (
	"fmt"
	"path/filepath"

	"downloader/download"
)

type Job struct {
	ID   int
	URL  string
	Path string
}

// Value receiver: menerima SALINAN. Cocok untuk method baca saja.
func (j Job) Label() string { return fmt.Sprintf("#%d %s", j.ID, j.URL) }

// Pointer receiver: mengubah struct asli.
func (j *Job) GantiPath(p string) { j.Path = p }

type Counter struct{ n int }

func (c Counter) IncSalah() { c.n++ } // menyalin → hasilnya hilang
func (c *Counter) Inc()     { c.n++ } // mengubah asli

// Go tidak punya constructor; konvensinya fungsi NewXxx.
func NewCounter(start int) *Counter { return &Counter{n: start} }

func main() {
	// 1) Struct literal dan akses field.
	j := Job{ID: 1, URL: "https://example.com/a.zip", Path: "downloads/a.zip"}
	fmt.Printf("1) %%v : %v\n", j)
	fmt.Printf("1) %%+v: %+v\n", j)
	fmt.Println("1) label:", j.Label())

	// 2) Struct disalin per nilai: mengubah salinan tidak menyentuh asli.
	salinan := j
	salinan.URL = "https://example.com/lain.zip"
	fmt.Println("2) asli:", j.URL)
	fmt.Println("2) salinan:", salinan.URL)

	// 3) Pointer receiver mengubah struct asli.
	j.GantiPath("downloads/baru.zip")
	fmt.Println("3) setelah GantiPath:", j.Path)

	// 4) Kenapa *Counter: nilai vs pointer receiver.
	c := NewCounter(0)
	c.Inc()
	c.Inc()
	c.IncSalah() // tidak berpengaruh
	fmt.Println("4) counter:", c.n, "(IncSalah tidak menambah)")

	// 5) Slice of struct: ubah lewat index supaya kena elemen asli.
	jobs := []Job{{ID: 1, URL: "a"}, {ID: 2, URL: "b"}}
	for i := range jobs {
		jobs[i].Path = fmt.Sprintf("out/%s.bin", jobs[i].URL)
	}
	fmt.Printf("5) slice of struct: %+v\n", jobs)

	// 6) Memakai tipe dari package proyek: download.Job.
	planned := download.Plan([]string{"https://example.com/laporan.pdf"}, "downloads")
	fmt.Printf("6) download.Job: ID=%d URL=%s file=%s err=%v\n",
		planned[0].ID, planned[0].URL, filepath.Base(planned[0].Path), planned[0].Err)
}
