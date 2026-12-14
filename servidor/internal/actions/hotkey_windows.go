package actions

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const keyEventExtended = 0x0001

// extendedVK: teclas que o Windows trata como estendidas (setas, edição).
var extendedVK = map[uint16]bool{
	0x21: true, 0x22: true, 0x23: true, 0x24: true, 0x25: true, 0x26: true, 0x27: true, 0x28: true, 0x2D: true, 0x2E: true, 0x5B: true,
}

// SendInputHotkey injeta atalhos com SendInput.
type SendInputHotkey struct{}

// NewSystemHotkey devolve o backend de atalhos do SO.
func NewSystemHotkey() HotkeyBackend { return SendInputHotkey{} }

// Available: SendInput sempre existe.
func (SendInputHotkey) Available() bool { return true }

// Press aperta modificadores e tecla e solta em ordem inversa, num único SendInput.
func (SendInputHotkey) Press(c Combo) error {
	vks := make([]uint16, 0, len(c.Mods)+1)
	for _, m := range c.Mods {
		vks = append(vks, modTable[m].VK)
	}
	vks = append(vks, keyTable[c.Key].VK)
	in := hotkeyInputs(vks)
	n, _, err := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		releaseAll(vks)
		if err == nil || err == windows.ERROR_SUCCESS {
			return ErrUnavailable
		}
		return err
	}
	return nil
}

func hotkeyInputs(vks []uint16) []winInput {
	in := make([]winInput, 0, 2*len(vks))
	for _, vk := range vks {
		in = append(in, winInput{Type: inputKeyboard, Ki: keybdInput{Vk: vk, Flags: extFlag(vk)}})
	}
	for i := len(vks) - 1; i >= 0; i-- {
		in = append(in, winInput{Type: inputKeyboard, Ki: keybdInput{Vk: vks[i], Flags: extFlag(vks[i]) | keyEventKeyUp}})
	}
	return in
}

func extFlag(vk uint16) uint32 {
	if extendedVK[vk] {
		return keyEventExtended
	}
	return 0
}

// releaseAll solta todas as teclas (falha parcial do SendInput não pode deixar modificador preso).
func releaseAll(vks []uint16) {
	in := make([]winInput, 0, len(vks))
	for i := len(vks) - 1; i >= 0; i-- {
		in = append(in, winInput{Type: inputKeyboard, Ki: keybdInput{Vk: vks[i], Flags: extFlag(vks[i]) | keyEventKeyUp}})
	}
	procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}
