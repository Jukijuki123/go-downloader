package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"downloader/download"
)

func testJobs(n int) []download.Job {
	jobs := make([]download.Job, n)
	for i := range jobs {
		name := fmt.Sprintf("file-%d.txt", i+1)
		jobs[i] = download.Job{ID: i + 1, URL: "http://example.com/" + name, Path: "out/" + name}
	}
	return jobs
}

func TestReportAllSuccess(t *testing.T) {
	jobs := testJobs(2)
	var buf bytes.Buffer
	r := newReport(&buf, false, jobs, "out", 2, 5*time.Second)

	r.Update(download.Event{Kind: download.EventStart, Job: jobs[0]})
	r.Update(download.Event{Kind: download.EventProgress, Job: jobs[0], Bytes: 512})
	r.Update(download.Event{Kind: download.EventDone, Job: jobs[0], Bytes: 1024, Duration: 100 * time.Millisecond})
	r.Update(download.Event{Kind: download.EventStart, Job: jobs[1]})
	r.Update(download.Event{Kind: download.EventDone, Job: jobs[1], Bytes: 2048, Duration: 50 * time.Millisecond})

	if code := r.Finish(); code != 0 {
		t.Fatalf("exit code = %d, mau 0", code)
	}
	out := buf.String()
	for _, want := range []string{"Mengunduh 2 URL", "✓ file-1.txt", "✓ file-2.txt", "2 berhasil, 0 gagal, 0 dibatalkan", "3.0 KB"} {
		if !strings.Contains(out, want) {
			t.Errorf("output tidak mengandung %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\r") {
		t.Errorf("mode non-live tidak boleh memakai \\r:\n%q", out)
	}
}

func TestReportFailureExitCode(t *testing.T) {
	jobs := testJobs(2)
	var buf bytes.Buffer
	r := newReport(&buf, false, jobs, "out", 1, 5*time.Second)

	r.Update(download.Event{Kind: download.EventStart, Job: jobs[0]})
	r.Update(download.Event{Kind: download.EventDone, Job: jobs[0], Bytes: 10, Duration: time.Millisecond})
	r.Update(download.Event{Kind: download.EventStart, Job: jobs[1]})
	r.Update(download.Event{Kind: download.EventDone, Job: jobs[1], Err: errors.New("HTTP 404 Not Found")})

	if code := r.Finish(); code != 1 {
		t.Fatalf("exit code = %d, mau 1", code)
	}
	out := buf.String()
	for _, want := range []string{"✗ file-2.txt", "HTTP 404 Not Found", "1 berhasil, 1 gagal, 0 dibatalkan"} {
		if !strings.Contains(out, want) {
			t.Errorf("output tidak mengandung %q:\n%s", want, out)
		}
	}
}

func TestReportCanceledExitCode(t *testing.T) {
	jobs := testJobs(3)
	var buf bytes.Buffer
	r := newReport(&buf, false, jobs, "out", 1, 5*time.Second)

	// job 1 sukses, job 2 dibatalkan in-flight, job 3 tidak sempat mulai.
	r.Update(download.Event{Kind: download.EventStart, Job: jobs[0]})
	r.Update(download.Event{Kind: download.EventDone, Job: jobs[0], Bytes: 10, Duration: time.Millisecond})
	r.Update(download.Event{Kind: download.EventStart, Job: jobs[1]})
	r.Update(download.Event{Kind: download.EventDone, Job: jobs[1], Err: context.Canceled})

	if code := r.Finish(); code != 130 {
		t.Fatalf("exit code = %d, mau 130", code)
	}
	out := buf.String()
	for _, want := range []string{"- file-2.txt", "dibatalkan", "1 berhasil, 0 gagal, 2 dibatalkan"} {
		if !strings.Contains(out, want) {
			t.Errorf("output tidak mengandung %q:\n%s", want, out)
		}
	}
}

func TestReportTimeoutMessage(t *testing.T) {
	jobs := testJobs(1)
	var buf bytes.Buffer
	r := newReport(&buf, false, jobs, "out", 1, 5*time.Second)
	r.Update(download.Event{Kind: download.EventStart, Job: jobs[0]})
	r.Update(download.Event{Kind: download.EventDone, Job: jobs[0], Err: fmt.Errorf("Get: %w", context.DeadlineExceeded)})

	if code := r.Finish(); code != 1 {
		t.Fatalf("exit code = %d, mau 1", code)
	}
	if out := buf.String(); !strings.Contains(out, "timeout setelah 5s") {
		t.Errorf("output tidak mengandung pesan timeout:\n%s", out)
	}
}

func TestReportLiveRendering(t *testing.T) {
	jobs := testJobs(1)
	var buf bytes.Buffer
	r := newReport(&buf, true, jobs, "out", 1, 5*time.Second)

	r.Update(download.Event{Kind: download.EventStart, Job: jobs[0]})
	// Progress pertama selalu dirender (lastRender masih zero).
	r.Update(download.Event{Kind: download.EventProgress, Job: jobs[0], Bytes: 1024, Total: 2048})
	if !strings.Contains(buf.String(), "\r") {
		t.Errorf("mode live harus memakai \\r untuk baris status")
	}
	r.Update(download.Event{Kind: download.EventDone, Job: jobs[0], Bytes: 2048, Duration: 20 * time.Millisecond})
	if code := r.Finish(); code != 0 {
		t.Fatalf("exit code = %d, mau 0", code)
	}
	out := buf.String()
	for _, want := range []string{"✓ file-1.txt", "Ringkasan: 1 berhasil"} {
		if !strings.Contains(out, want) {
			t.Errorf("output tidak mengandung %q:\n%q", want, out)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{1024 * 1024, "1.0 MB"},
		{1024 * 1024 * 1024, "1.0 GB"},
	}
	for _, tt := range tests {
		if got := formatBytes(tt.in); got != tt.want {
			t.Errorf("formatBytes(%d) = %q, mau %q", tt.in, got, tt.want)
		}
	}
}
