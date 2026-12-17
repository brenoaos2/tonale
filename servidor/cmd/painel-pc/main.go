// Comando painel-pc: servidor do painel de mesa (run, install, uninstall, open, status).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"painelpc/servidor/internal/app"
	"painelpc/servidor/internal/autostart"
)

func init() {
	// A bandeja do Windows exige a thread principal; sem isso o loop de mensagens se perde.
	runtime.LockOSThread()
}

const usage = `uso: painel-pc <comando> [opções]

comandos:
  run        inicia o servidor (instância única por usuário)
  install    inicia com o login (Windows: HKCU Run; Linux: systemd --user)
  uninstall  remove o início automático
  open       abre a página de administração no navegador
  status     diz se o servidor está rodando

opções de run/open/status: --port, --admin-port, --lan-ip, --data-dir
(ou PAINELPC_PORT, PAINELPC_ADMIN_PORT, PAINELPC_LAN_IP, PAINELPC_DATA_DIR; PAINELPC_APK_PATH para o APK)`

func main() {
	os.Exit(dispatch(defaultArgs(os.Args[1:], runtime.GOOS), os.Stdout, os.Stderr))
}

// defaultArgs faz o duplo clique no Windows iniciar o servidor: o .exe não tem
// console, então a ajuda não apareceria.
func defaultArgs(args []string, goos string) []string {
	if len(args) == 0 && goos == "windows" {
		return []string{"run"}
	}
	return args
}

// flags comuns a run/open/status.
type flags struct {
	port, adminPort int
	lanIP, dataDir  string
}

func parseFlags(name string, args []string, errOut io.Writer) (flags, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(errOut)
	f := flags{}
	fs.IntVar(&f.port, "port", app.EnvInt(app.EnvPort, app.DefaultPort), "porta TLS do transporte")
	fs.IntVar(&f.adminPort, "admin-port", app.EnvInt(app.EnvAdminPort, app.DefaultAdminPort), "porta do admin em 127.0.0.1")
	fs.StringVar(&f.lanIP, "lan-ip", os.Getenv(app.EnvLANIP), "IP de LAN para o QR (padrão: interface principal)")
	fs.StringVar(&f.dataDir, "data-dir", "", "diretório de dados (padrão: config do usuário/painel-pc)")
	err := fs.Parse(args)
	return f, err
}

func dispatch(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	cmds := map[string]func([]string, io.Writer, io.Writer) error{
		"run": cmdRun, "install": cmdInstall, "uninstall": cmdUninstall, "open": cmdOpen, "status": cmdStatus,
	}
	fn, ok := cmds[args[0]]
	if !ok {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	if err := fn(args[1:], out, errOut); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(errOut, "painel-pc:", err)
		return exitCode(err)
	}
	return 0
}

// exitCode: "já em execução" tem código próprio para o systemd não reiniciar em loop.
func exitCode(err error) int {
	if errors.Is(err, app.ErrAlreadyRunning) {
		return autostart.ExitAlreadyRunning
	}
	return 1
}

func (f flags) dir() (string, error) {
	if f.dataDir != "" {
		return f.dataDir, nil
	}
	return app.DataDir()
}

func cmdRun(args []string, _, errOut io.Writer) error {
	f, err := parseFlags("run", args, errOut)
	if err != nil {
		return err
	}
	dir, err := f.dir()
	if err != nil {
		return err
	}
	closeLog := logToFile(dir)
	defer closeLog()
	a, err := app.New(app.Options{DataDir: dir, Port: f.port, AdminPort: f.adminPort, LANIP: f.lanIP})
	if err != nil {
		log.Println("run:", err) // no Windows (windowsgui) só o arquivo de log é visível
		return err
	}
	if err := serve(a, dir, f.adminPort); err != nil {
		log.Println("run:", err)
		return err
	}
	return nil
}

// serve roda o servidor e a bandeja (Windows) até SIGINT/SIGTERM ou "Sair".
func serve(a *app.App, dir string, adminPort int) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx); cancel() }() // servidor parou sozinho: fecha a bandeja
	autostart.RunTray(ctx, autostart.TrayHandlers{
		Open: func() { openPanel(dir, a.AdminPort(), io.Discard) },
		Quit: cancel,
	})
	cancel()
	return <-done
}

func openPanel(dir string, port int, errOut io.Writer) {
	if _, err := app.OpenPanel(dir, port, runtime.GOOS, app.StartProcess); err != nil {
		fmt.Fprintln(errOut, "painel-pc:", err)
		log.Println("abrir painel:", err)
	}
}

func cmdOpen(args []string, out, errOut io.Writer) error {
	f, err := parseFlags("open", args, errOut)
	if err != nil {
		return err
	}
	dir, err := f.dir()
	if err != nil {
		return err
	}
	base, err := app.OpenPanel(dir, f.adminPort, runtime.GOOS, app.StartProcess)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "página aberta em", base)
	return nil
}

func cmdStatus(args []string, out, errOut io.Writer) error {
	f, err := parseFlags("status", args, errOut)
	if err != nil {
		return err
	}
	if app.Status(f.adminPort) {
		fmt.Fprintf(out, "em execução (admin em http://127.0.0.1:%d)\n", f.adminPort)
		return nil
	}
	fmt.Fprintf(out, "parado (nada responde em 127.0.0.1:%d)\n", f.adminPort)
	return errors.New("servidor parado")
}

func cmdInstall(_ []string, out, _ io.Writer) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	where, err := autostart.Install(exe)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "início automático instalado:", where)
	if runtime.GOOS == "windows" {
		fmt.Fprintln(out, "Na primeira execução o Windows pergunta sobre o Firewall: permita em rede PRIVADA para o celular alcançar o PC.")
	}
	return nil
}

func cmdUninstall(_ []string, out, _ io.Writer) error {
	if err := autostart.Uninstall(); err != nil {
		return err
	}
	fmt.Fprintln(out, "início automático removido")
	return nil
}
