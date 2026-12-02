package gamepad

import "sync/atomic"

const vkPause = 0x13

// Windows virtual-key codes for the keyboard controls, until the player changes them.
var defaultKeys = map[uint32]uint{
	0x26: ButtonUp, 0x28: ButtonDown, 0x25: ButtonLeft, 0x27: ButtonRight,
	0x58: ButtonA,      // X
	0x5A: ButtonB,      // Z
	0x41: ButtonL,      // A
	0x53: ButtonR,      // S
	0x43: ButtonY,      // C (SNES Y, Genesis A)
	0x44: ButtonX,      // D (SNES X)
	0x0D: ButtonStart,  // Enter
	0x08: ButtonSelect, // Backspace
}

// keyBindings is the keys in use. Key events read it, so it is swapped whole.
var keyBindings atomic.Pointer[map[uint32]uint]

// bindingsVersion changes whenever the keys do, so the keyboard can re-reserve them.
var bindingsVersion atomic.Uint32

func init() { SetKeyBindings(nil) }

// DefaultKeyBindings returns the default keys: Windows virtual-key code to button.
func DefaultKeyBindings() map[uint32]uint {
	keys := make(map[uint32]uint, len(defaultKeys))
	for vk, button := range defaultKeys {
		keys[vk] = button
	}
	return keys
}

// KeyBindings returns the keys in use.
func KeyBindings() map[uint32]uint {
	keys := map[uint32]uint{}
	for vk, button := range *keyBindings.Load() {
		keys[vk] = button
	}
	return keys
}

// SetKeyBindings replaces the keyboard controls (virtual-key code to button); nil restores the
// defaults. The caller keeps Pause and modifier keys out of it.
func SetKeyBindings(keys map[uint32]uint) {
	if keys == nil {
		keys = DefaultKeyBindings()
	}
	copied := make(map[uint32]uint, len(keys))
	for vk, button := range keys {
		copied[vk] = button
	}
	keyBindings.Store(&copied)
	bindingsVersion.Add(1)
}

// keyState tracks game keys from key events. It is shared by the input thread
// and the hub, so it only uses atomics. It only observes keys: keeping them
// away from other apps is the keyboard's job.
type keyState struct {
	held    atomic.Uint32
	grab    atomic.Bool
	presses atomic.Int32
	pause   atomic.Bool   // Pause is down; ignores auto-repeat
	passed  atomic.Uint32 // game keys pressed with a modifier; ignored until released
	mods    atomic.Uint32 // modifier keys held, one bit per physical key
}

// handle processes one key event and reports whether the game's state changed.
// modified says Ctrl, Alt, Shift or a Windows key is down: those are
// shortcuts (Win+D, Ctrl+C, Alt+Enter, Shift+arrows), so they belong to the
// system and never reach the game. A game key held before the modifier went
// down stays held until it is released.
func (k *keyState) handle(vk uint32, down, modified bool) (changed bool) {
	if vk == vkPause {
		if modified {
			return false // Win+Pause opens System, Ctrl+Break is Break
		}
		if down && !k.pause.Swap(true) {
			k.presses.Add(1)
			return true
		}
		if !down {
			k.pause.Store(false)
		}
		return false
	}
	bit, ok := (*keyBindings.Load())[vk]
	if !ok || !k.grab.Load() {
		return false
	}
	mask := uint32(1) << bit
	if down {
		if k.passed.Load()&mask != 0 || k.held.Load()&mask != 0 {
			return false // auto-repeat, or still the system's
		}
		if modified {
			k.passed.Or(mask)
			return false
		}
		k.held.Or(mask)
		return true
	}
	if k.passed.Load()&mask != 0 {
		k.passed.And(^mask)
		return false
	}
	if k.held.Load()&mask != 0 {
		k.held.And(^mask)
		return true
	}
	return false
}

// Modifier keys, told apart by side so releasing one Ctrl does not forget the other.
const (
	modLShift = 1 << iota
	modRShift
	modLCtrl
	modRCtrl
	modLAlt
	modRAlt
	modLWin
	modRWin
)

// modifierBit names the physical modifier key a raw key event is for. Raw
// input reports Shift, Ctrl and Alt without a side: the scan code tells the
// Shifts apart and the E0 prefix marks the right Ctrl and Alt.
func modifierBit(vk uint32, makeCode uint16, e0 bool) uint32 {
	switch vk {
	case 0x10, 0xA0, 0xA1:
		if vk == 0xA1 || makeCode == 0x36 {
			return modRShift
		}
		return modLShift
	case 0x11, 0xA2, 0xA3:
		if vk == 0xA3 || e0 {
			return modRCtrl
		}
		return modLCtrl
	case 0x12, 0xA4, 0xA5:
		if vk == 0xA5 || e0 {
			return modRAlt
		}
		return modLAlt
	case 0x5B:
		return modLWin
	case 0x5C:
		return modRWin
	}
	return 0
}

// rawKey processes one raw keyboard event. countPause is false while a hotkey
// counts Pause instead, so a press is not counted twice.
func (k *keyState) rawKey(vk uint32, makeCode uint16, e0, down, countPause bool) (changed bool) {
	if bit := modifierBit(vk, makeCode, e0); bit != 0 {
		if down {
			k.mods.Or(bit)
		} else {
			k.mods.And(^bit)
		}
		return false
	}
	if vk == vkPause && !countPause {
		return false
	}
	return k.handle(vk, down, k.mods.Load() != 0)
}

// pressPause counts a Pause press reported by its hotkey.
func (k *keyState) pressPause() { k.presses.Add(1) }

func (k *keyState) setGrab(on bool) {
	if k.grab.Swap(on) && !on {
		k.held.Store(0)
		k.passed.Store(0)
	}
}

// reset forgets everything, for when the keyboard stops listening.
func (k *keyState) reset() {
	k.setGrab(false)
	k.pause.Store(false)
	k.presses.Store(0)
	k.mods.Store(0)
}
