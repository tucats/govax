package edt

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// nkShown is a command as the tests write it: the sign and count, the
// verb, the entity (a string in quotes), "=buffer", and in braces I's,
// EXT's, and QUIT's text, SSEL's string, S's strings and parts, and ^'s
// code.
func nkShown(c nkCommand) string {
	var b strings.Builder

	signed := func(sign, count int) {
		switch sign {
		case 1:
			b.WriteByte('+')
		case -1:
			b.WriteByte('-')
		}

		if count >= 0 {
			fmt.Fprint(&b, count)
		}
	}

	signed(c.sign, c.count)

	switch c.verb {
	case "(":
		parts := make([]string, len(c.group))
		for i, g := range c.group {
			parts[i] = nkShown(g)
		}

		b.WriteString("(" + strings.Join(parts, " ") + ")")

		return b.String()

	case "^":
		fmt.Fprintf(&b, "^{%d}", c.code)

		return b.String()
	}

	b.WriteString(c.verb)

	if c.ent.name != "" || c.ent.isString {
		signed(c.ent.sign, c.ent.count)

		if c.ent.isString {
			b.WriteString(`"` + c.ent.str + `"`)

			switch c.ent.way {
			case 1:
				b.WriteString("ADV")
			case -1:
				b.WriteString("BACK")
			}
		} else {
			b.WriteString(c.ent.name)
		}
	}

	if c.buf != "" {
		b.WriteString("=" + c.buf)
	}

	switch nkVerbs[c.verb] {
	case synText, synRest, synString:
		b.WriteString("{" + c.text + "}")
	case synSubstitute:
		fmt.Fprintf(&b, "{%s|%s|%d}", c.s1, c.s2, c.parts)
	}

	return b.String()
}

// nkRead reads a whole line as the session does, a command at a time to
// the first error, giving the commands read and the error's message.
func nkRead(text string, stale []byte) ([]string, string) {
	r := newNKReader(text, stale)

	var got []string

	for {
		cmd, err := r.next()
		if err != nil {
			return got, err.msg
		}

		if cmd == nil {
			return got, ""
		}

		got = append(got, nkShown(*cmd))
	}
}

