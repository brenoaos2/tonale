package actions

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeOut struct {
	outs  map[string]string
	calls []string
	err   error
}

func (f *fakeOut) Output(_ context.Context, argv []string) ([]byte, error) {
	k := strings.Join(argv, " ")
	f.calls = append(f.calls, k)
	if f.err != nil {
		return nil, f.err
	}
	return []byte(f.outs[k]), nil
}

func linuxAudio(tools string, f *fakeOut) *LinuxAudio {
	return &LinuxAudio{out: f, has: func(n string) bool { return strings.Contains(tools, n) }}
}

const sinkInputsSample = `Sink Input #41
	Driver: PipeWire
	Volume: front-left: 52428 /  80% / -5.81 dB,   front-right: 52428 /  80% / -5.81 dB
	        balance 0.00
	Base Volume: 65536 / 100%
	Properties:
		application.name = "Firefox"
		application.process.binary = "firefox"
Sink Input #42
	Volume: front-left: 13107 /  20% / -41.92 dB
	Properties:
		application.name = "Spotify Player"
Sink Input #43
	Properties:
		application.process.binary = "/usr/bin/vlc"
	Volume: mono: 65536 / 100% / 0.00 dB
`

func TestParseSinkInputs(t *testing.T) {
	got := parseSinkInputs(sinkInputsSample)
	if len(got) != 3 {
		t.Fatalf("got=%+v", got)
	}
	if got[0].Index != 41 || got[0].Proc != "firefox" || got[0].Volume != 80 {
		t.Errorf("0=%+v", got[0])
	}
	if got[1].Proc != "spotify player" || got[1].Volume != 20 {
		t.Errorf("1=%+v", got[1])
	}
	if got[2].Proc != "vlc" || got[2].Volume != 100 {
		t.Errorf("2=%+v", got[2])
	}
}

func TestParseSinkInputsBounded(t *testing.T) {
	big := strings.Repeat("Sink Input #1\n\tVolume: mono: 1 / 10% / 0 dB\n", maxSessions*3)
	if n := len(parseSinkInputs(big)); n > maxSessions {
		t.Fatalf("sem limite: %d", n)
	}
}

func TestWpctlVolumeMuteArgv(t *testing.T) {
	f := &fakeOut{outs: map[string]string{
		"wpctl get-volume @DEFAULT_AUDIO_SINK@": "Volume: 0.40 [MUTED]\n",
	}}
	a := linuxAudio("wpctl pactl", f)
	v, err := a.Volume()
	if err != nil || v != 40 {
		t.Fatalf("v=%v err=%v", v, err)
	}
	if m, _ := a.Muted(); !m {
		t.Error("deveria estar mudo")
	}
	_ = a.SetVolume(72.4)
	_ = a.SetMuted(false)
	want := []string{"wpctl get-volume @DEFAULT_AUDIO_SINK@", "wpctl get-volume @DEFAULT_AUDIO_SINK@",
		"wpctl set-volume @DEFAULT_AUDIO_SINK@ 72%", "wpctl set-mute @DEFAULT_AUDIO_SINK@ 0"}
	if strings.Join(f.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls=%q", f.calls)
	}
}

func TestPactlFallbackWhenNoWpctl(t *testing.T) {
	f := &fakeOut{outs: map[string]string{
		"pactl get-sink-volume @DEFAULT_SINK@": "Volume: front-left: 32768 /  50% / -18.06 dB,   front-right: 32768 /  50% / -18.06 dB\n",
		"pactl get-sink-mute @DEFAULT_SINK@":   "Mute: yes\n",
	}}
	a := linuxAudio("pactl", f)
	if v, err := a.Volume(); err != nil || v != 50 {
		t.Fatalf("v=%v err=%v", v, err)
	}
	if m, err := a.Muted(); err != nil || !m {
		t.Fatalf("m=%v err=%v", m, err)
	}
	_ = a.SetVolume(150)
	_ = a.SetMuted(true)
	if f.calls[2] != "pactl set-sink-volume @DEFAULT_SINK@ 100%" || f.calls[3] != "pactl set-sink-mute @DEFAULT_SINK@ 1" {
		t.Fatalf("calls=%q", f.calls)
	}
}

func TestLinuxAudioUnavailableWithoutTools(t *testing.T) {
	a := linuxAudio("", &fakeOut{})
	if a.Available() {
		t.Fatal("sem wpctl/pactl deveria ser indisponível")
	}
	if _, err := a.Volume(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
	if _, err := a.Sessions(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
}

func TestLinuxSessionVolumeByProc(t *testing.T) {
	f := &fakeOut{outs: map[string]string{"pactl list sink-inputs": sinkInputsSample}}
	a := linuxAudio("wpctl pactl", f)
	ss, err := a.Sessions()
	if err != nil || len(ss) != 3 {
		t.Fatalf("ss=%v err=%v", ss, err)
	}
	if err := a.SetSessionVolume("firefox", 30); err != nil {
		t.Fatal(err)
	}
	if got := f.calls[len(f.calls)-1]; got != "pactl set-sink-input-volume 41 30%" {
		t.Fatalf("call=%q", got)
	}
	if err := a.SetSessionVolume("nada", 30); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
}

func TestLimitedBufferStopsOutput(t *testing.T) {
	b := &limitedBuffer{max: 4}
	if _, err := b.Write([]byte("abcdef")); err == nil {
		t.Fatal("deveria estourar o limite")
	}
}

func TestOSOutputForcesCLocale(t *testing.T) {
	out, err := osOutput{}.Output(context.Background(), []string{"env"})
	if err != nil {
		t.Skip("env indisponível:", err)
	}
	if !strings.Contains(string(out), "LC_ALL=C\n") || !strings.Contains(string(out), "LANG=C\n") {
		t.Fatalf("env sem locale C: %q", out)
	}
}

func TestSinkInputNegativeIndexRejected(t *testing.T) {
	if got := parseSinkInputs("Sink Input #-5\n\tVolume: mono: 1 / 10% / 0 dB\n"); len(got) != 0 {
		t.Fatalf("got=%+v", got)
	}
}

func TestOversizedOutputKillsChild(t *testing.T) {
	start := time.Now()
	_, err := osOutput{}.Output(context.Background(), []string{"yes"})
	if err == nil || time.Since(start) > audioCmdTimeout-500*time.Millisecond {
		t.Fatalf("deveria falhar rápido: err=%v em %v", err, time.Since(start))
	}
}
