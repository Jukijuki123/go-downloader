# Modul 2 — Tipe data: slice, map, string/byte/rune

> Prasyarat: [Modul 1](01-fondasi.md). Estimasi: 60–90 menit.
> Contoh: `go run ./belajar/contoh/tipedata`
> File proyek yang dibaca: `download/filename.go:39-151`, `download/pool.go:10-27`, `report.go:26-35`

## Tujuan

- Memahami slice (termasuk "view" dan `len`/`cap`), vs array.
- Memakai map dengan benar (comma-ok, delete, iterasi acak, map nil).
- Membedakan **byte** dan **rune** pada string, tahu kapan pakai `strings.Builder`.
- Mengenal tipe bernama (`type X int`) + `const iota` untuk "enum".

## 2.1 Array vs slice

- **Array** `[4]int{1,2,3,4}` — panjangnya bagian dari tipe, jarang dipakai langsung.
- **Slice** `[]int{1,2,3}` — panjang dinamis, adalah struktur `{pointer, len, cap}` yang
  menunjuk ke sebuah array di belakangnya.

```go
s := []string{"a.txt"}
s = append(s, "b.txt", "c.txt") // append MENGEMBALIKAN slice baru — wajib ditampung!
fmt.Println(len(s))             // 3
```

Slice adalah **view**, bukan salinan:

```go
asli := []int{1, 2, 3, 4}
view := asli[1:3] // elemen index 1 dan 2 — masih array yang sama
view[0] = 99      // → asli[1] ikut berubah!
```

Kalau mau salinan sungguhan:

```go
salin := make([]int, len(view))
copy(salin, view) // setelah ini mengubah salin tidak menyentuh asli
```

`append` pada slice yang `cap`-nya masih cukup akan menulis ke array yang sama;
kalau tidak cukup, Go mengalokasikan array baru. Jangan bergantung pada `cap` kecuali
kamu memang ingin optimasi — konsep yang perlu dipegang: **append bisa saja berbagi
array, `copy` tidak.**

## 2.2 Map

```go
used := map[string]bool{"file.txt": true}
used["file-1.txt"] = true

if dipakai, ok := used["file.txt"]; ok { // comma-ok: aman untuk key yang belum ada
	fmt.Println(dipakai)
}
delete(used, "file.txt")

for k := range used { } // URUTAN ITERASI ACAK — jangan pernah andalkan urutan!
```

- Membaca key yang tidak ada → zero value (`false`, `0`, `""`), tanpa error.
- **Map nil** (`var m map[string]int`): membaca aman, **menulis panic**.
  Karena itu map yang akan diisi harus dibuat dulu: `make(map[string]int)` atau literal.
- Urutan iterasi sengaja diacak Go. Kalau butuh urutan stabil (mis. untuk output),
  kumpulkan key lalu `sort.Strings(keys)`.
- Set idiomatik: `map[string]struct{}` (struct kosong tidak makan memori nilai).

## 2.3 String, byte, rune

String di Go adalah **kumpulan byte** (encoding UTF-8), immutable. Karakter Unicode
disebut **rune** (`int32`).

```go
teks := "a日本b"
len(teks)                    // 8 byte (1 + 3 + 3 + 1)
utf8.RuneCountInString(teks) // 4 rune/karakter

for i, r := range teks { // range MENDECODE UTF-8: i = indeks byte, r = rune
	fmt.Printf("%d %q\n", i, r) // 0 'a', 1 '日', 4 '本', 7 'b'
}
```

Akibat praktis:

- `nama[0]` memberi **byte**, bukan karakter.
- `len(nama)` = jumlah byte → batas nama file di OS diukur byte, bukan karakter.
- `strings.ToLower(name)` (proyek: `filename.go:141`) dipakai untuk perbandingan
  case-insensitive.
- Menggabung string di loop pakai `+` boros alokasi; pakai `strings.Builder`
  (proyek: `filename.go:101-107`).

## 2.4 Tipe bernama + `iota` ("enum")

Go tidak punya `enum`. Polanya: tipe sendiri + `const` + `iota` (`pool.go:10-17`):

```go
type EventKind int

const (
	EventStart    EventKind = iota // 0
	EventProgress                  // 1
	EventDone                      // 2
)
```

Keuntungannya: kompiler mencegah kamu mengisi `Kind` dengan integer sembarangan,
dan kodenya lebih terbaca (`ev.Kind == download.EventDone`) dibanding `ev.Kind == 2`.

