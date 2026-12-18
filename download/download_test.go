package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// collectEvents menghabiskan channel event lalu mengumpulkan EventDone per ID.
func collectEvents(t *testing.T, ctx context.Context, jobs []Job, opts Options) ([]Event, map[int]Event) {
	t.Helper()

	var all []Event
	for ev := range Run(ctx, jobs, opts) {
		all = append(all, ev)
	}

	dones := make(map[int]Event)
	for _, ev := range all {
		if ev.Kind != EventDone {
			continue
		}
		if _, dup := dones[ev.Job.ID]; dup {
			t.Fatalf("job #%d mengirim EventDone lebih dari sekali", ev.Job.ID)
		}
		dones[ev.Job.ID] = ev
	}
	return all, dones
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("membaca folder %s: %v", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestRunSuccess(t *testing.T) {
	payload := bytes.Repeat([]byte("belajar-go "), 100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/file.txt" {
			http.NotFound(w, r)
			return
		}
		w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	jobs := Plan([]string{srv.URL + "/file.txt"}, dir)
	if len(jobs) != 1 || jobs[0].Err != nil {
		t.Fatalf("Plan: %+v", jobs)
	}

	events, dones := collectEvents(t, context.Background(), jobs, Options{Workers: 2, Timeout: 5 * time.Second})
	done, ok := dones[1]
	if !ok {
		t.Fatalf("tidak ada EventDone: %+v", events)
	}
	if done.Err != nil {
		t.Fatalf("EventDone error: %v", done.Err)
	}
	if done.Bytes != int64(len(payload)) {
		t.Fatalf("bytes = %d, mau %d", done.Bytes, len(payload))
	}

	got, err := os.ReadFile(jobs[0].Path)
	if err != nil {
		t.Fatalf("baca file hasil: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("isi file tidak sama dengan payload")
	}

	if names := dirNames(t, dir); len(names) != 1 || names[0] != "file.txt" {
		t.Fatalf("isi folder = %v, mau [file.txt] (tidak boleh ada sisa temp)", names)
	}

	// Urutan: Start pertama, Done terakhir, dan ada minimal satu Progress.
	if len(events) < 3 || events[0].Kind != EventStart || events[len(events)-1].Kind != EventDone {
		t.Fatalf("urutan event tidak sesuai: %+v", events)
	}
	progressCount := 0
	for _, ev := range events {
		if ev.Kind != EventProgress {
			continue
		}
		progressCount++
		if ev.Bytes <= 0 || ev.Bytes > int64(len(payload)) {
			t.Fatalf("progress bytes aneh: %d", ev.Bytes)
		}
	}
	if progressCount == 0 {
		t.Fatalf("tidak ada EventProgress sama sekali")
	}
}

func TestProgressCumulativeAndThrottled(t *testing.T) {
	const chunks = 8
	chunk := bytes.Repeat([]byte("a"), 64<<10) // 64 KB per chunk
	total := int64(chunks) * int64(len(chunk))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(int(total)))
		for i := 0; i < chunks; i++ {
			w.Write(chunk)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(25 * time.Millisecond)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	jobs := Plan([]string{srv.URL + "/big.bin"}, dir)
	events, dones := collectEvents(t, context.Background(), jobs, Options{Workers: 1, Timeout: 10 * time.Second})

	done := dones[1]
	if done.Err != nil {
		t.Fatalf("EventDone error: %v", done.Err)
	}
	if done.Bytes != total {
		t.Fatalf("bytes = %d, mau %d", done.Bytes, total)
	}

	var last int64
	progressCount := 0
	for _, ev := range events {
		if ev.Kind != EventProgress {
			continue
		}
		progressCount++
		if ev.Bytes < last {
			t.Fatalf("progress mundur: %d setelah %d", ev.Bytes, last)
		}
		if ev.Bytes > total {
			t.Fatalf("progress melebihi total: %d > %d", ev.Bytes, total)
		}
		if ev.Total != total {
			t.Fatalf("Total = %d, mau %d", ev.Total, total)
		}
		last = ev.Bytes
	}
	if progressCount < 2 {
		t.Fatalf("progress event = %d, mau minimal 2", progressCount)
	}
	// Tanpa throttle, 64 KB × 8 dengan buffer io.Copy 32 KB akan menghasilkan
	// ~16 event; dengan throttle 100ms harusnya jauh lebih sedikit.
	if progressCount > chunks {
		t.Fatalf("progress event = %d, sepertinya throttle tidak jalan (maks %d)", progressCount, chunks)
	}
}

func TestHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "missing", http.StatusNotFound)
	}))
	defer srv.Close()

	dir := t.TempDir()
	jobs := Plan([]string{srv.URL + "/missing.zip"}, dir)
	_, dones := collectEvents(t, context.Background(), jobs, Options{Workers: 1, Timeout: 5 * time.Second})

	done := dones[1]
	if done.Err == nil || !strings.Contains(done.Err.Error(), "HTTP 404") {
		t.Fatalf("err = %v, mau mengandung HTTP 404", done.Err)
	}
	if names := dirNames(t, dir); len(names) != 0 {
		t.Fatalf("folder harus kosong, isinya %v", names)
	}
}

