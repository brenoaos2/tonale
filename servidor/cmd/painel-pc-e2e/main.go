// Comando painel-pc-e2e: só para o teste de integração do app. Sobe o servidor
// real com métricas e mídia falsas, imprime o conteúdo do QR e obedece a
// comandos na entrada padrão ("approve", "allowfree" e "revoke"). Termina no fim da entrada.
package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"time"

	"painelpc/servidor/internal/actions"
	"painelpc/servidor/internal/app"
	"painelpc/servidor/internal/metrics"
	"painelpc/servidor/internal/pairing"
)

const tokenTTL = time.Minute

type collector struct{}

func (collector) Name() string { return "e2e" }

func (collector) Collect(_ context.Context, s *metrics.Snapshot) error {
	s.CPU.Usage = 42
	s.RAM.UsedB, s.RAM.TotalB = 1, 2
	return nil
}

type media struct{}

func (media) Available() bool { return true }

func (media) Send(cmd actions.MediaCmd) error {
	_, err := fmt.Println("media", cmd)
	return err
}

type noAudio struct{ actions.AudioBackend }

func (noAudio) Available() bool { return false }

type noAnnounce struct{}

func (noAnnounce) Announce(string, int) (func(), error) { return func() {}, nil }

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "painel-pc-e2e:", err)
		os.Exit(1)
	}
}

func run() error {
	dir, err := os.MkdirTemp("", "painelpc-e2e")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	a, err := app.New(app.Options{
		DataDir: dir, Host: "pc-e2e", APKPath: dir + "/sem.apk",
		Platform: &app.Platform{
			GOOS:  "linux",
			Apps:  actions.NewAppCatalog(func() []actions.AppEntry { return nil }, time.Minute),
			Audio: noAudio{},
			Media: media{},
		},
		Collectors: []metrics.Collector{collector{}},
		Announcer:  noAnnounce{},
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	token := a.Pairing().NewToken(tokenTTL)
	fmt.Println("qr", pairing.QRPayload("127.0.0.1", a.TransportPort(), token, a.Fingerprint()))
	commands(a)
	cancel()
	return <-done
}

func commands(a *app.App) {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		switch in.Text() {
		case "approve":
			approveAll(a)
		case "allowfree":
			a.Approvals().SetAllowFree(true)
		case "revoke":
			revokeAll(a)
		}
	}
}

func approveAll(a *app.App) {
	for _, p := range a.Approvals().Pending() {
		if err := a.Approvals().Approve(p.ID); err != nil {
			fmt.Fprintln(os.Stderr, "approve:", err)
		}
	}
}

func revokeAll(a *app.App) {
	for _, d := range a.Pairing().Devices() {
		if err := a.Pairing().Revoke(d.ID); err != nil {
			fmt.Fprintln(os.Stderr, "revoke:", err)
		}
	}
}
