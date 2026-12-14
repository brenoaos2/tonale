package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"painelpc/servidor/internal/app"
)

func TestDispatchUnknownCommandShowsUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := dispatch([]string{"foo"}, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "comandos:") {
		t.Fatal(code, errOut.String())
	}
	if code := dispatch(nil, &out, &errOut); code != 2 {
		t.Fatal(code)
	}
}

func TestStatusReportsStoppedWhenNothingListens(t *testing.T) {
	var out, errOut bytes.Buffer
	code := dispatch([]string{"status", "--admin-port", "1"}, &out, &errOut)
	if code != 1 || !strings.Contains(out.String(), "parado") {
		t.Fatal(code, out.String(), errOut.String())
	}
}

func TestOpenWithoutServerGivesClearError(t *testing.T) {
	var out, errOut bytes.Buffer
	code := dispatch([]string{"open", "--data-dir", t.TempDir()}, &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "painel-pc run") {
		t.Fatal(code, errOut.String())
	}
}

func TestExitCodeAlreadyRunningIs75(t *testing.T) {
	if exitCode(fmt.Errorf("x: %w", app.ErrAlreadyRunning)) != 75 || exitCode(errors.New("outro")) != 1 {
		t.Fatal("códigos de saída")
	}
}