func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	jobs := Plan([]string{srv.URL + "/lambat.bin"}, dir)
	_, dones := collectEvents(t, context.Background(), jobs, Options{Workers: 1, Timeout: 50 * time.Millisecond})

	done := dones[1]
	if !errors.Is(done.Err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, mau context.DeadlineExceeded", done.Err)
	}
	if names := dirNames(t, dir); len(names) != 0 {
		t.Fatalf("folder harus kosong, isinya %v", names)
	}
}

func TestCancelInFlight(t *testing.T) {
	inHandler := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case inHandler <- struct{}{}:
		default:
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	dir := t.TempDir()
	jobs := Plan([]string{
		srv.URL + "/1.bin", srv.URL + "/2.bin", srv.URL + "/3.bin", srv.URL + "/4.bin",
	}, dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := Run(ctx, jobs, Options{Workers: 1, Timeout: 5 * time.Second})

	select {
	case <-inHandler:
	case <-time.After(2 * time.Second):
		t.Fatal("server tidak pernah menerima request")
	}
	cancel()

	var dones []Event
	for ev := range events {
		if ev.Kind == EventDone {
			dones = append(dones, ev)
		}
	}

	if len(dones) == 0 || len(dones) >= len(jobs) {
		t.Fatalf("jumlah EventDone = %d, mau 1..%d (sisanya tidak sempat mulai)", len(dones), len(jobs)-1)
	}
	for _, d := range dones {
		if !errors.Is(d.Err, context.Canceled) {
			t.Fatalf("job #%d err = %v, mau context.Canceled", d.Job.ID, d.Err)
		}
	}
	if names := dirNames(t, dir); len(names) != 0 {
		t.Fatalf("folder harus kosong setelah cancel, isinya %v", names)
	}
}

func TestCancelMidBodyCleansTemp(t *testing.T) {
	inBody := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1048576")
		w.WriteHeader(http.StatusOK)
		w.Write(bytes.Repeat([]byte("x"), 4096))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case inBody <- struct{}{}:
		default:
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	dir := t.TempDir()
	jobs := Plan([]string{srv.URL + "/partial.bin"}, dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := Run(ctx, jobs, Options{Workers: 1, Timeout: 5 * time.Second})

	select {
	case <-inBody:
	case <-time.After(2 * time.Second):
		t.Fatal("server tidak pernah mulai mengirim body")
	}
	time.Sleep(50 * time.Millisecond) // beri waktu worker membaca sebagian body
	cancel()

	var done Event
	for ev := range events {
		if ev.Kind == EventDone {
			done = ev
		}
	}
	if !errors.Is(done.Err, context.Canceled) {
		t.Fatalf("err = %v, mau context.Canceled", done.Err)
	}
	if names := dirNames(t, dir); len(names) != 0 {
		t.Fatalf("folder harus kosong (temp sudah dihapus), isinya %v", names)
	}
}

func TestWorkerLimit(t *testing.T) {
	var inFlight, maxInFlight atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			old := maxInFlight.Load()
			if cur <= old || maxInFlight.CompareAndSwap(old, cur) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		io.WriteString(w, "ok")
	}))
	defer srv.Close()

	const (
		nJobs   = 12
		workers = 3
	)
	urls := make([]string, nJobs)
	for i := range urls {
		urls[i] = fmt.Sprintf("%s/file-%d.txt", srv.URL, i)
	}

	dir := t.TempDir()
	jobs := Plan(urls, dir)
	_, dones := collectEvents(t, context.Background(), jobs, Options{Workers: workers, Timeout: 10 * time.Second})

	if len(dones) != nJobs {
		t.Fatalf("EventDone = %d, mau %d", len(dones), nJobs)
	}
	for id, d := range dones {
		if d.Err != nil {
			t.Fatalf("job #%d gagal: %v", id, d.Err)
		}
	}

	got := maxInFlight.Load()
	if got > workers {
		t.Fatalf("maksimal in-flight = %d, harus <= %d", got, workers)
	}
	if got < 2 {
		t.Fatalf("maksimal in-flight = %d, downloader tidak tampak paralel", got)
	}
	if names := dirNames(t, dir); len(names) != nJobs {
		t.Fatalf("file tersimpan = %d, mau %d", len(names), nJobs)
	}
}

