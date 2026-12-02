package console

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// PCALC, the PL/I milestone program (docs/planning/PHASE-133 - PLI
// milestone.md): fcalc rewritten in VAX-11 PL/I, held to fcalc's own
// scripts. This file is its harness.

// pcalcDirectory holds PCALC's own tests: what fcalc's scripts can't
// share. pcalcSourceDirectory is PCALC's sources' (internal/pcalc/src): a
// source file, NAME.PLI, for each of fcalc's modules, an include file,
// NAME.INC, of what others use from it, and compiles.txt, the order.
var (
	pcalcDirectory       = filepath.Join("..", "..", "testdata", "pcalc")
	pcalcSourceDirectory = filepath.Join("..", "pcalc", "src")
)

// The harness (Phase 133's A.6). PCALC runs fcalc's own scripts,
// testdata/fcalc/name.in, and what it prints is held to fcalc's, name.out,
// with fcalc's name mapped where PCALC prints its own (pcalcName). Two
// scripts type lines longer than a terminal READ's 133 characters, which
// FTNRTL splits and GOVAX$PLIRTL reads whole, as FTNRTL reads a file:
// those two are held to name.file.out, fcalc's transcript of the script
// read from a file. A line whose numbers come from arithmetic done in
// another order may be compared by value (pcalcDifferences).

// pcalcName maps fcalc's name to PCALC's in fcalc's expected output: the
// prompt at a line's start, the messages' facility, and the headings of
// the files SAVE and LOG write, at a line's start or after the prompt (a
// saved file run with SET ECHO shows its heading so). Other echoed lines,
// and the files' type (.fcalc, the command language's), keep fcalc's.
func pcalcName(text string) string {
	for _, r := range pcalcNames {
		text = r.from.ReplaceAllString(text, r.to)
	}

	return text
}

// pcalcNames are pcalcName's rules, in order.
var pcalcNames = []struct {
	from *regexp.Regexp
	to   string
}{
	{regexp.MustCompile(`(?m)^fcalc> `), "pcalc> "},
	{regexp.MustCompile(`%FCALC-`), "%PCALC-"},
	{regexp.MustCompile(`(?m)^-FCALC-`), "-PCALC-"},
	{regexp.MustCompile(`(?m)^(pcalc> )?! fcalc state, saved `), "$1! pcalc state, saved "},
	{regexp.MustCompile(`(?m)^(pcalc> )?! fcalc log, opened `), "$1! pcalc log, opened "},
}

// pcalcDifference is a line of fcalc's expected output PCALC may print
// otherwise: its numbers within Tolerance of fcalc's (relatively, or
// absolutely for a number near zero), the rest of the line the same; or,
// with Tolerance 0, anything. Reason says why.
type pcalcDifference struct {
	Script    string
	Line      int // in the expected file, from 1
	Tolerance float64
	Reason    string
}

// pcalcDifferences are the lines PCALC prints otherwise than fcalc, each
// with its reason (A.4: the expectation is none).
var pcalcDifferences []pcalcDifference

// pcalcNumber is a number in a line of output.
var pcalcNumber = regexp.MustCompile(`[-+]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][-+]?[0-9]+)?`)

// sameByValue reports whether two lines are the same but for their numbers,
// each within tolerance of the other's.
func sameByValue(got, want string, tolerance float64) bool {
	if pcalcNumber.ReplaceAllString(got, "#") != pcalcNumber.ReplaceAllString(want, "#") {
		return false
	}

	gotNumbers, wantNumbers := pcalcNumber.FindAllString(got, -1), pcalcNumber.FindAllString(want, -1)

	for i := range gotNumbers {
		x, errX := strconv.ParseFloat(gotNumbers[i], 64)
		y, errY := strconv.ParseFloat(wantNumbers[i], 64)

		if errX != nil || errY != nil {
			if gotNumbers[i] != wantNumbers[i] {
				return false
			}

			continue
		}

		if math.Abs(x-y) > tolerance*math.Max(1, math.Max(math.Abs(x), math.Abs(y))) {
			return false
		}
	}

	return true
}

