package edt

import (
	"strings"
	"testing"
)

// TestChangeKeys is DEFK's and HELP's key reads in hardcopy change mode,
// at a terminal that reads no keys (KeyReader), a line read standing in: a line's first
// character is the key, Return an empty line, and what follows it is
// typed ahead, shown after the next C* prompt as the driver echoes it and
// run (testdata/edt168b's X01, where DEFK took HELP's H and ELP ran).
// HELP reads keys until the space bar, each other key its page, for now
// line mode HELP's message.
func TestChangeKeys(t *testing.T) {
	t.Parallel()

	help := "\r\n" + msgHelpMissing + "\n" + msgFileName + defaultHelp + "\n"

	runTranscript(t, letterLines, "\r    1       Dear Pat,\n", []step{
		typed("SET TERMINAL HCPY", ""),
		typed("CHANGE", "\r[D]ear Pat,\n"),
		typed("DEFK", "\r"+msgPressKey+"\n"),
		typed("HL", "\r\n\a"+errNotDefinable+"\n[D]ear Pat,\n\rC*L\n\r[T]he meeting is on Tuesday afternoon\n"),
		typed("DEFK", "\r"+msgPressKey+"\n"),
		typed("", "\r\n\a"+errNotDefinable+"\n[T]he meeting is on Tuesday afternoon\n"),
		typed("HELP", help),
		typed("a L", help+"[T]he meeting is on Tuesday afternoon\n\rC*L\n\r[i]n the second floor room.\n"),
		typed("HELP", help),
		typed("", help),
		typed(" ", "\r[i]n the second floor room.\n"),
		typed("EX", ""),
	})
}

// TestChangeAtVT100 is CHANGE at a VT100 or a VT52, where it is the
// screen's (Phase 169): "Unrecognized command" until then, as it was.
func TestChangeAtVT100(t *testing.T) {
	t.Parallel()

	runTranscript(t, letterLines, "\r    1       Dear Pat,\n", []step{
		typed("CHANGE", "\r ^\nUnrecognized command\n"),
		typed("SET TERMINAL VT52", ""),
		typed("CHANGE", "\r ^\nUnrecognized command\n"),
		typed("SET TERMINAL HCPY", ""),
		typed("CHANGE", "\r[D]ear Pat,\n"),
	})
}

// keyTerminal is a fakeTerminal that reads keys (KeyReader): its key
// reads come from keys, its line reads from reads.
type keyTerminal struct {
	fakeTerminal
	keys []Input
}

func (k *keyTerminal) KeyReads() bool { return true }

func (k *keyTerminal) ReadKey() Input {
	if len(k.keys) == 0 {
		return Input{Kind: InputStopped}
	}

	in := k.keys[0]
	k.keys = k.keys[1:]

	return in
}

// TestChangeKeyReads is DEFK's and HELP's key reads at a terminal that
// reads keys: DEFK takes one key, an escape sequence whole, and the next
// line is read as a line; HELP reads keys until the space bar; a Ctrl/C
// at the key read ends DEFK, "CTRL/C ignored" after it.
func TestChangeKeyReads(t *testing.T) {
	t.Parallel()

	term := &keyTerminal{
		fakeTerminal: fakeTerminal{interactive: true, reads: []Input{
			line("SET TERMINAL HCPY"), line("CHANGE"), line("DEFK"), line("HELP"), line("DEFK"), line("EX"),
		}},
		keys: []Input{line("\x1b[A"), line("a"), line("\r"), line(" "), {Kind: InputCancelled}},
	}

	files := &fakeFiles{in: &InputFile{Name: "DUA1:[EDT]LETTER.TXT;1", Lines: letterLines}, name: "DUA1:[EDT]LETTER.TXT;2"}
	Run(term, Options{Input: "LETTER.TXT", Files: files})

	if len(term.keys) != 0 || len(term.reads) != 0 {
		t.Errorf("%d keys and %d lines left unread", len(term.keys), len(term.reads))
	}

	out := term.out.String()

	for _, want := range []struct {
		text string
		n    int
	}{
		{msgPressKey, 2},
		{errNotDefinable, 1},
		{msgHelpMissing, 3},
		{"CTRL/C ignored", 1},
	} {
		if got := strings.Count(out, want.text); got != want.n {
			t.Errorf("%q written %d times, want %d:\n%q", want.text, got, want.n, out)
		}
	}
}