// TestNKReader is the command line of testdata/edt168's P01 and P02, and
// the forms of the other cases' commands: the commands read before the
// first error, and its message.
func TestNKReader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text string
		want []string
		err  string
	}{
		// P01: several commands, blanks.
		{"3C2L", []string{"3C", "2L"}, ""},
		{"BR 3C 2L", []string{"BR", "3C", "2L"}, ""},
		{"BR3C 2L", []string{"BR", "3C", "2L"}, ""},
		{" 3C", []string{"3C"}, ""},
		{"3C ", []string{"3C"}, nkErrSubcommand},
		{"", nil, ""},
		{"C C C", []string{"C", "C", "C"}, ""},

		// Signs and counts.
		{"+3C", []string{"+3C"}, ""},
		{"-+3C", []string{"+3C"}, ""},
		{"+-C", []string{"-C"}, ""},
		{"--C", []string{"-C"}, ""},
		{"0C", []string{"0C"}, ""},
		{"0L", []string{"0L"}, ""},
		{"00003C", []string{"3C"}, ""},
		{"32767C", []string{"32767C"}, ""},
		{"32768C", nil, nkErrNumeric},
		{"99999C", nil, nkErrNumeric},
		{"D32768C", nil, nkErrNumeric},

		// Repeat groups.
		{"3(C)", []string{"3(C)"}, ""},
		{"2(L C)", []string{"2(L C)"}, ""},
		{"2(2(C))", []string{"2(2(C))"}, ""},
		{"(C)", []string{"(C)"}, ""},
		{"3( C )", []string{"3(C)"}, ""},
		{"3(C", nil, nkErrParenthesis},
		{"3C)", []string{"3C"}, ""},
		{"()", []string{"()"}, ""},
		{"3()", []string{"3()"}, ""},
		{"2(-C)", []string{"2(-C)"}, ""},
		{"2-(C)", nil, nkErrSubcommand},
		{"-2(C)", []string{"2(C)"}, ""},
		{"2(66ASC)", []string{"2(66ASC)"}, ""},
		{"5(IABCDEFGHIJ^Z)", []string{"5(I{ABCDEFGHIJ})"}, ""},
		{"2(C ZZZ)", nil, nkErrSubcommand},

		// Words that are no command, and the line stopping at them.
		{"C.", []string{"C"}, nkErrSubcommand},
		{"L.", []string{"L"}, nkErrSubcommand},
		{"C.L", []string{"C"}, nkErrSubcommand},
		{".", nil, nkErrSubcommand},
		{"C;L", []string{"C"}, nkErrSubcommand},
		{";", nil, nkErrSubcommand},
		{"c", []string{"C"}, ""},
		{"l", []string{"L"}, ""},
		{"bl", []string{"BL"}, ""},
		{"el", []string{"EL"}, ""},
		{"Cl", []string{"C", "L"}, ""},
		{"ZZZ", nil, nkErrSubcommand},
		{"3ZZZ", nil, nkErrSubcommand},
		{"=", nil, nkErrSubcommand},
		{"C=X", []string{"C"}, nkErrSubcommand},
		{"L=MAIN", []string{"L"}, nkErrSubcommand},
		{"3", nil, nkErrSubcommand},
		{"-", nil, nkErrSubcommand},
		{"+", nil, nkErrSubcommand},
		{"CHG", []string{"C"}, nkErrSubcommand},
		{"CHANGE", []string{"C"}, nkErrSubcommand},

		// Verbs and their entities.
		{"D", nil, nkErrEntity},
		{"DZ", nil, nkErrEntity},
		{"D3", nil, nkErrEntity},
		{"CHGCZ", nil, nkErrEntity},
		{"DEW", []string{"DEW"}, ""},
		{"DEL", []string{"DEL"}, ""},
		{"DESEL", []string{"DESEL"}, ""},
		{"D2W", []string{"D2W"}, ""},
		{"-DC", []string{"-DC"}, ""},
		{"CHGC-BL", []string{"CHGC-BL"}, ""},
		{"3CHGCC", []string{"3CHGCC"}, ""},
		{"CHGC3C", []string{"CHGC3C"}, ""},
		{"-9TADJ4L", []string{"-9TADJ4L"}, ""},
		{"TADJ-L", []string{"TADJ-L"}, ""},
		{"D\"str\"", []string{`D"str"`}, ""},
		{"D-'str'", []string{`D-"str"`}, ""},
		{"FILLSR", []string{"FILLSR"}, ""},
		{"RW", []string{"RW"}, ""},
		{"RL", []string{"RL"}, ""},
		{"REF", []string{"REF"}, ""},
		{"RWIabc^Z", []string{"RW", "I{abc}"}, ""},
		{"EL EW", []string{"EL", "EW"}, ""},

		// Buffers.
		{"CUTL=SAVE", []string{"CUTL=SAVE"}, ""},
		{"APPEND2W=save", []string{"APPEND2W=SAVE"}, ""},
		{"CUTSR=DELETE PASTEKS\"\"", []string{"CUTSR=DELETE", "PASTE", "KS", `""`}, ""},
		{"PASTE=NONE", []string{"PASTE=NONE"}, ""},
		{"PASTE =SAVE", []string{"PASTE"}, nkErrSubcommand},
		{"PASTE=MAIN", []string{"PASTE=MAIN"}, ""},
		{"CUT=MAIN", nil, nkErrEntity},
		{"3PASTE", []string{"3PASTE"}, ""},
		{"PASTE=9", nil, nkErrSubcommand},

		// Strings.
		{`"o"`, []string{`"o"`}, ""},
		{`-"o"`, []string{`-"o"`}, ""},
		{`-2"e"`, []string{`-2"e"`}, ""},
		{`""`, []string{`""`}, ""},
		{`''`, []string{`""`}, ""},
		{`'it''s'`, []string{`"it"`, `"s"`}, ""},
		{`"a""b"`, []string{`"a"`, `"b"`}, ""},
		{`"x"BACK`, []string{`"x"BACK`}, ""},
		// A count before a signed entity (keypad mode's GOLD 10 DOWN).
		{"10+V", []string{"+10V"}, ""},
		{"3-C", []string{"-3C"}, ""},
		{"3+", nil, nkErrSubcommand},
		// FIND's preset quotes with NULs (testdata/edt170's K01).
		{"\x00x y\x00", []string{`"x y"`}, ""},
		{"\x00\x00", []string{`""`}, ""},
		{"\x00x\x00ADV", []string{`"x"ADV`}, ""},
		{`"x"ADV C`, []string{`"x"ADV`, "C"}, ""},
		{`"x" BACK`, []string{`"x"`, "BACK"}, ""},
		{`"x"BL`, []string{`"x"`, "BL"}, ""},
		{`"unclosed`, []string{`"unclosed"`}, ""},
		{`" lead"`, []string{`" lead"`}, ""},
		{`SSEL"str"`, []string{"SSEL{str}"}, ""},
		{`SSEL""`, []string{"SSEL{}"}, ""},
		{`-SSEL"x"`, []string{"-SSEL{x}"}, ""},
		{"SSEL", nil, nkErrEntity},
		{"SSEL 'line'", nil, nkErrEntity},

		// I's text.
		{"Ix^My^Z", []string{"I{x^My}"}, ""},
		{"I second^Z", []string{"I{ second}"}, ""},
		{"I^Z", []string{"I{}"}, ""},
		{"IDr. \x1a", []string{"I{Dr. }"}, ""},
		{"Iab\x1a3C", []string{"I{ab}", "3C"}, ""},
		{"I", []string{"I{}"}, ""},
		{"Ief^Z3C", []string{"I{ef}", "3C"}, ""},
		{"3Icd^Z", []string{"3I{cd}"}, ""},
		{"2(Iab^Z)", []string{"2(I{ab})"}, ""},
		{"Itext to the end", []string{"I{text to the end}"}, ""},
		{"Iab^zC", []string{"I{ab}", "C"}, ""},

		// The circumflex.
		{"^G", []string{"^{7}"}, ""},
		{"3^A", []string{"3^{1}"}, ""},
		{"^z", []string{"^{26}"}, ""},
		{"^[", []string{"^{27}"}, ""},
		{"^?", []string{"^{255}"}, ""},
		// Past anything read, a NUL less 64 (edt168d's Z05).
		{"^", []string{"^{192}"}, ""},

		// S.
		{"S/quick/slow/", []string{"S{quick|slow|3}"}, ""},
		{"2S/o/0/", []string{"2S{o|0|3}"}, ""},
		{"-S/0/O/", []string{"-S{0|O|3}"}, ""},
		{"S///", []string{"S{||3}"}, ""},
		{"S/paragraph//", []string{"S{paragraph||3}"}, ""},
		{"S//PARA/", []string{"S{|PARA|3}"}, ""},
		{"S", []string{"S{||0}"}, ""},
		{"S C", []string{"S{||0}", "C"}, ""},
		{"S*two*2*", []string{"S{two|2|3}"}, ""},
		{"S!and!&!", []string{"S{and|&|3}"}, ""},
		{"Sapb", nil, nkErrSubcommand},
		{"S/x/y", []string{"S{x|y|2}"}, ""},
		{"S/x", []string{"S{x||1}"}, ""},
		{"S1x1y1", []string{"S{x|y|3}"}, ""},
		{"SN", []string{"SN"}, ""},
		{"3SN", []string{"3SN"}, ""},
		{"SX", nil, nkErrSubcommand},

		// EXT, QUIT, and the rest.
		{"EXT TYPE 1", []string{"EXT{TYPE 1}"}, ""},
		{"EXT", []string{"EXT{}"}, ""},
		{"EXT SHOW BUFFER", []string{"EXT{SHOW BUFFER}"}, ""},
		{"EX", []string{"EX"}, ""},
		{"QUIT/SAVE", []string{"QUIT{/SAVE}"}, ""},
		{"XLATE", []string{"XLATE"}, ""},
		{"XLATEabc", []string{"XLATE"}, nkErrSubcommand},
		{"ADV BACK SEL DESEL TGSEL CLSS KS", []string{"ADV", "BACK", "SEL", "DESEL", "TGSEL", "CLSS", "KS"}, ""},
		{"DLWC DUPC DMOV", []string{"DLWC", "DUPC", "DMOV"}, ""},
		{"UNDC 2UNDW UNDL", []string{"UNDC", "2UNDW", "UNDL"}, ""},
		{"TAB TC 9TD TI", []string{"TAB", "TC", "9TD", "TI"}, ""},
		{"BELL DEFK HELP REF TOP 2SHL SHR DATE", []string{"BELL", "DEFK", "HELP", "REF", "TOP", "2SHL", "SHR", "DATE"}, ""},
		{"7ASC ASC 256ASC", []string{"7ASC", "ASC", "256ASC"}, ""},
		{"V -V 3V", []string{"V", "-V", "3V"}, ""},
		{"SEN BSEN ESEN PAR BPAR EPAR PAGE BPAGE EPAGE BR ER SR NL BW EW W",
			[]string{"SEN", "BSEN", "ESEN", "PAR", "BPAR", "EPAR", "PAGE", "BPAGE", "EPAGE", "BR", "ER", "SR", "NL", "BW", "EW", "W"}, ""},

		// P02: a key definition's words, refused here.
		{"?'Entity: '", nil, nkErrSubcommand},
		{"3?'Count: 'C", nil, nkErrSubcommand},
		{"D?'What? '", nil, nkErrEntity},
		{"?\"Double: \"", nil, nkErrSubcommand},
		{"GOLD", nil, nkErrSubcommand},
		{"GOLD C", nil, nkErrSubcommand},
		{"RESET", nil, nkErrEntity},
	}

	for _, tt := range tests {
		got, err := nkRead(tt.text, nil)
		if !reflect.DeepEqual(got, tt.want) || err != tt.err {
			t.Errorf("%q: %q, %q; want %q, %q", tt.text, got, err, tt.want, tt.err)
		}
	}
}

