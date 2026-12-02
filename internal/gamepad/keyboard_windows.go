//go:build windows

package gamepad

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// The keyboard listens through a hidden message-only window:
//   - Hotkeys reserve the game keys while the game has them, so other apps
//     (the desktop, a focused window) do not also act on them, and reserve
//     Pause while play mode is on, so it can toggle the game from anywhere.
//     Windows hands a reserved key's press to its hotkey only, so WM_HOTKEY
//     is the key going down.
//   - Raw Input reports keys going up, and presses of game keys another app
//     already reserved, only while the game has the keys.
//
// Nothing listens outside play mode, and only the bound keys and Pause are
// ever looked at.

var (
	procRegisterClassEx  = user32.NewProc("RegisterClassExW")
	procCreateWindowEx   = user32.NewProc("CreateWindowExW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procDefWindowProc    = user32.NewProc("DefWindowProcW")
	procGetMessage       = user32.NewProc("GetMessageW")
	procDispatchMessage  = user32.NewProc("DispatchMessageW")
	procPostMessage      = user32.NewProc("PostMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	procRegisterRawInput = user32.NewProc("RegisterRawInputDevices")
	procGetRawInputData  = user32.NewProc("GetRawInputData")
	procGetModuleHandle  = kernel32.NewProc("GetModuleHandleW")
	inputWindowProc      = syscall.NewCallback(inputWndProc)
	inputClassOnce       sync.Once
	inputClassName       *uint16
	inputClassRegistered bool
	theKeyboard          = &inputKeyboard{}
)

const (
	wmDestroy       = 0x0002
	wmInput         = 0x00FF
	wmHotkey        = 0x0312
	wmApplyGrab     = 0x8001      // WM_APP+1
	wmStopListening = 0x8002      // WM_APP+2
	hwndMessage     = ^uintptr(2) // HWND_MESSAGE, (HWND)-3
	modNoRepeat     = 0x4000
	ridevRemove     = 0x0001
	ridevInputSink  = 0x0100
	ridInput        = 0x10000003
	rimTypeKeyboard = 1
	riKeyBreak      = 0x01
	riKeyE0         = 0x02
	vkFakeKey       = 0xFF // sent around Pause and some extended keys
	hotkeyPause     = 1
	hotkeyFirstGame = 2
)

type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	iconSm                             uintptr
}

type rawInputDevice struct {
	usagePage, usage uint16
	flags            uint32
	target           uintptr
}

type rawInputHeader struct {
	kind, size     uint32
	device, wParam uintptr
}

type rawKeyEvent struct {
	makeCode, flags, reserved, vkey uint16
	message, extra                  uint32
}

type rawKeyInput struct {
	header   rawInputHeader
	keyboard rawKeyEvent
	_        [16]byte // room for the larger union members
}

// inputKeyboard is the game's keyboard. Its window belongs to one thread, so
// there is a single instance.
type inputKeyboard struct {
	lifecycle sync.Mutex
	keys      keyState
	mu        sync.Mutex
	hwnd      uintptr
	events    chan<- struct{}
	done      chan struct{}
	// wantGrab is the grab last asked for; postedVersion is the key bindings
	// it was asked with. The input thread applies them.
	wantGrab      atomic.Bool
	postedVersion atomic.Uint32

	// Used only on the input thread.
	pauseHotkey bool // Pause is reserved; otherwise raw input watches for it
	listening   bool // raw input is registered
	grabbed     bool
	version     uint32
	reserved    []uintptr // hotkey ids of the reserved game keys
	// heldKeys is len(reserved) plus one while Pause is reserved, for tests.
	heldKeys atomic.Int32
}

func (k *inputKeyboard) Start(events chan<- struct{}) {
	k.lifecycle.Lock()
	defer k.lifecycle.Unlock()
	k.mu.Lock()
	if k.done != nil {
		k.mu.Unlock()
		return
	}
	k.events = events
	k.done = make(chan struct{})
	done := k.done
	k.mu.Unlock()
	ready := make(chan uintptr)
	go k.pump(done, ready)
	hwnd := <-ready
	k.mu.Lock()
	k.hwnd = hwnd
	k.mu.Unlock()
}

// pump owns the window. Windows delivers its messages only to this thread.
func (k *inputKeyboard) pump(done chan struct{}, ready chan<- uintptr) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)
	hwnd := createInputWindow()
	if hwnd == 0 {
		ready <- 0
		return
	}
	registered, _, _ := procRegisterHotKey.Call(hwnd, hotkeyPause, modNoRepeat, vkPause)
	k.pauseHotkey = registered != 0
	k.countHeld()
	k.apply(hwnd)
	ready <- hwnd
	var msg [64]byte
	for {
		result, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if result == 0 || int32(result) == -1 {
			break
		}
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg[0])))
	}
}

func createInputWindow() uintptr {
	instance, _, _ := procGetModuleHandle.Call(0)
	inputClassOnce.Do(func() {
		inputClassName, _ = syscall.UTF16PtrFromString("ZZZCompanionGameInput")
		class := wndClassEx{wndProc: inputWindowProc, instance: instance, className: inputClassName}
		class.size = uint32(unsafe.Sizeof(class))
		atom, _, _ := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class)))
		inputClassRegistered = atom != 0
	})
	if !inputClassRegistered {
		return 0
	}
	hwnd, _, _ := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(inputClassName)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, instance, 0)
	return hwnd
}

func inputWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	k := theKeyboard
	switch msg {
	case wmInput:
		k.readRawInput(lParam)
		// DefWindowProc frees the input, so fall through to it.
	case wmHotkey:
		if wParam == hotkeyPause {
			k.keys.pressPause()
			k.signal()
		} else if wParam >= hotkeyFirstGame {
			// Raw input never sees this press, only the release. A hotkey
			// without modifiers only fires while none is held.
			if k.keys.handle(uint32(lParam>>16&0xFFFF), true, false) {
				k.signal()
			}
		}
		return 0
	case wmApplyGrab:
		k.apply(hwnd)
		return 0
	case wmStopListening:
		k.release(hwnd)
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := procDefWindowProc.Call(hwnd, msg, wParam, lParam)
	return result
}

// apply makes the window's registrations match the wanted grab.
func (k *inputKeyboard) apply(hwnd uintptr) {
	grab := k.wantGrab.Load()
	version := bindingsVersion.Load()
	// Raw input is needed while the game has the keys, or all through play
	// mode when another app already holds Pause and raw input must watch it.
	listen := grab || !k.pauseHotkey
	if listen != k.listening {
		k.listening = setRawKeyboard(hwnd, listen) && listen
		k.keys.mods.Store(0)
	}
	if k.grabbed && (!grab || version != k.version) {
		k.unreserve(hwnd)
	}
	if grab && (!k.grabbed || version != k.version) {
		k.reserve(hwnd)
	}
	k.grabbed, k.version = grab, version
}

// reserve takes the bound keys, pressed without modifiers, from other apps.
// A key another app already reserved stays shared.
func (k *inputKeyboard) reserve(hwnd uintptr) {
	id := uintptr(hotkeyFirstGame)
	for vk := range *keyBindings.Load() {
		if ok, _, _ := procRegisterHotKey.Call(hwnd, id, modNoRepeat, uintptr(vk)); ok != 0 {
			k.reserved = append(k.reserved, id)
		}
		id++
	}
	k.countHeld()
}

func (k *inputKeyboard) countHeld() {
	held := int32(len(k.reserved))
	if k.pauseHotkey {
		held++
	}
	k.heldKeys.Store(held)
}

func (k *inputKeyboard) unreserve(hwnd uintptr) {
	for _, id := range k.reserved {
		procUnregisterHotKey.Call(hwnd, id)
	}
	k.reserved = k.reserved[:0]
	k.countHeld()
}

// release drops every registration before the window goes away.
func (k *inputKeyboard) release(hwnd uintptr) {
	k.unreserve(hwnd)
	if k.pauseHotkey {
		procUnregisterHotKey.Call(hwnd, hotkeyPause)
	}
	if k.listening {
		setRawKeyboard(hwnd, false)
	}
	k.pauseHotkey, k.listening, k.grabbed = false, false, false
	k.countHeld()
}

func setRawKeyboard(hwnd uintptr, on bool) bool {
	device := rawInputDevice{usagePage: 0x01, usage: 0x06} // generic desktop keyboard
	if on {
		device.flags, device.target = ridevInputSink, hwnd
	} else {
		device.flags = ridevRemove
	}
	ok, _, _ := procRegisterRawInput.Call(uintptr(unsafe.Pointer(&device)), 1, unsafe.Sizeof(device))
	return ok != 0
}

func (k *inputKeyboard) readRawInput(handle uintptr) {
	var input rawKeyInput
	size := uint32(unsafe.Sizeof(input))
	read, _, _ := procGetRawInputData.Call(handle, ridInput, uintptr(unsafe.Pointer(&input)), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(input.header))
	if int32(read) <= 0 || input.header.kind != rimTypeKeyboard {
		return
	}
	event := input.keyboard
	if event.vkey == 0 || event.vkey == vkFakeKey {
		return
	}
	down := event.flags&riKeyBreak == 0
	if k.keys.rawKey(uint32(event.vkey), event.makeCode, event.flags&riKeyE0 != 0, down, !k.pauseHotkey) {
		k.signal()
	}
}

func (k *inputKeyboard) signal() {
	k.mu.Lock()
	events := k.events
	k.mu.Unlock()
	if events == nil {
		return
	}
	select {
	case events <- struct{}{}:
	default:
	}
}

func (k *inputKeyboard) post(msg uintptr) {
	k.mu.Lock()
	hwnd := k.hwnd
	k.mu.Unlock()
	if hwnd != 0 {
		procPostMessage.Call(hwnd, msg, 0, 0)
	}
}

func (k *inputKeyboard) Stop() {
	k.lifecycle.Lock()
	defer k.lifecycle.Unlock()
	k.mu.Lock()
	done, hwnd := k.done, k.hwnd
	k.done, k.events, k.hwnd = nil, nil, 0
	k.mu.Unlock()
	if done == nil {
		return
	}
	k.wantGrab.Store(false)
	k.postedVersion.Store(0)
	if hwnd != 0 {
		procPostMessage.Call(hwnd, wmStopListening, 0, 0)
	}
	<-done
	k.keys.reset()
}

// SetGrab gives the game the bound keys or hands them back. The hub calls it
// on every poll, so it only wakes the input thread when something changed.
func (k *inputKeyboard) SetGrab(on bool) {
	k.keys.setGrab(on)
	version := bindingsVersion.Load()
	changed := k.wantGrab.Swap(on) != on
	if !changed && (!on || k.postedVersion.Load() == version) {
		return
	}
	k.postedVersion.Store(version)
	k.post(wmApplyGrab)
}

func (k *inputKeyboard) Keys() uint32      { return k.keys.held.Load() }
func (k *inputKeyboard) PausePresses() int { return int(k.keys.presses.Swap(0)) }
