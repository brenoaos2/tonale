package actions

import "strings"

// NewSystemMic devolve o backend de microfone do SO (pactl).
func NewSystemMic() MicBackend {
	a, _ := NewSystemAudio().(*LinuxAudio)
	return a
}

const defaultSource = "@DEFAULT_SOURCE@"

// Mics lista as fontes de captura, sem os monitores de saída.
func (a *LinuxAudio) Mics() ([]Mic, error) {
	list, err := a.run("pactl", "list", "short", "sources")
	if err != nil {
		return nil, ErrUnavailable
	}
	def, _ := a.run("pactl", "get-default-source")
	var out []Mic
	for _, line := range strings.Split(list, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 2 || strings.HasSuffix(f[1], ".monitor") {
			continue
		}
		out = append(out, Mic{ID: f[1], Name: f[1], Default: f[1] == strings.TrimSpace(def)})
	}
	return out, nil
}

// SetDefaultMic troca a fonte padrão.
func (a *LinuxAudio) SetDefaultMic(id string) error {
	_, err := a.run("pactl", "set-default-source", id)
	return err
}

// MicMuted informa se a fonte padrão está muda.
func (a *LinuxAudio) MicMuted() (bool, error) {
	s, err := a.run("pactl", "get-source-mute", defaultSource)
	if err != nil {
		return false, ErrUnavailable
	}
	return strings.Contains(s, "yes"), nil
}

// SetMicMuted muda ou desmuda a fonte padrão.
func (a *LinuxAudio) SetMicMuted(m bool) error {
	v := "0"
	if m {
		v = "1"
	}
	_, err := a.run("pactl", "set-source-mute", defaultSource, v)
	return err
}
