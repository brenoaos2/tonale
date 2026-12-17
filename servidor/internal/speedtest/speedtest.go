// Package speedtest mede a velocidade da internet contra o servidor público
// de teste da Cloudflare (sem chave nem cadastro). Só roda quando pedido.
package speedtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sync"
	"time"
)

const (
	DefaultURL = "https://speed.cloudflare.com"

	workers   = 4
	downReqs  = 5 // 50 MB no total
	upReqs    = 4 // 20 MB no total
	pings     = 4
	maxTime   = 45 * time.Second
	downBytes = 10_000_000 // a Cloudflare recusa pedidos maiores
	upBytes   = 5_000_000
)

// ErrBusy indica que já há um teste em andamento.
var ErrBusy = errors.New("teste em andamento")

// Result é uma medição; At em milissegundos desde 1970.
type Result struct {
	DownMbps float64 `json:"downMbps"`
	UpMbps   float64 `json:"upMbps"`
	PingMs   int64   `json:"pingMs"`
	At       int64   `json:"at"`
}

// Tester roda um teste por vez e guarda o último resultado (em memória).
type Tester struct {
	url    string
	client *http.Client

	mu   sync.Mutex
	busy bool
	last *Result
}

// New cria um Tester contra url.
func New(url string) *Tester {
	return &Tester{url: url, client: &http.Client{}}
}

// Last devolve o último resultado, se houve.
func (t *Tester) Last() (Result, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.last == nil {
		return Result{}, false
	}
	return *t.last, true
}

func (t *Tester) start() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.busy {
		return false
	}
	t.busy = true
	return true
}

func (t *Tester) finish(r *Result) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.busy = false
	if r != nil {
		t.last = r
	}
}

// Run mede ping, download e upload.
func (t *Tester) Run(ctx context.Context) (Result, error) {
	if !t.start() {
		return Result{}, ErrBusy
	}
	r, err := t.measure(ctx)
	if err != nil {
		t.finish(nil)
		return Result{}, err
	}
	t.finish(&r)
	return r, nil
}

func (t *Tester) measure(ctx context.Context) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, maxTime)
	defer cancel()
	ping, err := t.ping(ctx)
	if err != nil {
		return Result{}, err
	}
	down, err := throughput(downReqs, downBytes, func() error {
		return t.do(ctx, http.MethodGet, fmt.Sprintf("/__down?bytes=%d", downBytes), nil)
	})
	if err != nil {
		return Result{}, err
	}
	body := make([]byte, upBytes)
	up, err := throughput(upReqs, upBytes, func() error {
		return t.do(ctx, http.MethodPost, "/__up", body)
	})
	if err != nil {
		return Result{}, err
	}
	return Result{DownMbps: down, UpMbps: up, PingMs: ping, At: time.Now().UnixMilli()}, nil
}

// ping é o menor tempo de um pedido vazio.
func (t *Tester) ping(ctx context.Context) (int64, error) {
	best := time.Duration(math.MaxInt64)
	for range pings {
		start := time.Now()
		if err := t.do(ctx, http.MethodGet, "/__down?bytes=0", nil); err != nil {
			return 0, err
		}
		best = min(best, time.Since(start))
	}
	return best.Milliseconds(), nil
}

func (t *Tester) do(ctx context.Context, method, path string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, method, t.url+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	res, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("servidor de teste respondeu %d", res.StatusCode)
	}
	_, err = io.Copy(io.Discard, res.Body)
	return err
}

// throughput roda n pedidos de size bytes em paralelo e devolve Mb/s.
func throughput(n, size int, one func() error) (float64, error) {
	jobs := make(chan struct{}, n)
	for range n {
		jobs <- struct{}{}
	}
	close(jobs)
	errs := make(chan error, n)
	var wg sync.WaitGroup
	start := time.Now()
	for range workers {
		wg.Go(func() {
			for range jobs {
				errs <- one()
			}
		})
	}
	wg.Wait()
	secs := time.Since(start).Seconds()
	close(errs)
	for err := range errs {
		if err != nil {
			return 0, err
		}
	}
	return math.Round(float64(n*size)*8/1e6/max(secs, 0.001)*10) / 10, nil
}
