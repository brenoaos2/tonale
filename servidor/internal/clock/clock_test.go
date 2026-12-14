package clock

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func recv(c <-chan time.Time) (time.Time, bool) {
	select {
	case v := <-c:
		return v, true
	default:
		return time.Time{}, false
	}
}

func TestFakeNowAndAdvance(t *testing.T) {
	f := NewFake(t0)
	f.Advance(3 * time.Second)
	if got := f.Now(); !got.Equal(t0.Add(3 * time.Second)) {
		t.Fatalf("Now = %v", got)
	}
}

func TestFakeAfterFiresOnlyWhenDue(t *testing.T) {
	f := NewFake(t0)
	ch := f.After(5 * time.Second)
	f.Advance(4 * time.Second)
	if _, ok := recv(ch); ok {
		t.Fatal("disparou cedo")
	}
	f.Advance(time.Second)
	if v, ok := recv(ch); !ok || !v.Equal(t0.Add(5*time.Second)) {
		t.Fatalf("não disparou no prazo: %v %v", v, ok)
	}
}

func TestFakeTickerTicksAndStops(t *testing.T) {
	f := NewFake(t0)
	tk := f.NewTicker(time.Second)
	f.Advance(time.Second)
	if _, ok := recv(tk.C()); !ok {
		t.Fatal("sem tick 1")
	}
	f.Advance(time.Second)
	if _, ok := recv(tk.C()); !ok {
		t.Fatal("sem tick 2")
	}
	tk.Stop()
	f.Advance(5 * time.Second)
	if _, ok := recv(tk.C()); ok {
		t.Fatal("tick após Stop")
	}
}

func TestFakeAfterZeroFiresImmediately(t *testing.T) {
	f := NewFake(t0)
	if _, ok := recv(f.After(0)); !ok {
		t.Fatal("After(0) deve disparar já")
	}
}

func TestRealClockSatisfiesInterface(t *testing.T) {
	var c Clock = Real{}
	if c.Now().IsZero() {
		t.Fatal("Now zero")
	}
	tk := c.NewTicker(time.Millisecond)
	defer tk.Stop()
	<-tk.C()
	<-c.After(time.Millisecond)
}
