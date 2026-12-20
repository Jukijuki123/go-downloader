// Contoh Modul 5 — interface & io.
//
//	go run ./belajar/contoh/interfaceio
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// hitungWriter meniru progressWriter di download/download.go:
// membungkus io.Writer lain, menghitung byte yang lewat, lalu melapor.
type hitungWriter struct {
	w     io.Writer
	n     int64
	lapor func(n int64)
}

func (h *hitungWriter) Write(p []byte) (int, error) {
	n, err := h.w.Write(p)
	h.n += int64(n)
	if h.lapor != nil {
		h.lapor(h.n)
	}
	return n, err
}

// String membuat hitungWriter memenuhi fmt.Stringer.
func (h *hitungWriter) String() string { return fmt.Sprintf("%d byte", h.n) }

// Cek saat compile: *hitungWriter memang memenuhi io.Writer.
// Kalau salah signature, build gagal di baris ini — bukan saat runtime.
var _ io.Writer = (*hitungWriter)(nil)

func main() {
	// 1) io.Copy: satu fungsi untuk semua pasangan Reader → Writer.
	var buf bytes.Buffer
	hw := &hitungWriter{w: &buf, lapor: func(n int64) { fmt.Println("   progress:", n) }}
	n, err := io.Copy(hw, strings.NewReader("belajar go\n"))
	fmt.Printf("1) io.Copy: n=%d err=%v isi=%q hitung=%s\n", n, err, buf.String(), hw)

	// 2) io.MultiWriter: satu tulisan, banyak tujuan (dasar fitur -sha256).
	var buf2 bytes.Buffer
	h := sha256.New()
	mw := io.MultiWriter(&buf2, h)
	fmt.Fprint(mw, "belajar go\n")
	fmt.Printf("2) MultiWriter: isi=%q sha256=%s\n", buf2.String(), hex.EncodeToString(h.Sum(nil)))

	// 3) fmt.Fprintf menerima io.Writer apa pun — ini yang dipakai report.go
	//    supaya bisa dites dengan bytes.Buffer, bukan cuma os.Stdout.
	var buf3 bytes.Buffer
	fmt.Fprintf(&buf3, "  ✓ %-10s %6d B\n", "file.txt", 12)
	fmt.Printf("3) Fprintf ke buffer: %q\n", buf3.String())

	// 4) LimitReader: batasi jumlah byte yang dibaca dari Reader mana pun.
	terbatas, _ := io.ReadAll(io.LimitReader(strings.NewReader("0123456789"), 4))
	fmt.Printf("4) LimitReader: %q\n", terbatas)

	// 5) Satu interface, banyak implementasi concrete.
	var writers []io.Writer = []io.Writer{&bytes.Buffer{}, io.Discard, hw}
	for i, w := range writers {
		fmt.Fprintf(w, "x")
		fmt.Println("5) writer", i, "tipe:", fmt.Sprintf("%T", w))
	}
}
