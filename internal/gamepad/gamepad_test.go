package gamepad

import (
	"sync"
	"testing"
	"time"
)

type fakeSource struct {
	mu      sync.Mutex
	pad     uint32
	focused bool
	kb      *fakeKeyboard
}

func (f *fakeSource) Controller() (uint32, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pad, true
}

func (f *fakeSource) DesktopFocused() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.focused
}

func (f *fakeSource) Keyboard() Keyboard { return f.kb }

func (f *fakeSource) set(update func(*fakeSource)) {
	f.mu.Lock()
	update(f)
	f.mu.Unlock()
}

type fakeKeyboard struct {
	mu      sync.Mutex
	running bool
	grab    bool
	keys    uint32
	presses int
}

func (k *fakeKeyboard) Start(chan<- struct{}) { k.mu.Lock(); k.running = true; k.mu.Unlock() }
func (k *fakeKeyboard) Stop()                 { k.mu.Lock(); k.running = false; k.mu.Unlock() }
func (k *fakeKeyboard) SetGrab(on bool)       { k.mu.Lock(); k.grab = on; k.mu.Unlock() }
func (k *fakeKeyboard) Keys() uint32 {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.grab {
		return 0
	}
	return k.keys
}
func (k *fakeKeyboard) PausePresses() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	n := k.presses
	k.presses = 0
	return n
}
func (k *fakeKeyboard) press() { k.mu.Lock(); k.presses++; k.mu.Unlock() }
func (k *fakeKeyboard) isRunning() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.running
}

func newTestHub() (*Hub, *fakeSource) {
	src := &fakeSource{kb: &fakeKeyboard{}}
	return NewHub(src), src
}

func next(t *testing.T, ch <-chan Snapshot, want func(Snapshot) bool) Snapshot {
	t.Helper()
	timeout := time.After(time.Second)
	for {
		select {
		case s := <-ch:
			if want(s) {
				return s
			}
		case <-timeout:
			t.Fatal("timed out waiting for snapshot")
		}
	}
}

func TestInputOnlyReachesTheGameWhileCaptured(t *testing.T) {
	hub, src := newTestHub()
	ch, cancel := hub.Subscribe()
	defer cancel()
	src.set(func(s *fakeSource) { s.pad = 1 << ButtonA; s.kb.keys = 1 << ButtonStart; s.focused = true })
	s := next(t, ch, func(s Snapshot) bool { return s.Connected })
	if s.Buttons != 0 || s.Captured {
		t.Fatalf("input leaked without play mode: %+v", s)
	}
	hub.SetPlayMode(true, CaptureDesktop)
	next(t, ch, func(s Snapshot) bool { return s.Captured && s.Buttons == 1<<ButtonA|1<<ButtonStart })
	if !src.kb.isRunning() {
		t.Fatal("keyboard should listen in play mode")
	}
	hub.SetPlayMode(false, CaptureDesktop)
	next(t, ch, func(s Snapshot) bool { return !s.Captured && s.Buttons == 0 })
	time.Sleep(20 * time.Millisecond)
	if src.kb.isRunning() {
		t.Fatal("keyboard should stop when play mode ends")
	}
}

func TestDesktopModeFollowsFocusAndPauseKey(t *testing.T) {
	hub, src := newTestHub()
	ch, cancel := hub.Subscribe()
	defer cancel()
	src.set(func(s *fakeSource) { s.focused = true })
	hub.SetPlayMode(true, CaptureDesktop)
	next(t, ch, func(s Snapshot) bool { return s.Captured })
	src.set(func(s *fakeSource) { s.focused = false })
	next(t, ch, func(s Snapshot) bool { return !s.Captured })
	src.kb.press() // Pause plays from another window
	next(t, ch, func(s Snapshot) bool { return s.Captured })
	src.kb.press()
	next(t, ch, func(s Snapshot) bool { return !s.Captured })
	src.set(func(s *fakeSource) { s.focused = true })
	next(t, ch, func(s Snapshot) bool { return s.Captured })
}

func TestDesktopModeStartsPausedWhenAnotherWindowHasFocus(t *testing.T) {
	hub, src := newTestHub()
	ch, cancel := hub.Subscribe()
	defer cancel()
	hub.SetPlayMode(true, CaptureAlways)
	next(t, ch, func(s Snapshot) bool { return s.Captured })
	hub.SetPlayMode(true, CaptureDesktop)
	next(t, ch, func(s Snapshot) bool { return s.PlayMode && !s.Captured })
	src.set(func(s *fakeSource) { s.focused = true })
	next(t, ch, func(s Snapshot) bool { return s.Captured })
}

