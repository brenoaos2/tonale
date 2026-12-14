// Package autostart registra o painel-pc para iniciar no login (sem admin) e
// traz a bandeja do Windows. A geração de unit e comando é pura e testável em
// qualquer SO.
package autostart

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
)

const (
	// UnitName é o nome da unit systemd --user.
	UnitName = "painel-pc.service"
	// RunKeyPath é a chave de autostart por usuário do Windows (HKCU, sem admin).
	RunKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	// RunValueName é o nome do valor em RunKeyPath.
	RunValueName = "PainelPC"

	icoSize = 32
)

// ExitAlreadyRunning é o código de saída de `run` quando já há outra instância:
// a unit não reinicia nem trata como falha.
const ExitAlreadyRunning = 75

const exitAlready = "75"

// SessionEnvVars são as variáveis de sessão gráfica que o install importa para o manager.
var SessionEnvVars = []string{"DISPLAY", "XAUTHORITY", "WAYLAND_DISPLAY", "XDG_SESSION_TYPE", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS"}

// systemdQuote põe o argumento entre aspas no formato do systemd (escapa \, " e %).
func systemdQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%")
	return `"` + r.Replace(s) + `"`
}

// RenderSystemdUnit devolve a unit systemd --user que roda `exe run` na sessão gráfica.
func RenderSystemdUnit(exe string) string {
	var b strings.Builder
	b.WriteString("[Unit]\n")
	b.WriteString("Description=painel-pc: painel de mesa do computador\n")
	b.WriteString("After=graphical-session.target\n")
	b.WriteString("PartOf=graphical-session.target\n\n")
	b.WriteString("[Service]\n")
	b.WriteString("Type=simple\n")
	b.WriteString("ExecStart=" + systemdQuote(exe) + " run\n")
	b.WriteString("Restart=on-failure\n")
	b.WriteString("RestartPreventExitStatus=" + exitAlready + "\nSuccessExitStatus=" + exitAlready + "\n")
	b.WriteString("RestartSec=5\n\n")
	b.WriteString("[Install]\n")
	b.WriteString("WantedBy=graphical-session.target\n")
	return b.String()
}

// RenderRunKeyCommand devolve o comando gravado em HKCU\...\Run (caminho entre aspas).
func RenderRunKeyCommand(exe string) string {
	return `"` + exe + `" run`
}

// BuildICO gera um .ico 32x32 (PNG embutido) para a bandeja, sem arquivo externo.
func BuildICO() ([]byte, error) {
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, iconImage()); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	hdr := []any{
		uint16(0), uint16(1), uint16(1), // reservado, tipo ICO, 1 imagem
		uint8(icoSize), uint8(icoSize), uint8(0), uint8(0), // largura, altura, cores, reservado
		uint16(1), uint16(32), // planos, bits por pixel
		uint32(pngBuf.Len()), uint32(22), // tamanho e deslocamento do PNG
	}
	for _, v := range hdr {
		if err := binary.Write(&out, binary.LittleEndian, v); err != nil {
			return nil, err
		}
	}
	out.Write(pngBuf.Bytes())
	return out.Bytes(), nil
}

// iconImage desenha a marca do Tonale: a montanha do passo como gráfico.
func iconImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, icoSize, icoSize))
	bg, line := color.RGBA{0x0f, 0x17, 0x2a, 0xff}, color.RGBA{0x22, 0xd3, 0xee, 0xff}
	peak := color.RGBA{0xf8, 0xfa, 0xfc, 0xff}
	for y := 0; y < icoSize; y++ {
		for x := 0; x < icoSize; x++ {
			img.Set(x, y, pixel(float64(x)+0.5, float64(y)+0.5, bg, line, peak))
		}
	}
	return img
}

// markPoints é o traço da marca numa caixa de 108 unidades.
var markPoints = [][2]float64{{14, 74}, {34, 52}, {46, 62}, {66, 32}, {80, 54}, {94, 44}}

func pixel(px, py float64, bg, line, peak color.RGBA) color.RGBA {
	const scale = 108.0 / icoSize
	x, y := px*scale, py*scale
	if math.Hypot(x-66, y-32) <= 9 {
		return peak
	}
	for i := 1; i < len(markPoints); i++ {
		if segmentDistance(x, y, markPoints[i-1], markPoints[i]) <= 5 {
			return line
		}
	}
	return bg
}

func segmentDistance(x, y float64, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := max(0, min(1, ((x-a[0])*dx+(y-a[1])*dy)/(dx*dx+dy*dy)))
	return math.Hypot(x-a[0]-t*dx, y-a[1]-t*dy)
}