// comparePcalc holds what PCALC printed to what fcalc's expected file says
// (mapped), line by line, with pcalcDifferences' lines compared as they
// say; it returns a description of the first lines that differ, or "".
func comparePcalc(script, got, want string) string {
	gotLines := strings.Split(got, "\n")
	wantLines := strings.Split(want, "\n")

	var problems []string

	for i := 0; i < max(len(gotLines), len(wantLines)); i++ {
		var g, w string

		if i < len(gotLines) {
			g = gotLines[i]
		}

		if i < len(wantLines) {
			w = wantLines[i]
		}

		if g == w {
			continue
		}

		allowed := false

		for _, d := range pcalcDifferences {
			if d.Script == script && d.Line == i+1 && (d.Tolerance == 0 || sameByValue(g, w, d.Tolerance)) {
				allowed = true
			}
		}

		if !allowed {
			problems = append(problems, fmt.Sprintf("line %d:\n  got  %q\n  want %q", i+1, g, w))
			if len(problems) == 10 {
				break
			}
		}
	}

	return strings.Join(problems, "\n")
}

// pcalcOrder is PCALC's sources' order, compiles.txt's, the main program
// last; ok is false until PCALC has a main program.
func pcalcOrder(t *testing.T) (order []string, ok bool) {
	t.Helper()

	text, err := os.ReadFile(filepath.Join(pcalcSourceDirectory, "compiles.txt"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}

	if err != nil {
		t.Fatal(err)
	}

	order = strings.Fields(string(text))

	return order, len(order) > 0 && order[len(order)-1] == "PCALC"
}

// buildPcalc copies PCALC's sources and include files to the volume, and
// fcalc's files of commands the scripts run beside them, and compiles each
// source (/G_FLOAT, then PLI's qualifiers) in compiles.txt's order, and
// links PCALC.EXE. Each step must say nothing.
func buildPcalc(t *testing.T, d *Dispatcher, c *Console, buf *bytes.Buffer, order []string, qualifiers string) {
	t.Helper()

	includes, err := filepath.Glob(filepath.Join(pcalcSourceDirectory, "*.inc"))
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range includes {
		copyToVolume(t, c, path, strings.ToUpper(filepath.Base(path)))
	}

	var commands []string

	for _, name := range order {
		copyToVolume(t, c, filepath.Join(pcalcSourceDirectory, strings.ToLower(name)+".pli"), name+".PLI")
		commands = append(commands, "PLI/G_FLOAT"+qualifiers+" "+name)
	}

	copyFcalcFiles(t, c)

	// The main program first, so the image is named for it.
	commands = append(commands, "LINK "+order[len(order)-1]+","+strings.Join(order[:len(order)-1], ","))
	buildQuietly(t, d, buf, commands...)
}

// pcalcExpected is what PCALC must print for one of fcalc's scripts:
// name.file.out if there is one (a script whose lines a terminal splits),
// name.out otherwise, with fcalc's name mapped.
func pcalcExpected(t *testing.T, script string) string {
	t.Helper()

	base := strings.TrimSuffix(script, ".in")

	want, err := os.ReadFile(base + ".file.out")
	if errors.Is(err, fs.ErrNotExist) {
		want, err = os.ReadFile(base + ".out")
	}

	if err != nil {
		t.Fatal(err)
	}

	return pcalcName(string(want))
}

// runPcalcScripts runs PCALC on each of fcalc's scripts, its input from
// the script, and holds what it prints to fcalc's, followed by $STATUS.
func runPcalcScripts(t *testing.T, d *Dispatcher, c *Console, buf *bytes.Buffer) {
	t.Helper()

	scripts, err := filepath.Glob(filepath.Join(fcalcDirectory, "*.in"))
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no scripts in %s (%v)", fcalcDirectory, err)
	}

	for _, script := range scripts {
		name := strings.TrimSuffix(filepath.Base(script), ".in")

		t.Run(name, func(t *testing.T) {
			input, err := os.ReadFile(script)
			if err != nil {
				t.Fatal(err)
			}

			c.In = strings.NewReader(string(input))

			got := fcalcTime.ReplaceAllString(shareRun(t, d, buf, "PCALC"), fcalcTimeMask)
			want := pcalcExpected(t, script) + "  $STATUS == \"%X00000001\"\n"

			if problems := comparePcalc(name, got, want); problems != "" {
				t.Errorf("PCALC on %s.in differs from fcalc's:\n%s", name, problems)
			}
		})
	}
}

