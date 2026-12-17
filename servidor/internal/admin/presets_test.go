package admin

import "testing"

func TestExecPresetKeepsOneArgumentPerLine(t *testing.T) {
	got := presetValue("exec", "C:\\Program Files\\a.exe\r\n\n --x y \n")
	want := `["C:\\Program Files\\a.exe","--x y"]`
	if got != want {
		t.Fatalf("got %s", got)
	}
	if presetValue("hotkey", " ctrl+c ") != "ctrl+c" {
		t.Fatal("tecla")
	}
}
