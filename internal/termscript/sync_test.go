package termscript

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The tests of SYNC and TYPE FILE (Decisions 7 and 11). Each expected
// listing and capture was worked out by hand before the first run.

// blindTerm is a fakeTerm that can't tell when the session waits for
// input, as a host program's pseudo-terminal can't.
type blindTerm struct{ *fakeTerm }

func (blindTerm) KnowsInput() bool { return false }

// TestSyncKnowing: on a Terminal that knows when the session waits for
// input, SYNC is WAIT INPUT, its text not looked for, and the mark moves
// to the end of the output; SYNC QUIET is WAIT INPUT too.
func TestSyncKnowing(t *testing.T) {
	t.Parallel()

	term := newFake("$ ", true, cue{on: "ONE\r", send: "ONE\r\nanswer\r\n$ ", waiting: true})
	r := runScript(t, term, Options{}, `SYNC "never"
TYPE "ONE"
SYNC "never" TIMEOUT 5
WAIT "answer" TIMEOUT 0.02 ELSE NOTE "the mark is past it"
`)

	wantFailures(t, r)
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		`# 1 SYNC "never"`,
		`# 2 TYPE "ONE"`,
		"| ONE",
		"| answer",
		": $<SP>",
		`# 3 SYNC "never" TIMEOUT 5`,
		`# 4 WAIT "answer" TIMEOUT 0.02 ELSE NOTE "the mark is past it"`,
		`# not met at line 4: "answer" not seen within 0.02 seconds, so its ELSE runs`,
		`# 4 NOTE "the mark is past it"`,
		"# script TEST ended, 0 failures",
	)

	start := time.Now()
	r = runScript(t, newFake("$ ", true), Options{}, "SYNC QUIET 10 TIMEOUT 5\n")

	if !r.OK() || time.Since(start) > 2*time.Second {
		t.Errorf("SYNC QUIET: %v after %v", r.Failures, time.Since(start))
	}
}

// TestSyncBlind: on a Terminal that can't know, SYNC is WAIT "text" and
// SYNC QUIET is WAIT QUIET.
func TestSyncBlind(t *testing.T) {
	t.Parallel()

	term := blindTerm{newFake("$ ", true, cue{on: "ONE\r", send: "ONE\r\nanswer\r\n$ ", waiting: true})}
	r := runScript(t, term, Options{}, `SET FAILURE CONTINUE
SYNC "$ " TIMEOUT 5
TYPE "ONE"
SYNC "$ " TIMEOUT 5
SYNC "never" TIMEOUT 0.02
SYNC QUIET 0.05 TIMEOUT 5
`)

	wantFailures(t, r, Failure{Line: 5, Reason: `"never" not seen within 0.02 seconds`})
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 SET FAILURE CONTINUE",
		`# 2 SYNC "$ " TIMEOUT 5`,
		`# 3 TYPE "ONE"`,
		"| ONE",
		"| answer",
		": $<SP>",
		`# 4 SYNC "$ " TIMEOUT 5`,
		`# 5 SYNC "never" TIMEOUT 0.02`,
		`# FAILED at line 5: "never" not seen within 0.02 seconds`,
		"# 6 SYNC QUIET 0.05 TIMEOUT 5",
		"# script TEST ended, 1 failure",
	)
}

// mapFiles reads TYPE FILE's files from a map, as HostFile says when one
// can't be read.
func mapFiles(files map[string]string) Includer {
	return func(name, _ string) (string, string, error) {
		src, ok := files[name]
		if !ok {
			return "", "", fmt.Errorf("the file %s can't be read", name)
		}

		return name, src, nil
	}
}

// typeFiles are the files TestTypeFile types.
var typeFiles = map[string]string{
	"f.txt":    "a<b\tc\n\nlast\n",
	"long.txt": "short\n1234567890123456789\n",
	"tabs.txt": "\t\tabc\n",
	"e.txt":    "",
	"crlf.txt": "one\r\ntwo",
}

// loadTyped loads src with typeFiles and a screen columns wide.
func loadTyped(src string, columns int) (*Script, error) {
	return ParseWith("TEST", src, LoadOptions{Include: mapIncluder(nil), ReadFile: mapFiles(typeFiles), Columns: columns})
}

// TestTypeFile: TYPE FILE is laid out as its own statement and a TYPE for
// each line, labelled with the line's number in the file, each line in
// the notation; it types each line and RETURN.
func TestTypeFile(t *testing.T) {
	t.Parallel()

	src := `PROCEDURE P f
    TYPE FILE "<$f>"
END PROCEDURE
TYPE "CREATE X"
TYPE FILE "f.txt"
KEY CTRL/Z
P "crlf.txt"
`

	sc, err := loadTyped(src, 0)
	if err != nil {
		t.Fatal(err)
	}

	wantListing(t, sc,
		`4 TYPE "CREATE X"`,
		`5 TYPE FILE "f.txt"`,
		`5.1 TYPE "a<LT>b<HT>c"`,
		`5.2 TYPE ""`,
		`5.3 TYPE "last"`,
		"6 KEY CTRL/Z",
		`7 P "crlf.txt"`,
		`7.1 TYPE FILE "crlf.txt"`,
		`7.1.1 TYPE "one"`,
		`7.1.2 TYPE "two"`,
	)

	term := newEcho()
	sc.Run(NewSession(term, Options{}))

	if want := "CREATE X\ra<b\tc\r\rlast\r\x1aone\rtwo\r"; term.typed() != want {
		t.Errorf("typed %q, want %q", term.typed(), want)
	}
}

// TestTypeFileErrors: a line that would wrap, counting a tab to the next
// multiple of 8, a file that can't be read, and one with no lines; SET
// SIZE widens the screen for the TYPE FILEs after it.
func TestTypeFileErrors(t *testing.T) {
	t.Parallel()

	errs := []struct {
		src    string
		line   int
		reason string
	}{
		{`TYPE FILE "long.txt"`, 1, "line 2 of long.txt is 19 columns wide, and a line typed on a screen 20 columns wide may be 18 at most"},
		{`TYPE FILE "tabs.txt"`, 1, "line 1 of tabs.txt is 19 columns wide, and a line typed on a screen 20 columns wide may be 18 at most"},
		{`TYPE FILE "none.txt"`, 1, "the file none.txt can't be read"},
		{`TYPE FILE "e.txt"`, 1, "the file e.txt has no lines"},
		{"SET SIZE 40 24\nSET SIZE 20 24\nTYPE FILE \"long.txt\"", 3,
			"line 2 of long.txt is 19 columns wide, and a line typed on a screen 20 columns wide may be 18 at most"},
	}

	for _, c := range errs {
		_, err := loadTyped(c.src, 20)

		var se *SyntaxError
		if !errors.As(err, &se) || se.Line != c.line || se.Reason != c.reason {
			t.Errorf("%q: %v, want line %d: %s", c.src, err, c.line, c.reason)

			if se != nil {
				t.Errorf("reason %s", se.Reason)
			}
		}
	}

	if _, err := loadTyped("SET SIZE 21 24\nTYPE FILE \"long.txt\"\n", 20); err != nil {
		t.Errorf("after SET SIZE: %v", err)
	}
}

// TestTypeFileFromHost: HostFile finds the file from the main script's
// directory.
func TestTypeFileFromHost(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lines.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	sc, err := ParseWith(filepath.Join(dir, "probe.script"), `TYPE FILE "lines.txt"`, LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}

	wantListing(t, sc, `1 TYPE FILE "lines.txt"`, `1.1 TYPE "one"`)
}