// checkPcalcFiles holds each file the scripts wrote to fcalc's copy in
// testdata/fcalc/expected, mapped, the times in their headings masked.
func checkPcalcFiles(t *testing.T, c *Console) {
	t.Helper()

	files, err := filepath.Glob(filepath.Join(fcalcDirectory, "expected", "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no files in %s (%v)", filepath.Join(fcalcDirectory, "expected"), err)
	}

	for _, file := range files {
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		name := "DUA3:[000000]" + strings.ToUpper(filepath.Base(file))

		records, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: name}, rms.TextRecords)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		var got strings.Builder

		for _, record := range records {
			got.WriteString(fcalcTime.ReplaceAllString(string(record), fcalcTimeMask) + "\n")
		}

		if problems := comparePcalc(filepath.Base(file), got.String(), pcalcName(string(want))); problems != "" {
			t.Errorf("%s differs from fcalc's:\n%s", name, problems)
		}
	}
}

// runPcalcOneShot runs fcalc's oneshot.com with CALC$IMAGE naming PCALC,
// and holds what it prints, and $STATUS after it, to oneshot.out, mapped.
func runPcalcOneShot(t *testing.T, d *Dispatcher, c *Console, buf *bytes.Buffer) {
	t.Helper()

	copyToVolume(t, c, filepath.Join(fcalcDirectory, "oneshot.com"), "ONESHOT.COM")

	want, err := os.ReadFile(filepath.Join(fcalcDirectory, "oneshot.out"))
	if err != nil {
		t.Fatal(err)
	}

	shareFindRun(t, d, "DEFINE CALC$IMAGE PCALC.EXE")
	buf.Reset()

	if err := d.Dispatch("@ONESHOT"); err != nil && !vmserrors.MessageInhibited(err) {
		fmt.Fprintf(buf, "%%%s\n", err) // as cmd/govax shows it
	}

	shareFindRun(t, d, "SHOW SYMBOL $STATUS")

	got := fcalcTime.ReplaceAllString(buf.String(), fcalcTimeMask)
	if problems := comparePcalc("oneshot", got, pcalcName(string(want))); problems != "" {
		t.Errorf("@ONESHOT with PCALC differs from fcalc's:\n%s", problems)
	}
}

// TestPcalcHarness checks the harness's own pieces: fcalc's name mapped in
// every expected file PCALC is held to, leaving no %FCALC- message or
// fcalc> prompt; and lines compared by value.
func TestPcalcHarness(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join(fcalcDirectory, "*.out"))
	if err != nil {
		t.Fatal(err)
	}

	expected, err := filepath.Glob(filepath.Join(fcalcDirectory, "expected", "*"))
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range append(files, expected...) {
		if filepath.Base(file) == "fcalcd.out" {
			continue // the debugger's session on FCALC's routines: not shared
		}

		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		mapped := pcalcName(string(text))

		for _, line := range strings.Split(mapped, "\n") {
			if strings.HasPrefix(line, "fcalc> ") || strings.Contains(line, "%FCALC-") || strings.HasPrefix(line, "-FCALC-") ||
				strings.HasPrefix(line, "! fcalc state") || strings.HasPrefix(line, "! fcalc log") {
				t.Errorf("%s: unmapped: %q", filepath.Base(file), line)
			}
		}
	}

	for _, c := range []struct {
		got, want string
		tolerance float64
		same      bool
	}{
		{"x = 1.00000000001", "x = 1", 1e-10, true},
		{"x = 1.0001", "x = 1", 1e-10, false},
		{"y = 1.00000000001", "x = 1", 1e-10, false},
		{"[1e-20, 2]", "[0, 2]", 1e-10, true},
		{"3 + 4i", "3 - 4i", 1e-10, false},
	} {
		if got := sameByValue(c.got, c.want, c.tolerance); got != c.same {
			t.Errorf("sameByValue(%q, %q) = %v", c.got, c.want, got)
		}
	}

	if problems := comparePcalc("none", "a\nb\n", "a\nc\n"); !strings.Contains(problems, "line 2") {
		t.Errorf("comparePcalc missed line 2: %q", problems)
	}
}

