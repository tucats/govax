package termscript

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Phase 143's terminal probe in this package's grammar (the phase doc's
// subtask 13). testdata/tt143/tt143.script holds the cases ttprobe.py typed
// at VMS 7.1 on simh, and vax/tt143.raw what VMS sent. ConvertTTProbe
// (tools/ttconvert's, since Phase 178) turns the DCL cases (S00 to H02)
// into a termscript script, testdata/script165/tt143.script, which `govax
// script --command` can run against the same VAX; TestTT143Compare then
// holds the capture it makes to the raw log, case by case, both read by
// ReadRecord. That checks the tool against a recording made without it.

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
! TestTT143Script writes it from testdata/tt143/tt143.script, by
! tools/ttconvert's conversion, when GOVAX_TT143_UPDATE=1. A06 is left
! out (it types Ctrl/E, simh's stop key), and so are TTQIO's cases (I00
! on: they need the TTQIO program).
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
! too, so each send here is followed by SLEEP 0.05: the WAIT after it then
! sees what ttprobe's saw, and each CASE's note falls after the last
! case's output, where ttprobe's CASE marker fell. A failed WAIT doesn't
! end its case (SET FAILURE CONTINUE). D02's last wait is for the output
! to stop, not for "$ ": the prompt may come before its second Ctrl/O.
SET KEYDELAY 50
SET TIMEOUT 20
SET FAILURE CONTINUE
INTERACT "Boot VMS, log in as SYSTEM, MOUNT DUA1: TT143, @DUA1:[000000]TT143, then at the $ prompt"
`

// tt143Convert converts the probe's script, up to its first TTQIO case
// (I00), into this package's grammar.
func tt143Convert(src string) (string, error) {
	return ConvertTTProbe(src, ConvertOptions{Header: tt143Header, Quiet: tt143Quiet, Until: "I00"})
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

	order, got, err := tt143Cases(path, capture)
	if err != nil {
		t.Fatal(err)
	}

	_, want, err := tt143Cases(tt143Raw, raw)
	if err != nil {
		t.Fatal(err)
	}

	same := 0

	for _, id := range order {
		w, ok := want[id]
		if !ok {
			t.Errorf("%s: not in the probe's log", id)

			continue
		}

		g, wc := tt143Canon(got[id]), tt143Canon(w)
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

	t.Logf("%d of %d cases the same", same, len(order))
}

// tt143Cases is a record's cases (the log's, or a capture's), each its
// bytes, by id, and their ids in order.
func tt143Cases(name string, data []byte) ([]string, map[string][]byte, error) {
	rec, err := ParseRecord(name, data)
	if err != nil {
		return nil, nil, err
	}

	var order []string

	cases := map[string][]byte{}

	for _, c := range rec.Cases {
		order = append(order, c.ID)
		cases[c.ID] = c.Bytes()
	}

	return order, cases, nil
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
// a capture written from the probe's log itself, each case between its
// CASE and END CASE notes, reads back to every case's bytes.
func TestTT143CompareSelf(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(tt143Raw)
	if err != nil {
		t.Fatal(err)
	}

	_, want, err := tt143Cases(tt143Raw, raw)
	if err != nil {
		t.Fatal(err)
	}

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
		_ = w.Event(fmt.Sprintf("%d CASE %s \"a title\"", 2*i+2, id))
		_, _ = w.Write(want[id])
		_ = w.Event(fmt.Sprintf("%d END CASE %s passed", 2*i+3, id))
	}

	_ = w.Event("script tt143.script ended, 0 failures")
	_ = w.Flush()

	gotOrder, got, err := tt143Cases("self.capture", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	if strings.Join(gotOrder, " ") != strings.Join(order, " ") {
		t.Fatalf("cases %v, want %v", gotOrder, order)
	}

	for _, id := range order {
		if len(want[id]) == 0 {
			t.Errorf("%s: nothing in the log", id)
		}

		if !bytes.Equal(got[id], want[id]) {
			t.Errorf("%s: %q, want %q", id, got[id], want[id])
		}
	}
}
