package keymap

import (
	"runtime"

	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// Platform selects the native meaning of the primary modifier and platform
// keyboard conventions. PlatformCurrent follows the operating system running
// this process.
type Platform uint8

const (
	PlatformCurrent Platform = iota
	PlatformDarwin
	PlatformOther
)

// CurrentPlatform is the platform this process runs on.
func CurrentPlatform() Platform {
	if runtime.GOOS == "darwin" {
		return PlatformDarwin
	}
	return PlatformOther
}

func (p Platform) resolved() Platform {
	if p == PlatformCurrent {
		return CurrentPlatform()
	}
	return p
}

// NormalizeModifiers converts Etch input modifier bits to canonical modifiers.
// On macOS Command is primary and Control stays distinct; elsewhere Control
// is primary and Super stays distinct. Etch reports no Function modifier.
func NormalizeModifiers(modifiers input.Modifiers, platform Platform) Modifiers {
	var normalized Modifiers
	if modifiers&input.ModShift != 0 {
		normalized = normalized.With(ModifierShift)
	}
	if modifiers&input.ModAlt != 0 {
		normalized = normalized.With(ModifierAlt)
	}
	if platform.resolved() == PlatformDarwin {
		if modifiers&input.ModCtrl != 0 {
			normalized = normalized.With(ModifierControl)
		}
		if modifiers&input.ModSuper != 0 {
			normalized = normalized.With(ModifierPrimary)
		}
		return normalized
	}
	if modifiers&input.ModCtrl != 0 {
		normalized = normalized.With(ModifierPrimary)
	}
	if modifiers&input.ModSuper != 0 {
		normalized = normalized.With(ModifierSuper)
	}
	return normalized
}

// NativeModifiers is the inverse of NormalizeModifiers. A chord with Fn, or
// with both Control and Super where the platform folds one into primary,
// has no Etch input spelling.
func NativeModifiers(modifiers Modifiers, platform Platform) (input.Modifiers, bool) {
	if modifiers.Has(ModifierFunction) {
		return 0, false
	}
	var native input.Modifiers
	if modifiers.Has(ModifierShift) {
		native |= input.ModShift
	}
	if modifiers.Has(ModifierAlt) {
		native |= input.ModAlt
	}
	if platform.resolved() == PlatformDarwin {
		if modifiers.Has(ModifierSuper) {
			return 0, false
		}
		if modifiers.Has(ModifierControl) {
			native |= input.ModCtrl
		}
		if modifiers.Has(ModifierPrimary) {
			native |= input.ModSuper
		}
		return native, true
	}
	if modifiers.Has(ModifierControl) {
		return 0, false
	}
	if modifiers.Has(ModifierPrimary) {
		native |= input.ModCtrl
	}
	if modifiers.Has(ModifierSuper) {
		native |= input.ModSuper
	}
	return native, true
}

// Native spells chord as the Etch modifiers and key that press it.
func Native(chord Chord, platform Platform) (input.Modifiers, input.Key, bool) {
	key, ok := input.KeyNamed(chord.Key)
	if !ok {
		return 0, 0, false
	}
	modifiers, ok := NativeModifiers(chord.Modifiers, platform)
	return modifiers, key, ok
}

// EventChords returns the chords one key-down event may mean, in lookup
// order. The layout's logical key is authoritative; the ANSI physical key is
// considered only when the layout reports none and a shortcut modifier is
// held, so typing on non-US layouts is not disturbed.
func EventChords(event ui.InputEvent, platform Platform) []Chord {
	if event.Kind != ui.EventKeyDown {
		return nil
	}
	modifiers := NormalizeModifiers(event.Mods, platform)
	chords := make([]Chord, 0, 2)
	if key, ok := event.Key.Name(); ok {
		chords = append(chords, NewChord(key, modifiers))
	}
	if event.Key == input.KeyUnknown && event.PhysicalKey != input.KeyUnknown &&
		event.Mods&(input.ModCtrl|input.ModAlt|input.ModSuper) != 0 {
		if key, ok := event.PhysicalKey.Name(); ok {
			chord := NewChord(key, modifiers)
			if len(chords) == 0 || chords[0] != chord {
				chords = append(chords, chord)
			}
		}
	}
	return chords
}

// ResolveEvent returns the command a key-down event runs.
func ResolveEvent(keymap *Keymap, event ui.InputEvent, platform Platform) (CommandID, bool) {
	for _, chord := range EventChords(event, platform) {
		if command, ok := keymap.CommandFor(chord); ok {
			return command, true
		}
	}
	return "", false
}