// TestPcalcPrompt runs PROMPT (testdata/pcalc/prompt), which prompts,
// reads, and shows lines as PCALC does, at the terminal and from a
// procedure's data lines (Phase 133's A.5): both transcripts must be
// prompt.out, the line read shown after the prompt on its line, a line
// of 199 characters split after the prompt's room, and longer lines, one
// past the 1,000 characters PROMPT reads, too long.
func TestPcalcPrompt(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	d, c, buf := fcalcConsole(t, false)
	dir := filepath.Join(pcalcDirectory, "prompt")
	copyToVolume(t, c, filepath.Join(dir, "prompt.pli"), "PROMPT.PLI")
	copyToVolume(t, c, filepath.Join(dir, "prompt.com"), "PROMPT.COM")
	buildQuietly(t, d, buf, "PLI PROMPT", "LINK PROMPT")

	input, err := os.ReadFile(filepath.Join(dir, "prompt.in"))
	if err != nil {
		t.Fatal(err)
	}

	want, err := os.ReadFile(filepath.Join(dir, "prompt.out"))
	if err != nil {
		t.Fatal(err)
	}

	c.In = strings.NewReader(string(input))
	if got, expected := shareRun(t, d, buf, "PROMPT"), string(want)+"  $STATUS == \"%X00000001\"\n"; got != expected {
		t.Errorf("PROMPT at the terminal printed:\n%s\nwant:\n%s", got, expected)
	}

	buf.Reset()

	if err := d.Dispatch("@PROMPT"); err != nil && !vmserrors.MessageInhibited(err) {
		fmt.Fprintf(buf, "%%%s\n", err)
	}

	if got := buf.String(); got != string(want) {
		t.Errorf("PROMPT from a procedure printed:\n%s\nwant:\n%s", got, want)
	}
}

