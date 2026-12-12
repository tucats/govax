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
// HELP reads keys until the space bar: the VT52 diagram first and for
// Return, each other key its page (edt168c's Y06, edt168d's Z06).
func TestChangeKeys(t *testing.T) {
	t.Parallel()

	kh := testKeyHelpOf("VT52")
	diagram := "\n" + hardcopyClear + strings.Join(kh.diagram, "\n") + "\n\r"
	goldA, _ := kh.page("GOLD A")
	leave := hardcopyReset + "\x0f\x1bG\n"

	runTranscript(t, letterLines, "\r    1       Dear Pat,\n", []step{
		typed("SET TERMINAL HCPY", ""),
		typed("CHANGE", "\r[D]ear Pat,\n"),
		typed("DEFK", "\r"+msgPressKey+"\n"),
		typed("HL", "\r\n\a"+errNotDefinable+"\n[D]ear Pat,\n\rC*L\n\r[T]he meeting is on Tuesday afternoon\n"),
		typed("DEFK", "\r"+msgPressKey+"\n"),
		typed("", "\r\n\a"+errNotDefinable+"\n[T]he meeting is on Tuesday afternoon\n"),
		typed("HELP", "\r"+diagram),
		typed("a L", "\r\n"+hardcopyReset+hardcopyPage(goldA)+leave+
			"[T]he meeting is on Tuesday afternoon\n\rC*L\n\r[i]n the second floor room.\n"),
		typed("HELP", "\r"+diagram),
		typed("", "\r\n"+hardcopyReset+diagram),
		typed("3", "\r\n"+hardcopyReset+errNotDefinable+"\n\n"+strings.Join(helpFooter, "\n")+"\n"),
		typed(" ", "\r"+leave+"[i]n the second floor room.\n"),
		typed("EX", ""),
	})
}

// TestHardcopyPage is a key's page in hardcopy change mode, as Z06 laid
// out GOLD A's: the title with two blanks before the key, dashes under
// the function, the text, two empty lines, and the lines at the foot.
func TestHardcopyPage(t *testing.T) {
	t.Parallel()

	got := hardcopyPage([]helpPage{{title: "TAB COMPUTE - (GOLD A)", text: []string{"Sets the tab level."}}})
	want := "\nTAB COMPUTE  (GOLD A)\n-----------\nSets the tab level.\n\n\n" +
		"To return to the keypad diagram, press the return key\n" +
		"To exit from HELP, press the spacebar\n" +
		"For help on any other keypad key, press the key\n"

	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestChangeAtVT100 is CHANGE at a VT52, whose screen govax hasn't:
// "Unrecognized command" (at a VT100 it is the screen's, Phases 169 and
// 170).
func TestChangeAtVT100(t *testing.T) {
	t.Parallel()

	runTranscript(t, letterLines, "\r    1       Dear Pat,\n", []step{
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
		{hardcopyClear, 2},
		{"TAB COMPUTE  (GOLD A)", 1},
		{"CTRL/C ignored", 1},
	} {
		if got := strings.Count(out, want.text); got != want.n {
			t.Errorf("%q written %d times, want %d:\n%q", want.text, got, want.n, out)
		}
	}
}
