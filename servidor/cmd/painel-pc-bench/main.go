// Comando painel-pc-bench: cliente de carga que pareia por token, assina metrics
// a N Hz e fica conectado por um tempo, para medir o custo do servidor.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"

	"painelpc/servidor/internal/admin"
	"painelpc/servidor/internal/app"
	"painelpc/servidor/internal/protocol"
)

type config struct {
	dataDir   string
	port      int
	adminPort int
	hz        float64
	duration  time.Duration
}

func main() {
	var c config
	flag.StringVar(&c.dataDir, "data-dir", "", "diretório de dados do servidor (padrão: config do usuário)")
	flag.IntVar(&c.port, "port", app.DefaultPort, "porta TLS do servidor")
	flag.IntVar(&c.adminPort, "admin-port", app.DefaultAdminPort, "porta do admin")
	flag.Float64Var(&c.hz, "hz", 1, "taxa de assinatura de metrics")
	flag.DurationVar(&c.duration, "duration", 2*time.Minute, "tempo conectado")
	flag.Parse()
	if err := run(c); err != nil {
		fmt.Fprintln(os.Stderr, "painel-pc-bench:", err)
		os.Exit(1)
	}
}

func run(c config) error {
	if c.dataDir == "" {
		d, err := app.DataDir()
		if err != nil {
			return err
		}
		c.dataDir = d
	}
	token, err := fetchPairToken(c)
	if err != nil {
		return fmt.Errorf("pareamento: %w", err)
	}
	return stream(c, token)
}

// fetchPairToken usa o mesmo caminho da página: código de login, sessão e QR.
func fetchPairToken(c config) (string, error) {
	secret, err := admin.ReadSessionToken(app.SecretPath(c.dataDir))
	if err != nil {
		return "", err
	}
	base := "http://127.0.0.1:" + strconv.Itoa(c.adminPort)
	code, err := admin.RequestLoginCode(base, secret)
	if err != nil {
		return "", err
	}
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if err := postJSON(hc, base, "/login", `{"code":"`+code+`"}`, nil); err != nil {
		return "", err
	}
	var qr struct {
		Payload string `json:"payload"`
	}
	if err := postJSON(hc, base, "/api/qr", "{}", &qr); err != nil {
		return "", err
	}
	u, err := url.Parse(qr.Payload)
	if err != nil || u.Query().Get("tok") == "" {
		return "", errors.New("QR sem token")
	}
	return u.Query().Get("tok"), nil
}

func postJSON(hc *http.Client, base, path, body string, out any) error {
	req, err := http.NewRequest(http.MethodPost, base+path, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("%s: %d %s", path, resp.StatusCode, b)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func stream(c config, token string) error {
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} // só loopback/medição
	ctx, cancel := context.WithTimeout(context.Background(), c.duration)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "wss://127.0.0.1:"+strconv.Itoa(c.port), &websocket.DialOptions{HTTPClient: hc})
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	hello := `{"t":"hello","v":` + strconv.Itoa(protocol.Version) + `,"device":"bench","token":"` + token + `"}`
	sub := `{"t":"sub","v":` + strconv.Itoa(protocol.Version) + `,"topic":"metrics","hz":` + strconv.FormatFloat(c.hz, 'f', -1, 64) + `}`
	for _, m := range []string{hello, sub} {
		if err := conn.Write(ctx, websocket.MessageText, []byte(m)); err != nil {
			return err
		}
	}
	go pingLoop(ctx, conn)
	return readLoop(ctx, conn)
}

// pingLoop mantém a sessão viva (o servidor derruba sessões sem ping).
func pingLoop(ctx context.Context, conn *websocket.Conn) {
	ping := `{"t":"ping","v":` + strconv.Itoa(protocol.Version) + `}`
	tk := time.NewTicker(10 * time.Second)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			if conn.Write(ctx, websocket.MessageText, []byte(ping)) != nil {
				return
			}
		}
	}
}

func readLoop(ctx context.Context, conn *websocket.Conn) error {
	frames := 0
	start := time.Now()
	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			break
		}
		m, derr := protocol.DecodeServer(b)
		if _, ok := m.(protocol.Metrics); derr == nil && ok {
			frames++
			if frames == 1 {
				fmt.Println("READY")
			}
		}
	}
	el := time.Since(start).Seconds()
	fmt.Printf("frames=%d elapsed=%.1fs rate=%.2fHz\n", frames, el, float64(frames)/el)
	if frames == 0 {
		return errors.New("nenhum snapshot recebido")
	}
	return nil
}
