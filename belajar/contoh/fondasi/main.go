// Contoh Modul 1 — fondasi: package, fungsi, variabel, kontrol.
//
// Jalankan dari folder downloader:
//
//	go run ./belajar/contoh/fondasi
//
// Setiap blok mencetak satu baris supaya kamu bisa mencocokkan output
// dengan kode yang membacanya.
package main

import (
	"fmt"
	"os"
	"strings"
)

// Konstanta tingkat paket. iota = 0, 1, 2, ... di dalam satu blok const.
const (
	LevelDasar = iota
	LevelMenengah
	LevelLanjut
)

// minMax mengembalikan DUA nilai sekaligus — pola yang sama dengan
// `fetch(...) fetchResult` di download/download.go.
func minMax(nilai ...int) (int, int) {
	min, max := nilai[0], nilai[0]
	for _, v := range nilai[1:] {
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	return min, max
}

// sanitize meniru sanitizeName di download/filename.go: ganti karakter
// ilegal dengan '_' memakai strings.Builder (bukan konkatenasi "+").
func sanitize(nama string) string {
	var b strings.Builder
	for _, r := range nama {
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func main() {
	// 1) Variabel: var (tipe eksplisit) vs := (tipe disimpulkan).
	//    Variabel yang tidak diberi nilai berisi ZERO VALUE, bukan nil.
	var nama string = "downloader"
	workers := 4
	var timeout int // 0
	fmt.Printf("1) var: nama=%q workers=%d timeout=%d level=%d\n", nama, workers, timeout, LevelMenengah)

	// 2) if dengan init statement: n hanya hidup di dalam if/else ini.
	if n := len(os.Args); n > 1 {
		fmt.Println("2) if init: ada", n-1, "argumen:", os.Args[1:])
	} else {
		fmt.Println("2) if init: tidak ada argumen tambahan (normal kalau dijalankan tanpa flag)")
	}

	// 3) for adalah SATU-SATUNYA loop di Go. Tiga gaya pemakaian.
	total := 0
	for i := 1; i <= 3; i++ { // gaya klasik
		total += i
	}
	for total > 3 { // gaya "while"
		total--
	}
	for i, v := range []string{"a", "b"} { // range: index + nilai
		if i == 0 {
			fmt.Printf("3) for/range: index=%d nilai=%s\n", i, v)
		}
	}
	fmt.Println("3) for: total akhir =", total)

	// 4) switch tanpa ekspresi = rantai if/else yang lebih rapi.
	switch {
	case workers > 8:
		fmt.Println("4) switch: terlalu banyak worker")
	case workers >= 2:
		fmt.Println("4) switch: paralel, worker =", workers)
	default:
		fmt.Println("4) switch: berurutan")
	}

	// 5) Fungsi dengan banyak nilai kembali.
	lo, hi := minMax(3, 9, 1, 7)
	fmt.Printf("5) minMax: min=%d max=%d\n", lo, hi)

	// 6) defer dieksekusi LIFO (terakhir didaftarkan, pertama jalan).
	func() {
		for i := 1; i <= 3; i++ {
			defer fmt.Println("6) defer urutan:", i)
		}
		fmt.Println("6) defer: badan fungsi selesai dulu")
	}()

	// 7) strings.Builder + range rune: dasar sanitizeName di proyek.
	fmt.Println("7) sanitize:", sanitize(`laporan:final?.pdf`))
}
