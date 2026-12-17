package speedtest

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestRunMeasuresAndKeepsLast(t *testing.T) {
	var sent, got atomic.Int64
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			n, _ := io.Copy(io.Discard, r.Body)
			got.Add(n)
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
		sent.Add(int64(n))
		_, _ = w.Write(make([]byte, n))
	}))
	defer ts.Close()
	s := New(ts.URL)
	if _, ok := s.Last(); ok {
		t.Fatal("sem teste não há resultado")
	}
	r, err := s.Run(context.Background())
	if err != nil || r.DownMbps <= 0 || r.UpMbps <= 0 || r.At == 0 {
		t.Fatal(r, err)
	}
	if last, ok := s.Last(); !ok || last != r {
		t.Fatal("não guardou o resultado")
	}
	if sent.Load() != 50_000_000 || got.Load() != 20_000_000 {
		t.Fatal(sent.Load(), got.Load())
	}
}

func TestRunFailsOnRefusalAndReleases(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer ts.Close()
	s := New(ts.URL)
	for range 2 {
		if _, err := s.Run(context.Background()); err == nil || err == ErrBusy {
			t.Fatal(err)
		}
	}
}
