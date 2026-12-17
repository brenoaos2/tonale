package transport

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestAnnouncementIsRedoneWhenIPChanges(t *testing.T) {
	var registered, stopped int
	ip := "192.168.1.10"
	fail := false
	a := &announcement{
		addrs: func() string { return ip },
		register: func() (func(), error) {
			if fail {
				return nil, errors.New("sem rede")
			}
			registered++
			return func() { stopped++ }, nil
		},
	}
	a.refresh()
	a.refresh()
	if registered != 1 || stopped != 0 {
		t.Fatalf("mesmo IP: %d/%d", registered, stopped)
	}
	ip, fail = "192.168.1.42", true
	a.refresh()
	fail = false
	a.refresh()
	if registered != 2 || stopped != 1 {
		t.Fatalf("IP novo: %d/%d", registered, stopped)
	}
}

func TestKeepAnnouncedStops(t *testing.T) {
	var stopped atomic.Int32
	stop := keepAnnounced(func() (func(), error) { return func() { stopped.Add(1) }, nil },
		func() string { return "x" }, time.Millisecond)
	stop()
	stop()
	if stopped.Load() != 1 {
		t.Fatalf("stopped = %d", stopped.Load())
	}
}
