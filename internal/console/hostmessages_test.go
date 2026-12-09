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
// H is the host directory, which holds dir, a directory, text.txt, and
// sources: ok.mar, ok.for, and ok.pli, which compile, and bad.for, which
// doesn't.

// hostMessageCases are each command line and what it shows. todo, for a
// command the phase has still to change, names the subtask: its output
// isn't checked.
var hostMessageCases = []struct {
	line string
	want []string
	todo string
	// last says want is the output's last line alone, after a
	// compiler's diagnostics.
	last bool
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
	{line: `LINK "H/dir"`, want: []string{
		`%LINK-F-OPENIN, error opening "H/dir" as input`, "-HFS-E-ISDIR, file is a directory"}},
	{line: `LIBRARY/LIST "H/nosuch.olb"`, want: []string{
		`%LIBRAR-F-OPENIN, error opening "H/nosuch.olb" as input`, "-RMS-E-FNF, file not found"}},
	{line: `ANALYZE/OBJECT "H/nosuch.obj"`, want: []string{
		`%ANALYZE-E-OPENIN, error opening "H/nosuch.obj" as input`, "-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `ANALYZE/IMAGE "H/nosuch.exe"`, want: []string{
		`%ANALYZE-E-OPENIN, error opening "H/nosuch.exe" as input`, "-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `ANALYZE/OBJECT/OUTPUT="H/nodir/x.anl" "H/text.txt"`, want: []string{
		`%ANALYZE-F-OPENOUT, error opening "H/nodir/x.anl" as output`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `FORTRAN "H/nosuch.for"`, want: []string{
		`%FORT-F-OPENIN, error opening "H/nosuch.for" as input`, "-RMS-E-FNF, file not found"}},
	{line: `PLI "H/nosuch.pli"`, want: []string{
		`%PLIG-F-OPENIN, error opening "H/nosuch.pli" as input`, "-RMS-E-FNF, file not found"}},
	{line: `PLI "H/dir"`, want: []string{
		`%PLIG-F-OPENIN, error opening "H/dir" as input`, "-HFS-E-ISDIR, file is a directory"}},
	{line: `MACRO/OBJECT="H/nodir/x.obj" "H/ok.mar"`, want: []string{
		`%MACRO-E-OPENOUT, error opening "H/nodir/x.obj" as output`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `MACRO/NOOBJECT/LIST="H/nodir/x.lis" "H/ok.mar"`, want: []string{
		`%MACRO-E-OPENOUT, error opening "H/nodir/x.lis" as output`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `FORTRAN/OBJECT="H/nodir/x.obj" "H/ok.for"`, want: []string{
		`%FORT-F-OPENOUT, error opening "H/nodir/x.obj" as output`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `FORTRAN/NOOBJECT/MACRO="H/nodir/x.mar" "H/ok.for"`, want: []string{
		`%FORT-F-OPENOUT, error opening "H/nodir/x.mar" as output`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `FORTRAN "H/bad.for"`, last: true, want: []string{
		`%FORT-E-ENDNOOBJ, "H/bad.for" completed with 1 diagnostic - object deleted`}},
	{line: `FORTRAN/NOOBJECT "H/bad.for"`, last: true, want: []string{
		`%FORT-E-ENDDIAGS, "H/bad.for" completed with 1 diagnostic`}},
	{line: `PLI/OBJECT="H/nodir/x.obj" "H/ok.pli"`, want: []string{
		`%PLIG-F-OPENOUT, error opening "H/nodir/x.obj" as output`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `PLI/NOOBJECT/LIST="H/nodir/x.lis" "H/ok.pli"`, want: []string{
		`%PLIG-F-OPENOUT, error opening "H/nodir/x.lis" as output`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	// DCL's @ of a host procedure (S.7: this was the host's "invalid
	// argument").
	{line: `@"H/nosuch"`, want: []string{
		`%DCL-E-OPENIN, error opening "H/nosuch.com" as input`, "-RMS-E-FNF, file not found"}},
	{line: `@"H/nodir/nosuch"`, want: []string{
		`%DCL-E-OPENIN, error opening "H/nodir/nosuch.com" as input`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	// DIRECTORY, DELETE, and RENAME work on volume files only: a host
	// name is RMS$_FNF (RMS$_DNF), or SS$_UNSUPPORTED for one that is
	// there (S.2: these were RMS$_TYP and RMS$_SYN).
	{line: `DIRECTORY "H/nosuch.txt"`, want: []string{
		`%DIRECT-E-OPENIN, error opening "H/nosuch.txt" as input`, "-RMS-E-FNF, file not found"}},
	{line: `DIRECTORY "H/text.txt"`, want: []string{
		`%DIRECT-E-OPENIN, error opening "H/text.txt" as input`, "-SYSTEM-E-UNSUPPORTED, unsupported operation or function"}},
	{line: `DELETE "H/nosuch.txt;"`, want: []string{
		`%DELETE-W-SEARCHFAIL, error searching for "H/nosuch.txt"`, "-RMS-E-FNF, file not found"}},
	{line: `DELETE "H/nodir/nosuch.txt;"`, want: []string{
		`%DELETE-W-SEARCHFAIL, error searching for "H/nodir/nosuch.txt"`, "-RMS-E-DNF, directory not found",
		"-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `RENAME "H/nosuch.txt" "H/b.txt"`, want: []string{
		`%RENAME-E-SEARCHFAIL, error searching for "H/nosuch.txt"`, "-RMS-E-FNF, file not found"}},
	// The other file commands: a host file that isn't there, or whose
	// directory isn't (COPY's second line makes X.TXT for the third);
	// DUMP of a host file that is there, which it doesn't show.
	{line: `TYPE "H/nosuch.txt"`, want: []string{
		`%TYPE-W-SEARCHFAIL, error searching for "H/nosuch.txt"`, "-RMS-E-FNF, file not found"}},
	{line: `TYPE "H/nodir/nosuch.txt"`, want: []string{
		`%TYPE-W-SEARCHFAIL, error searching for "H/nodir/nosuch.txt"`, "-RMS-E-DNF, directory not found", "-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `COPY "H/nosuch.txt" X.TXT`, want: []string{
		`%COPY-E-OPENIN, error opening "H/nosuch.txt" as input`, "-RMS-E-FNF, file not found"}},
	{line: `COPY "H/text.txt" X.TXT`},
	{line: `COPY X.TXT "H/nodir/x.txt"`, want: []string{
		`%COPY-E-OPENOUT, error opening "H/nodir/x.txt" as output`, "-RMS-E-DNF, directory not found", "-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `APPEND "H/nosuch.txt" X.TXT`, want: []string{
		`%APPEND-E-OPENIN, error opening "H/nosuch.txt" as input`, "-RMS-E-FNF, file not found"}},
	{line: `DIFFERENCES "H/nosuch.txt" "H/text.txt"`, want: []string{
		`%DIFF-F-OPENIN, error opening "H/nosuch.txt" as input`, "-RMS-E-FNF, file not found"}},
	{line: `SEARCH "H/nosuch.txt" X`, want: []string{
		`%SEARCH-W-OPENIN, error opening "H/nosuch.txt" as input`, "-RMS-E-FNF, file not found", "%SEARCH-E-NOFILE, no file found"}},
	{line: `DUMP "H/nosuch.txt"`, want: []string{
		`%DUMP-E-OPENIN, error opening "H/nosuch.txt" as input`, "-RMS-E-FNF, file not found"}},
	{line: `DUMP "H/text.txt"`, want: []string{
		`%DUMP-E-OPENIN, error opening "H/text.txt" as input`, "-SYSTEM-E-UNSUPPORTED, unsupported operation or function"}},
	{line: `CONVERT "H/nosuch.txt" X.TXT`, want: []string{
		`%CONV-F-OPENIN, error opening "H/nosuch.txt" as input`, "-RMS-E-FNF, file not found"}},
	{line: `BACKUP/LIST "H/nosuch.bck"/SAVE_SET`, want: []string{
		"Listing of save set(s)", "", `%BACKUP-F-OPENIN, error opening "H/nosuch.bck" as input`, "-RMS-E-FNF, file not found"}},
	{line: `OPEN/READ F "H/nosuch.txt"`, want: []string{
		`%DCL-E-OPENIN, error opening "H/nosuch.txt" as input`, "-RMS-E-FNF, file not found"}},
	{line: `OPEN/WRITE F "H/nodir/x.txt"`, want: []string{
		`%DCL-E-OPENOUT, error opening "H/nodir/x.txt" as output`, "-RMS-E-DNF, directory not found", "-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `SET COMMAND "H/nosuch.cld"`, want: []string{
		`%CDU-E-OPENIN, error opening "H/nosuch.cld" as input`, "-RMS-E-FNF, file not found"}},
	{line: `DIRECTORY/OUTPUT="H/nodir/x.lis" [000000]`, want: []string{
		`%DIRECT-F-OPENOUT, error opening "H/nodir/x.lis" as output`, "-RMS-E-DNF, directory not found", "-SYSTEM-W-NOSUCHFILE, no such file"}},
	{line: `TYPE/OUTPUT="H/nodir/x.lis" "H/text.txt"`, want: []string{
		`%TYPE-F-OPENOUT, error opening "H/nodir/x.lis" as output`, "-RMS-E-DNF, directory not found", "-SYSTEM-W-NOSUCHFILE, no such file"}},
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

	files := map[string]string{
		"text.txt": "hello\n",
		"ok.mar":   "\t.END\n",
		"ok.for":   "      END\n",
		"ok.pli":   "OK: PROCEDURE OPTIONS(MAIN);\nEND OK;\n",
		"bad.for":  "      X = \n      END\n",
	}

	for name, text := range files {
		if err := os.WriteFile(filepath.Join(host, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	d, c, buf := newCommandDispatcher(t)

	// A volume for a command's other file (COPY's, DIRECTORY's).
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:[000000]"); err != nil {
		t.Fatal(err)
	}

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

		if tc.last {
			got = got[strings.LastIndexByte(got, '\n')+1:]
		}

		if want := strings.Join(tc.want, "\n"); got != want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, want)
		}
	}
}
