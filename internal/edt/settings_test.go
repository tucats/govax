package edt

import (
	"slices"
	"strings"
	"testing"
)

// TestShowAtStart is testdata/edt167b's G01: every SHOW at a session's
// start, and SHOW's errors. SHOW FILES names the command's file (here
// LETTER.TXT), SHOW HELP the library's default name (the fake files find
// no library file), and SHOW VERSION govax's own text (Phase 166's Decision 13).
func TestShowAtStart(t *testing.T) {
	t.Parallel()

	steps := []step{}
	for _, c := range []struct{ cmd, want string }{
		{"SHOW AUTOREPEAT", said("autorepeat")},
		{"SHOW CASE", said("None")},
		{"SHOW COMMAND", said("")},
		{"SHOW CURSOR", said("7:14")},
		{"SHOW ENTITY WORD", said("        <LF><VT><FF><CR>")},
		{"SHOW ENTITY SENTENCE", said(".!?")},
		{"SHOW ENTITY PARAGRAPH", said("<CR><CR>")},
		{"SHOW ENTITY PAGE", said("<FF>")},
		{"SHOW ENTITY", caret(11, errEntity)},
		{"SHOW FILES", said("Input  File: LETTER.TXT\nOutput File: LETTER.TXT")},
		{"SHOW FNF", said("fnf")},
		{"SHOW HELP", said("Help file name: SYS$HELP:EDTHELP.HLB")},
		{"SHOW KEY 7", said("PAGETOP.")},
		{"SHOW KEY GOLD 7", said("EXT ?'Command: '.")},
		{"SHOW KEY CONTROL N", said(msgNoDefinition)},
		{"SHOW KEY CONTROL A", said("TC.")},
		{"SHOW KEY DELETE", said("D-C.")},
		{"SHOW KEY FUNCTION 24", said("BL.")},
		{"SHOW KEY 21", said(".")},
		{"SHOW KEY", caret(8, errNotDefinable)},
		{"SHOW KEYPAD", said("keypad")},
		{"SHOW LINES", said("22")},
		{"SHOW MODE", said("Line")},
		{"SHOW NUMBERS", said("numbers")},
		{"SHOW PARAGRAPH", said("nowps ")},
		{"SHOW PROMPT LINE", said("<CR><LF>*")},
		{"SHOW PROMPT INSERT", said("<CR><LF>" + strings.Repeat(" ", 12))},
		{"SHOW PROMPT INSERTN", said("<CR><LF>")},
		{"SHOW PROMPT QUERY", said("<CR><LF>?")},
		{"SHOW PROMPT KEYPAD", said("")},
		{"SHOW PROMPT NOKEYPAD", said("")},
		{"SHOW PROMPT HCCHANGE", said("<CR><LF>C*")},
		{"SHOW PROMPT", caret(11, errParameter)},
		{"SHOW QUIET", said("noquiet")},
		{"SHOW REPEAT", said("repeat")},
		{"SHOW SCREEN", said("80")},
		{"SHOW SEARCH", said("general begin unbounded")},
		{"SHOW SUMMARY", said("summary")},
		{"SHOW TAB", said("notab")},
		{"SHOW TERMINAL", said("VT100, scroll, noeightbit, noedit")},
		{"SHOW TEXT END", said("[EOB]")},
		{"SHOW TEXT PAGE", said("<FF>")},
		{"SHOW TRUNCATE", said("truncate")},
		{"SHOW VERIFY", said("noverify")},
		{"SHOW VERSION", said("V1 EDIT/EDT, EMULATED BY GOVAX")},
		{"SHOW WORD", said("delimiter ")},
		{"SHOW WRAP", said("nowrap")},
		{"SHOW", caret(4, errParameter)},
		{"SHOW NOSUCH", caret(5, errParameter)},
	} {
		steps = append(steps, typed(c.cmd, c.want))
	}

	runTranscriptFiles(t, listFiles(), shownList(1), steps)
}

