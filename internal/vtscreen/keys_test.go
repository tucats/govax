package vtscreen

import (
	"errors"
	"slices"
	"testing"
)

// The expected codes are copied by hand from the VT100 User Guide's
// chapter 3 (the table each case names) and, for the LK201's keys, from
// the codes a VT220 sends (ESC [ n ~), never from a run.

// The modes the tests use. Each starts from power-up (ANSI, numeric
// keypad, cursor key mode reset, new line mode reset).
var (
	ansiNumeric = powerUpModes
	ansiAppl    = withModes(func(m *Modes) { m.KeypadApplication = true })
	ansiCKM     = withModes(func(m *Modes) { m.KeypadApplication = true; m.CursorKeys = true })
	ckmOnly     = withModes(func(m *Modes) { m.CursorKeys = true })
	vt52Numeric = withModes(func(m *Modes) { m.ANSI = false })
	vt52Appl    = withModes(func(m *Modes) { m.ANSI = false; m.KeypadApplication = true })
	newLine     = withModes(func(m *Modes) { m.NewLine = true })
)

// withModes returns the power-up modes changed by f.
func withModes(f func(*Modes)) Modes {
	m := powerUpModes
	f(&m)

	return m
}

// wantKey checks one key's code in one set of modes.
func wantKey(t *testing.T, name string, m Modes, want string) {
	t.Helper()

	got, err := KeyCode(name, m)
	if err != nil {
		t.Errorf("%s in %+v: %v", name, m, err)

		return
	}

	if string(got) != want {
		t.Errorf("%s in %+v: %q, want %q", name, m, got, want)
	}
}

// TestFunctionKeys checks table 3-4: the same code in every mode, but
// RETURN, which sends CR LF in new line mode (the table's note).
func TestFunctionKeys(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, want string }{
		{"RETURN", "\r"},
		{"LINEFEED", "\n"},
		{"BACKSPACE", "\b"},
		{"TAB", "\t"},
		{"SPACE", " "},
		{"ESCAPE", "\x1b"},
		{"DELETE", "\x7f"},
	}

	for _, c := range cases {
		for _, m := range []Modes{ansiNumeric, ansiAppl, ansiCKM, vt52Numeric, vt52Appl} {
			wantKey(t, c.name, m, c.want)
		}
	}

	wantKey(t, "RETURN", newLine, "\r\n")
	wantKey(t, "LINEFEED", newLine, "\n")
}

// TestCursorKeys checks table 3-6, and the DECCKM entry's condition that
// cursor key mode counts only in keypad application mode.
func TestCursorKeys(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, vt52, reset, set string }{
		{"UP", "\x1bA", "\x1b[A", "\x1bOA"},
		{"DOWN", "\x1bB", "\x1b[B", "\x1bOB"},
		{"RIGHT", "\x1bC", "\x1b[C", "\x1bOC"},
		{"LEFT", "\x1bD", "\x1b[D", "\x1bOD"},
	}

	for _, c := range cases {
		wantKey(t, c.name, vt52Numeric, c.vt52)
		wantKey(t, c.name, vt52Appl, c.vt52)
		wantKey(t, c.name, ansiNumeric, c.reset)
		wantKey(t, c.name, ansiAppl, c.reset)
		wantKey(t, c.name, ckmOnly, c.reset)
		wantKey(t, c.name, ansiCKM, c.set)
	}
}

