package actions

import (
	"errors"
	"testing"
)

func TestCreateRejectsInvalidURL(t *testing.T) {
	r := newRig(t, baseCat())
	for _, u := range []string{"", "file:///etc/passwd", "javascript:alert(1)", "ftp://x.com", " https://a.com", "https://"} {
		_, _, err := r.svc.Create("d1", KindURL, map[string]string{paramURL: u})
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("url %q: err=%v", u, err)
		}
	}
	if _, pending, err := r.svc.Create("d1", KindURL, map[string]string{paramURL: "https://example.com/?a=1&b=2"}); err != nil || !pending {
		t.Fatalf("url válida: pending=%v err=%v", pending, err)
	}
}

func TestCreateRejectsMalformedExecCmd(t *testing.T) {
	r := newRig(t, baseCat())
	r.svc.Approvals().SetAllowFree(true)
	for _, c := range []string{"", "notepad.exe", "rm -rf /", `[]`, `[""]`, `{"a":1}`, `["a\u0000b"]`} {
		_, _, err := r.svc.Create("d1", KindExec, map[string]string{paramCmd: c})
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("cmd %q: err=%v", c, err)
		}
	}
	if _, pending, err := r.svc.Create("d1", KindExec, map[string]string{paramCmd: `["/bin/echo","a b"]`}); err != nil || !pending {
		t.Fatalf("cmd válido: pending=%v err=%v", pending, err)
	}
}

func TestCreateRejectsInvalidHotkey(t *testing.T) {
	r := newRig(t, baseCat())
	for _, k := range []string{"", "ctrl+", "f25", "ctrl+a;b", "ctrl + a", "a+b", "ctrl+ctrl+a"} {
		_, _, err := r.svc.Create("d1", KindHotkey, map[string]string{paramKeys: k})
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("keys %q: err=%v", k, err)
		}
	}
	if _, pending, err := r.svc.Create("d1", KindHotkey, map[string]string{paramKeys: "ctrl+shift+m"}); err != nil || !pending {
		t.Fatalf("hotkey válido: pending=%v err=%v", pending, err)
	}
}