// TestSetEach is testdata/edt167b's G02: each SET, then SHOW, the values
// refused, and what SET CASE, SET NONUMBERS, SET SCREEN, and SET TEXT END
// do to TYPE.
func TestSetEach(t *testing.T) {
	t.Parallel()

	illegal := said(errIllegal)

	runTranscriptFiles(t, listFiles(), shownList(1), []step{
		typed("SET NOAUTOREPEAT", ""),
		typed("SHOW AUTOREPEAT", said("noautorepeat")),
		typed("SET CASE UPPER", ""),
		typed("SHOW CASE", said("Upper")),
		typed("TYPE 1 THRU 2", "\r    1       'Calendar for 'Tuesday\n    2       'Staff meeting at nine, 'Glen 'Room\n"),
		typed("SET CASE LOWER", ""),
		typed("SHOW CASE", said("Lower")),
		typed("TYPE 1 THRU 2", "\r    1       C'a'l'e'n'd'a'r 'f'o'r T'u'e's'd'a'y\n"+
			"    2       S't'a'f'f 'm'e'e't'i'n'g 'a't 'n'i'n'e, G'l'e'n R'o'o'm\n"),
		typed("SET CASE NONE", ""),
		typed("SET COMMAND X.EDT", ""),
		typed("SET CURSOR 2:20", ""),
		typed("SHOW CURSOR", said("2:20")),
		typed("SET CURSOR 20:2", illegal),
		typed("SET CURSOR 0:21", ""),
		typed("SHOW CURSOR", said("0:21")),
		typed("SET CURSOR 0:22", illegal),
		typed("SET CURSOR 5", caret(12, errColon)),
		typed("SHOW CURSOR", said("0:21")),
		typed("SET ENTITY WORD ' {}[]()'", ""),
		typed("SHOW ENTITY WORD", said(" {}[]()")),
		typed(`SET ENTITY SENTENCE ".!?""'"`, ""),
		typed("SHOW ENTITY SENTENCE", said(`.!?"'`)),
		typed(`SET ENTITY PARAGRAPH "<CR><CR><CR>"`, ""),
		typed("SHOW ENTITY PARAGRAPH", said("<CR><CR><CR>")),
		typed("SET ENTITY PAGE '.HL1'", ""),
		typed("SHOW ENTITY PAGE", said(".HL1")),
		typed("SET NOFNF", ""),
		typed("SHOW FNF", said("nofnf")),
		typed("SET HELP MYHELP", said(msgHelpMissing+"\n"+msgFileName+"MYHELP")),
		typed("SHOW HELP", said("Help file name: SYS$HELP:EDTHELP.HLB")),
		typed("SET HELP", ""),
		typed("SET NOKEYPAD", ""),
		typed("SHOW KEYPAD", said("nokeypad")),
		typed("SET KEYPAD", ""),
		typed("SET LINES 10", ""),
		typed("SHOW LINES", said("10")),
		typed("SHOW CURSOR", said("0:9")),
		typed("SET LINES 0", illegal),
		typed("SET LINES 23", illegal),
		typed("SET LINES 22", ""),
		typed("SHOW CURSOR", said("0:9")),
		typed("SET MODE CHANGE", ""),
		typed("SHOW MODE", said("Change")),
		typed("SET MODE LINE", ""),
		typed("SHOW MODE", said("Line")),
		typed("SET NONUMBERS", ""),
		typed("SHOW NUMBERS", said("nonumbers")),
		typed("TYPE 1 THRU 2", "\rCalendar for Tuesday\nStaff meeting at nine, Glen Room\n"),
		typed("SET NUMBERS", ""),
		typed("SET PARAGRAPH WPS", ""),
		typed("SHOW PARAGRAPH", said("wps ")),
		typed("SET QUIET", ""),
		typed("SHOW QUIET", said("quiet")),
		typed("SET NOREPEAT", ""),
		typed("SHOW REPEAT", said("norepeat")),
		typed("SET SCREEN 40", said("\x1b[H\x1b[?3l")),
		typed("SHOW SCREEN", said("40")),
		typed("TYPE 2", "\r    2       Staff meeting at nine, Glen \nRoom\n"),
		typed("SET SCREEN 132", said("\x1b[H\x1b[?3h")),
		typed("SHOW SCREEN", said("132")),
		typed("SET SCREEN 0", illegal),
		typed("SET SCREEN 133", said("\x1b[H\x1b[?3h")),
		typed("SET SCREEN 255", said("\x1b[H\x1b[?3h")),
		typed("SET SCREEN 256", illegal),
		typed("SHOW SCREEN", said("255")),
		typed("SET SCREEN", caret(10, errNumeric)),
		typed("SET SCREEN 80", said("\x1b[H\x1b[?3l")),
		typed("SET TAB 8", ""),
		typed("SHOW TAB", said("tab size 8; tab level 1")),
		typed("SET TERMINAL HCPY", ""),
		typed("SHOW TERMINAL", said("Hardcopy, scroll, noeightbit, noedit")),
		typed("SET TERMINAL VT100", ""),
		typed("SET TERMINAL NOSCROLL", ""),
		typed("SET TERMINAL EIGHTBIT", ""),
		typed("SET TERMINAL EDIT", ""),
		typed("SHOW TERMINAL", said("VT100, noscroll, eightbit, edit")),
		typed("SET TERMINAL VT52", ""),
		typed("SHOW TERMINAL", said("VT52, noscroll, eightbit, edit")),
		typed("SET TERMINAL VT100", ""),
		typed("SET TERMINAL SCROLL", ""),
		typed("SET TERMINAL NOEIGHTBIT", ""),
		typed("SET TERMINAL NOEDIT", ""),
		typed("SHOW TERMINAL", said("VT100, scroll, noeightbit, noedit")),
		typed(`SET TEXT END "-- end --"`, ""),
		typed("SET TEXT PAGE '== page =='", ""),
		typed("SHOW TEXT END", said("-- end --")),
		typed("SHOW TEXT PAGE", said("== page ==")),
		typed("TYPE END", said("-- end --")),
		typed("SET TEXT END", caret(12, errQuoted)),
		typed("SET NOTRUNCATE", ""),
		typed("SHOW TRUNCATE", said("notruncate")),
		typed("SET VERIFY", ""),
		typed("SHOW VERIFY", said("verify")),
		typed("SET NOVERIFY", ""),
		typed("SET WORD NODELIMITER", ""),
		typed("SHOW WORD", said("nodelimiter ")),
		typed("SET WRAP 50", ""),
		typed("SHOW WRAP", said("50")),
		typed("SET WRAP 0", ""),
		typed("SHOW WRAP", said("0")),
		typed("SET WRAP 256", illegal),
		typed("SHOW WRAP", said("0")),
		typed("SET NOSUCH", caret(4, errParameter)),
		typed("SET", caret(3, errParameter)),
	})
}

