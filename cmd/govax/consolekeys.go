package main

import (
	"unicode/utf16"
	"unicode/utf8"
)

// consoleKey is one key event from a Windows console's input buffer, as
// ReadConsoleInputW reports it (terminal_windows.go reads them; this file
// is portable so its tests run on every host). A console reports keys,
// not characters: each press and release, the key's virtual key code, the
// character it makes, if any, as one UTF-16 code unit, and which shift
// keys were down.
type consoleKey struct {
	// Down is true for a press, false for a release.
	Down bool

	// Repeat is how many times the key repeated, held down (0 or 1 for
	// once).
	Repeat uint16

	// VirtualKey is the key's virtual key code (VK_LEFT, ...).
	VirtualKey uint16

	// Char is the character the key makes, one UTF-16 code unit: half of
	// a surrogate pair for a character past U+FFFF. 0 is none (an arrow
	// key, a shift key).
	Char uint16

	// State is the shift keys' state (dwControlKeyState).
	State uint32
}

// The bytes the translation makes of keys that make no character of
// their own.
const (
	charBackspace = 0x08
	charEscape    = 0x1B
	charDEL       = 0x7F
)

// Virtual key codes the translation needs.
const (
	vkBack   = 0x08
	vkMenu   = 0x12 // Alt
	vkPrior  = 0x21 // Page Up
	vkNext   = 0x22 // Page Down
	vkEnd    = 0x23
	vkHome   = 0x24
	vkLeft   = 0x25
	vkUp     = 0x26
	vkRight  = 0x27
	vkDown   = 0x28
	vkInsert = 0x2D
	vkDelete = 0x2E
)

// The shift keys' bits in consoleKey.State.
const (
	stateRightAlt  = 0x0001
	stateLeftAlt   = 0x0002
	stateLeftCtrl  = 0x0008
	stateAltGraphs = stateRightAlt | stateLeftCtrl // AltGr, as Windows reports it
)

// vtKeys are the escape sequences a VT terminal (and a Unix terminal
// emulator) sends for the keys that make no character, the ones govax's
// terminal driver knows (internal/ttline) and a few it doesn't, which it
// drops or takes as a line's end.
var vtKeys = map[uint16]string{
	vkUp:     "\x1b[A",
	vkDown:   "\x1b[B",
	vkRight:  "\x1b[C",
	vkLeft:   "\x1b[D",
	vkHome:   "\x1b[H",
	vkEnd:    "\x1b[F",
	vkInsert: "\x1b[2~",
	vkDelete: "\x1b[3~",
	vkPrior:  "\x1b[5~",
	vkNext:   "\x1b[6~",
}

// keyTranslator turns a console's key events into the bytes a Unix
// terminal sends for the same keys, so that everything above the console
// reader (hostKeyLine, and the terminal driver over it) sees one kind of
// terminal:
//
//   - A key's character, as UTF-8, a surrogate pair joined into one
//     character, as many times as the key repeated. Backspace's is DEL
//     (0x7F), as a Unix terminal sends it; CTRL/H stays 0x08.
//   - With Alt held (but not AltGr, which Windows reports as right Alt
//     and left CTRL together), ESC before the character, as a terminal
//     sends a meta key.
//   - For the arrow and editing keys, which make no character, their VT
//     escape sequences (vtKeys). With the console's VT input on
//     (ENABLE_VIRTUAL_TERMINAL_INPUT, vtInput), the console has already
//     put such a key's sequence in the buffer as characters, so a key
//     with no character is dropped, not translated a second time.
//   - Releases make nothing, but the release of Alt that ends an
//     Alt+number-pad code, which carries the character the code made.
type keyTranslator struct {
	// vtInput says the console's VT input is on.
	vtInput bool

	// high is the first half of a surrogate pair, waiting for its second.
	high uint16
}

// translate appends to out the bytes key e makes, and returns out.
func (k *keyTranslator) translate(e consoleKey, out []byte) []byte {
	if !e.Down {
		if e.VirtualKey == vkMenu && e.Char != 0 {
			return k.character(e, out, false) // Alt's own state is no meta key
		}

		return out
	}

	if e.Char != 0 {
		return k.character(e, out, true)
	}

	seq, ok := vtKeys[e.VirtualKey]
	if !ok || k.vtInput {
		return out
	}

	for range repeats(e) {
		out = append(out, seq...)
	}

	return out
}

// character appends the character key e makes; meta says Alt held puts
// ESC before it.
func (k *keyTranslator) character(e consoleKey, out []byte, meta bool) []byte {
	c := e.Char

	var r rune

	switch {
	case utf16.IsSurrogate(rune(c)) && c < 0xDC00: // the first half
		k.high = c

		return out

	case utf16.IsSurrogate(rune(c)): // the second half
		if k.high == 0 {
			return out // no first half: dropped
		}

		r = utf16.DecodeRune(rune(k.high), rune(c))
		k.high = 0

	default:
		k.high = 0
		r = rune(c)
	}

	if e.VirtualKey == vkBack && r == charBackspace {
		r = charDEL
	}

	alt := meta && e.State&(stateLeftAlt|stateRightAlt) != 0 && e.State&stateAltGraphs != stateAltGraphs

	for range repeats(e) {
		if alt {
			out = append(out, charEscape)
		}

		out = utf8.AppendRune(out, r)
	}

	return out
}

// repeats is how many times key e repeated: at least once.
func repeats(e consoleKey) int {
	return max(1, int(e.Repeat))
}
