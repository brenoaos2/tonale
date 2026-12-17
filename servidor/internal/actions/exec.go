package actions

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"painelpc/servidor/internal/protocol"
)

// ExecTimeout é o limite de um comando livre.
const ExecTimeout = 30 * time.Second

// ParseExecArgv lê params["cmd"]: uma lista JSON de strings (argv explícito), nunca linha de shell.
func ParseExecArgv(raw string) ([]string, error) {
	var argv []string
	if err := json.Unmarshal([]byte(raw), &argv); err != nil || len(argv) == 0 || argv[0] == "" {
		return nil, ErrInvalid
	}
	for _, s := range argv {
		if strings.ContainsRune(s, 0) {
			return nil, ErrInvalid
		}
	}
	return argv, nil
}

// DescribeExec devolve o texto de aprovação com o comando exato (cada argumento entre aspas).
func DescribeExec(a Action) string {
	argv, err := ParseExecArgv(a.Params[paramCmd])
	if err != nil {
		return "comando inválido"
	}
	q := make([]string, len(argv))
	for i, s := range argv {
		q[i] = strconv.Quote(s)
	}
	return strings.Join(q, " ")
}

// ExecExecutor implementa o comando livre: argv, sem shell, com timeout.
type ExecExecutor struct {
	Runner  Runner
	Timeout time.Duration
}

// Kind implementa Executor.
func (ExecExecutor) Kind() string { return KindExec }

// Run implementa Executor.
func (x ExecExecutor) Run(ctx context.Context, a Action, _ *float64, _ bool) error {
	argv, err := ParseExecArgv(a.Params[paramCmd])
	if err != nil {
		return err
	}
	// Atalho salvo costuma abrir um programa: esperar o fim o mataria no prazo.
	if strings.HasPrefix(a.Item, presetPrefix) {
		return x.Runner.Start(argv, nil)
	}
	d := x.Timeout
	if d <= 0 {
		d = ExecTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	return x.Runner.Run(ctx, argv)
}

// State implementa Executor.
func (ExecExecutor) State(Action) (protocol.State, bool) { return protocol.State{}, true }
