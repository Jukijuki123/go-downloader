// Contoh Modul 6 — goroutine, channel, worker pool, mutex vs ownership.
//
//	go run ./belajar/contoh/concurrency
package main

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	// 1) Goroutine + WaitGroup: kumpulkan hasil lewat channel, bukan print
	//    langsung dari goroutine (supaya urutan output bisa diatur).
	hasil := make(chan int, 3)
	var wg sync.WaitGroup
	for i := 1; i <= 3; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			time.Sleep(time.Duration(id) * 5 * time.Millisecond) // kerja "berat"
			hasil <- id * id
		}(i)
	}
	wg.Wait()
	close(hasil) // aman: semua pengirim sudah selesai
	kuadrat := make([]int, 0, 3)
	for v := range hasil {
		kuadrat = append(kuadrat, v)
	}
	sort.Ints(kuadrat)
	fmt.Println("1) 3 goroutine selesai, hasil urut:", kuadrat)

	// 2) Channel unbuffered: pengirim menunggu penerima.
	takBuffered := make(chan string)
	select {
	case takBuffered <- "halo":
		fmt.Println("2) unbuffered: terkirim (ada penerima)")
	default:
		fmt.Println("2) unbuffered: tidak ada penerima → default yang jalan, tidak memblokir")
	}

	// 3) Channel buffered: tampung dulu, kiriman berikutnya baru menunggu.
	buffered := make(chan int, 2)
	buffered <- 1
	buffered <- 2
	fmt.Printf("3) buffered: len=%d cap=%d\n", len(buffered), cap(buffered))
	select {
	case buffered <- 3:
		fmt.Println("3) buffered: kiriman ke-3 masuk")
	default:
		fmt.Println("3) buffered: penuh → kiriman ke-3 akan memblokir")
	}
	<-buffered
	<-buffered

	// 4) Worker pool mini: pola download/pool.go dalam ±20 baris.
	//    jobs unbuffered (backpressure), keluaran buffered, closer menutup.
	jobs := make(chan int)
	keluaran := make(chan int, 7)
	var pekerja sync.WaitGroup
	for w := 0; w < 3; w++ {
		pekerja.Add(1)
		go func() {
			defer pekerja.Done()
			for j := range jobs {
				keluaran <- j * 10
			}
		}()
	}
	go func() { // feeder
		defer close(jobs) // hanya pengirim yang boleh menutup channel
		for j := 1; j <= 7; j++ {
			jobs <- j
		}
	}()
	go func() { // closer
		pekerja.Wait()
		close(keluaran)
	}()

	semua := make([]int, 0, 7)
	for v := range keluaran {
		semua = append(semua, v)
	}
	sort.Ints(semua)
	fmt.Println("4) pool: 7 job, 3 worker →", semua)

	// 5) Kalau state memang harus dibagi: mutex / atomic.
	var mu sync.Mutex
	counter := 0
	var wg2 sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			mu.Lock()
			counter++
			mu.Unlock()
		}()
	}
	wg2.Wait()

	var atomik atomic.Int64
	var wg3 sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg3.Add(1)
		go func() { defer wg3.Done(); atomik.Add(1) }()
	}
	wg3.Wait()
	fmt.Printf("5) 100 goroutine: mutex=%d atomic=%d (proyek ini memilih ownership lewat channel)\n",
		counter, atomik.Load())
}