// TestDefineKey is testdata/edt167b's K01: DEFINE KEY kept and shown by
// SHOW KEY, CONTROL C and CONTROL Y taken and kept (testdata/edt170's
// K02), and DEFINE's errors.
func TestDefineKey(t *testing.T) {
	t.Parallel()

	runTranscriptFiles(t, listFiles(), shownList(1), []step{
		typed(`DEFINE KEY 7 AS "+PAR."`, ""),
		typed("SHOW KEY 7", said("+PAR.")),
		typed(`DEFINE KEY GOLD Z AS "EXT EXIT."`, ""),
		typed("SHOW KEY GOLD Z", said("EXT EXIT.")),
		typed(`DEFINE KEY CONTROL N AS "?'Nokeypad: '."`, ""),
		typed("SHOW KEY CONTROL N", said("?'Nokeypad: '.")),
		typed(`DEFINE KEY CONTROL C AS "X."`, ""),
		typed(`DEFINE KEY CONTROL Y AS "X."`, ""),
		typed("SHOW KEY CONTROL Y", said("X.")),
		typed(`DEFINE KEY GOLD 5 AS "X."`, ""),
		typed(`DEFINE KEY FUNCTION 24 AS "BL."`, ""),
		typed("SHOW KEY FUNCTION 24", said("BL.")),
		typed(`DEFINE KEY 22 AS "X."`, caret(14, errNotDefinable)),
		typed("DEFINE KEY 7 AS +PAR.", caret(16, errQuoted)),
		typed("DEFINE KEY 7", caret(12, errAS)),
		typed("DEFINE MACRO", caret(12, errBufferName)),
		typed("DEFINE", caret(6, errDefine)),
	})
}

