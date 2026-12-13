package dclcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
)

// TestAppendHostFiles: APPEND takes a host file as an input or as its
// output, a text file whose lines are its records, named in double
// quotes, as COPY does: from the host to a volume, from a volume to the
// host, and with /NEW_VERSION made by COPY in either direction. SEARCH
// reads a host file the same way. A host input not there is OPENIN, its
// path quoted. (APPEND of a host file was OPENIN over RMS$_FNF for every
// one until docs/planning/PHASE-174 - RUN process.md's checklist found
// it.)
func TestAppendHostFiles(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, map[string][]string{"A.TXT": {"zero"}})
	dir := t.TempDir()

	// host is a host file's path, as the command gets it (DCL's grammar
	// takes a quoted name's quotes off); quoted is how messages name it.
	host := func(name string) string { return filepath.Join(dir, name) }
	quoted := func(name string) string { return `"` + host(name) + `"` }

	if err := os.WriteFile(host("x.txt"), []byte("line one\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(host("y.txt"), []byte("start\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	records := func(name string) string {
		t.Helper()

		got, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: name}, rms.TextRecords)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		var lines []string
		for _, r := range got {
			lines = append(lines, string(r))
		}

		return strings.Join(lines, "|")
	}

	hostText := func(name string) string {
		t.Helper()

		b, err := os.ReadFile(host(name))
		if err != nil {
			t.Fatal(err)
		}

		return string(b)
	}

	// From the host to a volume: appended, with INCOMPAT (a host file
	// is Stream_LF, as COPY would make it, and A.TXT is variable).
	_ = c.Append(AppendOptions{Inputs: []string{host("x.txt")}, Output: "A.TXT", Log: true})

	if got := records("A.TXT"); got != "zero|line one" {
		t.Errorf("A.TXT after APPEND from the host: %q\n%s", got, out)
	}

	if want := "%APPEND-S-APPENDED, " + quoted("x.txt") + " appended to DUA0:[000000]A.TXT;1 (1 record)\n"; !strings.Contains(out.String(), want) {
		t.Errorf("APPEND/LOG from the host:\n%s\nwant\n%s", out, want)
	}

	// From a volume to a host file that is there.
	out.Reset()
	_ = c.Append(AppendOptions{Inputs: []string{"A.TXT"}, Output: host("y.txt"), Log: true})

	if got := hostText("y.txt"); got != "start\nzero\nline one\n" {
		t.Errorf("y.txt after APPEND to the host: %q\n%s", got, out)
	}

	if want := " appended to " + quoted("y.txt") + " (2 records)\n"; !strings.Contains(out.String(), want) {
		t.Errorf("APPEND/LOG to the host:\n%s\nwant %q", out, want)
	}

	// One host file to another.
	out.Reset()

	if err := c.Append(AppendOptions{Inputs: []string{host("x.txt")}, Output: host("y.txt")}); err != nil {
		t.Errorf("APPEND host to host: %v\n%s", err, out)
	}

	if got := hostText("y.txt"); got != "start\nzero\nline one\nline one\n" {
		t.Errorf("y.txt after APPEND host to host: %q", got)
	}

	// /NEW_VERSION, from the host to a volume and from a volume to the
	// host.
	out.Reset()

	if err := c.Append(AppendOptions{Inputs: []string{host("x.txt")}, Output: "B.TXT", NewVersion: true, Log: true}); err != nil {
		t.Errorf("APPEND/NEW_VERSION from the host: %v\n%s", err, out)
	}

	if got := records("B.TXT"); got != "line one" {
		t.Errorf("B.TXT: %q", got)
	}

	if want := "%APPEND-S-COPIED, " + quoted("x.txt") + " copied to "; !strings.Contains(out.String(), want) {
		t.Errorf("APPEND/NEW_VERSION/LOG from the host:\n%s\nwant %q", out, want)
	}

	out.Reset()

	if err := c.Append(AppendOptions{Inputs: []string{"B.TXT"}, Output: host("z.txt"), NewVersion: true, Log: true}); err != nil {
		t.Errorf("APPEND/NEW_VERSION to the host: %v\n%s", err, out)
	}

	if got := hostText("z.txt"); got != "line one\n" {
		t.Errorf("z.txt: %q", got)
	}

	if want := "%APPEND-I-CREATED, " + quoted("z.txt") + " created\n"; !strings.Contains(out.String(), want) {
		t.Errorf("APPEND/NEW_VERSION/LOG to the host:\n%s\nwant %q", out, want)
	}

	// A host output not there, without /NEW_VERSION: OPENOUT, the path
	// quoted as it was typed.
	status, text := statusAndText(c.Append(AppendOptions{Inputs: []string{"A.TXT"}, Output: host("none.txt")}))
	if want := "APPEND-E-OPENOUT, error opening " + quoted("none.txt") + " as output\n"; !strings.HasPrefix(text, want) || status != appendOpenOutStatus {
		t.Errorf("APPEND to a missing host file: %%X%08X %q, want %q", status, text, want)
	}

	// A host input not there: OPENIN, the path quoted.
	out.Reset()

	status, _ = statusAndText(c.Append(AppendOptions{Inputs: []string{host("none.txt")}, Output: "A.TXT"}))
	if want := "%APPEND-E-OPENIN, error opening " + quoted("none.txt") + " as input\n-RMS-E-FNF, file not found\n"; out.String() != want || status != appendOpenInStatus {
		t.Errorf("APPEND of a missing host file: %%X%08X\n%q\nwant\n%q", status, out, want)
	}

	// SEARCH of a host file.
	out.Reset()

	if err := c.Search(SearchOptions{Files: []string{host("x.txt")}, Strings: []string{"ONE"}}); err != nil {
		t.Errorf("SEARCH of a host file: %v\n%s", err, out)
	}

	if !strings.Contains(out.String(), "line one") {
		t.Errorf("SEARCH of a host file:\n%s", out)
	}
}
