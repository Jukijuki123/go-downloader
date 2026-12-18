// Package download berisi logika concurrent file downloader:
// perencanaan nama file, pengunduhan satu file, dan worker pool-nya.
//
// Package ini tidak pernah menulis ke stdout — hasilnya dikirim lewat
// channel Event supaya gampang dites dan dirender oleh main.
package download

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Job adalah satu URL yang siap diunduh.
type Job struct {
	ID   int
	URL  string
	Path string // lokasi file final; kosong kalau URL tidak valid
	Err  error  // error validasi (job tetap dihitung gagal, URL lain tetap jalan)
}

// Plan memvalidasi URL dan menentukan lokasi file unik untuk tiap URL.
//
// Aturan nama file:
//   - diambil dari segmen terakhir path URL (path.Base), fallback "index.html"
//   - karakter yang ilegal di Windows dibersihkan, nama device reserved
//     (CON, NUL, COM1, ...) diberi prefix "_"
//   - kalau nama sudah dipakai job lain atau file sudah ada di outDir,
//     ditambah suffix -1, -2, ... sebelum ekstensi
//   - perbandingan case-insensitive (Windows tidak membedakan huruf besar/kecil)
//
// Plan tidak menyentuh jaringan dan tidak membuat file. Semua nama ditentukan
// di satu goroutine SEBELUM worker jalan, jadi dua worker tidak mungkin
// berebut path yang sama.
func Plan(urls []string, outDir string) []Job {
	jobs := make([]Job, 0, len(urls))
	used := make(map[string]bool) // nama yang sudah diklaim job lain (lowercase)

	for i, raw := range urls {
		job := Job{ID: i + 1, URL: strings.TrimSpace(raw)}

		u, err := url.Parse(job.URL)
		if err != nil {
			job.Err = fmt.Errorf("URL tidak valid: %w", err)
			jobs = append(jobs, job)
			continue
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			job.Err = fmt.Errorf("skema %q tidak didukung (pakai http atau https)", u.Scheme)
			jobs = append(jobs, job)
			continue
		}
		if u.Host == "" {
			job.Err = errors.New("URL tidak punya host")
			jobs = append(jobs, job)
			continue
		}

		name := uniqueName(filenameFromURL(u), outDir, used)
		job.Path = filepath.Join(outDir, name)
		jobs = append(jobs, job)
	}
	return jobs
}

func filenameFromURL(u *url.URL) string {
	if u.Path == "" || strings.HasSuffix(u.Path, "/") {
		return "index.html"
	}
	base := path.Base(u.Path) // u.Path sudah dalam bentuk ter-decode
	if base == "" || base == "." || base == "/" || base == ".." {
		return "index.html"
	}
	if clean := sanitizeName(base); clean != "" {
		return clean
	}
	return "index.html"
}

// invalidNameChars adalah karakter yang tidak boleh ada di nama file Windows.
const invalidNameChars = `<>:"/\|?*`

// reservedNames adalah nama device yang dipakai Windows; nama file dengan
// base ini (dengan atau tanpa ekstensi) tidak valid.
var reservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// sanitizeName membersihkan nama file supaya aman di Windows & Unix.
// Return "" kalau nama tidak bisa dipakai sama sekali.
func sanitizeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(invalidNameChars, r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}

	// Windows tidak mengizinkan spasi/titik di akhir nama.
	name = strings.TrimRight(b.String(), " .")
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return ""
	}

	// "CON.txt" juga ditolak Windows — cek bagian sebelum titik pertama.
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if reservedNames[strings.ToUpper(base)] {
		name = "_" + name
	}
	return name
}

// uniqueName mencari nama yang belum terpakai, baik oleh job lain di batch
// yang sama maupun file yang sudah ada di disk.
func uniqueName(name, outDir string, used map[string]bool) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" { // file tersembunyi ala Unix, mis. ".gitignore"
		base, ext = name, ""
	}

	candidate := name
	for i := 1; ; i++ {
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d%s", base, i-1, ext)
		}
		key := strings.ToLower(candidate)
		if used[key] {
			continue
		}
		if _, err := os.Stat(filepath.Join(outDir, candidate)); err == nil {
			continue // sudah ada di disk → jangan timpa
		}
		used[key] = true
		return candidate
	}
}
