package console_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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
	dispatch(`MOUNT/WRITE DUA1 /CONTAINER="` + dsk + `"`)
	dispatch(`MOUNT/NOWRITE DUA5 /CONTAINER="` + disk + `"`)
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

// runFor114OnFTNRTL runs one of testdata/for114's programs (FOR114, the probe;
// FOR114X, the study of FLOCONFAI) on FTNRTL, its FOR$ calls passed on by
// testdata/for88's for88f.mar and testdata/for114's for114f.mar, and returns its
// output (docs/planning/PHASE-114 - FORTRAN CONVERT.md, subtask 5).
func runFor114OnFTNRTL(t *testing.T, name string) string {
	t.Helper()

	_, dispatch := wsDispatcher(t)
	dsk := filepath.Join(t.TempDir(), "ftn114.dsk")

	dispatch(`INITIALIZE/CONTAINER "` + dsk + `" /DEVICE=RD54 FOR114`)
	dispatch(`MOUNT/WRITE DUA1 /CONTAINER="` + dsk + `"`)
	dispatch("SET DEFAULT DUA1:[000000]")

	for _, source := range []string{
		filepath.Join(for114Dir, strings.ToLower(name)+".mar"),
		filepath.Join(for114Dir, "for114f.mar"),
		filepath.Join(for88Dir, "for88f.mar"),
	} {
		path, err := filepath.Abs(source)
		if err != nil {
			t.Fatal(err)
		}

		module := strings.ToUpper(strings.TrimSuffix(filepath.Base(source), ".mar"))
		dispatch(`COPY "` + path + `"/HOST ` + module + `.MAR`)

		if out := dispatch("MACRO/NOLIST " + module); out != "" {
			t.Fatalf("MACRO %s: %s", module, out)
		}
	}

	if out := dispatch("LINK/NOMAP " + name + ",FOR114F,FOR88F"); out != "" {
		t.Fatalf("LINK: %s", out)
	}

	return dispatch("RUN " + name)
}

// for114FTNRTLDifferences are the cases whose output on FTNRTL differs from
// VMS's, by the case's line, with why.
var for114FTNRTLDifferences = map[string]string{}

// TestFor114OnFTNRTL runs the probe on FTNRTL and holds every case of both parts
// to VMS's run on FORRTL (testdata/for114/vax/for114-vax.txt): FTNRTL's
// conversions in sequential, direct, and keyed statements, the unit's from OPEN
// or FOR$CONVERTnnn, and INQUIRE's answer. Part C's rows call govax's
// CVT$CONVERT_FLOAT, as TestFor114Oracle's do. With FTN114_WRITE set it keeps
// the output in that file.
func TestFor114OnFTNRTL(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	out := runFor114OnFTNRTL(t, "FOR114")

	if path := os.Getenv("FTN114_WRITE"); path != "" {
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

	for title, w := range want {
		_, expected := for114FTNRTLDifferences[title]

		switch g, ok := got[title]; {
		case !ok:
			t.Errorf("%s: not run", title)
		case g != w && !expected:
			t.Errorf("%s:\nVMS:\n%s\nFTNRTL:\n%s", title, w, g)
		case g == w && expected:
			t.Errorf("%s: expected to differ from VMS, but matches; remove it from for114FTNRTLDifferences", title)
		}
	}
}

// maskFor114X hides what in FOR114X's output is an address, which differs
// between FORRTL's image and FTNRTL's with the adapters linked in: in each
// signal array a4 (the file name's descriptor), a5 and the user PC line (the
// user PC), and the PC before the PSL. FORRTL's user PC was 0 for some failures
// where FTNRTL gives the item call's return address (the phase doc's A.9 has it
// unconfirmed), so it isn't compared either.
func maskFor114X(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "|", "\n"), "\n")
	pc := ""

	for i, line := range lines {
		name, value, ok := strings.Cut(strings.TrimSpace(line), "=")

		switch {
		case ok && name == "a0":
			n, err := strconv.ParseUint(value, 16, 32)
			if err == nil {
				pc = fmt.Sprintf("a%d", n-1)
			}
		case ok && (name == "a4" || name == "a5" || name == pc):
			lines[i] = " " + name + "=(address)"
		case strings.HasPrefix(line, "  user PC "):
			lines[i] = "  user PC (address)"
		}
	}

	return strings.Join(lines, "\n")
}

// TestFor114XOnFTNRTL runs FOR114X on FTNRTL and holds it to its run on VMS's
// FORRTL over govax (testdata/for114/vax/for114x-forrtl.txt), addresses masked:
// FLOCONFAI's signal array, with CVT$CONVERT_FLOAT's status as its second
// condition, what a failing READ leaves in its items, and a failing WRITE's
// missing record (the phase doc's A.9).
func TestFor114XOnFTNRTL(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	out := runFor114OnFTNRTL(t, "FOR114X")

	if !strings.Contains(out, "##### the end of the cases") {
		t.Errorf("FOR114X stopped before its end; its last lines:\n%s", lastLines(out, 30))
	}

	want, err := os.ReadFile(filepath.Join(for114Dir, "vax", "for114x-forrtl.txt"))
	if err != nil {
		t.Fatal(err)
	}

	if g, w := maskFor114X(out), maskFor114X(string(want)); g != w {
		t.Errorf("FOR114X on FTNRTL differs from FORRTL's run:\nFORRTL:\n%s\nFTNRTL:\n%s", w, g)
	}
}

// TestFor114DOracle runs FOR114D, round 2 (direct and keyed I/O the probe left
// out: DEFINE FILE and FOR$CONVERTnnn, relative files, REWRITE, failing direct
// and keyed statements), on VMS's FORRTL.EXE over govax, and holds it to the run
// kept in testdata/for114/vax/for114d-forrtl.txt (FORRTL's behavior, no VAX run;
// the phase doc's A.10). With FOR114D_WRITE set it rewrites that file.
func TestFor114DOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	out := strings.ReplaceAll(runFor114OnFORRTL(t, "FOR114D"), "|", "\n")
	path := filepath.Join(for114Dir, "vax", "for114d-forrtl.txt")

	if os.Getenv("FOR114D_WRITE") != "" {
		if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out, "##### the end of the cases") {
		t.Errorf("FOR114D stopped before its end; its last lines:\n%s", lastLines(out, 30))
	}

	if out != string(want) {
		t.Errorf("FOR114D's output differs from %s:\n%s", path, out)
	}
}

// TestFor114DOnFTNRTL runs FOR114D on FTNRTL and holds every case to its run on
// VMS's FORRTL over govax (testdata/for114/vax/for114d-forrtl.txt).
func TestFor114DOnFTNRTL(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	out := runFor114OnFTNRTL(t, "FOR114D")

	if !strings.Contains(out, "##### the end of the cases") {
		t.Errorf("FOR114D stopped before its end; its last lines:\n%s", lastLines(out, 30))
	}

	text, err := os.ReadFile(filepath.Join(for114Dir, "vax", "for114d-forrtl.txt"))
	if err != nil {
		t.Fatal(err)
	}

	got, want := for114Cases(out), for114Cases(string(text))
	if len(want) < 13 {
		t.Fatalf("%d cases in FORRTL's run", len(want))
	}

	for title, w := range want {
		if g, ok := got[title]; !ok {
			t.Errorf("%s: not run", title)
		} else if g != w {
			t.Errorf("%s:\nFORRTL:\n%s\nFTNRTL:\n%s", title, w, g)
		}
	}
}
