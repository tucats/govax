package termscript

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Phase 143's terminal probe in this package's grammar (the phase doc's
// subtask 13). testdata/tt143/tt143.script holds the cases ttprobe.py typed
// at VMS 7.1 on simh, and vax/tt143.raw what VMS sent. tt143Convert turns
// the DCL cases (S00 to H02) into a termscript script,
// testdata/script165/tt143.script, which `govax script --command` can run
// against the same VAX; TestTT143Compare then holds the capture it makes
// to the raw log, case by case. That checks the tool against a recording
// made without it.

var (
	tt143Source    = filepath.Join("..", "..", "testdata", "tt143", "tt143.script")
	tt143Raw       = filepath.Join("..", "..", "testdata", "tt143", "vax", "tt143.raw")
	tt143Converted = filepath.Join("..", "..", "testdata", "script165", "tt143.script")
)

// tt143Header is the converted script's opening: how to run it, the
// probe's pacing (keys 50 ms apart, 20 seconds a WAIT), and the operator's
// part, which ttprobe left to the person before Ctrl/\ started it.
const tt143Header = `! tt143.script: Phase 143's terminal probe, its DCL cases S00 to H02, in
! the terminal scripts' grammar (README.md). Don't edit it: termscript's
! TestTT143Script writes it from testdata/tt143/tt143.script when
! GOVAX_TT143_UPDATE=1. A06 is left out (it types Ctrl/E, simh's stop
! key), and so are TTQIO's cases (they need ttprobe's WAITOR).
!
! Run it against simh's VAX, from the repository root:
!
!     govax script --command "vax <your simh .ini>" \
!         --output tt143.out testdata/script165/tt143.script
!
! At the INTERACT, attach testdata/disks/tt143-exchange.dsk at sim> as
! for the probe (testdata/tt143/README.md), boot, log in as SYSTEM,
! MOUNT DUA1: TT143, @DUA1:[000000]TT143, and at the "$ " prompt press
! Ctrl/\. Then compare the capture with the probe's log:
!
!     GOVAX_TT143_CAPTURE=$PWD/tt143.out go test -run TestTT143Compare ./internal/termscript
!
! ttprobe typed keys 50 ms apart and waited 50 ms after a SEND's last key
! too, so each SEND here is followed by SLEEP 0.05: the WAIT after it then
! sees what ttprobe's saw, and each case's NOTE falls after that case's
! output, where ttprobe's CASE marker fell. A failed WAIT doesn't end the
! run (SET FAILURE CONTINUE). D02's last wait is for the output to stop,
! not for "$ ": the prompt may come before its second Ctrl/O.
SET KEYDELAY 50
SET TIMEOUT 20
SET FAILURE CONTINUE
INTERACT "Boot VMS, log in as SYSTEM, MOUNT DUA1: TT143, @DUA1:[000000]TT143, then at the $ prompt"
`

// tt143Statement matches a probe statement: its word and the rest.
var tt143Statement = regexp.MustCompile(`^(CASE|NEEDS|SEND|WAIT|SLEEP|SENDF|WAITRE|WAITOR)\s+(.*)$`)

// tt143String matches a Python string in double quotes, and an optional
// number after it.
var tt143String = regexp.MustCompile(`^"((?:[^"\\]|\\.)*)"\s*([0-9.]+)?$`)

// tt143Convert converts the probe's script, up to its first TTQIO case
// (I00), into this package's grammar.
func tt143Convert(src string) (string, error) {
	var (
		out  strings.Builder
		cur  strings.Builder // the case being converted
		skip bool            // the case needs Ctrl/E
		id   string
	)

	out.WriteString(tt143Header)

	flush := func() {
		if id == "" {
			return
		}

		if skip {
			fmt.Fprintf(&out, "\n! %s is left out: it needs Ctrl/E, simh's stop key.\n", id)
		} else {
			out.WriteString(cur.String())
		}

		cur.Reset()
	}

	for n, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		m := tt143Statement.FindStringSubmatch(line)
		if m == nil {
			return "", fmt.Errorf("line %d: not a statement: %s", n+1, line)
		}

		word, rest := m[1], m[2]

		if word == "CASE" {
			flush()

			id, skip = strings.Fields(rest)[0], false
			if id == "I00" {
				return out.String(), nil
			}

			fmt.Fprintf(&cur, "\nNOTE \"CASE %s\"\n", strings.ReplaceAll(rest, `"`, `""`))

			continue
		}

		switch word {
		case "NEEDS":
			skip = true
		case "SLEEP":
			fmt.Fprintf(&cur, "SLEEP %s\n", rest)
		case "SEND", "WAIT":
			s := tt143String.FindStringSubmatch(rest)
			if s == nil {
				return "", fmt.Errorf("line %d: %s: not a string", n+1, word)
			}

			b, err := tt143Python(s[1])
			if err != nil {
				return "", fmt.Errorf("line %d: %w", n+1, err)
			}

			text := strings.ReplaceAll(EncodeString(b), `"`, `""`)
			if word == "SEND" {
				fmt.Fprintf(&cur, "SEND \"%s\"\nSLEEP 0.05\n", text)
			} else if s[2] != "" && tt143Quiet[id] {
				fmt.Fprintf(&cur, "WAIT QUIET 2 TIMEOUT %s\n", s[2])
			} else if s[2] != "" {
				fmt.Fprintf(&cur, "WAIT \"%s\" TIMEOUT %s\n", text, s[2])
			} else {
				fmt.Fprintf(&cur, "WAIT \"%s\"\n", text)
			}
		default:
			return "", fmt.Errorf("line %d: %s has no form here", n+1, word)
		}
	}

	return "", fmt.Errorf("no case I00 to end the DCL cases")
}

