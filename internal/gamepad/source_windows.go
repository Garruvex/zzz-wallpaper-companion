//go:build windows

package gamepad

import (
	"sync"
	"syscall"
	"unsafe"
)

type xinputGamepad struct {
	buttons                   uint16
	leftTrigger, rightTrigger uint8
	thumbLX, thumbLY          int16
	thumbRX, thumbRY          int16
}

type xinputState struct {
	packet  uint32
	gamepad xinputGamepad
}

const (
	xDpadUp    = 0x0001
	xDpadDown  = 0x0002
	xDpadLeft  = 0x0004
	xDpadRight = 0x0008
	xStart     = 0x0010
	xBack      = 0x0020
	xLStick    = 0x0040
	xRStick    = 0x0080
	xLB        = 0x0100
	xRB        = 0x0200
	xA         = 0x1000
	xB         = 0x2000
	xX         = 0x4000
	xY         = 0x8000
	stickDead  = 16000
	maxPads    = 4
	// Asking XInput about an empty slot is slow, so empty slots are checked
	// about once a second instead of every poll.
	emptySlotEvery = 250
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetClassName        = user32.NewProc("GetClassNameW")
	procXInputGetState      *syscall.LazyProc
	_                       = loadXInput()
)

func loadXInput() *syscall.LazyDLL {
	for _, name := range []string{"xinput1_4.dll", "xinput1_3.dll", "xinput9_1_0.dll"} {
		dll := syscall.NewLazyDLL(name)
		if dll.Load() == nil {
			procXInputGetState = dll.NewProc("XInputGetState")
			return dll
		}
	}
	return nil
}

type winSource struct {
	mu        sync.Mutex
	connected [maxPads]bool
	sony      sonyReader
	tick      int
}

func NewSource() Source { return &winSource{} }

func (s *winSource) Controller() (uint32, bool) {
	state := s.DetailedController()
	return state.Buttons, state.Connected
}

func (s *winSource) DetailedController() ControllerState {
	if procXInputGetState == nil {
		return s.sony.read()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tick++
	var resultState ControllerState
	for i := 0; i < maxPads; i++ {
		if !s.connected[i] && s.tick%emptySlotEvery != 1 {
			continue
		}
		var state xinputState
		result, _, _ := procXInputGetState.Call(uintptr(i), uintptr(unsafe.Pointer(&state)))
		s.connected[i] = result == 0
		if s.connected[i] {
			resultState.Buttons |= padMask(state.gamepad)
			if !resultState.Connected {
				p := state.gamepad
				resultState.DigitalButtons = digitalPadMask(p)
				resultState.Axes = [4]int16{padAxis(int32(p.thumbLX)), padAxis(-int32(p.thumbLY)), padAxis(int32(p.thumbRX)), padAxis(-int32(p.thumbRY))}
			}
			resultState.Connected = true
		}
	}
	// A PlayStation pad is not XInput; an Xbox pad wins when both are connected.
	if !resultState.Connected {
		return s.sony.read()
	}
	return resultState
}

func padAxis(v int32) int16 {
	const dead = 7849
	if v >= -dead && v <= dead {
		return 0
	}
	negative := v < 0
	if negative {
		v = -v
	}
	if v > 32767 {
		v = 32767
	}
	v = (v - dead) * 32767 / (32767 - dead)
	if v < 32767 {
		v = v / 256 * 256
	}
	if negative {
		v = -v
	}
	return int16(v)
}

func digitalPadMask(p xinputGamepad) uint32 {
	// Keep positional face buttons; remove stick-to-D-pad/trigger aliases.
	digital := p
	digital.thumbLX, digital.thumbLY = 0, 0
	digital.leftTrigger, digital.rightTrigger = 0, 0
	m := padMask(digital)
	if p.leftTrigger > 30 {
		m |= 1 << ButtonL2
	}
	if p.rightTrigger > 30 {
		m |= 1 << ButtonR2
	}
	if p.buttons&xLStick != 0 {
		m |= 1 << ButtonL3
	}
	if p.buttons&xRStick != 0 {
		m |= 1 << ButtonR3
	}
	return m
}

// DesktopFocused is true when the desktop (the window the wallpaper is drawn
// behind) is the foreground window, which is what clicking the wallpaper does.
func (s *winSource) DesktopFocused() bool {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}
	var name [32]uint16
	n, _, _ := procGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	class := syscall.UTF16ToString(name[:n])
	return class == "Progman" || class == "WorkerW"
}

func (s *winSource) Keyboard() Keyboard { return theKeyboard }

// padMask maps an Xbox pad to the Nintendo layout by position: east is A,
// south is B, west is Y and north is X.
func padMask(p xinputGamepad) uint32 {
	var m uint32
	set := func(cond bool, bit uint) {
		if cond {
			m |= 1 << bit
		}
	}
	b := p.buttons
	set(b&xDpadUp != 0 || p.thumbLY > stickDead, ButtonUp)
	set(b&xDpadDown != 0 || p.thumbLY < -stickDead, ButtonDown)
	set(b&xDpadLeft != 0 || p.thumbLX < -stickDead, ButtonLeft)
	set(b&xDpadRight != 0 || p.thumbLX > stickDead, ButtonRight)
	set(b&xB != 0, ButtonA)
	set(b&xA != 0, ButtonB)
	set(b&xX != 0, ButtonY)
	set(b&xY != 0, ButtonX)
	set(b&xLB != 0 || p.leftTrigger > 128, ButtonL)
	set(b&xRB != 0 || p.rightTrigger > 128, ButtonR)
	set(b&xStart != 0, ButtonStart)
	set(b&xBack != 0, ButtonSelect)
	return m
}