func TestKeyModeWaitsForPause(t *testing.T) {
	hub, src := newTestHub()
	ch, cancel := hub.Subscribe()
	defer cancel()
	src.set(func(s *fakeSource) { s.focused = true })
	hub.SetPlayMode(true, CaptureKey)
	next(t, ch, func(s Snapshot) bool { return s.PlayMode && !s.Captured })
	src.kb.press()
	next(t, ch, func(s Snapshot) bool { return s.Captured })
}

func TestAlwaysModeIgnoresFocusAndPause(t *testing.T) {
	hub, src := newTestHub()
	ch, cancel := hub.Subscribe()
	defer cancel()
	hub.SetPlayMode(true, CaptureAlways)
	next(t, ch, func(s Snapshot) bool { return s.Captured })
	src.kb.press()
	select {
	case s := <-ch:
		if !s.Captured {
			t.Fatal("Pause must not release capture in always mode")
		}
	case <-time.After(50 * time.Millisecond):
	}
}

func TestPlayModeResetsWhenLastListenerLeaves(t *testing.T) {
	hub, src := newTestHub()
	if hub.SetPlayMode(true, CaptureDesktop).PlayMode {
		t.Fatal("play mode must not turn on with no listener")
	}
	_, cancel := hub.Subscribe()
	hub.SetPlayMode(true, CaptureDesktop)
	if !hub.PlayMode() {
		t.Fatal("play mode should be on with a listener")
	}
	cancel()
	time.Sleep(20 * time.Millisecond)
	if hub.PlayMode() || src.kb.isRunning() {
		t.Fatal("play mode and the keyboard should reset when the last listener leaves")
	}
}

func TestKeyStateTracksOnlyGameKeysWhileGrabbing(t *testing.T) {
	var k keyState
	if changed := k.handle(0x58, true, false); changed || k.held.Load() != 0 {
		t.Fatal("X is not the game's when not grabbing")
	}
	k.setGrab(true)
	if changed := k.handle(0x58, true, false); !changed || k.held.Load() != 1<<ButtonA {
		t.Fatal("X should be held for the game while grabbing")
	}
	if changed := k.handle(0x58, true, false); changed {
		t.Fatal("auto-repeat is not a change")
	}
	if changed := k.handle(0x51, true, false); changed {
		t.Fatal("Q is not a game key")
	}
	k.handle(0x58, false, false)
	if k.held.Load() != 0 {
		t.Fatal("key up should release")
	}
	k.handle(vkPause, true, false)
	k.handle(vkPause, true, false) // auto-repeat
	k.handle(vkPause, false, false)
	if k.presses.Load() != 1 {
		t.Fatalf("pause presses = %d, want 1", k.presses.Load())
	}
	k.handle(0x26, true, false)
	k.setGrab(false)
	if k.held.Load() != 0 {
		t.Fatal("releasing the grab should drop held keys")
	}
}

func TestShortcutsWithModifiersNeverReachTheGame(t *testing.T) {
	var k keyState
	k.setGrab(true)
	// Ctrl+C on the desktop: C is a game key, but this is a shortcut.
	if k.handle(0x43, true, true); k.held.Load() != 0 {
		t.Fatal("Ctrl+C must not reach the game")
	}
	if k.handle(0x43, true, false); k.held.Load() != 0 {
		t.Fatal("repeats of a key pressed with a modifier stay with the system")
	}
	if changed := k.handle(0x43, false, false); changed {
		t.Fatal("its release is not the game's either")
	}
	if k.handle(0x43, true, false); k.held.Load() != 1<<ButtonY {
		t.Fatal("after release, C is the game's again")
	}
	k.handle(0x43, false, false)
	// A game key held before the modifier stays held until released.
	k.handle(0x27, true, false)
	if k.handle(0x27, true, true); k.held.Load() != 1<<ButtonRight {
		t.Fatal("a held key stays held when a modifier goes down")
	}
	if changed := k.handle(0x27, false, true); !changed || k.held.Load() != 0 {
		t.Fatal("its release clears it")
	}
	if changed := k.handle(0x28, false, false); changed {
		t.Fatal("a stray key-up changes nothing")
	}
	// Win+Pause is the system's; plain Pause is ours.
	if k.handle(vkPause, true, true); k.presses.Load() != 0 {
		t.Fatal("Win+Pause must not toggle the game")
	}
}

