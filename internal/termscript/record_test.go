package termscript

import (
	"strings"
	"testing"
)

// TestConvertTTProbe: each ttprobe statement's form in the script
// language, a case that NEEDS a key left out, comments kept, and Until.
func TestConvertTTProbe(t *testing.T) {
	t.Parallel()

	src := `# demo.script - a probe.

# the first case
CASE A01 a "quoted" title
SEND "SHOW TIME\r"
WAIT "$ "
SEND "\x1a"
SEND "\x1b[A\r"
WAIT "ENDMARK" 60
WAITRE "[Rr]equest +(\\d+)" 30
SENDF "REPLY/TO={1} \"ok\"\r"
WAITOR "SYSMAN> " 20 "\r"
SLEEP 2

CASE A02 needs a stop key
NEEDS ctrl-e
SEND "\x05"

CASE A03 a quiet one
SEND "TYPE LONG.TXT\r"
WAIT "$ " 10

CASE I00 not converted
SEND "X\r"
`

	got, err := ConvertTTProbe(src, ConvertOptions{Source: "demo.script", Quiet: map[string]bool{"A03": true}, Until: "I00"})
	if err != nil {
		t.Fatal(err)
	}

	want := `! Converted from demo.script by tools/ttconvert.
SET KEYDELAY 50
SET TIMEOUT 20

! demo.script - a probe.

! the first case
CASE A01 "a ""quoted"" title"
    TYPE "SHOW TIME"
    SLEEP 0.05
    WAIT "$ "
    KEY CTRL/Z
    SLEEP 0.05
    SEND "<ESC>[A<CR>"
    SLEEP 0.05
    WAIT "ENDMARK" TIMEOUT 60
    WAIT MATCH "[Rr]equest +(\d+)" TIMEOUT 30
    TYPE "REPLY/TO=<$1> ""ok"""
    SLEEP 0.05
    WAIT FIRST TIMEOUT 20
        WHEN "SYSMAN> "
        WHEN TIMEOUT
            KEY RETURN
            WAIT "SYSMAN> "
    END WAIT
    SLEEP 2
END CASE

! A02 is left out: it needs Ctrl/E, simh's stop key.

CASE A03 "a quiet one"
    TYPE "TYPE LONG.TXT"
    SLEEP 0.05
    WAIT QUIET 2 TIMEOUT 10
END CASE
`
	if got != want {
		t.Errorf("converted:\n%s\nwant:\n%s", got, want)
	}

	if _, err := Parse("demo.script", got); err != nil {
		t.Errorf("the conversion doesn't parse: %v", err)
	}

	for _, bad := range []string{"SEND \"x\"\n", "CASE A01\nFROB\n", "CASE A01\nSEND x\n", "CASE A01\nSLEEP\n"} {
		if _, err := ConvertTTProbe(bad, ConvertOptions{}); err == nil {
			t.Errorf("%q converted", bad)
		}
	}
}

// TestRecordLog: a ttprobe log's cases, each its lead and its pieces,
// the keys decoded from the SEND markers; a case run twice is its last
// run in the place of its first; a TIMEOUT's bytes are the piece's Late;
// what follows END is no case's.
func TestRecordLog(t *testing.T) {
	t.Parallel()

	log := "boot\r\n" +
		"\n#### CASE A01 the first\nlead\n#### SEND 'SHOW TIME\\r'\nSHOW TIME\r\n  13-DEC-2026\r\n$ " +
		"\n#### CASE B01 the second\n\n#### SEND '\\x1a'\nExit\r\n$ \n#### TIMEOUT 'never'\nlate" +
		"\n#### CASE A01 again\n\n#### SEND 'X\\r'\nX\r\n" +
		"\n#### END\nafter"

	rec, err := ParseRecord("demo.raw", []byte(log))
	if err != nil {
		t.Fatal(err)
	}

	if len(rec.Cases) != 2 || rec.Cases[0].ID != "A01" || rec.Cases[1].ID != "B01" {
		t.Fatalf("cases %+v", rec.Cases)
	}

	a := rec.Case("a01")
	if a.Title != "again" || len(a.Pieces) != 1 || a.Pieces[0].Keys != "X\r" || string(a.Pieces[0].Output) != "X\r\n" ||
		a.Pieces[0].Sent != `SEND 'X\r'` {
		t.Errorf("A01's last run: %+v", a)
	}

	b := rec.Case("B01")
	if p := b.Pieces[0]; p.Keys != "\x1a" || string(p.Output) != "Exit\r\n$ " || !p.TimedOut || string(p.Late) != "late" {
		t.Errorf("B01: %+v", p)
	}

	if got := string(b.Bytes()); got != "Exit\r\n$ late" {
		t.Errorf("B01's bytes: %q", got)
	}
}

