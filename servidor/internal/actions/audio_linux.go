package actions

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Limites da saída dos comandos de áudio.
const (
	audioCmdTimeout = 3 * time.Second
	maxAudioOutput  = 1 << 20
)

var errOutputTooLarge = errors.New("saída grande demais")

// CmdOutput executa um argv (sem shell) e devolve a saída padrão, limitada.
type CmdOutput interface {
	Output(ctx context.Context, argv []string) ([]byte, error)
}

type limitedBuffer struct {
	buf    bytes.Buffer
	max    int
	cancel func() // mata o filho ao estourar o limite
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.max {
		if b.cancel != nil {
			b.cancel()
		}
		return 0, errOutputTooLarge
	}
	return b.buf.Write(p)
}

type osOutput struct{}

func (osOutput) Output(ctx context.Context, argv []string) ([]byte, error) {
	if len(argv) == 0 || argv[0] == "" {
		return nil, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, audioCmdTimeout)
	defer cancel()
	out := &limitedBuffer{max: maxAudioOutput, cancel: cancel}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C") // saída parseável em qualquer idioma
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return out.buf.Bytes(), nil
}

// LinuxAudio usa wpctl (PipeWire) para o volume mestre quando existe, senão pactl
// (PulseAudio). O volume por app usa sempre pactl (funciona também com pipewire-pulse).
type LinuxAudio struct {
	out CmdOutput
	has func(name string) bool
}

// NewSystemAudio devolve o backend de áudio do SO.
func NewSystemAudio() AudioBackend {
	return &LinuxAudio{out: osOutput{}, has: func(n string) bool { _, err := exec.LookPath(n); return err == nil }}
}

func (a *LinuxAudio) master() string {
	switch {
	case a.has("wpctl"):
		return "wpctl"
	case a.has("pactl"):
		return "pactl"
	}
	return ""
}

// Available: há wpctl ou pactl no PATH.
func (a *LinuxAudio) Available() bool { return a.master() != "" }

func (a *LinuxAudio) run(argv ...string) (string, error) {
	b, err := a.out.Output(context.Background(), argv)
	return string(b), err
}

// Volume devolve o volume mestre (0 a 100).
func (a *LinuxAudio) Volume() (float64, error) {
	switch a.master() {
	case "wpctl":
		s, err := a.run("wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@")
		if err != nil {
			return 0, err
		}
		return parseWpctlVolume(s)
	case "pactl":
		s, err := a.run("pactl", "get-sink-volume", "@DEFAULT_SINK@")
		if err != nil {
			return 0, err
		}
		return parsePercent(s)
	}
	return 0, ErrUnavailable
}

// SetVolume ajusta o volume mestre (0 a 100).
func (a *LinuxAudio) SetVolume(v float64) error {
	pct := strconv.Itoa(int(math.Round(math.Min(MaxVolume, math.Max(MinVolume, v))))) + "%"
	switch a.master() {
	case "wpctl":
		_, err := a.run("wpctl", "set-volume", "@DEFAULT_AUDIO_SINK@", pct)
		return err
	case "pactl":
		_, err := a.run("pactl", "set-sink-volume", "@DEFAULT_SINK@", pct)
		return err
	}
	return ErrUnavailable
}

// Muted informa se a saída padrão está muda.
func (a *LinuxAudio) Muted() (bool, error) {
	switch a.master() {
	case "wpctl":
		s, err := a.run("wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@")
		return strings.Contains(s, "[MUTED]"), err
	case "pactl":
		s, err := a.run("pactl", "get-sink-mute", "@DEFAULT_SINK@")
		return strings.Contains(strings.ToLower(s), "mute: yes"), err
	}
	return false, ErrUnavailable
}

