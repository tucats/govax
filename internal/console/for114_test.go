package console_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// for114Dir is the Phase 114 probe's directory, from this package's.
var for114Dir = filepath.Join("..", "..", "testdata", "for114")

// runFor114OnFORRTL runs one of testdata/for114's programs (FOR114, the probe,
// both parts; FOR114X, the study of FLOCONFAI) on VMS's FORRTL.EXE over govax,
// so FORRTL's conversions call govax's CVT$CONVERT_FLOAT
// (docs/planning/PHASE-114 - FORTRAN CONVERT.md, subtask 4), and returns its
// output. It skips without FORRTL.EXE on a local volume.
func runFor114OnFORRTL(t *testing.T, name string) string {
	t.Helper()

	disk, file := findFORRTL(t)
	_, dispatch := wsDispatcher(t)
	dsk := filepath.Join(t.TempDir(), "for114.dsk")

	dispatch(`INITIALIZE/CONTAINER "` + dsk + `" /DEVICE=RD54 FOR114`)
	dispatch(`MOUNT/WRITE DUA1 "` + dsk + `"`)
	dispatch(`MOUNT/NOWRITE DUA5 "` + disk + `"`)
	dispatch("SET DEFAULT DUA1:[000000]")
	dispatch("DEFINE/NOLOG FORRTL DUA5:" + file)

	src, err := filepath.Abs(filepath.Join(for114Dir, strings.ToLower(name)+".mar"))
	if err != nil {
		t.Fatal(err)
	}

	// The VAX's options file names SYS$SHARE:FORRTL; here the logical name
	// FORRTL leads to the local volume's copy.
	opt := filepath.Join(t.TempDir(), "forrtl.opt")
	if err := os.WriteFile(opt, []byte("FORRTL/SHAREABLE\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	dispatch(`COPY "` + src + `"/HOST ` + name + `.MAR`)
	dispatch(`COPY "` + opt + `"/HOST FOR114O.OPT`)

	if out := dispatch("MACRO/NOLIST " + name); out != "" {
		t.Fatalf("MACRO: %s", out)
	}

	if out := dispatch("LINK/NOMAP " + name + ",FOR114O/OPTIONS"); out != "" {
		t.Fatalf("LINK: %s", out)
	}

	return dispatch("RUN " + name)
}

// for114Differences are the cases whose output differs from VMS's, by the
// case's line, with why.
var for114Differences = map[string]string{}

// for114Cases splits the probe's output into its cases. A part F case is the
// lines after its "#n title" line; a part C row is a case of one line, named by
// its "#Cn", and the status messages after the rows are one case, "msg".
func for114Cases(text string) map[string]string {
	cases := map[string]string{}
	title := ""

	// The console's output may join lines with "|", as for88's does.
	for line := range strings.SplitSeq(strings.NewReplacer("\r", "", "|", "\n").Replace(text), "\n") {
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "#C"):
			name, _, _ := strings.Cut(line, " ")
			cases[name] = line + "\n"
			title = ""
		case strings.HasPrefix(line, " msg "):
			cases["msg"] += line + "\n"
		case strings.HasPrefix(line, "#") || strings.HasPrefix(line, "##### "):
			title = line
			cases[title] += ""
		case title != "":
			cases[title] += line + "\n"
		}
	}

	return cases
}

// TestFor114Oracle runs the probe on VMS's FORRTL.EXE over govax, its
// conversions by govax's CVT$CONVERT_FLOAT, and holds every case of both
// parts to VMS's run (testdata/for114/vax/for114-vax.txt). With FOR114_WRITE
// set it keeps the output in that file.
func TestFor114Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	out := runFor114OnFORRTL(t, "FOR114")

	if path := os.Getenv("FOR114_WRITE"); path != "" {
		if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if !strings.Contains(out, "##### the end of the cases") {
		t.Errorf("the probe stopped before its end; its last lines:\n%s", lastLines(out, 30))
	}

	text, err := os.ReadFile(filepath.Join(for114Dir, "vax", "for114-vax.txt"))
	if err != nil {
		t.Fatal(err)
	}

	got, want := for114Cases(out), for114Cases(string(text))
	if len(want) < 1321+80 {
		t.Fatalf("%d cases in VMS's run", len(want))
	}

	for title, w := range want {
		_, expected := for114Differences[title]

		switch g, ok := got[title]; {
		case !ok:
			t.Errorf("%s: not run", title)
		case g != w && !expected:
			t.Errorf("%s:\nVMS:\n%s\ngovax:\n%s", title, w, g)
		case g == w && expected:
			t.Errorf("%s: expected to differ from VMS, but matches; remove it from for114Differences", title)
		}
	}
}

// TestFor114XOracle runs FOR114X, the study of what FORRTL's FLOCONFAI
// carries and what a failing READ leaves in its items, on VMS's FORRTL.EXE
// over govax, and holds it to the run kept in
// testdata/for114/vax/for114x-forrtl.txt (FORRTL's behavior, no VAX run; the
// phase doc's A.9). With FOR114X_WRITE set it rewrites that file.
func TestFor114XOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	out := strings.ReplaceAll(runFor114OnFORRTL(t, "FOR114X"), "|", "\n")
	path := filepath.Join(for114Dir, "vax", "for114x-forrtl.txt")

	if os.Getenv("FOR114X_WRITE") != "" {
		if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out, "##### the end of the cases") {
		t.Errorf("FOR114X stopped before its end; its last lines:\n%s", lastLines(out, 30))
	}

	if out != string(want) {
		t.Errorf("FOR114X's output differs from %s:\n%s", path, out)
	}
}