// TestRecordCapture: a capture's cases, from CASE to END CASE, each
// piece at a statement that types keys (the keys TYPE spells out), the
// statements between them and the events left out of the bytes.
func TestRecordCapture(t *testing.T) {
	t.Parallel()

	capture := "# script demo.script started\n" +
		": $<SP>\n" +
		"# 1 CASE A01 \"a \"\"title\"\"\"\n" +
		"# 2 TYPE \"SHOW TIME\"\n" +
		"| SHOW TIME\n" +
		"|   13-DEC-2026\n" +
		": $<SP>\n" +
		"# 3 WAIT \"$ \"\n" +
		"# 3.1 KEY CTRL/Z\n" +
		"| Exit\n" +
		"# 4 END CASE A01 passed\n" +
		"# 5 CASE B01\n" +
		": early\n" +
		"# 6 SEND \"<ESC>[A\"\n" +
		": up\n" +
		"# 7 END CASE B01 failed\n" +
		"# script demo.script ended, 0 failures\n"

	rec, err := ParseRecord("demo.capture", []byte(capture))
	if err != nil {
		t.Fatal(err)
	}

	if len(rec.Cases) != 2 {
		t.Fatalf("cases %+v", rec.Cases)
	}

	a := rec.Case("A01")
	if a.Title != `a "title"` || len(a.Pieces) != 2 || len(a.Lead) != 0 {
		t.Fatalf("A01: %+v", a)
	}

	if p := a.Pieces[0]; p.Keys != "SHOW TIME\r" || p.Sent != `TYPE "SHOW TIME"` || string(p.Output) != "SHOW TIME\r\n  13-DEC-2026\r\n$ " {
		t.Errorf("A01's first piece: %+v", p)
	}

	if p := a.Pieces[1]; p.Keys != "" || p.Sent != "KEY CTRL/Z" || string(p.Output) != "Exit\r\n" {
		t.Errorf("A01's second piece: %+v", p)
	}

	b := rec.Case("B01")
	if string(b.Lead) != "early" || len(b.Pieces) != 1 || b.Pieces[0].Keys != "\x1b[A" || string(b.Pieces[0].Output) != "up" {
		t.Errorf("B01: %+v", b)
	}

	if strings.Join(a.Outputs(), "|") != "SHOW TIME\r\n  13-DEC-2026\r\n$ |Exit\r\n" {
		t.Errorf("A01's outputs: %q", a.Outputs())
	}

	// Nothing came straight after A01's end; "early" came straight
	// after B01's CASE statement, which follows A01's END CASE.
	if len(a.After) != 0 || len(a.Early) != 0 || string(b.Early) != "early" || b.follows != a || a.follows != nil {
		t.Errorf("A01: after %q, early %q, follows %v; B01: early %q, follows %v", a.After, a.Early, a.follows, b.Early, b.follows)
	}

	// Each case's first keys are the next thing noted after its CASE
	// statement (output isn't a note).
	if !a.keysFirst || !b.keysFirst {
		t.Errorf("keys first: A01 %v, B01 %v; want both", a.keysFirst, b.keysFirst)
	}
}

// TestParseCaptureBetweenCases: output that reaches a capture straight
// after a case's END CASE is the case's After, not lost: the echo of
// keys a case left typed ahead can come then. What follows another
// statement there (a note, a statement outside any case) is no case's.
func TestParseCaptureBetweenCases(t *testing.T) {
	const capture = "" +
		"# 1 CASE A01\n" +
		"# 2 SEND \"AB<CR>\"\n" +
		": $ AB\n" +
		"# 3 END CASE A01 passed\n" +
		"|\n" +
		"# 5 CASE A02\n" +
		": <CR>%DCL-W-IVVERB\n" +
		"# 6 TYPE \"X\"\n" +
		"| X\n" +
		"# 7 END CASE A02 passed\n" +
		": late\n" +
		"# 9 ATTACH REEL \"a.tap\" MUA0\n" +
		"| sim> ATTACH\n" +
		"# 11 CASE A03\n" +
		"# 12 TYPE \"Y\"\n" +
		"| Y\n" +
		"# 13 END CASE A03 passed\n"

	rec, err := ParseRecord("between.capture", []byte(capture))
	if err != nil {
		t.Fatal(err)
	}

	a, b, c := rec.Case("A01"), rec.Case("A02"), rec.Case("A03")
	if a == nil || b == nil || c == nil {
		t.Fatalf("cases %+v", rec.Cases)
	}

	if string(a.After) != "\r\n" || string(a.Pieces[0].Output) != "$ AB" {
		t.Errorf("A01: after %q, output %q", a.After, a.Pieces[0].Output)
	}

	if b.follows != a || string(b.Early) != "\r%DCL-W-IVVERB" || string(b.Lead) != "\r%DCL-W-IVVERB" || string(b.Pieces[0].Output) != "X\r\n" {
		t.Errorf("A02: follows %v, early %q, lead %q, output %q", b.follows, b.Early, b.Lead, b.Pieces[0].Output)
	}

	// The simulator's line follows a statement outside any case.
	if string(b.After) != "late" || c.follows != nil || len(c.Early) != 0 || len(c.Lead) != 0 {
		t.Errorf("A02's after %q; A03: follows %v, early %q, lead %q", b.After, c.follows, c.Early, c.Lead)
	}

	got := rec.Settled()
	for id, want := range map[string]string{"A01": "$ AB\r\n\r%DCL-W-IVVERB", "A02": "X\r\nlate", "A03": "Y\r\n"} {
		if string(got[id]) != want {
			t.Errorf("%s settled is %q, want %q", id, got[id], want)
		}
	}
}