// TestKeypad checks tables 3-7 and 3-8 in all four combinations of
// VT52/ANSI and numeric/application keypad mode.
func TestKeypad(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, numeric, vt52Appl, ansiAppl string }{
		{"KP0", "0", "\x1b?p", "\x1bOp"},
		{"KP1", "1", "\x1b?q", "\x1bOq"},
		{"KP2", "2", "\x1b?r", "\x1bOr"},
		{"KP3", "3", "\x1b?s", "\x1bOs"},
		{"KP4", "4", "\x1b?t", "\x1bOt"},
		{"KP5", "5", "\x1b?u", "\x1bOu"},
		{"KP6", "6", "\x1b?v", "\x1bOv"},
		{"KP7", "7", "\x1b?w", "\x1bOw"},
		{"KP8", "8", "\x1b?x", "\x1bOx"},
		{"KP9", "9", "\x1b?y", "\x1bOy"},
		{"KPMINUS", "-", "\x1b?m", "\x1bOm"},
		{"KPCOMMA", ",", "\x1b?l", "\x1bOl"},
		{"KPPERIOD", ".", "\x1b?n", "\x1bOn"},
		{"ENTER", "\r", "\x1b?M", "\x1bOM"},
	}

	for _, c := range cases {
		wantKey(t, c.name, vt52Numeric, c.numeric)
		wantKey(t, c.name, ansiNumeric, c.numeric)
		wantKey(t, c.name, vt52Appl, c.vt52Appl)
		wantKey(t, c.name, ansiAppl, c.ansiAppl)
	}

	// ENTER in numeric mode is "same as RETURN key", new line mode
	// included; in application mode it is not.
	wantKey(t, "ENTER", newLine, "\r\n")
	wantKey(t, "ENTER", withModes(func(m *Modes) { m.NewLine = true; m.KeypadApplication = true }), "\x1bOM")

	pf := []struct{ name, vt52, ansi string }{
		{"PF1", "\x1bP", "\x1bOP"},
		{"PF2", "\x1bQ", "\x1bOQ"},
		{"PF3", "\x1bR", "\x1bOR"},
		{"PF4", "\x1bS", "\x1bOS"},
	}

	for _, c := range pf {
		wantKey(t, c.name, vt52Numeric, c.vt52)
		wantKey(t, c.name, vt52Appl, c.vt52)
		wantKey(t, c.name, ansiNumeric, c.ansi)
		wantKey(t, c.name, ansiAppl, c.ansi)
	}
}

