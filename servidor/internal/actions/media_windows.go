package actions

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	vkMediaNext      = 0xB0
	vkMediaPrev      = 0xB1
	vkMediaPlayPause = 0xB3
	inputKeyboard    = 1
	keyEventKeyUp    = 0x0002
)

var winMediaKeys = map[MediaCmd]uint16{
	MediaPlayPause: vkMediaPlayPause,
	MediaNext:      vkMediaNext,
	MediaPrev:      vkMediaPrev,
}

// keybdInput espelha KEYBDINPUT; o preenchimento final iguala o tamanho do MOUSEINPUT (a união do INPUT).
type keybdInput struct {
	Vk        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
	_         [8]byte
}

type winInput struct {
	Type uint32
	Ki   keybdInput
}

var procSendInput = windows.NewLazySystemDLL("user32.dll").NewProc("SendInput")

// SendInputMedia injeta teclas de mídia com SendInput.
type SendInputMedia struct{}

// NewSystemMedia devolve o backend de mídia do SO.
func NewSystemMedia() MediaBackend { return SendInputMedia{} }

// Available: as teclas de mídia sempre podem ser enviadas.
func (SendInputMedia) Available() bool { return true }

// Send aperta e solta a tecla de mídia.
func (SendInputMedia) Send(cmd MediaCmd) error {
	vk, ok := winMediaKeys[cmd]
	if !ok {
		return ErrInvalid
	}
	in := [2]winInput{
		{Type: inputKeyboard, Ki: keybdInput{Vk: vk}},
		{Type: inputKeyboard, Ki: keybdInput{Vk: vk, Flags: keyEventKeyUp}},
	}
	n, _, err := procSendInput.Call(2, uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if n != 2 {
		return err
	}
	return nil
}