// specialLines are testdata/edt167b's SPECIAL.TXT: a line for each of
// several codes, tabs, a long line, and mixed case.
var specialLines = func() []string {
	var lines []string

	for _, c := range []int{0, 1, 7, 8, 10, 11, 12, 13, 27, 31, 127, 128, 155, 159, 160, 164, 193, 215, 252, 253, 255} {
		lines = append(lines, "Code "+itoa(c)+": x"+string([]byte{byte(c)})+"y")
	}

	return append(lines, "Tab\tat three", "1234567\tx", "12345678\ty", "\t\ttwo tabs",
		strings.Repeat("0123456789", 12), "Mixed Case Text")
}()

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}

	return itoa(n/10) + string(rune('0'+n%10))
}

// TestDisplay is testdata/edt167b's Y01: Appendix A's symbols, SET
// TERMINAL EIGHTBIT, tabs, long lines at the terminal's width and at SET
// SCREEN 40, with and without numbers, and SET CASE.
func TestDisplay(t *testing.T) {
	t.Parallel()

	files := &fakeFiles{in: &InputFile{Name: "DUA1:[EDT]SPECIAL.TXT;1", Lines: specialLines}, name: "N;1"}

	symbolsShown := []string{
		"^@", "^A", "^G", "^H", "<LF>", "<VT>", "<FF>", "<CR>", "<ESC>", "^_", "<DEL>", "<X80>",
		"<CSI>", "<APC>", "<XA0>", "<XA4>", "<A'>", "<OE>", `<u">`, `<y">`, "<XFF>",
	}
	codes := []int{0, 1, 7, 8, 10, 11, 12, 13, 27, 31, 127, 128, 155, 159, 160, 164, 193, 215, 252, 253, 255}

	var whole strings.Builder

	whole.WriteString("\r")

	for i, sym := range symbolsShown {
		whole.WriteString(row(itoa(i+1), "Code "+itoa(codes[i])+": x"+sym+"y"))
	}

	whole.WriteString(row("22", "Tab at three") + row("23", "1234567     x") + row("24", "12345678    y") +
		row("25", "            two tabs") +
		"   26       " + strings.Repeat("0123456789", 6) + "01234567\n\r" +
		"89" + strings.Repeat("0123456789", 5) + "\n" +
		row("27", "Mixed Case Text") + "[EOB]\n")

	digits := strings.Repeat("0123456789", 12)

	runTranscriptFiles(t, files, "\r"+row("1", "Code 0: x^@y"), []step{
		typed("TYPE WHOLE", whole.String()),
		typed("SET TERMINAL EIGHTBIT", ""),
		typed("TYPE 14 THRU 21", "\r"+row("14", "Code 159: x<APC>y")+row("15", "Code 160: x<XA0>y")+
			row("16", "Code 164: x<XA4>y")+row("17", "Code 193: x\xc1y")+row("18", "Code 215: x\xd7y")+
			row("19", "Code 252: x\xfcy")+row("20", "Code 253: x\xfdy")+row("21", "Code 255: x<XFF>y")),
		typed("SET TERMINAL NOEIGHTBIT", ""),
		typed("SET SCREEN 40", said("\x1b[H\x1b[?3l")),
		typed(`TYPE "0123"`, "\r   26       "+digits[:28]+"\n"+digits[28:68]+"\n"+digits[68:108]+"\n"+digits[108:]+"\n"),
		typed("SET NONUMBERS", ""),
		typed(`TYPE "0123"`, "\r"+digits[:40]+"\n"+digits[40:80]+"\n"+digits[80:]+"\n"),
		typed("TYPE 22 THRU 25", "\rTab     at three\n1234567 x\n12345678        y\n                two tabs\n"),
		typed("SET NUMBERS", ""),
		typed("SET SCREEN 80", said("\x1b[H\x1b[?3l")),
		typed("SET CASE UPPER", ""),
		typed("TYPE END-1", said("   27       'Mixed 'Case 'Text")),
		typed("SET CASE LOWER", ""),
		typed("TYPE END-1", said("   27       M'i'x'e'd C'a's'e T'e'x't")),
		typed("TYPE 19", said("   19       C'o'd'e 252: 'x'<u\">'y")),
		typed("SET CASE UPPER", ""),
		typed("TYPE 17 THRU 18", "\r"+row("17", "'Code 193: x'<A'>y")+row("18", "'Code 215: x'<OE>y")),
	})
}

