package termscript

import (
	"bytes"
	"strings"
	"testing"
)

// captureStep is one thing a capture test gives a CaptureWriter: output
// bytes, or (with event set) a script event's text.
type captureStep struct {
	out     string
	event   string
	isEvent bool
}

// out and event make a test's steps short to write.
func out(s string) captureStep   { return captureStep{out: s} }
func event(s string) captureStep { return captureStep{event: s, isEvent: true} }

// runCapture gives steps to a CaptureWriter, flushes it, and returns the
// capture. With bytewise, output goes in a byte at a time, which must
// make no difference.
func runCapture(t *testing.T, steps []captureStep, bytewise bool) string {
	t.Helper()

	var buf bytes.Buffer

	c := NewCaptureWriter(&buf)

	for _, s := range steps {
		if s.isEvent {
			if err := c.Event(s.event); err != nil {
				t.Fatal(err)
			}

			continue
		}

		if !bytewise {
			if _, err := c.Write([]byte(s.out)); err != nil {
				t.Fatal(err)
			}

			continue
		}

		for i := range len(s.out) {
			if _, err := c.Write([]byte{s.out[i]}); err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := c.Flush(); err != nil {
		t.Fatal(err)
	}

	return buf.String()
}

// TestCaptureLines checks the capture's tags and breaks. Each want is
// worked by hand from the phase doc's Decision 4.
func TestCaptureLines(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []captureStep
		want  string
	}{
		{
			// The phase doc's DIRECTORY example: the prompt left waiting
			// when the event comes, then the echo and the output.
			name: "directory",
			steps: []captureStep{
				out("\r\n$ "),
				event(`5 TYPE "DIRECTORY *.COM"`),
				out("DIRECTORY *.COM\r\n\r\nDirectory SYS$SYSROOT:[SYSMGR]\r\n\r\n" +
					"LOGIN.COM;1         SYSTARTUP_VMS.COM;1\r\n\r\nTotal of 2 files.\r\n$ "),
				event("6 WAIT INPUT"),
			},
			want: "|\n" +
				": $<SP>\n" +
				"# 5 TYPE \"DIRECTORY *.COM\"\n" +
				"| DIRECTORY *.COM\n" +
				"|\n" +
				"| Directory SYS$SYSROOT:[SYSMGR]\n" +
				"|\n" +
				"| LOGIN.COM;1         SYSTARTUP_VMS.COM;1\n" +
				"|\n" +
				"| Total of 2 files.\n" +
				": $<SP>\n" +
				"# 6 WAIT INPUT\n",
		},
		{
			// The phase doc's redraw: cursor movement, the scrolling
			// region, and an erase each start a line; SGR stays inline.
			name: "redraw",
			steps: []captureStep{
				out("\x1b[1;24r\x1b[24;1H\x1b[7m Buffer: MAIN\x1b[m\x1b[K\x1b[1;1HThe first line of the file"),
			},
			want: ": <ESC>[1;24r\n" +
				": <ESC>[24;1H<ESC>[7m Buffer: MAIN<ESC>[m\n" +
				": <ESC>[K\n" +
				": <ESC>[1;1HThe first line of the file\n",
		},
		{
			name:  "lone LF and LF CR",
			steps: []captureStep{out("one\ntwo\n\rthree\r\n")},
			want:  ": one<LF>\n: two<LF>\n| <CR>three\n",
		},
		{
			name:  "lone CR stays inline",
			steps: []captureStep{out("50%\r75%\r\n")},
			want:  "| 50%<CR>75%\n",
		},
		{
			// A CR pending when an event comes is written then; the LF
			// after the event is then a lone one.
			name:  "CR at an event",
			steps: []captureStep{out("abc\r"), event("E"), out("\ndef")},
			want:  ": abc<CR>\n# E\n: <LF>\n: def\n",
		},
		{
			// An unfinished escape sequence at an event is written as it
			// stands, with no break before it.
			name:  "escape at an event",
			steps: []captureStep{out("x\x1b[2"), event("E"), out("J")},
			want:  ": x<ESC>[2\n# E\n: J\n",
		},
		{
			name:  "trailing spaces",
			steps: []captureStep{out("a  \r\n \r\nb ")},
			want:  "| a <SP>\n| <SP>\n: b<SP>\n",
		},
		{
			// DECALN (ESC # 8) has an intermediate: not DECRC, no break.
			// DECSC (ESC 7) and RI (ESC M) do break.
			name:  "escape sequences with and without breaks",
			steps: []captureStep{out("a\x1b#8b\x1b7c\x1bMd\x1b(0e\x1b=f\x1b[?1hg")},
			want:  ": a<ESC>#8b\n: <ESC>7c\n: <ESC>Md<ESC>(0e<ESC>=f<ESC>[?1hg\n",
		},
		{
			name:  "8-bit CSI",
			steps: []captureStep{out("a\x9b2Jb\x9b1mc")},
			want:  ": a\n: <CSI>2Jb<CSI>1mc\n",
		},
		{
			// A control character breaks an escape sequence in progress:
			// the sequence is written as plain notation, with no break.
			name:  "broken escape sequence",
			steps: []captureStep{out("a\x1b[1\x08H")},
			want:  ": a<ESC>[1<BS>H\n",
		},
		{
			name:  "a break before a cursor move only after text",
			steps: []captureStep{out("\x1b[H\x1b[2J")},
			want:  ": <ESC>[H\n: <ESC>[2J\n",
		},
		{
			name:  "multi-line event, and an empty one",
			steps: []captureStep{event("SCREEN\n   1 |x|"), event("")},
			want:  "# SCREEN\n#    1 |x|\n#\n",
		},
		{
			name:  "less-than sign",
			steps: []captureStep{out("<DIR>\r\n")},
			want:  "| <LT>DIR>\n",
		},
	}

	for _, c := range cases {
		for _, bytewise := range []bool{false, true} {
			got := runCapture(t, c.steps, bytewise)
			if got != c.want {
				t.Errorf("%s (bytewise %v):\ngot:\n%s\nwant:\n%s", c.name, bytewise, got, c.want)
			}

			// Every case decodes back to its output.
			var all strings.Builder

			for _, s := range c.steps {
				all.WriteString(s.out)
			}

			back, err := DecodeCapture(got)
			if err != nil {
				t.Errorf("%s: DecodeCapture: %v", c.name, err)
			} else if string(back) != all.String() {
				t.Errorf("%s: DecodeCapture gave %q, want %q", c.name, back, all.String())
			}
		}
	}
}

// TestCaptureWidth checks the break at CaptureWidth, which never splits
// a token.
func TestCaptureWidth(t *testing.T) {
	t.Parallel()

	// 119 letters and an ESC: the ESC's five characters don't fit.
	text := strings.Repeat("a", CaptureWidth-1) + "\x1bc"
	got := runCapture(t, []captureStep{out(text)}, false)
	want := ": " + strings.Repeat("a", CaptureWidth-1) + "\n: <ESC>c\n"

	if got != want {
		t.Errorf("width break:\ngot  %q\nwant %q", got, want)
	}

	// 250 letters: lines of exactly CaptureWidth.
	got = runCapture(t, []captureStep{out(strings.Repeat("b", 250))}, false)
	want = ": " + strings.Repeat("b", 120) + "\n: " + strings.Repeat("b", 120) + "\n: bbbbbbbbbb\n"

	if got != want {
		t.Errorf("long line:\ngot  %q\nwant %q", got, want)
	}
}

// TestDecodeCaptureErrors checks the captures DecodeCapture refuses.
func TestDecodeCaptureErrors(t *testing.T) {
	t.Parallel()

	cases := []struct{ in, want string }{
		{"| ok\n\n", "line 2 is empty, a capture line starts with a tag"},
		{"x text\n", `line 1 starts with 'x', not a capture tag`},
		{"|text\n", "line 1 has no space after its tag"},
		{": a<BAD>\n", "line 1: <BAD> is not a name the notation knows"},
		{"| <$1>\n", "line 1: <$1> has no value, no WAIT MATCH has set it"},
	}

	for _, c := range cases {
		_, err := DecodeCapture(c.in)
		if err == nil || err.Error() != c.want {
			t.Errorf("DecodeCapture(%q): %v, want %q", c.in, err, c.want)
		}
	}

	// A capture with no newline at its end, and one of events only, are
	// fine.
	if b, err := DecodeCapture("| a\n: b"); err != nil || string(b) != "a\r\nb" {
		t.Errorf("no final newline: %q, %v", b, err)
	}

	if b, err := DecodeCapture("# only\n#\n"); err != nil || len(b) != 0 {
		t.Errorf("events only: %q, %v", b, err)
	}
}

// FuzzCaptureRoundTrip checks that a capture loses nothing, however the
// output is split into writes and wherever events fall: the fuzzer's
// bytes are the output, and each byte of cuts says where a write ends
// (odd values add an event there).
func FuzzCaptureRoundTrip(f *testing.F) {
	f.Add([]byte("\r\n$ DIR\r\n\x1b[1;1H\x1b[2Jtext \r"), []byte{3, 1, 7, 2})
	f.Add([]byte("\x1b[?1h\x1b=\x9b24;1H\n\r\x1b#8\x1b"), []byte{1, 1, 1})

	f.Fuzz(func(t *testing.T, output, cuts []byte) {
		var buf bytes.Buffer

		c := NewCaptureWriter(&buf)
		rest := output

		for _, cut := range cuts {
			n := min(int(cut>>1), len(rest))
			_, _ = c.Write(rest[:n])
			rest = rest[n:]

			if cut&1 == 1 {
				_ = c.Event("event")
			}
		}

		_, _ = c.Write(rest)
		_ = c.Flush()

		got, err := DecodeCapture(buf.String())
		if err != nil {
			t.Fatalf("DecodeCapture: %v\n%s", err, buf.String())
		}

		if !bytes.Equal(got, output) {
			t.Fatalf("round trip of %q gave %q\n%s", output, got, buf.String())
		}

		for i, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
			if strings.HasSuffix(line, " ") {
				t.Fatalf("line %d ends in a space: %q", i+1, line)
			}
		}
	})
}