// TestNKCircumflexStale is testdata/edt168c's Y06: "^" at a line's end
// takes the byte after the line in the read buffer, which an earlier
// read left there.
func TestNKCircumflexStale(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text, stale string
		want        []string
	}{
		// CHANGE typed at "*", then ^ at C*: CHANGE's H.
		{"^", "^HANGE", []string{"^{8}"}},
		{"C ^", "C ^NGE", []string{"C", "^{14}"}},
		{"^A ^", "^A ^GE", []string{"^{1}", "^{7}"}},
		// edt168b: ^z, then ^ alone.
		{"^", "^z", []string{"^{26}"}},
		{"^", "^?", []string{"^{255}"}},
		{"^", "^", []string{"^{192}"}},
	}

	for _, tt := range tests {
		got, err := nkRead(tt.text, []byte(tt.stale))
		if !reflect.DeepEqual(got, tt.want) || err != "" {
			t.Errorf("%q over %q: %q, %q; want %q", tt.text, tt.stale, got, err, tt.want)
		}
	}
}

// TestReadBuffer is the session's read buffer: each line written over
// the start, the rest of a longer one kept.
func TestReadBuffer(t *testing.T) {
	t.Parallel()

	s := &session{}

	for _, step := range []struct{ text, want string }{
		{"CHANGE", "CHANGE"},
		{"^", "^HANGE"},
		{"C ^", "C ^NGE"},
		{"EXT TYPE 1", "EXT TYPE 1"},
	} {
		s.noteRead(step.text)

		if got := string(s.readBuf); got != step.want {
			t.Errorf("after %q: %q, want %q", step.text, got, step.want)
		}
	}
}