// SetMuted muda ou desmuda a saída padrão.
func (a *LinuxAudio) SetMuted(m bool) error {
	flag := "0"
	if m {
		flag = "1"
	}
	switch a.master() {
	case "wpctl":
		_, err := a.run("wpctl", "set-mute", "@DEFAULT_AUDIO_SINK@", flag)
		return err
	case "pactl":
		_, err := a.run("pactl", "set-sink-mute", "@DEFAULT_SINK@", flag)
		return err
	}
	return ErrUnavailable
}

func (a *LinuxAudio) inputs() ([]sinkInput, error) {
	if !a.has("pactl") {
		return nil, ErrUnavailable
	}
	s, err := a.run("pactl", "list", "sink-inputs")
	if err != nil {
		return nil, err
	}
	return parseSinkInputs(s), nil
}

// Sessions lista os fluxos de áudio dos apps.
func (a *LinuxAudio) Sessions() ([]AudioSession, error) {
	in, err := a.inputs()
	if err != nil {
		return nil, err
	}
	out := make([]AudioSession, 0, len(in))
	for _, s := range in {
		out = append(out, AudioSession{Proc: s.Proc, Volume: s.Volume})
	}
	return out, nil
}

// SetSessionVolume ajusta todos os fluxos do processo.
func (a *LinuxAudio) SetSessionVolume(proc string, v float64) error {
	in, err := a.inputs()
	if err != nil {
		return err
	}
	pct := strconv.Itoa(int(math.Round(math.Min(MaxVolume, math.Max(MinVolume, v))))) + "%"
	found := false
	for _, s := range in {
		if s.Proc != proc {
			continue
		}
		found = true
		if _, err := a.run("pactl", "set-sink-input-volume", strconv.Itoa(s.Index), pct); err != nil {
			return err
		}
	}
	if !found {
		return ErrUnavailable
	}
	return nil
}

// parseWpctlVolume lê "Volume: 0.40" (fração) e devolve 0 a 100.
func parseWpctlVolume(s string) (float64, error) {
	f := strings.Fields(s)
	if len(f) < 2 || f[0] != "Volume:" {
		return 0, ErrInvalid
	}
	v, err := strconv.ParseFloat(f[1], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, ErrInvalid
	}
	return math.Round(v * 100), nil
}

// parsePercent devolve o primeiro valor "NN%" do texto.
func parsePercent(s string) (float64, error) {
	for _, tok := range strings.Fields(s) {
		if !strings.HasSuffix(tok, "%") {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64)
		if err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v, nil
		}
	}
	return 0, ErrInvalid
}

type sinkInput struct {
	Index  int
	Proc   string
	Volume float64
	name   string
}

func (s sinkInput) finish() sinkInput {
	if s.Proc == "" {
		s.Proc = strings.ToLower(s.name)
	}
	return s
}

// parseSinkInputs lê a saída de `pactl list sink-inputs` (no máximo maxSessions fluxos).
func parseSinkInputs(text string) []sinkInput {
	var out []sinkInput
	var cur *sinkInput
	flush := func() {
		if cur != nil {
			out = append(out, cur.finish())
			cur = nil
		}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if idx, ok := sinkInputHeader(line); ok {
			flush()
			if len(out) >= maxSessions {
				return out
			}
			cur = &sinkInput{Index: idx}
			continue
		}
		if cur != nil {
			applyInputLine(cur, line)
		}
	}
	flush()
	return out
}

func sinkInputHeader(line string) (int, bool) {
	rest, ok := strings.CutPrefix(line, "Sink Input #")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n >= 0
}

func applyInputLine(s *sinkInput, line string) {
	switch {
	case strings.HasPrefix(line, "Volume:"):
		if v, err := parsePercent(line); err == nil {
			s.Volume = v
		}
	case strings.HasPrefix(line, "application.process.binary = "):
		s.Proc = procKey(unquote(strings.TrimPrefix(line, "application.process.binary = ")))
	case strings.HasPrefix(line, "application.name = "):
		s.name = unquote(strings.TrimPrefix(line, "application.name = "))
	}
}

func unquote(s string) string {
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return s
}
