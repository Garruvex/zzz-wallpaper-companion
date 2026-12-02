//go:build windows

package gamepad

import (
	"testing"
	"time"
	"unsafe"
)

func TestKeyboardImmediateStopAndRestart(t *testing.T) {
	for i := 0; i < 30; i++ {
		theKeyboard.Start(make(chan struct{}, 1))
		theKeyboard.SetGrab(i%2 == 0)
		done := make(chan struct{})
		go func() { theKeyboard.Stop(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("keyboard did not stop")
		}
	}
}

// keyIsFree reports whether a key pressed alone can be reserved right now,
// which it cannot while the keyboard holds it.
func keyIsFree(t *testing.T, vk uint32) bool {
	t.Helper()
	const probeID = 0xBF00
	ok, _, _ := procRegisterHotKey.Call(0, probeID, modNoRepeat, uintptr(vk))
	if ok != 0 {
		procUnregisterHotKey.Call(0, probeID)
	}
	return ok != 0
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The tests bind F13 and F14: no keyboard sends them unless told to, so they
// stay free while a real companion runs and never type into another window.
const (
	vkF13 = 0x7C
	vkF14 = 0x7D
)

// waitHeld waits until the keyboard holds want hotkeys. Probing a key with
// keyIsFree while the keyboard reserves it would make the reservation fail.
func waitHeld(t *testing.T, what string, want int32) {
	t.Helper()
	waitFor(t, what, func() bool { return theKeyboard.heldKeys.Load() == want })
}

func bindTestKeys(t *testing.T) {
	t.Helper()
	if !keyIsFree(t, vkF13) || !keyIsFree(t, vkF14) {
		t.Skip("another app holds F13 or F14 as a hotkey")
	}
	SetKeyBindings(map[uint32]uint{vkF13: ButtonA})
	t.Cleanup(func() { SetKeyBindings(nil) })
}

func TestKeyboardReservesGameKeysOnlyWhileGrabbing(t *testing.T) {
	bindTestKeys(t)
	pauseFree := keyIsFree(t, vkPause) // false while a companion is in play mode
	pause := int32(0)
	if pauseFree {
		pause = 1
	}
	theKeyboard.Start(make(chan struct{}, 1))
	defer theKeyboard.Stop()
	if pauseFree && keyIsFree(t, vkPause) {
		t.Fatal("Pause should be reserved in play mode")
	}
	if theKeyboard.heldKeys.Load() != pause || !keyIsFree(t, vkF13) {
		t.Fatal("game keys must stay free until the game has them")
	}
	theKeyboard.SetGrab(true)
	waitHeld(t, "F13 should be reserved while grabbing", pause+1)
	if keyIsFree(t, vkF13) {
		t.Fatal("F13 should be reserved while grabbing")
	}

	// Rebinding while grabbing moves the reservation.
	SetKeyBindings(map[uint32]uint{vkF14: ButtonA})
	theKeyboard.SetGrab(true)
	waitFor(t, "the rebinding should be applied", func() bool { return theKeyboard.postedVersion.Load() == bindingsVersion.Load() })
	waitHeld(t, "F14 should be reserved after rebinding", pause+1)
	time.Sleep(50 * time.Millisecond) // let the thread finish moving the hotkey
	if !keyIsFree(t, vkF13) || keyIsFree(t, vkF14) {
		t.Fatal("rebinding should move the reservation from F13 to F14")
	}

	theKeyboard.SetGrab(false)
	waitHeld(t, "F14 should be released with the grab", pause)
	if !keyIsFree(t, vkF14) {
		t.Fatal("F14 should be released with the grab")
	}
	theKeyboard.Stop()
	if pauseFree && !keyIsFree(t, vkPause) {
		t.Fatal("Pause should be released when play mode ends")
	}
}

type keybdInput struct {
	kind        uint32
	_           uint32
	vk, scan    uint16
	flags, time uint32
	extra       uintptr
	_           [8]byte // INPUT is the size of its largest member
}

// sendKey types a key as if pressed on a keyboard.
func sendKey(t *testing.T, vk uint16, up bool) {
	t.Helper()
	input := keybdInput{kind: 1, vk: vk} // INPUT_KEYBOARD
	if up {
		input.flags = 0x0002 // KEYEVENTF_KEYUP
	}
	if sent, _, _ := user32.NewProc("SendInput").Call(1, uintptr(unsafe.Pointer(&input)), unsafe.Sizeof(input)); sent != 1 {
		t.Skip("SendInput is blocked in this session")
	}
}

// Windows gives a reserved key's press to its hotkey, never to raw input: the
// press must still reach the game.
func TestReservedGameKeyReachesTheGame(t *testing.T) {
	bindTestKeys(t)
	theKeyboard.Start(make(chan struct{}, 8))
	defer theKeyboard.Stop()
	pause := theKeyboard.heldKeys.Load()
	theKeyboard.SetGrab(true)
	waitHeld(t, "F13 should be reserved while grabbing", pause+1)
	sendKey(t, vkF13, false)
	waitFor(t, "pressing F13 should hold A", func() bool { return theKeyboard.Keys() == 1<<ButtonA })
	sendKey(t, vkF13, true)
	waitFor(t, "releasing F13 should let go of A", func() bool { return theKeyboard.Keys() == 0 })
}

func TestAnalogPadKeepsDpadAndTriggersIndependent(t *testing.T) {
	p := xinputGamepad{thumbLX: 32767, thumbLY: -32768, leftTrigger: 255, buttons: xA | xLStick}
	legacy := padMask(p)
	digital := digitalPadMask(p)
	if legacy&(1<<ButtonRight) == 0 || legacy&(1<<ButtonL) == 0 {
		t.Fatal("legacy aliases changed")
	}
	if digital&((1<<ButtonRight)|(1<<ButtonDown)|(1<<ButtonL)) != 0 {
		t.Fatal("analog aliases leaked into digital mask")
	}
	if digital&(1<<ButtonL2) == 0 || digital&(1<<ButtonL3) == 0 || digital&(1<<ButtonB) == 0 {
		t.Fatal("missing digital controls")
	}
	if padAxis(7849) != 0 || padAxis(-7849) != 0 || padAxis(32768) != 32767 || padAxis(-32768) != -32767 {
		t.Fatal("axis bounds/deadzone incorrect")
	}
}