func TestPlanNames(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lama.txt"), []byte("isi lama"), 0o644); err != nil {
		t.Fatal(err)
	}

	urls := []string{
		"https://example.com/a/b/report.pdf",
		"https://example.com/",
		"https://example.com/dir/",
		"https://example.com/a%20b.txt",
		"https://example.com/a%3Ab%2Ac.txt",
		"https://example.com/CON.txt",
		"https://example.com/x/file.txt",
		"https://example.com/y/file.txt",
		"https://example.com/File.txt",
		"https://example.com/evil/../../etc/passwd",
		"https://example.com/lama.txt",
	}
	want := []string{
		"report.pdf", "index.html", "index-1.html", "a b.txt", "a_b_c.txt", "_CON.txt",
		"file.txt", "file-1.txt", "File-2.txt", "passwd", "lama-1.txt",
	}

	jobs := Plan(urls, dir)
	if len(jobs) != len(urls) {
		t.Fatalf("jumlah job = %d, mau %d", len(jobs), len(urls))
	}
	for i, job := range jobs {
		if job.Err != nil {
			t.Fatalf("job #%d (%s) error validasi: %v", i+1, job.URL, job.Err)
		}
		if got := filepath.Base(job.Path); got != want[i] {
			t.Errorf("job #%d (%s): nama = %q, mau %q", i+1, job.URL, got, want[i])
		}
		if filepath.Dir(job.Path) != filepath.Clean(dir) {
			t.Errorf("job #%d: path %q keluar dari folder output %q", i+1, job.Path, dir)
		}
	}

	seen := make(map[string]bool)
	for _, job := range jobs {
		key := strings.ToLower(filepath.Base(job.Path))
		if seen[key] {
			t.Errorf("nama file duplikat (case-insensitive): %q", filepath.Base(job.Path))
		}
		seen[key] = true
	}
}

func TestPlanFallbackAndInvalid(t *testing.T) {
	dir := t.TempDir()
	jobs := Plan([]string{
		"https://example.com/..",  // base ".." → fallback
		"ftp://example.com/a.zip", // skema tidak didukung
		"http://",                 // tidak ada host
		"",                        // kosong
		"https://example.com",     // tanpa path → index.html (sudah dipakai job #1)
	}, dir)

	if jobs[0].Err != nil || filepath.Base(jobs[0].Path) != "index.html" {
		t.Errorf("job #1 = %+v, mau index.html", jobs[0])
	}
	for _, i := range []int{1, 2, 3} {
		if jobs[i].Err == nil {
			t.Errorf("job #%d (%q) seharusnya error validasi", i+1, jobs[i].URL)
		}
		if jobs[i].Path != "" {
			t.Errorf("job #%d (%q) seharusnya tidak punya Path", i+1, jobs[i].URL)
		}
	}
	if jobs[4].Err != nil || filepath.Base(jobs[4].Path) != "index-1.html" {
		t.Errorf("job #5 = %+v, mau index-1.html", jobs[4])
	}
}

func TestSanitizeName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{`a<b>c:d"e\f|g?h*i.txt`, `a_b_c_d_e_f_g_h_i.txt`},
		{"  laporan akhir. . ", "laporan akhir"},
		{"CON", "_CON"},
		{"nul.txt", "_nul.txt"},
		{"..", ""},
		{"", ""},
		{"file\x00.txt", "file_.txt"},
		{"normal-file_1.txt", "normal-file_1.txt"},
	}
	for _, tt := range tests {
		if got := sanitizeName(tt.in); got != tt.want {
			t.Errorf("sanitizeName(%q) = %q, mau %q", tt.in, got, tt.want)
		}
	}
}

func TestInvalidURLDoesNotStopOthers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	defer srv.Close()

	dir := t.TempDir()
	jobs := Plan([]string{"ftp://example.com/a.zip", srv.URL + "/ok.txt"}, dir)

	events, dones := collectEvents(t, context.Background(), jobs, Options{Workers: 2, Timeout: 5 * time.Second})
	if len(dones) != 2 {
		t.Fatalf("EventDone = %d, mau 2", len(dones))
	}
	if dones[1].Err == nil {
		t.Fatalf("job invalid seharusnya gagal")
	}
	if dones[2].Err != nil {
		t.Fatalf("job valid seharusnya sukses: %v", dones[2].Err)
	}
	for _, ev := range events {
		if ev.Job.ID == 1 && ev.Kind == EventStart {
			t.Fatalf("job invalid tidak boleh mengirim EventStart")
		}
	}
	if _, err := os.Stat(jobs[1].Path); err != nil {
		t.Fatalf("file hasil tidak ada: %v", err)
	}
}

func TestNoOverwriteExistingFile(t *testing.T) {
	payload := []byte("isi baru")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	oldPath := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(oldPath, []byte("isi lama"), 0o644); err != nil {
		t.Fatal(err)
	}

	jobs := Plan([]string{srv.URL + "/file.txt"}, dir)
	if got := filepath.Base(jobs[0].Path); got != "file-1.txt" {
		t.Fatalf("nama file = %q, mau file-1.txt", got)
	}

	_, dones := collectEvents(t, context.Background(), jobs, Options{Workers: 1, Timeout: 5 * time.Second})
	if dones[1].Err != nil {
		t.Fatalf("err: %v", dones[1].Err)
	}

	old, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatalf("baca file lama: %v", err)
	}
	if string(old) != "isi lama" {
		t.Fatalf("file lama berubah jadi %q", old)
	}
	newContent, err := os.ReadFile(jobs[0].Path)
	if err != nil {
		t.Fatalf("baca file baru: %v", err)
	}
	if !bytes.Equal(newContent, payload) {
		t.Fatalf("isi file baru = %q, mau %q", newContent, payload)
	}
}