## 2.5 Di proyek ini

| Konsep | Cuplikan di proyek |
|---|---|
| Slice of struct | `jobs := make([]Job, 0, len(urls))` (`filename.go:40`) — `make` dengan kapasitas awal supaya tidak realloc |
| Slice + append | `jobs = append(jobs, job)` (`filename.go:49`) |
| Map sebagai set | `used := make(map[string]bool)` (`filename.go:41`), dicek di `uniqueName` (`filename.go:142`) |
| Map literal | `var reservedNames = map[string]bool{"CON": true, ...}` (`filename.go:89-95`) |
| Map untuk state UI | `bytesByID map[int]int64`, `results map[int]bool` (`report.go:31-34`) |
| Iterasi rune | `for _, r := range name { ... }` di `sanitizeName` (`filename.go:101-107`) |
| Case-insensitive | `key := strings.ToLower(candidate)` (`filename.go:141`) |

Contoh nyata di `sanitizeName` (`filename.go:99-110`):

```go
func sanitizeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(invalidNameChars, r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	...
```

Perhatikan: `invalidNameChars` adalah **string**, dan `strings.ContainsRune` mengecek
apakah sebuah rune ada di dalamnya — jadi `\` (backslash) ikut diganti `_`. Itulah
kenapa URL dengan `%5C` tidak bisa menjadi path traversal di Windows.

## 2.6 Jalankan contohnya

```bash
go run ./belajar/contoh/tipedata
```

Output terverifikasi:

```
1) awal: [a.txt] len=1
1) append: [a.txt b.txt c.txt] len=3
2) view mengubah asli: [1 99 3 4] [99 3]
3) setelah copy: [1 99 3 4] [-1 3]
4) comma-ok: true
4) setelah delete, len: 1
4) keys urut: [file-1.txt]
5) baca map nil: 0 | len: 0
6) len=8 byte, 4 rune
   byte ke-0: 'a' (1 byte)
   byte ke-1: '日' (3 byte)
   byte ke-4: '本' (3 byte)
   byte ke-7: 'b' (1 byte)
6) []byte→string: ab | ToLower: file.txt
7) a.txt        12 byte
7) b.bin      2048 byte
7) c.zip   1048576 byte
```

## Latihan

1. **Tiru `uniqueName`** (`filename.go:129-151`) dalam versi sederhana tanpa `os.Stat`.
   Input nama berurutan: `"file.txt"`, `"file.txt"`, `"File.txt"`, `"file.txt"`.
   Output yang harus keluar: `file.txt`, `file-1.txt`, `File-2.txt`, `file-3.txt`.
   Petunjuk: pakai `map[string]bool` untuk `used`, `strings.ToLower` untuk key,
   `filepath.Ext` untuk memisah ekstensi.
2. Tanpa menjalankan: berapa `len("Rp10.000")` dan `utf8.RuneCountInString("Rp10.000")`?
   Lalu cek dengan program.
3. Kenapa `keys urut` di contoh harus di-sort dulu sebelum dicetak? Apa yang terjadi
   kalau tidak, dan kenapa tes yang bergantung pada urutan map itu rapuh?
4. Ubah contoh bagian 7: urutkan `daftar` berdasarkan `Nama` menurun (Z→A), bukan ukuran.
5. Tulis ulang map `used` di soal 1 memakai `map[string]struct{}` (set idiomatik).
   Apa bedanya dengan `map[string]bool`?
6. Jelaskan kenapa `string([]byte{97, 98})` menghasilkan `"ab"`, dan kenapa `'a'`
   (petik tunggal) berbeda dengan `"a"` (petik ganda).

## Checklist

- [ ] Saya paham `append` harus ditampung dan tahu beda `len` vs `cap`.
- [ ] Saya bisa menjelaskan kenapa mengubah slice hasil `s[1:3]` bisa mengubah slice aslinya.
- [ ] Saya bisa memakai map dengan aman: literal/`make`, comma-ok, delete, tidak menulis ke map nil.
- [ ] Saya tahu kenapa urutan iterasi map tidak boleh diandalkan.
- [ ] Saya paham string = byte (UTF-8), rune = karakter, kapan pakai `strings.Builder`.
- [ ] Saya bisa membuat "enum" dengan `type` + `const` + `iota`.
