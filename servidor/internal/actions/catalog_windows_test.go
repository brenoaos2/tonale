package actions

import "testing"

// Chamar o fechar muitas vezes não pode criar callbacks novos (limite do runtime ~2000).
func TestCloseWindowsReusesSingleCallback(t *testing.T) {
	var made int
	onCallbackCreated = func() { made++ }
	defer func() { onCallbackCreated = nil }()
	for i := 0; i < 5000; i++ {
		_ = closeWindowsOf(0xFFFFFFF0)
	}
	if n := made; n != 1 {
		t.Fatalf("callbacks = %d", n)
	}
}
