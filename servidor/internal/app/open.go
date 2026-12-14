package app

import (
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"painelpc/servidor/internal/admin"
)

// Launcher abre um URL no navegador padrão com argv fixo (sem shell).
type Launcher func(argv []string) error

// BrowserArgv monta o argv para abrir url no navegador padrão.
func BrowserArgv(goos, url string) []string {
	if goos == "windows" {
		return []string{"rundll32", "url.dll,FileProtocolHandler", url}
	}
	return []string{"xdg-open", url}
}

// StartProcess é o Launcher real: inicia e não espera.
func StartProcess(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// OpenPanel lê o segredo de bootstrap de dir, pede um código de login de uso único
// ao admin local e abre http://127.0.0.1:PORTA/#c=<código> no navegador.
func OpenPanel(dir string, port int, goos string, launch Launcher) (string, error) {
	secret, err := admin.ReadSessionToken(SecretPath(dir))
	if err != nil {
		return "", fmt.Errorf("segredo de bootstrap ausente (o painel-pc está rodando? `painel-pc run`): %w", err)
	}
	base := "http://" + adminHost + ":" + strconv.Itoa(port)
	code, err := admin.RequestLoginCode(base, secret)
	if err != nil {
		return "", fmt.Errorf("não consegui falar com o admin em %s (o painel-pc está rodando? porta certa?): %w", base, err)
	}
	if err := launch(BrowserArgv(goos, base+"/#c="+code)); err != nil {
		return "", err
	}
	return base, nil
}

// adminTitle identifica a página do painel-pc na porta do admin.
const adminTitle = "Tonale - Administração"

// Status diz se há um painel-pc respondendo em 127.0.0.1:port.
func Status(port int) bool {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://" + adminHost + ":" + strconv.Itoa(port) + "/")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	return strings.Contains(string(b), adminTitle)
}
