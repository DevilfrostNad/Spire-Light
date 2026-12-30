package main

import (
	"slices"
	"testing"
)

// Simulate a missing final wake-up followed by redundant or nested messages.
// No desktop or real KJK installation is needed.
func TestWorkerWakeups(t *testing.T) {
	old := current
	defer func() { current = old }()
	for _, wake := range []uintptr{wmTimer, wmEvent} {
		h := newHub(session{}, true)
		current = h.ui
		h.busy = true
		var calls []int
		h.queue <- func() { calls = append(calls, 1) }
		h.queue <- func() {
			calls = append(calls, 2)
			dispatch(h.hwnd, wmEvent, 0, 0)
		}
		h.queue <- func() { calls = append(calls, 3); h.busy = false }
		dispatch(h.hwnd, wmTimer, workTimer+1, 0)
		if len(calls) != 0 {
			t.Fatal("unrelated timer drained work")
		}
		dispatch(h.hwnd, wake, workTimer, 0)
		if h.busy || !slices.Equal(calls, []int{1, 2, 3}) {
			t.Fatalf("wake %d: %v", wake, calls)
		}
		dispatch(h.hwnd, wmEvent, 0, 0)
		dispatch(h.hwnd, wmTimer, workTimer, 0)
		if len(calls) != 3 {
			t.Fatal("duplicate completion")
		}
	}
	current = newUI()
	dispatch(current.hwnd, wmEvent, 0, 0)
}
