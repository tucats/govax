package anldisk_test

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/ods2/vmstime"
)

// dumpRecord matches DUMP/RECORD's line that begins a record: its number
// and length.
var dumpRecord = regexp.MustCompile(`^Record number (\d+) \(\w+\), (\d+) \(\w+\) bytes`)

// vmsUsageRecords are the records of the usage file VMS 7.1 wrote for the
// probe's clean volume, read back from case V0E's DUMP/RECORD. Each dump
// line shows up to 32 bytes as eight longwords, the highest byte of each
// on the left and the line's first longword rightmost, so a line's hex
// digits read right to left, two at a time, are its bytes in order.
func vmsUsageRecords(t *testing.T, log string) [][]byte {
	t.Helper()

	at := strings.Index(log, "#### CASE V0E ")
	send := strings.Index(log[at:], "#### SEND 'DUMP/RECORD ")
	if at < 0 || send < 0 {
		t.Fatal("no DUMP/RECORD in case V0E")
	}

	var records [][]byte

	var current []byte

	want := 0

	done := func() {
		if current != nil {
			records = append(records, current[:want])
		}
	}

	// The script's next line, MK, typed ahead, is logged where it was
	// sent: inside the dump, between two halves of a line.
	dump := strings.Replace(log[at+send:], "\n#### SEND 'MK\\r'\n", "", 1)

	for _, line := range strings.Split(dump, "\n")[2:] {
		if strings.HasPrefix(line, "$ ") || strings.HasPrefix(line, "#### ") {
			break
		}

		if m := dumpRecord.FindStringSubmatch(line); m != nil {
			done()

			want, _ = strconv.Atoi(m[2])
			current = []byte{}

			continue
		}

		// A data line: eight columns of nine characters, then the
		// characters and the offset.
		if current == nil || len(line) < 72 || strings.HasPrefix(line, "Dump of") || strings.HasPrefix(line, "File ID") {
			continue
		}

		b, err := hex.DecodeString(strings.ReplaceAll(line[:72], " ", ""))
		if err != nil {
			t.Fatalf("dump line %q: %v", line, err)
		}

		slices.Reverse(b)
		current = append(current, b...)
	}

	done()

	return records
}

// TestUsageOracle holds /USAGE's records to the file VMS 7.1 wrote for the
// probe's clean volume (ANA0, case V0E), byte for byte, but the time the
// identification record ends with.
func TestUsageOracle(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(probeLog)
	if err != nil {
		t.Fatal(err)
	}

	log := strings.NewReplacer("\r", "", "\x00", "").Replace(string(raw))
	want := vmsUsageRecords(t, log)

	if len(want) != 62 {
		t.Fatalf("%d records read from the dump, want VMS's 62", len(want))
	}

	path := filepath.Join(t.TempDir(), "probe.dsk")
	if err := damage.BuildProbeVolume(0, path, nil); err != nil {
		t.Fatal(err)
	}

	at, _ := vmstime.ParseVMSTime("10-DEC-2026 21:02:33.43")
	got := analyze(t, path).Usage(at)

	if len(got) != len(want) {
		t.Errorf("%d records, want %d", len(got), len(want))
	}

	for i := range min(len(got), len(want)) {
		g, w := got[i], want[i]
		if i == 0 && len(g) == 61 && len(w) == 61 {
			g, w = g[:53], w[:53] // the time
		}

		if !bytes.Equal(g, w) {
			t.Errorf("record %d:\n%s\nwant\n%s", i+1, dumpText(g), dumpText(w))
		}
	}
}

// dumpText is a record's bytes in hex, then as text, for a failure.
func dumpText(b []byte) string {
	return fmt.Sprintf("% x\n%q", b, b)
}