// TestSettled: the output a case leaves owing (here the echo of a Return
// typed ahead, DCL's message for the line, and its next prompt) is
// counted with that case wherever the record has it: in the case
// itself, between the cases, before the next case's first keys, or
// after them. The four records differ only in where that output fell.
func TestSettled(t *testing.T) {
	const (
		head = "# 1 CASE A01\n" +
			"# 2 SEND \"AB<^U>D<CR>\"\n" +
			"| AB<NAK>\n" +
			": <CR><NUL>$ D\n"
		end  = "# 3 END CASE A01 passed\n"
		next = "# 5 CASE A02\n"
		keys = "# 6 TYPE \"SHOW TIME\"\n"
		tail = "| SHOW TIME\n" +
			"|   27-DEC-2026 12:00:00\n" +
			": <CR><NUL>$<SP>\n" +
			"# 7 END CASE A02 passed\n"

		// What A01 owes: the Return's echo, the message, the prompt.
		echo = "|\n"
		rest = "| <CR>%DCL-W-ABVERB, ambiguous command verb\n" +
			": <CR><NUL>$<SP>\n"
	)

	records := map[string]string{
		"in the case that owes it":      head + echo + rest + end + next + keys + tail,
		"the echo between the cases":    head + end + echo + next + rest + keys + tail,
		"all of it between the cases":   head + end + echo + rest + next + keys + tail,
		"before the next case's keys":   head + end + next + echo + rest + keys + tail,
		"after the next case's keys":    head + end + next + keys + echo + rest + tail,
		"split at the next case's keys": head + end + next + echo + keys + rest + tail,
		"split at the case's end":       head + echo + end + next + rest + keys + tail,
		"split three ways":              head + echo + end + rest[:strings.Index(rest, ": ")] + next + rest[strings.Index(rest, ": "):] + keys + tail,
	}

	const (
		wantA01 = "AB\x15\r\n\r\x00$ D\r\n\r%DCL-W-ABVERB, ambiguous command verb\r\n\r\x00$ "
		wantA02 = "SHOW TIME\r\n  27-DEC-2026 12:00:00\r\n\r\x00$ "
	)

	for name, capture := range records {
		rec, err := ParseRecord(name, []byte(capture))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		got := rec.Settled()
		if string(got["A01"]) != wantA01 {
			t.Errorf("%s: A01 is %q, want %q", name, got["A01"], wantA01)
		}

		if string(got["A02"]) != wantA02 {
			t.Errorf("%s: A02 is %q, want %q", name, got["A02"], wantA02)
		}
	}
}

// TestSettledUnechoed: a first piece whose keys are no echoed line (a
// KEY, control keys, one character) has only what came before it moved;
// one that isn't the capture's next line after its CASE statement has
// nothing of its output moved; and the first case keeps everything.
func TestSettledUnechoed(t *testing.T) {
	const capture = "" +
		": early\n" +
		"# 1 CASE A01\n" +
		": lead\n" +
		"# 2 TYPE \"SHOW TIME\"\n" +
		": $ SHOW TIME\n" +
		"# 3 END CASE A01 passed\n" +
		": after\n" +
		"# 5 CASE A02\n" +
		": early\n" +
		"# 6 KEY CTRL/Z\n" +
		": Exit\n" +
		"# 7 END CASE A02 passed\n" +
		"# 8 CASE A03\n" +
		"# 9 TYPE \"Y\"\n" +
		": xY\n" +
		"# 10 END CASE A03 passed\n" +
		"# 11 CASE A04\n" +
		"# 12 SLEEP 1\n" +
		": slept\n" +
		"# 13 TYPE \"SHOW TIME\"\n" +
		": $ SHOW TIME\n" +
		"# 14 END CASE A04 passed\n"

	rec, err := ParseRecord("unechoed.capture", []byte(capture))
	if err != nil {
		t.Fatal(err)
	}

	got := rec.Settled()

	for id, want := range map[string]string{
		"A01": "$ SHOW TIMEafterearly", "A02": "Exit", "A03": "xY", "A04": "$ SHOW TIME",
	} {
		if string(got[id]) != want {
			t.Errorf("%s is %q, want %q", id, got[id], want)
		}
	}
}
