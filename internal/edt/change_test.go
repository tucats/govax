package edt

import "testing"

// TestChangeKeys is DEFK's and HELP's key reads in hardcopy change mode,
// a line read standing in for keys until Phase 169: a line's first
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
