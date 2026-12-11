package vtscreen

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// This file is the key encoder: it turns the name of a key on a VT100's
// keyboard (RETURN, UP, PF1, KP7, CTRL/Z, ...) into the bytes a VT100
// would send the host when that key is pressed
// (docs/planning/PHASE-165 - terminal scripts.md, Decision 6).
//
// Most keys always send the same code. Three groups don't: the cursor
// (arrow) keys and the auxiliary keypad send different codes depending on
// the modes the host has set (DECANM, DECCKM, DECKPAM/DECKPNM), and
// RETURN sends CR LF instead of CR when new line mode (LNM) is set. That
// is why the encoder takes a Modes value, and why a script asks the
// Screen (which knows the modes the program has set) for a key's code.
//
// The codes come from the VT100 User Guide's chapter 3: table 3-4 (the
// function keys), table 3-5 (CTRL with a key), table 3-6 (the cursor
// keys), and tables 3-7 and 3-8 (the auxiliary keypad in VT52 and ANSI
// mode). The LK201 keyboard's editing and function keys (FIND, DO, F6 to
// F20, ...), which a VT100 doesn't have, send the codes a VT220 sends in
// its VT100 mode, ESC [ n ~, because EDT gives them meanings.

// ErrBreak is KeyCode's answer for BREAK. The BREAK key sends no
// character: it holds the line in its zero state for a moment (the
// guide's "BREAK"), which a caller has to give as a line condition of
// its own, if its line has one.
var ErrBreak = errors.New("BREAK sends no character")

// A KeyError reports a name that isn't a key the encoder knows.
type KeyError struct {
	Name string
}

func (e *KeyError) Error() string {
	return fmt.Sprintf("%q is not a key name", e.Name)
}

// keyKind says how a key's code is worked out from the modes.
type keyKind uint8

const (
	kindFixed  keyKind = iota // always the same bytes
	kindReturn                // CR, or CR LF in new line mode
	kindCursor                // an arrow key: table 3-6
	kindKeypad                // a keypad key other than PF1-PF4: tables 3-7 and 3-8
	kindPF                    // PF1-PF4: ESC P in VT52 mode, ESC O P in ANSI mode
)

// keyDef describes one key. For kindFixed, text is the code. For
// kindCursor and kindPF, final is the letter after ESC, ESC [, or ESC O.
// For kindKeypad, text is the numeric-mode code and final the
// application-mode letter.
type keyDef struct {
	kind  keyKind
	text  string
	final byte
}

// keys is the table of every key name but CTRL/x, which ctrlCode works
// out. The names are upper case; KeyCode looks them up case-blind.
var keys = map[string]keyDef{
	// Table 3-4, the function keys.
	"RETURN":    {kind: kindReturn},
	"LINEFEED":  {text: "\n"},
	"BACKSPACE": {text: "\b"},
	"TAB":       {text: "\t"},
	"SPACE":     {text: " "},
	"ESCAPE":    {text: "\x1b"},
	"DELETE":    {text: "\x7f"},

	// Table 3-6, the cursor keys.
	"UP":    {kind: kindCursor, final: 'A'},
	"DOWN":  {kind: kindCursor, final: 'B'},
	"RIGHT": {kind: kindCursor, final: 'C'},
	"LEFT":  {kind: kindCursor, final: 'D'},

	// Tables 3-7 and 3-8, the auxiliary keypad.
	"PF1":      {kind: kindPF, final: 'P'},
	"PF2":      {kind: kindPF, final: 'Q'},
	"PF3":      {kind: kindPF, final: 'R'},
	"PF4":      {kind: kindPF, final: 'S'},
	"KP0":      {kind: kindKeypad, text: "0", final: 'p'},
	"KP1":      {kind: kindKeypad, text: "1", final: 'q'},
	"KP2":      {kind: kindKeypad, text: "2", final: 'r'},
	"KP3":      {kind: kindKeypad, text: "3", final: 's'},
	"KP4":      {kind: kindKeypad, text: "4", final: 't'},
	"KP5":      {kind: kindKeypad, text: "5", final: 'u'},
	"KP6":      {kind: kindKeypad, text: "6", final: 'v'},
	"KP7":      {kind: kindKeypad, text: "7", final: 'w'},
	"KP8":      {kind: kindKeypad, text: "8", final: 'x'},
	"KP9":      {kind: kindKeypad, text: "9", final: 'y'},
	"KPMINUS":  {kind: kindKeypad, text: "-", final: 'm'},
	"KPCOMMA":  {kind: kindKeypad, text: ",", final: 'l'},
	"KPPERIOD": {kind: kindKeypad, text: ".", final: 'n'},
	// ENTER's numeric code is "the same as RETURN", which kindKeypad's
	// code works out when text is empty.
	"ENTER": {kind: kindKeypad, final: 'M'},

	// The LK201's keys, as a VT220 sends them: ESC [ n ~.
	"FIND":   {text: "\x1b[1~"},
	"INSERT": {text: "\x1b[2~"},
	"REMOVE": {text: "\x1b[3~"},
	"SELECT": {text: "\x1b[4~"},
	"PREV":   {text: "\x1b[5~"},
	"NEXT":   {text: "\x1b[6~"},
	"F6":     {text: "\x1b[17~"},
	"F7":     {text: "\x1b[18~"},
	"F8":     {text: "\x1b[19~"},
	"F9":     {text: "\x1b[20~"},
	"F10":    {text: "\x1b[21~"},
	"F11":    {text: "\x1b[23~"},
	"F12":    {text: "\x1b[24~"},
	"F13":    {text: "\x1b[25~"},
	"F14":    {text: "\x1b[26~"},
	"HELP":   {text: "\x1b[28~"}, // F15
	"DO":     {text: "\x1b[29~"}, // F16
	"F17":    {text: "\x1b[31~"},
	"F18":    {text: "\x1b[32~"},
	"F19":    {text: "\x1b[33~"},
	"F20":    {text: "\x1b[34~"},
}