func TestRawKeysTrackModifiersBySide(t *testing.T) {
	var k keyState
	k.setGrab(true)
	const lCtrl, rCtrl = 0x1D, 0x1D
	k.rawKey(0x11, lCtrl, false, true, true) // left Ctrl down
	k.rawKey(0x11, rCtrl, true, true, true)  // right Ctrl down
	k.rawKey(0x11, rCtrl, true, false, true) // right Ctrl up; left still down
	if k.rawKey(0x58, 0x2D, false, true, true); k.held.Load() != 0 {
		t.Fatal("left Ctrl is still down, so Ctrl+X is a shortcut")
	}
	k.rawKey(0x58, 0x2D, false, false, true)
	k.rawKey(0x11, lCtrl, false, false, true)
	if k.rawKey(0x58, 0x2D, false, true, true); k.held.Load() != 1<<ButtonA {
		t.Fatal("with no modifier down, X is the game's")
	}
	k.rawKey(0x10, 0x36, false, true, true)  // right Shift
	k.rawKey(0x10, 0x2A, false, false, true) // left Shift up: right is still down
	if k.mods.Load() != modRShift {
		t.Fatalf("mods = %b, want right Shift only", k.mods.Load())
	}
}

func TestRawPauseIsCountedOnlyWithoutItsHotkey(t *testing.T) {
	var k keyState
	k.rawKey(vkPause, 0x45, false, true, false)
	k.rawKey(vkPause, 0x45, false, false, false)
	if k.presses.Load() != 0 {
		t.Fatal("the Pause hotkey counts presses; raw input must not count them again")
	}
	k.rawKey(vkPause, 0x45, false, true, true)
	k.pressPause()
	if k.presses.Load() != 2 {
		t.Fatalf("presses = %d, want 2", k.presses.Load())
	}
	k.reset()
	if k.presses.Load() != 0 || k.mods.Load() != 0 || k.grab.Load() {
		t.Fatal("reset should forget everything")
	}
}

// A reconnect must not start a replacement keyboard before the old one has
// finished shutting down.
type slowStopKeyboard struct {
	fakeKeyboard
	stopping chan struct{}
	release  chan struct{}
	starts   chan struct{}
}

func (k *slowStopKeyboard) Start(events chan<- struct{}) {
	k.fakeKeyboard.Start(events)
	k.starts <- struct{}{}
}
func (k *slowStopKeyboard) Stop() { close(k.stopping); <-k.release; k.fakeKeyboard.Stop() }

type reconnectSource struct{ kb *slowStopKeyboard }

func (s *reconnectSource) Controller() (uint32, bool) { return 0, false }
func (s *reconnectSource) DesktopFocused() bool       { return true }
func (s *reconnectSource) Keyboard() Keyboard         { return s.kb }
func TestReconnectWaitsForOldKeyboardShutdown(t *testing.T) {
	kb := &slowStopKeyboard{stopping: make(chan struct{}), release: make(chan struct{}), starts: make(chan struct{}, 2)}
	hub := NewHub(&reconnectSource{kb: kb})
	_, cancel := hub.Subscribe()
	hub.SetPlayMode(true, CaptureDesktop)
	select {
	case <-kb.starts:
	case <-time.After(time.Second):
		t.Fatal("first keyboard did not start")
	}
	cancel()
	select {
	case <-kb.stopping:
	case <-time.After(time.Second):
		t.Fatal("first keyboard did not stop")
	}
	_, cancelNext := hub.Subscribe()
	hub.SetPlayMode(true, CaptureDesktop)
	select {
	case <-kb.starts:
		t.Fatal("replacement started before shutdown finished")
	case <-time.After(30 * time.Millisecond):
	}
	// No second keyboard is needed for this assertion; disable before releasing.
	hub.SetPlayMode(false, CaptureDesktop)
	close(kb.release)
	cancelNext()
}

func TestIdleWatcherOnlySeesTheControllerOutsidePlayMode(t *testing.T) {
	source := &fakeSource{kb: &fakeKeyboard{keys: 1 << ButtonA}, focused: true, pad: 1 << ButtonUp}
	hub := NewHub(source)
	var mu sync.Mutex
	var seen []uint32
	hub.WatchIdle(func(buttons uint32) { mu.Lock(); seen = append(seen, buttons); mu.Unlock() })
	_, cancel := hub.Subscribe()
	defer cancel()
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(seen) }
	deadline := time.Now().Add(time.Second)
	for count() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	if len(seen) == 0 || seen[0] != 1<<ButtonUp {
		t.Fatalf("idle watcher saw %v, want the controller only", seen)
	}
	mu.Unlock()
	hub.SetPlayMode(true, CaptureAlways)
	time.Sleep(30 * time.Millisecond)
	before := count()
	time.Sleep(30 * time.Millisecond)
	if count() != before {
		t.Fatal("idle watcher kept getting input in play mode")
	}
}
