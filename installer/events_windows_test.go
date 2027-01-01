package main

import (
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"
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

// Version checks leave the window interactive. Simulate a dropped wake-up
// both on its own and immediately after a foreground operation finishes.
func TestLookupWakeup(t *testing.T) {
	old := current
	defer func() { current = old }()
	for _, overlap := range []bool{false, true} {
		h := newHub(session{}, true)
		current = h.ui
		h.setChecking(true)
		if overlap {
			h.receiving(true)
			h.receiving(false)
		}
		calls := 0
		h.queue <- func() {
			calls++
			h.setChecking(false)
		}
		dispatch(h.hwnd, wmTimer, workTimer+1, 0)
		if calls != 0 || h.busy {
			t.Fatal("lookup must leave the launcher interactive")
		}
		dispatch(h.hwnd, wmTimer, workTimer, 0)
		if h.checking || calls != 1 {
			t.Fatalf("missed result after foreground overlap %t", overlap)
		}
		dispatch(h.hwnd, wmEvent, 0, 0)
		if calls != 1 {
			t.Fatal("duplicate completion")
		}
	}
}

// Exercise the real 250 ms timer without opening a desktop window or
// contacting the network. The producer deliberately omits PostMessage.
func TestLookupWindowTimer(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old := current
	defer func() { current = old }()
	h := newHub(session{}, true)
	current = h.ui
	class := utf("STATIC")
	const messageOnly = ^uintptr(2) // HWND_MESSAGE
	hwnd, _, err := createWin.Call(0, uintptr(unsafe.Pointer(class)), 0, 0,
		0, 0, 0, 0, messageOnly, 0, 0, 0)
	runtime.KeepAlive(class)
	if hwnd == 0 {
		t.Skipf("message-only window unavailable: %v", err)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	h.hwnd = hwnd
	peek := user32.NewProc("PeekMessageW")
	wait := func() {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			var m message
			got, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), hwnd, wmTimer, wmTimer, 1)
			if got != 0 && m.window == hwnd && m.id == wmTimer && m.wp == workTimer {
				dispatch(hwnd, uintptr(m.id), m.wp, m.lp)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("no timer for a pending result")
	}
	calls := 0
	h.setChecking(true)
	h.receiving(true)
	h.receiving(false)
	h.queue <- func() {
		calls++
		h.setChecking(false)
	}
	wait()
	if h.waitingForResult() || h.busy || calls != 1 {
		t.Fatalf("check outlived job: %d completions", calls)
	}

	h.setChecking(true)
	h.receiving(true)
	h.setChecking(false)
	h.queue <- func() {
		calls++
		h.receiving(false)
	}
	wait()
	if h.waitingForResult() || h.busy || calls != 2 {
		t.Fatalf("job outlived check: %d completions", calls)
	}
	if killed, _, _ := user32.NewProc("KillTimer").Call(hwnd, workTimer); killed != 0 {
		t.Fatal("idle window retained its work timer")
	}
}
