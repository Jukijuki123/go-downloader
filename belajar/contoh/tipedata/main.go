// Contoh Modul 2 — slice, map, string/rune/byte.
//
//	go run ./belajar/contoh/tipedata
package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

type berkas struct {
	Nama   string
	Ukuran int64
}

func main() {
	// 1) Slice: "array" dengan panjang dinamis.
	s := []string{"a.txt"}
	fmt.Printf("1) awal: %v len=%d\n", s, len(s))
	s = append(s, "b.txt", "c.txt")
	fmt.Printf("1) append: %v len=%d\n", s, len(s))

	// 2) Slice adalah VIEW ke array di belakangnya — bukan salinan data.
	asli := []int{1, 2, 3, 4}
	view := asli[1:3] // elemen 1..2
	view[0] = 99      // mengubah asli[1]
	fmt.Println("2) view mengubah asli:", asli, view)

	// 3) Ingin salinan sungguhan? copy (atau slices.Clone di Go 1.21+).
	salin := make([]int, len(view))
	copy(salin, view)
	salin[0] = -1
	fmt.Println("3) setelah copy:", asli, salin)

	// 4) Map: key → value, akses cepat, URUTAN ITERASI ACAK.
	used := map[string]bool{"file.txt": true}
	used["file-1.txt"] = true
	if dipakai, ok := used["file.txt"]; ok { // comma-ok
		fmt.Println("4) comma-ok:", dipakai)
	}
	delete(used, "file.txt")
	fmt.Println("4) setelah delete, len:", len(used))

	// Urutkan key dulu supaya output stabil.
	keys := make([]string, 0, len(used))
	for k := range used {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println("4) keys urut:", keys)

	// 5) Map nil: membaca aman, MENULIS panic.
	var kosong map[string]int
	fmt.Println("5) baca map nil:", kosong["tidak-ada"], "| len:", len(kosong))

	// 6) string = kumpulan BYTE (UTF-8), rune = satu karakter Unicode.
	teks := "a日本b"
	fmt.Printf("6) len=%d byte, %d rune\n", len(teks), utf8.RuneCountInString(teks))
	for i, r := range teks {
		fmt.Printf("   byte ke-%d: %q (%d byte)\n", i, r, utf8.RuneLen(r))
	}
	fmt.Println("6) []byte→string:", string([]byte{97, 98}), "| ToLower:", strings.ToLower("FiLe.TXT"))

	// 7) Slice of struct + sort: pola `jobs []download.Job` di proyek.
	daftar := []berkas{{"b.bin", 2048}, {"a.txt", 12}, {"c.zip", 1 << 20}}
	sort.Slice(daftar, func(i, j int) bool { return daftar[i].Ukuran < daftar[j].Ukuran })
	for _, b := range daftar {
		fmt.Printf("7) %-6s %8d byte\n", b.Nama, b.Ukuran)
	}
}