// tt143Python is the bytes of a Python string literal's body, with the
// escapes the probe uses: \r, \n, \t, \\, \", \', and \xHH.
func tt143Python(s string) ([]byte, error) {
	var b []byte

	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b = append(b, s[i])

			continue
		}

		i++
		if i == len(s) {
			return nil, fmt.Errorf("a string ends with \\")
		}

		switch s[i] {
		case 'r':
			b = append(b, '\r')
		case 'n':
			b = append(b, '\n')
		case 't':
			b = append(b, '\t')
		case 'x':
			if i+3 > len(s) {
				return nil, fmt.Errorf("a short \\x escape")
			}

			v, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				return nil, err
			}

			b = append(b, byte(v))
			i += 2
		default:
			b = append(b, s[i])
		}
	}

	return b, nil
}

// TestTT143Script checks the committed conversion against the probe's
// script, and that it parses. GOVAX_TT143_UPDATE=1 rewrites it.
func TestTT143Script(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile(tt143Source)
	if err != nil {
		t.Fatal(err)
	}

	want, err := tt143Convert(string(src))
	if err != nil {
		t.Fatal(err)
	}

	if os.Getenv("GOVAX_TT143_UPDATE") == "1" {
		if err := os.WriteFile(tt143Converted, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got, err := os.ReadFile(tt143Converted)
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != want {
		t.Errorf("%s isn't the probe's script converted: run the test with GOVAX_TT143_UPDATE=1", tt143Converted)
	}

	if _, err := Parse("tt143.script", want); err != nil {
		t.Errorf("the conversion doesn't parse: %v", err)
	}
}

// tt143Varies are the cases whose output depends on the moment, not on
// the keys: where in LONG.TXT's lines Ctrl/O takes effect (D01, D02:
// VMS writes the file as fast as it can, so how far it has got when the
// key comes is a matter of timing; on the author's first run the two
// sides matched byte for byte up to that point), whether TYPE ends before
// D02's second Ctrl/O (on the author's
// first run it did, and the prompt came before the second Ctrl/O, which
// ttprobe's WAIT still saw but termscript's mark, moved by the keys,
// doesn't), Ctrl/T's status line (the time and the counts), and a
// subprocess's write landing in a line half typed.
// tt143Quiet are the cases whose long WAIT (the one with a TIMEOUT of its
// own) becomes WAIT QUIET: in D02 the prompt may come before the second
// Ctrl/O (govax types LONG.TXT in less than ttprobe's second between
// them), and a WAIT looks only past the last keys typed, so it would never
// see that prompt. Waiting for the output to stop serves either order.
var tt143Quiet = map[string]bool{"D02": true}

var tt143Varies = map[string]bool{"D01": true, "D02": true, "E01": true, "G01": true, "G02": true}

// TestTT143Compare holds a capture of tt143.script run against simh's VAX
// (GOVAX_TT143_CAPTURE names it; the test is skipped without it) to the
// probe's log, case by case: each case's bytes, decoded from the capture,
// against the bytes VMS sent in that case's latest run in the log, with CR
// and LF runs and NULs brought to one form (the terminal's fill, and the
// moment a line feed came, aren't the tool's doing). Cases in tt143Varies
// are reported, not failed.
func TestTT143Compare(t *testing.T) {
	path := os.Getenv("GOVAX_TT143_CAPTURE")
	if path == "" {
		t.Skip("GOVAX_TT143_CAPTURE names no capture")
	}

	capture, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(tt143Raw)
	if err != nil {
		t.Fatal(err)
	}

	got, err := tt143CaptureCases(string(capture))
	if err != nil {
		t.Fatal(err)
	}

	want := tt143RawCases(raw)

	same := 0

	for _, id := range got.order {
		w, ok := want[id]
		if !ok {
			t.Errorf("%s: not in the probe's log", id)

			continue
		}

		g, wc := tt143Canon(got.cases[id]), tt143Canon(w)
		if g == wc {
			same++

			continue
		}

		i := 0
		for i < len(g) && i < len(wc) && g[i] == wc[i] {
			i++
		}

		msg := fmt.Sprintf("%s differs at byte %d:\n  capture %q\n  log     %q", id, i, tt143Around(g, i), tt143Around(wc, i))
		if tt143Varies[id] {
			t.Log("(varies) " + msg)
		} else {
			t.Error(msg)
		}
	}

	t.Logf("%d of %d cases the same", same, len(got.order))
}

// tt143Cases is a capture's cases, by id, in order.
type tt143Cases struct {
	order []string
	cases map[string][]byte
}

// tt143CaseNote matches the capture's note of a case's start.
var tt143CaseNote = regexp.MustCompile(`^# [0-9]+ NOTE "CASE ([A-Z][0-9]+) `)

// tt143CaptureCases splits a capture at its cases' notes and decodes each
// case's output.
func tt143CaptureCases(capture string) (*tt143Cases, error) {
	c := &tt143Cases{cases: map[string][]byte{}}

	var (
		id   string
		part strings.Builder
	)

	end := func() error {
		// What comes before the first case (the boot, the login) is no
		// case's.
		if id == "" {
			part.Reset()

			return nil
		}

		b, err := DecodeCapture(part.String())
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}

		c.order = append(c.order, id)
		c.cases[id] = b
		part.Reset()

		return nil
	}

	for _, line := range strings.SplitAfter(capture, "\n") {
		if m := tt143CaseNote.FindStringSubmatch(line); m != nil {
			if err := end(); err != nil {
				return nil, err
			}

			id = m[1]

			continue
		}

		// The script's end isn't part of the last case.
		if strings.HasPrefix(line, "# script ") {
			continue
		}

		part.WriteString(line)
	}

	return c, end()
}

// tt143RawCases is the log's cases, by id: the bytes after each marker,
// the markers (and the line breaks ttprobe put around them) left out. A
// case run more than once (the log keeps every run) is its latest run.
func tt143RawCases(raw []byte) map[string][]byte {
	cases := map[string][]byte{}

	var cur string

	for _, part := range bytes.Split(raw, []byte("\n#### "))[1:] {
		nl := bytes.IndexByte(part, '\n')
		if nl < 0 {
			nl = len(part)
		}

		marker, data := string(part[:nl]), part[min(nl+1, len(part)):]

		switch {
		case strings.HasPrefix(marker, "CASE "):
			cur = strings.Fields(marker)[1]
			cases[cur] = append([]byte(nil), data...)
		case strings.HasPrefix(marker, "SEND ") && cur != "":
			cases[cur] = append(cases[cur], data...)
		default:
			// SKIP, TIMEOUT, STOPPED, END: what follows isn't a case's.
			cur = ""
		}
	}

	return cases
}

// tt143Canon drops NULs (fill) and writes each run of CRs and LFs that
// holds an LF as one LF, as the probe's oracle test compares
// (internal/corevms/probe143_test.go).
func tt143Canon(b []byte) string {
	b = bytes.ReplaceAll(b, []byte{0}, nil)

	var sb strings.Builder

	for i := 0; i < len(b); {
		if b[i] != '\r' && b[i] != '\n' {
			sb.WriteByte(b[i])
			i++

			continue
		}

		j := i
		for j < len(b) && (b[j] == '\r' || b[j] == '\n') {
			j++
		}

		if bytes.IndexByte(b[i:j], '\n') >= 0 {
			sb.WriteByte('\n')
		} else {
			sb.Write(b[i:j])
		}

		i = j
	}

	return sb.String()
}

// tt143Around is up to 30 bytes of s around index i.
func tt143Around(s string, i int) string {
	return s[max(0, i-10):min(len(s), i+20)]
}

// TestTT143CompareSelf checks TestTT143Compare's machinery without simh:
// a capture written from the probe's log itself, each case after its
// note, splits and decodes back to every case's bytes.
func TestTT143CompareSelf(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(tt143Raw)
	if err != nil {
		t.Fatal(err)
	}

	want := tt143RawCases(raw)

	var (
		buf   bytes.Buffer
		order []string
	)

	w := NewCaptureWriter(&buf)
	_ = w.Event("script tt143.script started")
	_ = w.Event(`1 INTERACT "log in"`)
	_, _ = w.Write([]byte("Username: SYSTEM\r\nPassword: \r\n$ "))
	_ = w.Event("the operator handed the keyboard back")

	for i, id := range []string{"S00", "A01", "A02", "A03", "A10", "B01", "C01", "D01", "H01"} {
		order = append(order, id)
		_ = w.Event(fmt.Sprintf("%d NOTE \"CASE %s a title\"", i+1, id))
		_, _ = w.Write(want[id])
	}

	_ = w.Event("script tt143.script ended, 0 failures")
	_ = w.Flush()

	got, err := tt143CaptureCases(buf.String())
	if err != nil {
		t.Fatal(err)
	}

	if strings.Join(got.order, " ") != strings.Join(order, " ") {
		t.Fatalf("cases %v, want %v", got.order, order)
	}

	for _, id := range order {
		if len(want[id]) == 0 {
			t.Errorf("%s: nothing in the log", id)
		}

		if !bytes.Equal(got.cases[id], want[id]) {
			t.Errorf("%s: %q, want %q", id, got.cases[id], want[id])
		}
	}
}