// TestShortestSetWords is testdata/edt167b's Z02 for SET's and SHOW's
// words: enough letters to name one alone, W WRAP, C CURSOR, V VERIFY, VE
// VERSION, P PROMPT, K KEY.
func TestShortestSetWords(t *testing.T) {
	t.Parallel()

	bad := func(pos int) string { return caret(pos, errParameter) }

	runTranscriptFiles(t, listFiles(), shownList(1), []step{
		typed("SHOW S", bad(5)),
		typed("SHOW SC", said("80")),
		typed("SHOW SE", said("general begin unbounded")),
		typed("SHOW SU", said("summary")),
		typed("SHOW B", bad(5)),
		typed("SHOW V", said("noverify")),
		typed("SHOW VE", said("V1 EDIT/EDT, EMULATED BY GOVAX")),
		typed("SHOW VERS", said("V1 EDIT/EDT, EMULATED BY GOVAX")),
		typed("SHOW VERI", said("noverify")),
		typed("SHOW T", bad(5)),
		typed("SHOW TA", said("notab")),
		typed("SHOW TE", said("VT100, scroll, noeightbit, noedit")),
		typed("SHOW TR", said("truncate")),
		typed("SHOW W", said("nowrap")),
		typed("SHOW WO", said("delimiter ")),
		typed("SHOW WR", said("nowrap")),
		typed("SHOW K", caret(6, errNotDefinable)),
		typed("SHOW KEYP", said("keypad")),
		typed("SHOW C", said("7:14")),
		typed("SHOW CA", said("None")),
		typed("SHOW CU", said("7:14")),
		typed("SHOW CO", bad(5)),
		typed("SHOW A", bad(5)),
		typed("SHOW F", bad(5)),
		typed("SHOW FI", said("Input  File: LETTER.TXT\nOutput File: LETTER.TXT")),
		typed("SHOW FN", bad(5)),
		typed("SHOW L", said("22")),
		typed("SHOW M", said("Line")),
		typed("SHOW N", bad(5)),
		typed("SHOW P", bad(6)),
		typed("SHOW PA", said("nowps ")),
		typed("SHOW Q", said("noquiet")),
		typed("SHOW R", bad(5)),
		typed("SHOW E W", bad(5)),
		typed("SET NON", ""),
		typed("SET NONU", ""),
		typed("SHOW NU", said("nonumbers")),
		typed("SET NU", ""),
		typed("SET NOSU", ""),
		typed("SHOW SUM", said("nosummary")),
		typed("SET SU", ""),
		typed("SET SEA EXACT", ""),
		typed("SHOW SEA", said("exact begin unbounded")),
		typed("SET SCR 60", said("\x1b[H\x1b[?3l")),
		typed("SHOW SCR", said("60")),
		typed("SET TERM HCPY", ""),
		typed("SHOW TERM", said("Hardcopy, scroll, noeightbit, noedit")),
	})
}

// TestInsertPromptNoNumbers is G02's INSERT under SET NONUMBERS: the
// insert state's prompt is its CR alone.
func TestInsertPromptNoNumbers(t *testing.T) {
	t.Parallel()

	s := &session{set: defaultSettings(80, 24)}
	if got := s.insertPrompt(); got != strings.Repeat(" ", 12) {
		t.Errorf("insert prompt %q, want twelve blanks", got)
	}

	s.set.Numbers = false
	if got := s.insertPrompt(); got != "" {
		t.Errorf("insert prompt under NONUMBERS %q, want none", got)
	}
}