// TestControlKeys checks table 3-5, CTRL with each key, in either case.
func TestControlKeys(t *testing.T) {
	t.Parallel()

	letters := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for i, c := range letters {
		want := string(rune(i + 1))
		wantKey(t, "CTRL/"+string(c), ansiNumeric, want)
		wantKey(t, "ctrl/"+string(c+'a'-'A'), vt52Appl, want)
	}

	others := []struct{ name, want string }{
		{"CTRL/SPACE", "\x00"},
		{"CTRL/@", "\x00"},
		{"CTRL/[", "\x1b"},
		{`CTRL/\`, "\x1c"},
		{"CTRL/]", "\x1d"},
		{"CTRL/~", "\x1e"},
		{"CTRL/^", "\x1e"},
		{"CTRL/?", "\x1f"},
		{"CTRL/_", "\x1f"},
	}

	for _, c := range others {
		wantKey(t, c.name, ansiAppl, c.want)
	}
}

// TestLK201Keys checks the editing and function keys a VT220 adds, which
// send ESC [ n ~ whatever the modes.
func TestLK201Keys(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, want string }{
		{"FIND", "\x1b[1~"},
		{"INSERT", "\x1b[2~"},
		{"REMOVE", "\x1b[3~"},
		{"SELECT", "\x1b[4~"},
		{"PREV", "\x1b[5~"},
		{"NEXT", "\x1b[6~"},
		{"F6", "\x1b[17~"},
		{"F7", "\x1b[18~"},
		{"F8", "\x1b[19~"},
		{"F9", "\x1b[20~"},
		{"F10", "\x1b[21~"},
		{"F11", "\x1b[23~"},
		{"F12", "\x1b[24~"},
		{"F13", "\x1b[25~"},
		{"F14", "\x1b[26~"},
		{"HELP", "\x1b[28~"},
		{"DO", "\x1b[29~"},
		{"F17", "\x1b[31~"},
		{"F18", "\x1b[32~"},
		{"F19", "\x1b[33~"},
		{"F20", "\x1b[34~"},
	}

	for _, c := range cases {
		for _, m := range []Modes{ansiNumeric, ansiCKM, vt52Appl} {
			wantKey(t, c.name, m, c.want)
		}
	}
}

// TestKeyErrors checks the refusals: BREAK, and names that aren't keys.
func TestKeyErrors(t *testing.T) {
	t.Parallel()

	if _, err := KeyCode("break", ansiNumeric); !errors.Is(err, ErrBreak) {
		t.Errorf("BREAK: %v", err)
	}

	if !IsKey("Break") || !IsKey("kp7") || !IsKey("CTRL/z") {
		t.Error("IsKey refused a key")
	}

	for _, name := range []string{"", "CTRL/", "CTRL/1", "CTRL/AB", "KP10", "F5", "GOLD", "PF5", "CTRL/RETURN"} {
		var ke *KeyError

		if _, err := KeyCode(name, ansiNumeric); !errors.As(err, &ke) || ke.Name != name {
			t.Errorf("%q: %v", name, err)
		}

		if IsKey(name) {
			t.Errorf("IsKey(%q)", name)
		}
	}
}

// TestKeyNames checks that every name KeyNames gives is a key, that the
// list is sorted, and that it has the counts expected: 7 function keys,
// BREAK, 4 cursor keys, 18 keypad keys, 21 LK201 keys, 26 CTRL letters,
// and 9 other CTRL keys.
func TestKeyNames(t *testing.T) {
	t.Parallel()

	names := KeyNames()

	if len(names) != 7+1+4+18+21+26+9 {
		t.Errorf("%d names", len(names))
	}

	if !slices.IsSorted(names) {
		t.Error("not sorted")
	}

	for _, name := range names {
		if !IsKey(name) {
			t.Errorf("%s is not a key", name)
		}
	}
}

// TestScreenKey checks that a Screen's Key follows the modes the host's
// output sets: DECKPAM and DECCKM, then DECKPNM, then VT52 mode.
func TestScreenKey(t *testing.T) {
	t.Parallel()

	s := New(80, 24)

	key := func(name, want string) {
		t.Helper()

		got, err := s.Key(name)
		if err != nil || string(got) != want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, want)
		}
	}

	key("UP", "\x1b[A")
	key("KP7", "7")

	_, _ = s.Write([]byte("\x1b=\x1b[?1h"))
	key("UP", "\x1bOA")
	key("KP7", "\x1bOw")

	_, _ = s.Write([]byte("\x1b>"))
	key("UP", "\x1b[A") // DECCKM still set, but counts only with DECKPAM
	key("KP7", "7")

	_, _ = s.Write([]byte("\x1b[?2l\x1b="))
	key("UP", "\x1bA")
	key("KP7", "\x1b?w")
	key("PF1", "\x1bP")

	_, _ = s.Write([]byte("\x1b[20h")) // LNM is an ANSI sequence: in VT52 mode it is text
	key("RETURN", "\r")
}

// TestParseKeyRepeat checks the "*n" suffix of a KEY statement's word.
func TestParseKeyRepeat(t *testing.T) {
	t.Parallel()

	good := []struct {
		word, name string
		count      int
	}{
		{"DOWN", "DOWN", 1},
		{"DOWN*5", "DOWN", 5},
		{"kp7*1", "kp7", 1},
		{"CTRL/Z*2", "CTRL/Z", 2},
	}

	for _, c := range good {
		name, count, err := ParseKeyRepeat(c.word)
		if err != nil || name != c.name || count != c.count {
			t.Errorf("%q: %q %d %v", c.word, name, count, err)
		}
	}

	for _, word := range []string{"DOWN*", "DOWN*0", "DOWN*-1", "DOWN*+2", "DOWN*x", "DOWN*2*3"} {
		if _, _, err := ParseKeyRepeat(word); err == nil {
			t.Errorf("%q accepted", word)
		}
	}
}
