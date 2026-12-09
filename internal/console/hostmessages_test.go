package console

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// The messages of a command given a host file it can't use
// (docs/planning/PHASE-157 - normalized messages.md, D.3 and D.4): a
// host file is named by its path in double quotes, over the RMS condition
// its host error means, and no message holds Go's error text. VMS has no
// host files, so these are govax's, in VMS's form: the msg157 oracle
// (internal/multitest) holds the volume files' to VMS 7.1.
//
// H is the host directory, which holds dir, a directory, and text.txt.

// hostMessageCases are each command line and what it shows. todo, for a
// command the phase has still to change, names the subtask: its output
// isn't checked.
var hostMessageCases = []struct {
	line string
	want []string
	todo string
}{
	{line: `MACRO "H/nosuch.mar"`, want: []string{
		`%MACRO-E-OPENIN, error opening "H/nosuch.mar" as input`, "-RMS-E-FNF, file not found"}},
	{line: `MACRO "H/nodir/nosuch.mar"`, want: []string{
		`%MACRO-E-OPENIN, error opening "H/nodir/nosuch.mar" as input`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `MACRO "H/dir"`, want: []string{
		`%MACRO-E-OPENIN, error opening "H/dir" as input`, "-HFS-E-ISDIR, file is a directory"}},
	{line: `LINK "H/nosuch.obj"`, want: []string{
		`%LINK-F-OPENIN, error opening "H/nosuch.obj" as input`, "-RMS-E-FNF, file not found"}},
	{line: `LINK "H/nodir/nosuch.obj"`, want: []string{
		`%LINK-F-OPENIN, error opening "H/nodir/nosuch.obj" as input`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `LINK "H/dir"`, todo: "subtask 5"},
	{line: `LIBRARY/LIST "H/nosuch.olb"`, want: []string{
		`%LIBRAR-F-OPENIN, error opening "H/nosuch.olb" as input`, "-RMS-E-FNF, file not found"}},
	{line: `ANALYZE/OBJECT "H/nosuch.obj"`, todo: "subtask 5"},
	{line: `ANALYZE/IMAGE "H/nosuch.exe"`, todo: "subtask 5"},
	{line: `FORTRAN "H/nosuch.for"`, want: []string{
		`%FORT-F-OPENIN, error opening "H/nosuch.for" as input`, "-RMS-E-FNF, file not found"}},
	{line: `PLI "H/nosuch.pli"`, want: []string{
		`%PLIG-F-OPENIN, error opening "H/nosuch.pli" as input`, "-RMS-E-FNF, file not found"}},
	{line: `PLI "H/dir"`, todo: "subtask 4"},
}

// goErrorText are the marks of Go's error text, which no message may
// hold.
var goErrorText = regexp.MustCompile(`: open |rms: |diskimage: |lbr: |no such file or directory|%!|: is a directory`)

// TestHostFileMessages runs hostMessageCases (this file's opening
// comment).
func TestHostFileMessages(t *testing.T) {
	t.Parallel()

	host := t.TempDir()
	if err := os.Mkdir(filepath.Join(host, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(host, "text.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	d, _, buf := newCommandDispatcher(t)

	for _, tc := range hostMessageCases {
		buf.Reset()

		if err := d.Dispatch(strings.ReplaceAll(tc.line, "H/", host+"/")); err != nil && !vmserrors.MessageInhibited(err) {
			buf.WriteString("%" + err.Error() + "\n")
		}

		got := strings.ReplaceAll(strings.TrimRight(strings.ReplaceAll(buf.String(), "\r", ""), "\n"), host+"/", "H/")

		if tc.todo != "" {
			continue
		}

		if m := goErrorText.FindString(got); m != "" {
			t.Errorf("%s: Go's error text (%q):\n%s", tc.line, m, got)
		}

		if want := strings.Join(tc.want, "\n"); got != want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, want)
		}
	}
}