// TestSymbols is Appendix A's table at its edges: each C0 and C1 code,
// the reserved codes, and the letters' symbols.
func TestSymbols(t *testing.T) {
	t.Parallel()

	tests := map[byte]string{
		0x00: "^@", 0x09: "^I", 0x1C: `^\`, 0x1F: "^_", 0x0A: "<LF>", 0x1B: "<ESC>", 0x7F: "<DEL>",
		0x80: "<X80>", 0x84: "<IND>", 0x8D: "<RI>", 0x97: "<EPA>", 0x98: "<X98>", 0x9A: "<X9A>",
		0x9B: "<CSI>", 0x9C: "<ST>", 0x9F: "<APC>", 0xA0: "<XA0>", 0xA1: "<!!>", 0xA8: "<X0>",
		0xB4: "<XB4>", 0xC0: "<A`>", 0xC5: "<A*>", 0xC6: "<AE>", 0xCF: `<I">`, 0xD0: "<XD0>",
		0xD7: "<OE>", 0xDD: `<Y">`, 0xDF: "<ss>", 0xE9: "<e'>", 0xF0: "<XF0>", 0xF7: "<oe>",
		0xFD: `<y">`, 0xFE: "<XFE>", 0xFF: "<XFF>",
	}

	for c, want := range tests {
		if mcsSymbols[c] != want {
			t.Errorf("symbol of %#x %q, want %q", c, mcsSymbols[c], want)
		}
	}

	for _, c := range []byte{0xA0, 0xA4, 0xA8, 0xC1, 0xFF} {
		want := c != 0xA0 && c != 0xA4 && c != 0xFF
		if isMCSGraphic(c) != want {
			t.Errorf("isMCSGraphic(%#x) = %v", c, !want)
		}
	}
}

// TestShowFilesOutput is testdata/edt166b's B03: SHOW FILES's output file
// is "**Readonly**" under /NOOUTPUT or /READ_ONLY, and /OUTPUT's file as
// typed when it names one.
func TestShowFilesOutput(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name string
		opts Options
		want string
	}{
		{"NOOUTPUT", Options{Output: FileOption{Given: true, Negated: true}}, "**Readonly**"},
		{"READ_ONLY", Options{ReadOnly: true}, "**Readonly**"},
		{"OUTPUT", Options{Output: FileOption{Given: true, Spec: "OUT3.TXT"}}, "OUT3.TXT"},
		{"none", Options{}, "LETTER.TXT;1"},
	} {
		tr := &transcript{reads: []Input{line("SHOW FILES"), line("QUIT")}}
		c.opts.Input = "LETTER.TXT;1"
		c.opts.Files = &fakeFiles{in: letter()}
		Run(tr, c.opts)

		want := "\rInput  File: LETTER.TXT;1\nOutput File: " + c.want + "\n"
		if len(tr.outs) < 2 || tr.outs[1] != want {
			t.Errorf("%s: %q, want %q", c.name, tr.outs, want)
		}
	}
}

// TestSetPromptUsed is SET PROMPT's strings as line mode's prompts (the
// manual's EDT-197; the bytes unconfirmed, testdata/edt172's P01): the
// LINE prompt, INSERTN's under SET NONUMBERS, and INSERT's, each written
// after the read's CR, with the CR LF a default begins with or without.
func TestSetPromptUsed(t *testing.T) {
	t.Parallel()

	term := &fakeTerminal{interactive: true, reads: []Input{
		line(`SET PROMPT LINE "!!!"`),
		line("SET NONUMBERS"),
		line(`SET PROMPT INSERTN "+"`),
		line("INSERT"),
		line("a"),
		{Kind: InputEnd},
		line("SET NUMBERS"),
		line(`SET PROMPT INSERT "{"`),
		line("INSERT"),
		{Kind: InputEnd},
		line(`SHOW PROMPT LINE`),
		line("QUIT"),
	}}

	Run(term, Options{Input: "LETTER.TXT"})

	want := []string{"\r*", "\r!!!", "\r!!!", "\r!!!", "\r+", "\r+", "\r!!!", "\r!!!", "\r!!!", "\r{", "\r!!!", "\r!!!"}
	if !slices.Equal(term.prompts, want) {
		t.Errorf("prompts %q,\nwant %q", term.prompts, want)
	}

	// SET PROMPT puts CR LF before a string without it, as SHOW PROMPT
	// shows (testdata/edt172's P01).
	if out := term.out.String(); !strings.Contains(out, "\r<CR><LF>!!!\n") {
		t.Errorf("SHOW PROMPT LINE's output %q, want <CR><LF>!!!", out)
	}
}
