package dclshr_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// hostFiles makes a host directory of the test's own and returns its
// path: a.txt (its first line ended by a carriage return and a line
// feed), b.lis, c.txt (no line feed after its last line), empty.txt, and
// a directory, sub.
func hostFiles(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	for name, text := range map[string]string{
		"a.txt":     "alpha one\r\nalpha two\n",
		"b.lis":     "bee\n",
		"c.txt":     "gamma",
		"empty.txt": "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	return dir
}

// TestTypeHostFiles: TYPE.EXE types host files as govax's Go TYPE does,
// through DCLSHR's DCL$M_HOST and HFSRTL, each command's output and
// $STATUS the same. MYTYPE (MYTYPE.CLD, which has no Go handler) runs
// the image; TYPE, for a host file, the Go handler. A host path, a name
// given the default type, one not there, a list (no headings), a host
// file after a volume's, /HOST, the selection qualifiers (a file they
// leave out is one not found), an empty file, a directory. A few
// results are spelled out too, so that the two can't drift together.
func TestTypeHostFiles(t *testing.T) {
	t.Parallel()

	dir := hostFiles(t)

	s := typeSystem(t)
	s.WriteText("[TEST]A.TXT", "volume alpha")
	s.Quietly("DEFINE MYTYPE_DIR SYS$SYSTEM:",
		"SET COMMAND SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]MYTYPE")

	q := func(name string) string { return `"` + dir + "/" + name + `"` }

	spelled := map[string]string{
		q("a.txt"): "alpha one\nalpha two\n",
		q("b"):     "bee\n",
		q("nosuch.txt"): "%TYPE-W-SEARCHFAIL, error searching for DIR/nosuch.txt\n" +
			"-RMS-E-FNF, file not found\n",
		q("a.txt") + "," + q("c.txt"):            "alpha one\nalpha two\ngamma\n",
		q("c.txt") + "/EXCLUDE=C.TXT":            "%TYPE-W-SEARCHFAIL, error searching for DIR/c.txt\n-RMS-E-FNF, file not found\n",
		q("c.txt") + "/BY_OWNER=[200,201]":       "%TYPE-W-SEARCHFAIL, error searching for DIR/c.txt\n-RMS-E-FNF, file not found\n",
		q("c.txt") + "/MODIFIED/BEFORE=TOMORROW": "gamma\n",
	}

	for _, args := range []string{
		q("a.txt"),
		q("b"),
		q("nosuch.txt"),
		q("a.txt") + "," + q("c.txt"),
		q("nosuch.txt") + "," + q("c.txt"),
		"A.TXT," + q("c.txt"),
		"/HOST " + q("c.txt"),
		q("c.txt") + "/HOST",
		q("c.txt") + "/EXCLUDE=C.TXT",
		q("c.txt") + "/EXCLUDE=*.LIS",
		q("c.txt") + "/EXCLUDE=[000000]C.*",
		q("c.txt") + "/EXCLUDE=[FOO]C.TXT",
		q("c.txt") + "/SINCE=TOMORROW",
		q("c.txt") + "/MODIFIED/BEFORE=TOMORROW",
		q("c.txt") + "/BACKUP/SINCE=YESTERDAY",
		q("c.txt") + "/BY_OWNER",
		q("c.txt") + "/BY_OWNER=[200,201]",
		q("empty.txt"),
		q("sub"),
	} {
		got := typeBoth(t, s, "MYTYPE "+args, dir)
		want := typeBoth(t, s, "TYPE "+args, dir)

		if got != want {
			t.Errorf("%s:\nTYPE.EXE (MYTYPE):\n%s\nGo's TYPE:\n%s", args, got, want)
		}

		if text, ok := spelled[args]; ok {
			if out, _, _ := strings.Cut(got, "$STATUS"); out != text {
				t.Errorf("MYTYPE %s:\n got %q\nwant %q", args, out, text)
			}
		}
	}
}

// typeBoth runs command on s and returns what it wrote, then "$STATUS"
// and its value, dir shown as DIR.
func typeBoth(t *testing.T, s *consoletest.System, command, dir string) string {
	t.Helper()

	out := s.Run(command)
	status := s.Run("WRITE SYS$OUTPUT $STATUS")

	return strings.ReplaceAll(out+"$STATUS "+status, dir, "DIR")
}

// TestTypeHostConfirmAndAccess: more of TYPE.EXE's host files, each the
// same as the Go TYPE's: /CONFIRM's question about a host file (YES, NO,
// QUIT; a file not there is asked about, then not found, as the open
// finds it); a directory, OPENIN with HFS$_ISDIR; a bare name that isn't
// on the host but is one of govax's own files, which HFSRTL's open
// finds as the Go TYPE's read does; and, with vax.sysprv.host on and
// SYSPRV off, OPENIN with RMS$_PRV.
func TestTypeHostConfirmAndAccess(t *testing.T) {
	t.Parallel()

	dir := hostFiles(t)

	s := typeSystem(t)
	s.Quietly("DEFINE MYTYPE_DIR SYS$SYSTEM:",
		"SET COMMAND SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]MYTYPE")

	q := func(name string) string { return `"` + dir + "/" + name + `"` }
	same := func(args, typed string) string {
		t.Helper()

		s.Console.In = strings.NewReader(typed)
		got := typeBoth(t, s, "MYTYPE "+args, dir)
		s.Console.In = strings.NewReader(typed)
		want := typeBoth(t, s, "TYPE "+args, dir)

		if got != want {
			t.Errorf("%s, typing %q:\nTYPE.EXE (MYTYPE):\n%s\nGo's TYPE:\n%s", args, typed, got, want)
		}

		return got
	}

	list := q("a.txt") + "," + q("nosuch.txt") + "," + q("c.txt") + "/CONFIRM"
	for _, typed := range []string{"y\ny\ny\n", "n\nn\ny\n", "y\nq\n", ""} {
		same(list, typed)
	}

	if got, want := same(list, "y\ny\ny\n"),
		"TYPE DIR/a.txt ? [N]: alpha one\nalpha two\n"+
			"TYPE DIR/nosuch.txt ? [N]: %TYPE-W-SEARCHFAIL, error searching for DIR/nosuch.txt\n-RMS-E-FNF, file not found\n"+
			"TYPE DIR/c.txt ? [N]: gamma\n$STATUS %X10951238\n"; got != want {
		t.Errorf("%s:\n got %q\nwant %q", list, got, want)
	}

	if got, want := same(q("sub"), ""),
		"%TYPE-W-OPENIN, error opening DIR/sub as input\n-HFS-E-ISDIR, file is a directory\n$STATUS %X10951098\n"; got != want {
		t.Errorf("a directory:\n got %q\nwant %q", got, want)
	}

	if got := same(`/HOST "startup.com"`, ""); !strings.Contains(got, "$ ") || strings.Contains(got, "%TYPE") {
		t.Errorf("govax's own startup.com, by a bare name: %q", got)
	}

	s.Console.RTL.System.HostRequiresSYSPRV = true
	s.Quietly("SET PROCESS/PRIVILEGES=NOSYSPRV")

	if got, want := same(q("a.txt"), ""),
		"%TYPE-W-OPENIN, error opening DIR/a.txt as input\n-RMS-E-PRV, insufficient privilege or file protection violation\n$STATUS %X10951098\n"; got != want {
		t.Errorf("without SYSPRV:\n got %q\nwant %q", got, want)
	}
}
