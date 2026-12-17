package main

import (
	"slices"
	"testing"
)

func TestDoubleClickOnWindowsRuns(t *testing.T) {
	if got := defaultArgs(nil, "windows"); !slices.Equal(got, []string{"run"}) {
		t.Fatalf("windows = %v", got)
	}
	if got := defaultArgs(nil, "linux"); len(got) != 0 {
		t.Fatalf("linux = %v", got)
	}
	if got := defaultArgs([]string{"status"}, "windows"); !slices.Equal(got, []string{"status"}) {
		t.Fatalf("com argumento = %v", got)
	}
}