// pcalcDrivers are the twin programs that hold PCALC's files to fcalc's
// modules before PCALC can run a script (Phase 133's A.7): each driver,
// name.f90 using fcalc's modules and name.pli using PCALC's files, does the
// same operations on the same values, and the two must print the same
// lines, fcalc's name mapped as the milestone maps it.
var pcalcDrivers = []struct {
	name    string
	fortran []string // fcalc's modules it uses, in compiles.txt's order
	pli     []string // PCALC's sources it uses
}{
	{"values", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES"}, []string{"PCPLATFORM", "PCMESSAGES", "PCVALUES"}},
	{"arrays", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES", "FCARRAYS"},
		[]string{"PCPLATFORM", "PCMESSAGES", "PCVALUES", "PCARRAYS"}},
	{"funcs", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES", "FCFUNCS"},
		[]string{"PCPLATFORM", "PCMESSAGES", "PCVALUES", "PCFUNCS"}},
	{"symbols", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES", "FCARRAYS", "FCLEXER", "FCTREE", "FCSYMBOLS"},
		[]string{"PCPLATFORM", "PCMESSAGES", "PCVALUES", "PCARRAYS", "PCLEXER", "PCTREE", "PCSYMBOLS"}},
	{"parse", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES", "FCLEXER", "FCTREE"},
		[]string{"PCPLATFORM", "PCMESSAGES", "PCVALUES", "PCLEXER", "PCTREE"}},
	{"matrix", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES", "FCARRAYS", "FCFUNCS", "FCPOLY", "FCMATRIX"},
		[]string{"PCPLATFORM", "PCMESSAGES", "PCVALUES", "PCARRAYS", "PCPOLY", "PCMATRIX"}},
	{"eval", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES", "FCARRAYS", "FCLEXER", "FCTREE", "FCSYMBOLS",
		"FCFUNCS", "FCPOLY", "FCMATRIX", "FCEVAL"},
		[]string{"PCPLATFORM", "PCMESSAGES", "PCVALUES", "PCARRAYS", "PCLEXER", "PCTREE", "PCSYMBOLS", "PCFUNCS",
			"PCPOLY", "PCMATRIX", "PCEVAL"}},
	{"numeric", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES", "FCARRAYS", "FCLEXER", "FCTREE", "FCSYMBOLS",
		"FCFUNCS", "FCPOLY", "FCMATRIX", "FCEVAL", "FCNUMERIC"},
		[]string{"PCPLATFORM", "PCMESSAGES", "PCVALUES", "PCARRAYS", "PCLEXER", "PCTREE", "PCSYMBOLS", "PCFUNCS",
			"PCPOLY", "PCMATRIX", "PCEVAL", "PCNUMERIC"}},
	{"plot", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES", "FCARRAYS", "FCLEXER", "FCTREE", "FCSYMBOLS",
		"FCFUNCS", "FCPOLY", "FCMATRIX", "FCEVAL", "FCNUMERIC", "FCPLOT"},
		[]string{"PCPLATFORM", "PCMESSAGES", "PCVALUES", "PCARRAYS", "PCLEXER", "PCTREE", "PCSYMBOLS", "PCFUNCS",
			"PCPOLY", "PCMATRIX", "PCEVAL", "PCNUMERIC", "PCPLOT"}},
	{"state", []string{"FCPLATFORM", "FCKINDS", "FCMESSAGES", "FCVALUES", "FCARRAYS", "FCLEXER", "FCTREE", "FCSYMBOLS",
		"FCFUNCS", "FCPOLY", "FCMATRIX", "FCEVAL", "FCNUMERIC", "FCSTATE"},
		[]string{"PCPLATFORM", "PCMESSAGES", "PCVALUES", "PCARRAYS", "PCLEXER", "PCTREE", "PCSYMBOLS", "PCFUNCS",
			"PCPOLY", "PCMATRIX", "PCEVAL", "PCNUMERIC", "PCSTATE"}},
}

// TestPcalcModules builds each of pcalcDrivers both ways, /G_FLOATING and
// /G_FLOAT, runs them, and holds the PL/I driver's lines to the Fortran
// one's (testdata/pcalc/drivers).
func TestPcalcModules(t *testing.T) {
	testproc.Parallel(t)

	for _, driver := range pcalcDrivers {
		t.Run(driver.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			d, c, buf := fcalcConsole(t, false)
			dir := filepath.Join(pcalcDirectory, "drivers")
			upper := strings.ToUpper(driver.name)

			var commands []string

			for _, m := range driver.fortran {
				copyToVolume(t, c, filepath.Join(fcalcSourceDirectory, strings.ToLower(m)+".f90"), m+".F90")
				commands = append(commands, "FORTRAN/G_FLOATING "+m, "MACRO "+m)
			}

			copyToVolume(t, c, filepath.Join(dir, driver.name+".f90"), "F"+upper+".F90")
			commands = append(commands, "FORTRAN/G_FLOATING F"+upper, "MACRO F"+upper,
				"LINK F"+upper+","+strings.Join(driver.fortran, ","))

			includes, err := filepath.Glob(filepath.Join(pcalcSourceDirectory, "*.inc"))
			if err != nil {
				t.Fatal(err)
			}

			for _, path := range includes {
				copyToVolume(t, c, path, strings.ToUpper(filepath.Base(path)))
			}

			for _, m := range driver.pli {
				copyToVolume(t, c, filepath.Join(pcalcSourceDirectory, strings.ToLower(m)+".pli"), m+".PLI")
				commands = append(commands, "PLI/G_FLOAT "+m)
			}

			// A driver's data, name.dat, the two read alike.
			if _, err := os.Stat(filepath.Join(dir, driver.name+".dat")); err == nil {
				copyToVolume(t, c, filepath.Join(dir, driver.name+".dat"), upper+".DAT")
			}

			copyToVolume(t, c, filepath.Join(dir, driver.name+".pli"), "P"+upper+".PLI")
			commands = append(commands, "PLI/G_FLOAT P"+upper, "LINK P"+upper+","+strings.Join(driver.pli, ","))
			buildQuietly(t, d, buf, commands...)

			want := pcalcName(shareRun(t, d, buf, "F"+upper))
			got := shareRun(t, d, buf, "P"+upper)

			if problems := comparePcalc(driver.name, got, want); problems != "" {
				t.Errorf("P%s differs from F%s:\n%s", upper, upper, problems)
			}
		})
	}
}

