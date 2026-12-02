//go:build windows

package gamepad

import (
	"testing"
	"time"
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

func TestKeyboardReservesGameKeysOnlyWhileGrabbing(t *testing.T) {
	const x = 0x58 // A by default
	if !keyIsFree(t, x) || !keyIsFree(t, vkPause) {
		t.Skip("another app holds X or Pause as a hotkey")
	}
	theKeyboard.Start(make(chan struct{}, 1))
	defer theKeyboard.Stop()
	waitFor(t, "Pause should be reserved in play mode", func() bool { return !keyIsFree(t, vkPause) })
	if !keyIsFree(t, x) {
		t.Fatal("game keys must stay free until the game has them")
	}
	theKeyboard.SetGrab(true)
	waitFor(t, "X should be reserved while grabbing", func() bool { return !keyIsFree(t, x) })

	// Rebinding while grabbing moves the reservation.
	SetKeyBindings(map[uint32]uint{0x4B: ButtonA}) // K
	defer SetKeyBindings(nil)
	theKeyboard.SetGrab(true)
	waitFor(t, "X should be released after rebinding", func() bool { return keyIsFree(t, x) })
	if keyIsFree(t, 0x4B) {
		t.Fatal("K should be reserved after rebinding")
	}

	theKeyboard.SetGrab(false)
	waitFor(t, "K should be released with the grab", func() bool { return keyIsFree(t, 0x4B) })
	theKeyboard.Stop()
	if !keyIsFree(t, vkPause) {
		t.Fatal("Pause should be released when play mode ends")
	}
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