// ctrlKeys are the keys other than letters that table 3-5 lets CTRL turn
// into a control code, with the code each sends. A VT100's keyboard sends
// RS with "~" and US with "?"; "^" and "_", which later keyboards use and
// which ASCII's own table pairs with those codes, are accepted too.
var ctrlKeys = map[string]byte{
	"SPACE": 0x00,
	"@":     0x00,
	"[":     0x1B,
	`\`:     0x1C,
	"]":     0x1D,
	"~":     0x1E,
	"^":     0x1E,
	"?":     0x1F,
	"_":     0x1F,
}

// KeyCode returns the bytes a VT100 sends for the named key when its modes
// are m. Names are case-blind. A name that isn't a key gives a *KeyError,
// and BREAK gives ErrBreak.
func KeyCode(name string, m Modes) ([]byte, error) {
	upper := strings.ToUpper(name)

	if upper == "BREAK" {
		return nil, ErrBreak
	}

	if rest, ok := strings.CutPrefix(upper, "CTRL/"); ok {
		if c, ok := ctrlCode(rest); ok {
			return []byte{c}, nil
		}

		return nil, &KeyError{Name: name}
	}

	k, ok := keys[upper]
	if !ok {
		return nil, &KeyError{Name: name}
	}

	return []byte(k.code(m)), nil
}

// Key returns the bytes the named key sends with the screen's modes as
// they are now, as KeyCode does.
func (s *Screen) Key(name string) ([]byte, error) {
	return KeyCode(name, s.modes)
}

// IsKey reports whether name is a key KeyCode knows, BREAK included, so a
// script's KEY statement can be checked before it runs.
func IsKey(name string) bool {
	_, err := KeyCode(name, powerUpModes)

	return err == nil || errors.Is(err, ErrBreak)
}

// KeyNames returns every key name, sorted, with CTRL/A to CTRL/Z and the
// other CTRL keys among them.
func KeyNames() []string {
	names := []string{"BREAK"}

	for name := range keys {
		names = append(names, name)
	}

	for c := 'A'; c <= 'Z'; c++ {
		names = append(names, "CTRL/"+string(c))
	}

	for name := range ctrlKeys {
		names = append(names, "CTRL/"+name)
	}

	sort.Strings(names)

	return names
}

// ctrlCode is table 3-5: the code CTRL with the named key sends. A letter
// gives its position in the alphabet (CTRL/A is 1, SOH), whether or not
// SHIFT is down, so a lowercase letter, which the caller has already
// raised, is the same key.
func ctrlCode(key string) (byte, bool) {
	if len(key) == 1 && key[0] >= 'A' && key[0] <= 'Z' {
		return key[0] - 'A' + 1, true
	}

	c, ok := ctrlKeys[key]

	return c, ok
}

// code works out the key's bytes for the modes m.
func (k keyDef) code(m Modes) string {
	switch k.kind {
	case kindReturn:
		return returnCode(m)

	case kindCursor:
		// Table 3-6. The guide's DECCKM entry says cursor key mode is
		// "only effective when the terminal is in keypad application
		// mode" and in ANSI mode, so DECCKM alone doesn't give the
		// application codes (an unconfirmed reading; see the phase doc).
		switch {
		case !m.ANSI:
			return "\x1b" + string(k.final)
		case m.CursorKeys && m.KeypadApplication:
			return "\x1bO" + string(k.final)
		default:
			return "\x1b[" + string(k.final)
		}

	case kindPF:
		// Tables 3-7 and 3-8: PF1 to PF4 send the same code in either
		// keypad mode.
		if !m.ANSI {
			return "\x1b" + string(k.final)
		}

		return "\x1bO" + string(k.final)

	case kindKeypad:
		switch {
		case !m.KeypadApplication && k.text == "":
			return returnCode(m) // ENTER: "same as RETURN key"
		case !m.KeypadApplication:
			return k.text
		case !m.ANSI:
			return "\x1b?" + string(k.final)
		default:
			return "\x1bO" + string(k.final)
		}
	}

	return k.text
}

// returnCode is what RETURN sends: CR, or CR LF when new line mode is set
// (table 3-4's note, and LNM).
func returnCode(m Modes) string {
	if m.NewLine {
		return "\r\n"
	}

	return "\r"
}

// ParseKeyRepeat splits a KEY statement's word, such as "DOWN*5", into
// the key's name and the number of times it is pressed (1 when there is
// no "*n"). It checks the count, not the name.
func ParseKeyRepeat(word string) (name string, count int, err error) {
	name, n, found := strings.Cut(word, "*")
	if !found {
		return word, 1, nil
	}

	count, err = strconv.Atoi(n)
	if err != nil || count < 1 || strings.HasPrefix(n, "+") {
		return name, 0, fmt.Errorf("%q is not a repeat count", n)
	}

	return name, count, nil
}