// pcalcModes are the ways TestPcalcMilestone builds PCALC beyond
// optimizerModes, each with paging off, as fcalc's milestone builds fcalc:
// every check, and /DEBUG's table with nothing optimized.
var pcalcModes = []struct{ name, qualifier string }{
	{"check", "/CHECK=ALL"},
	{"debug", "/NOOPTIMIZE/DEBUG=ALL"},
}

// TestPcalcMilestone is the PL/I program's milestone (Phase 133): PCALC
// built /OPTIMIZE and /NOOPTIMIZE, each with paging off and on, then
// /CHECK=ALL and /DEBUG, each run on every one of fcalc's scripts, the
// files they wrote checked, and oneshot.com run with CALC$IMAGE naming
// PCALC, each build printing fcalc's lines. "-run
// TestPcalcMilestone/nopaging/opt" is the usual build alone. It skips if
// compiles.txt doesn't end with PCALC, the main program, as it didn't
// while the port was under way.
func TestPcalcMilestone(t *testing.T) {
	order, ok := pcalcOrder(t)
	if !ok {
		t.Skip("PCALC has no main program yet")
	}

	testproc.Parallel(t)

	type mode struct {
		name, qualifier string
		paging          bool
	}

	var modes []mode

	for _, paging := range []bool{false, true} {
		for _, m := range optimizerModes {
			modes = append(modes, mode{m.name, m.qualifier, paging})
		}
	}

	for _, m := range pcalcModes {
		modes = append(modes, mode{m.name, m.qualifier, false})
	}

	for _, m := range modes {
		name := map[bool]string{false: "nopaging", true: "paging"}[m.paging] + "/" + m.name

		t.Run(name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			d, c, buf := fcalcConsole(t, m.paging)
			buildPcalc(t, d, c, buf, order, m.qualifier)
			runPcalcScripts(t, d, c, buf)
			checkPcalcFiles(t, c)
			runPcalcOneShot(t, d, c, buf)
		})
	}
}

// copyToVolume copies a host file to the volume's default directory as
// name, a file of text records.
func copyToVolume(t *testing.T, c *Console, host, name string) {
	t.Helper()

	text, err := os.ReadFile(host)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA3:[000000]" + name},
		rms.TextRecords, splitSource(string(text))); err != nil {
		t.Fatal(err)
	}
}

// buildQuietly runs each command, which must say nothing.
func buildQuietly(t *testing.T, d *Dispatcher, buf *bytes.Buffer, commands ...string) {
	t.Helper()

	buf.Reset()

	for _, command := range commands {
		if err := d.Dispatch(command); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, buf.String())
		}

		if out := buf.String(); out != "" {
			t.Fatalf("%s said:\n%s", command, out)
		}
	}
}

