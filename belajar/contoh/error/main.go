// Contoh Modul 4 — error handling.
//
//	go run ./belajar/contoh/error
package main

import (
	"errors"
	"fmt"
)

// Sentinel error: nilai pembanding yang dicek dengan errors.Is.
var ErrKosong = errors.New("url kosong")

// Custom error type: simpan detail terstruktur.
type HTTPError struct {
	Code   int
	Status string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("HTTP %d %s", e.Code, e.Status) }

func unduh(url string) error {
	if url == "" {
		// %w membungkus error asli → rantai tetap bisa ditelusuri errors.Is.
		return fmt.Errorf("unduh: %w", ErrKosong)
	}
	if url == "404" {
		return &HTTPError{Code: 404, Status: "Not Found"}
	}
	return nil
}

// hasil meniru fetchResult di download/download.go:
// error diperlakukan sebagai NILAI BIASA, bukan panic.
type hasil struct {
	bytes int64
	err   error
}

func proses(url string) hasil {
	if err := unduh(url); err != nil {
		return hasil{err: err}
	}
	return hasil{bytes: 42}
}

func main() {
	// 1) Membungkus dengan %w: pesan bertambah, rantai utuh.
	err := unduh("")
	fmt.Println("1) err:", err)
	fmt.Println("1) errors.Is(err, ErrKosong):", errors.Is(err, ErrKosong))
	fmt.Println("1) err == ErrKosong:", err == ErrKosong, "← gagal karena err sudah dibungkus")

	// 2) errors.As: ambil error bertipe tertentu dari rantai.
	err = fmt.Errorf("worker #2: %w", unduh("404"))
	var he *HTTPError
	if errors.As(err, &he) {
		fmt.Printf("2) errors.As: code=%d status=%q\n", he.Code, he.Status)
	}

	// 3) Error sebagai nilai biasa — pemanggil yang memutuskan artinya.
	r := proses("404")
	fmt.Println("3) hasil: bytes =", r.bytes, "| err =", r.err)

	// 4) %v memutus rantai, %w tidak.
	v := fmt.Errorf("pakai %%v: %v", ErrKosong)
	w := fmt.Errorf("pakai %%w: %w", ErrKosong)
	fmt.Printf("4) pakai %%v → errors.Is: %v | pakai %%w → errors.Is: %v\n",
		errors.Is(v, ErrKosong), errors.Is(w, ErrKosong))

	// 5) errors.Join (Go 1.20+): gabungkan beberapa error jadi satu.
	gabung := errors.Join(ErrKosong, &HTTPError{Code: 500, Status: "Internal"})
	fmt.Println("5) Join:", gabung)
	fmt.Println("5) Join errors.Is:", errors.Is(gabung, ErrKosong))

	// 6) Idiom paling sering di Go: `if err != nil { return err }`.
	if err := unduh("ok"); err == nil {
		fmt.Println("6) sukses: err == nil")
	}
}
