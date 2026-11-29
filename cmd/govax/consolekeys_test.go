package main

import "testing"

// press is a key pressed once.
func press(vk, char uint16) consoleKey {
	return consoleKey{Down: true, Repeat: 1, VirtualKey: vk, Char: char}
}

// translateAll runs keys through a translator and returns the bytes.
func translateAll(vtInput bool, keys ...consoleKey) string {
	k := &keyTranslator{vtInput: vtInput}

	var out []byte

	for _, e := range keys {
		out = k.translate(e, out)
	}

	return string(out)
}

func TestKeyTranslator(t *testing.T) {
	release := func(e consoleKey) consoleKey { e.Down = false; return e }
	withState := func(e consoleKey, state uint32) consoleKey { e.State = state; return e }
	repeated := func(e consoleKey, n uint16) consoleKey { e.Repeat = n; return e }

	a := press('A', 'a')

	cases := []struct {
		name    string
		vtInput bool
		keys    []consoleKey
		want    string
	}{
		{"a character, its release nothing", false, []consoleKey{a, release(a)}, "a"},
		{"repeated", false, []consoleKey{repeated(a, 3)}, "aaa"},
		{"repeat 0 is once", false, []consoleKey{repeated(a, 0)}, "a"},
		{"Return", false, []consoleKey{press(0x0D, '\r')}, "\r"},
		{"Backspace is DEL", false, []consoleKey{press(vkBack, 0x08)}, "\x7f"},
		{"CTRL/H stays", false, []consoleKey{withState(press('H', 0x08), stateLeftCtrl)}, "\x08"},
		{"CTRL/C, CTRL/Y, CTRL/Z", false, []consoleKey{press('C', 3), press('Y', 0x19), press('Z', 0x1A)}, "\x03\x19\x1a"},
		{"UTF-8", false, []consoleKey{press(0xDE, 0xE9)}, "é"},
		{"surrogate pair", false, []consoleKey{press(0, 0xD83D), press(0, 0xDE00)}, "\U0001F600"},
		{"lone second half dropped", false, []consoleKey{press(0, 0xDE00), a}, "a"},
		{"lone first half dropped", false, []consoleKey{press(0, 0xD83D), a}, "a"},
		{"arrows", false, []consoleKey{press(vkUp, 0), press(vkDown, 0), press(vkRight, 0), press(vkLeft, 0)}, "\x1b[A\x1b[B\x1b[C\x1b[D"},
		{"editing keys", false, []consoleKey{press(vkHome, 0), press(vkEnd, 0), press(vkDelete, 0), press(vkInsert, 0), press(vkPrior, 0), press(vkNext, 0)}, "\x1b[H\x1b[F\x1b[3~\x1b[2~\x1b[5~\x1b[6~"},
		{"repeated arrow", false, []consoleKey{repeated(press(vkLeft, 0), 2)}, "\x1b[D\x1b[D"},
		{"shift keys alone nothing", false, []consoleKey{press(0x10, 0), press(0x11, 0), press(vkMenu, 0)}, ""},
		{"Alt is meta", false, []consoleKey{withState(press('B', 'b'), stateLeftAlt)}, "\x1bb"},
		{"AltGr is not", false, []consoleKey{withState(press('E', 0x20AC), stateAltGraphs)}, "€"},
		{"Alt+number pad", false, []consoleKey{withState(press(0x61, 0), stateLeftAlt), withState(release(press(vkMenu, 0xE9)), stateLeftAlt)}, "é"},
		{"VT input: no-character keys dropped", true, []consoleKey{press(vkUp, 0), press(vkLeft, 0)}, ""},
		{"VT input: the console's sequence passes", true, []consoleKey{press(0, 0x1B), press(0, '['), press(0, 'A')}, "\x1b[A"},
		{"a cursor position report passes", true, []consoleKey{press(0, 0x1B), press(0, '['), press(0, '5'), press(0, ';'), press(0, '1'), press(0, 'R')}, "\x1b[5;1R"},
	}

	for _, c := range cases {
		if got := translateAll(c.vtInput, c.keys...); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