// digitsField is one number as FTNRTL's ES and GOVAX$PLIRTL's E formats
// write it: a sign, a digit, a point, more digits, E, and the exponent,
// whose own width differs (E+003 and E+03).
var digitsField = regexp.MustCompile(`(-?)([0-9])\.([0-9]+)E([-+][0-9]+)`)

// digitsOf is each number's sign, digits, and exponent in a program's
// output, the exponent without its leading zeros.
func digitsOf(t *testing.T, out string) []string {
	t.Helper()

	var fields []string

	for _, m := range digitsField.FindAllStringSubmatch(out, -1) {
		exponent := strings.TrimLeft(m[4][1:], "0")
		if exponent == "" {
			exponent = "0"
		}

		fields = append(fields, m[1]+m[2]+m[3]+"e"+m[4][:1]+exponent)
	}

	return fields
}

// TestPcalcDigits holds GOVAX$PLIRTL's E format to FTNRTL's ES on the same
// values (Phase 133's A.4): fcalc shows a value by ES at the display's
// digits, 12 by default, and SAVE writes each number in the fewest of 15,
// 16, and 17 digits that read back the same, so PCALC shows and saves the
// same text only if the two libraries choose the same digits, rounding
// included. DIGFOR and DIGPLI compute 200 values, from 1e-300 to 1e+303,
// by the same G_floating operations, and write each at 12, 15, 16, and 17
// digits; then 100 from 1e-5 to 1e14 by F40.d and F(40,d), at 6 and 12
// places, as SET FORMAT FIXED shows them.
func TestPcalcDigits(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	d, c, buf := fcalcConsole(t, false)
	dir := filepath.Join(pcalcDirectory, "digits")
	copyToVolume(t, c, filepath.Join(dir, "digfor.f90"), "DIGFOR.F90")
	copyToVolume(t, c, filepath.Join(dir, "digpli.pli"), "DIGPLI.PLI")
	buildQuietly(t, d, buf, "FORTRAN/G_FLOATING DIGFOR", "MACRO DIGFOR", "LINK DIGFOR",
		"PLI/G_FLOAT DIGPLI", "LINK DIGPLI")

	fortranOut, pliOut := shareRun(t, d, buf, "DIGFOR"), shareRun(t, d, buf, "DIGPLI")
	fortran, pli := digitsOf(t, fortranOut), digitsOf(t, pliOut)

	if len(fortran) != 800 || len(pli) != 800 {
		t.Fatalf("DIGFOR wrote %d numbers and DIGPLI %d, not 800 each:\n%.400s\n%.400s", len(fortran), len(pli), fortranOut, pliOut)
	}

	differ := 0

	for i := range fortran {
		if fortran[i] != pli[i] {
			differ++
			if differ <= 10 {
				t.Errorf("value %d at %d digits: FTNRTL %s, GOVAX$PLIRTL %s", i/4+1, []int{12, 15, 16, 17}[i%4], fortran[i], pli[i])
			}
		}
	}

	if differ > 10 {
		t.Errorf("... %d numbers in all differ", differ)
	}

	// The F lines: each number as it is written, blanks around it aside.
	fixed := func(out string) []string {
		var fields []string

		for _, line := range strings.Split(out, "\n") {
			if f := strings.Fields(line); len(f) == 3 && f[0] == "F" {
				fields = append(fields, f[1], f[2])
			}
		}

		return fields
	}

	fortranFixed, pliFixed := fixed(fortranOut), fixed(pliOut)
	if len(fortranFixed) != 200 || len(pliFixed) != 200 {
		t.Fatalf("DIGFOR wrote %d fixed numbers and DIGPLI %d, not 200 each", len(fortranFixed), len(pliFixed))
	}

	for i := range fortranFixed {
		if fortranFixed[i] != pliFixed[i] {
			t.Errorf("fixed value %d at %d places: FTNRTL %s, GOVAX$PLIRTL %s", i/2+1, []int{6, 12}[i%2], fortranFixed[i], pliFixed[i])
		}
	}
}
