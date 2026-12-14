package browsertest

import (
	"fmt"
	"strings"
)

// A key, as a browser reports it to a page, is a KeyboardEvent with two
// names: key, what the key means with the modifiers held ("a", "A",
// "Enter", "ArrowUp", "7"), and code, which key it is on the keyboard,
// whatever it means ("KeyA", "Enter", "ArrowUp", "Numpad7"). The keypad's
// 7 and the main keyboard's 7 have the same key and different codes,
// which is how a page can make the keypad a VT100's keypad. Older pages
// read keyCode, a number from Windows' table of virtual keys, which a
// driver gives too; location says which of two keys of the same meaning
// was pressed (3 for the keypad's).
//
// The harness names keys as govax's terminal scripts name them
// (SCRIPTING.md's KEY: RETURN, PF1, KP7, CTRL/Z, ...; vtscreen's
// KeyNames), and keyEvents below says which browser key each one is. The
// page's keyboard (internal/webline/static/keyboard.js) turns the event
// back into the name, and webline's browser tests type every name and
// check that the page sent vtscreen's bytes for it, so the two tables
// agree (docs/planning/PHASE-182 - web browser under test.md, the
// survey's key table).

// The modifier bits CDP's Input.dispatchKeyEvent takes.
const (
	modAlt   = 1
	modCtrl  = 2
	modMeta  = 4
	modShift = 8
)

// locationKeypad is KeyboardEvent.location for the keypad's keys.
const locationKeypad = 3

// keyEvent is one key as a browser reports it.
type keyEvent struct {
	key      string // KeyboardEvent.key
	code     string // KeyboardEvent.code
	vk       int    // KeyboardEvent.keyCode, Windows' virtual key code
	text     string // the text it types, "" for none
	location int    // KeyboardEvent.location
	mods     int    // the modifiers held: modCtrl, modShift
}

// keyEvents are the named keys other than CTRL/x (ctrlEvent), upper case.
var keyEvents = map[string]keyEvent{
	"RETURN": {key: "Enter", code: "Enter", vk: 13, text: "\r"},
	"TAB":    {key: "Tab", code: "Tab", vk: 9},
	"SPACE":  {key: " ", code: "Space", vk: 32, text: " "},
	"ESCAPE": {key: "Escape", code: "Escape", vk: 27},

	// The key above Return, Backspace on a PC and delete on a Mac, is a
	// VT100's DELETE (Phase 179's Decision 13). A VT100's BACKSPACE and
	// LINEFEED are Ctrl/H and Ctrl/J at a browser.
	"DELETE":    {key: "Backspace", code: "Backspace", vk: 8},
	"BACKSPACE": {key: "h", code: "KeyH", vk: 72, mods: modCtrl},
	"LINEFEED":  {key: "j", code: "KeyJ", vk: 74, mods: modCtrl},

	"UP":    {key: "ArrowUp", code: "ArrowUp", vk: 38},
	"DOWN":  {key: "ArrowDown", code: "ArrowDown", vk: 40},
	"LEFT":  {key: "ArrowLeft", code: "ArrowLeft", vk: 37},
	"RIGHT": {key: "ArrowRight", code: "ArrowRight", vk: 39},

	// The keypad: its top row, a Mac's Clear (NumLock elsewhere), =, /,
	// and *, is PF1 to PF4; its + is the VT100's comma, which is where
	// the VT100's comma key sits.
	"PF1":      {key: "Clear", code: "NumLock", vk: 12, location: locationKeypad},
	"PF2":      {key: "=", code: "NumpadEqual", vk: 187, text: "=", location: locationKeypad},
	"PF3":      {key: "/", code: "NumpadDivide", vk: 111, text: "/", location: locationKeypad},
	"PF4":      {key: "*", code: "NumpadMultiply", vk: 106, text: "*", location: locationKeypad},
	"KPMINUS":  {key: "-", code: "NumpadSubtract", vk: 109, text: "-", location: locationKeypad},
	"KPCOMMA":  {key: "+", code: "NumpadAdd", vk: 107, text: "+", location: locationKeypad},
	"KPPERIOD": {key: ".", code: "NumpadDecimal", vk: 110, text: ".", location: locationKeypad},
	"ENTER":    {key: "Enter", code: "NumpadEnter", vk: 13, text: "\r", location: locationKeypad},

	// The LK201's editing keys, on a PC's six above the arrows, as
	// terminal programs commonly place them.
	"FIND":   {key: "Home", code: "Home", vk: 36},
	"INSERT": {key: "Insert", code: "Insert", vk: 45},
	"REMOVE": {key: "Delete", code: "Delete", vk: 46},
	"SELECT": {key: "End", code: "End", vk: 35},
	"PREV":   {key: "PageUp", code: "PageUp", vk: 33},
	"NEXT":   {key: "PageDown", code: "PageDown", vk: 34},

	// The LK201's HELP and DO are its F15 and F16.
	"HELP": functionKey(15),
	"DO":   functionKey(16),
}

