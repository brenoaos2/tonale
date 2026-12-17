package actions

import (
	"encoding/binary"
	"slices"
	"testing"
	"unicode/utf16"
)

// Atalho como o do Gerenciador de Tarefas: sem LinkInfo, só o bloco com %windir%.
func envLnk(target string) []byte {
	head := make([]byte, lnkHeaderSize)
	binary.LittleEndian.PutUint32(head, lnkHeaderSize)
	binary.LittleEndian.PutUint32(head[0x14:], lnkFlagUnicode|lnkFlagExpand|lnkFlagIcon)
	icon := []byte{1, 0, 'x', 0}
	block := make([]byte, lnkEnvBlockSize)
	binary.LittleEndian.PutUint32(block, lnkEnvBlockSize)
	binary.LittleEndian.PutUint32(block[4:], lnkEnvBlock)
	for i, c := range utf16.Encode([]rune(target)) {
		binary.LittleEndian.PutUint16(block[268+2*i:], c)
	}
	return slices.Concat(head, icon, block, []byte{0, 0, 0, 0})
}

func TestLnkWithEnvironmentTarget(t *testing.T) {
	t.Setenv("windir", `C:\Windows`)
	argv, err := lnkToArgv(envLnk(`%windir%\system32\Taskmgr.exe`))
	if err != nil || !slices.Equal(argv, []string{`C:\Windows\system32\Taskmgr.exe`}) {
		t.Fatal(argv, err)
	}
	for _, bad := range []string{`%naoexiste%\a.exe`, `%windir\a.exe`, `%windir%\system32\services.msc`} {
		if _, err := lnkToArgv(envLnk(bad)); err == nil {
			t.Fatal("deveria recusar", bad)
		}
	}
}
