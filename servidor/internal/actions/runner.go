package actions

import (
	"context"
	"os/exec"
)

// Runner inicia processos por argv. Nunca passa por shell: argv[0] é o programa e o
// resto são argumentos literais.
type Runner interface {
	// Start inicia o processo desanexado e não espera.
	Start(argv, env []string) error
	// Run inicia e espera o fim (ou o cancelamento de ctx).
	Run(ctx context.Context, argv []string) error
}

// OSRunner é o Runner real.
type OSRunner struct{}

// Start inicia o processo e o recolhe em segundo plano.
func (OSRunner) Start(argv, env []string) error {
	if len(argv) == 0 || argv[0] == "" {
		return ErrInvalid
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	if len(env) > 0 {
		cmd.Env = append(cmd.Environ(), env...)
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return startElevated(argv, err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// Run executa e espera.
func (OSRunner) Run(ctx context.Context, argv []string) error {
	if len(argv) == 0 || argv[0] == "" {
		return ErrInvalid
	}
	return exec.CommandContext(ctx, argv[0], argv[1:]...).Run()
}