// ctrlKeyEvents are the keys other than letters that a CTRL/x name
// holds Ctrl with (vtscreen's ctrlKeys), as on a US keyboard: "~", "^",
// "?", "_", and "@" are shifted keys.
var ctrlKeyEvents = map[string]keyEvent{
	"SPACE": {key: " ", code: "Space", vk: 32},
	"@":     {key: "@", code: "Digit2", vk: 50, mods: modShift},
	"[":     {key: "[", code: "BracketLeft", vk: 219},
	`\`:     {key: `\`, code: "Backslash", vk: 220},
	"]":     {key: "]", code: "BracketRight", vk: 221},
	"~":     {key: "~", code: "Backquote", vk: 192, mods: modShift},
	"^":     {key: "^", code: "Digit6", vk: 54, mods: modShift},
	"?":     {key: "?", code: "Slash", vk: 191, mods: modShift},
	"_":     {key: "_", code: "Minus", vk: 189, mods: modShift},
}

func init() {
	for n := 0; n <= 9; n++ {
		d := string(rune('0' + n))
		keyEvents["KP"+d] = keyEvent{key: d, code: "Numpad" + d, vk: 96 + n, text: d, location: locationKeypad}
	}

	for n := 6; n <= 20; n++ {
		if n != 15 && n != 16 {
			keyEvents[fmt.Sprintf("F%d", n)] = functionKey(n)
		}
	}
}

// functionKey is the function key Fn.
func functionKey(n int) keyEvent {
	name := fmt.Sprintf("F%d", n)

	return keyEvent{key: name, code: name, vk: 111 + n}
}

// namedKey is the browser key for a key name, case-blind. BREAK, a
// condition of the line rather than a key, has none; nor has a name that
// isn't a key.
func namedKey(name string) (keyEvent, error) {
	upper := strings.ToUpper(name)

	if rest, ok := strings.CutPrefix(upper, "CTRL/"); ok {
		if k, ok := ctrlEvent(rest); ok {
			return k, nil
		}

		return keyEvent{}, fmt.Errorf("browsertest: %q is not a key name", name)
	}

	if upper == "BREAK" {
		return keyEvent{}, fmt.Errorf("browsertest: a browser has no BREAK key")
	}

	k, ok := keyEvents[upper]
	if !ok {
		return keyEvent{}, fmt.Errorf("browsertest: %q is not a key name", name)
	}

	return k, nil
}

// ctrlEvent is Ctrl with the key that types rest: a letter, or one of
// ctrlKeyEvents.
func ctrlEvent(rest string) (keyEvent, bool) {
	if len(rest) == 1 && rest[0] >= 'A' && rest[0] <= 'Z' {
		return keyEvent{key: strings.ToLower(rest), code: "Key" + rest, vk: int(rest[0]), mods: modCtrl}, true
	}

	k, ok := ctrlKeyEvents[rest]
	if !ok {
		return keyEvent{}, false
	}

	k.mods |= modCtrl

	return k, true
}

// usPunctuation are the codes of a US keyboard's punctuation keys, with
// whether the character is the key's shifted one.
var usPunctuation = map[rune]struct {
	code    string
	vk      int
	shifted bool
}{
	'`': {"Backquote", 192, false}, '~': {"Backquote", 192, true},
	'-': {"Minus", 189, false}, '_': {"Minus", 189, true},
	'=': {"Equal", 187, false}, '+': {"Equal", 187, true},
	'[': {"BracketLeft", 219, false}, '{': {"BracketLeft", 219, true},
	']': {"BracketRight", 221, false}, '}': {"BracketRight", 221, true},
	'\\': {"Backslash", 220, false}, '|': {"Backslash", 220, true},
	';': {"Semicolon", 186, false}, ':': {"Semicolon", 186, true},
	'\'': {"Quote", 222, false}, '"': {"Quote", 222, true},
	',': {"Comma", 188, false}, '<': {"Comma", 188, true},
	'.': {"Period", 190, false}, '>': {"Period", 190, true},
	'/': {"Slash", 191, false}, '?': {"Slash", 191, true},
	'!': {"Digit1", 49, true}, '@': {"Digit2", 50, true},
	'#': {"Digit3", 51, true}, '$': {"Digit4", 52, true},
	'%': {"Digit5", 53, true}, '^': {"Digit6", 54, true},
	'&': {"Digit7", 55, true}, '*': {"Digit8", 56, true},
	'(': {"Digit9", 57, true}, ')': {"Digit0", 48, true},
}

// charKey is the key that types c on a US keyboard: its letter or digit
// key, or a punctuation key, shifted as need be. A control character is
// its CTRL/x key, carriage return RETURN, tab TAB, and DEL DELETE, so
// that typed text may hold them. A character no US key types (an
// accented letter, a symbol) is sent with no code, as a keyboard of
// another layout or an input method would give it.
func charKey(c rune) keyEvent {
	switch {
	case c == '\r':
		return keyEvents["RETURN"]
	case c == '\t':
		return keyEvents["TAB"]
	case c == 0x7F:
		return keyEvents["DELETE"]
	case c < 0x20:
		k, _ := ctrlEvent(string('@' + c))

		return k
	case c == ' ':
		return keyEvents["SPACE"]
	case c >= 'a' && c <= 'z':
		up := c - 'a' + 'A'

		return keyEvent{key: string(c), code: "Key" + string(up), vk: int(up), text: string(c)}
	case c >= 'A' && c <= 'Z':
		return keyEvent{key: string(c), code: "Key" + string(c), vk: int(c), text: string(c), mods: modShift}
	case c >= '0' && c <= '9':
		return keyEvent{key: string(c), code: "Digit" + string(c), vk: int(c), text: string(c)}
	}

	if p, ok := usPunctuation[c]; ok {
		k := keyEvent{key: string(c), code: p.code, vk: p.vk, text: string(c)}
		if p.shifted {
			k.mods = modShift
		}

		return k
	}

	return keyEvent{key: string(c), text: string(c)}
}
