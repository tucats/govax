package console

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// The PL/I program's VMS round (docs/planning/PHASE-137 - PLI close-out.md;
// testdata/pli137): the PL/I corpus, its modules and variants, the optimizer's
// kernels, and PCALC, compiled by govax, assembled and linked by VMS's MACRO and LINK
// against a PLIGRTL built there from its sources. TestPLI137Procedure rehearses the
// procedure on govax, so a mistake in it shows here before it reaches the VAX.

// pli137Difference is why a program doesn't print its name.out when PLI137.COM runs
// it, and what must still hold of what it prints, so that the difference can't hide
// another.
type pli137Difference struct {
	why   string
	holds func(got, want string) bool
}

var (
	// pli137Wide: SYSPRINT's line size is the terminal's width at a terminal (80
	// columns, the test terminal's), and 132 writing a file (PLI.md's OPEN), so LIST's items
	// fill longer lines, and an item longer than 80 columns isn't split. The text
	// is the same, but for where its lines end and the blanks between items.
	pli137Wide = pli137Difference{
		"SYSPRINT is 132 columns writing a file, 80 at the test terminal",
		func(got, want string) bool { return withoutBlanks(got) == withoutBlanks(want) },
	}

	// pli137Open: a PUT's line to a terminal is written as it goes, and to a file
	// when it ends (17.2.2), so a line a condition interrupts is written as SYSPRINT
	// closes, at image exit, after the condition's messages. The lines are the same,
	// in another order.
	pli137Open = pli137Difference{
		"the line a condition interrupts is written at exit, after the messages, to a file",
		func(got, want string) bool { return slices.Equal(sortedLines(got), sortedLines(want)) },
	}

	// pli137Prompts: a prompt is written to a terminal and not to a file, where
	// the line a GET reads isn't shown after it either, so the lines a terminal
	// made one are separate records.
	pli137Prompts = pli137Difference{
		"reads its input from a file: no prompt, and each PUT line a record of its own",
		func(got, want string) bool { return strings.HasSuffix(got, "  $STATUS == \"%X00000001\"\n") },
	}
)

// pli137FileDifferences are the corpus's programs (by directory: the N variant
// too) that don't print their name.out when PLI137.COM runs them: a name.out is a
// terminal's output, and the procedure's runs write a file and read a file.
var pli137FileDifferences = map[string]pli137Difference{
	"ARRAYS": pli137Wide, "BITS": pli137Wide, "BUILTIN": pli137Wide, "CALENDAR": pli137Wide,
	"CPLXDCL": pli137Wide, "CPLXIO": pli137Wide, "DATADEF": pli137Wide, "DATAGET": pli137Wide,
	"DATAIBM": pli137Wide, "DATAPUT": pli137Wide, "DATAROUND": pli137Wide, "EUCLID": pli137Wide,
	"GETLIST": pli137Wide, "LAYOUT": pli137Wide, "LOOPS": pli137Wide, "M_SHARED": pli137Wide,
	"POWERS": pli137Wide, "STRUCTS": pli137Wide, "V_BIFMTS17": pli137Wide,
	"V_CPLXFMTS26": pli137Wide, "V_FORMATS10": pli137Wide,

	"BINOVF": pli137Open, "BITERR": pli137Open, "BITOVF": pli137Open, "CHROVF": pli137Open,
	"CNVERR": pli137Open, "CNVGET": pli137Open, "CTLERR": pli137Open, "CVTOVF": pli137Open,
	"DATANAME": pli137Open, "DECOVF": pli137Open, "FINERR": pli137Open, "FLOOVF": pli137Open,
	"FLOUND": pli137Open, "KEYERR": pli137Open, "MATHNEG": pli137Open, "OVERFLOW": pli137Open,
	"PICBAD": pli137Open, "PICERR": pli137Open, "POWUND": pli137Open, "RECERR": pli137Open,
	"SELERR": pli137Open, "UNDEFF": pli137Open,

	"ASKING": pli137Prompts, "MANREL": pli137Prompts,
}

// withoutBlanks is text without its blanks and line ends.
func withoutBlanks(text string) string {
	return strings.Join(strings.Fields(text), "")
}

// sortedLines are text's lines, sorted.
func sortedLines(text string) []string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	slices.Sort(lines)

	return lines
}

// runPLI137 builds the volume as exchange.cmd does and runs PLI137.COM on it,
// returning the log.
func runPLI137(t *testing.T) (string, *Console, *Dispatcher) {
	t.Helper()

	// gen.go's headers and directories.
	return runVMSRound(t, "pli137", 200000, "PLI137", rms.ContainerSpace{Headers: 6000, Directories: 800})
}

// pli137Log is the procedure's log, run once in a whole go test run (sharedRoundLog).
func pli137Log(t *testing.T) string {
	t.Helper()

	return sharedRoundLog(t, "pli137", runPLI137)
}

// pli137Expected is what one of the corpus's sections must print, by the directory
// PLI137.COM ran it in, or "" and false if the directory isn't the corpus's: its
// name.out, for a program of several modules once for each line of links.txt, and for
// a variant what its expected file says RUN prints, after what PLI said, which the
// volume's build kept quiet (pli137RunPart).
func pli137Expected(t *testing.T, section string) (want string, ok bool) {
	t.Helper()

	pli := filepath.Join(testdataDir, "pli")
	read := func(path string) string {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		return string(text)
	}

	switch {
	case strings.HasPrefix(section, "M_"):
		name := strings.ToLower(strings.TrimPrefix(section, "M_"))
		program := filepath.Join(pli, "modules", name)

		if _, err := os.Stat(program); err != nil {
			program = filepath.Join(pli, "modules", strings.TrimSuffix(name, "n"))
		}

		out := read(filepath.Join(program, filepath.Base(program)+".out"))

		return strings.Repeat(out, len(strings.Fields(read(filepath.Join(program, "links.txt"))))), true

	case strings.HasPrefix(section, "V_"):
		builds := strings.Split(read(filepath.Join(pli, "variants", "builds.txt")), "\n")

		for number, line := range builds {
			fields := strings.Fields(line)
			if len(fields) >= 2 && section == "V_"+strings.ToUpper(fields[0])+strconv.Itoa(number+1) {
				return pli137RunPart(read(filepath.Join(pli, "variants", fields[1]))), true
			}
		}

		return "", false
	}

	for _, name := range []string{section, strings.TrimSuffix(section, "N")} {
		lower := strings.ToLower(name)

		for _, dir := range []string{pli, filepath.Join(testdataDir, "opt131", "kernels")} {
			if text, err := os.ReadFile(filepath.Join(dir, lower+".out")); err == nil {
				if _, err := os.Stat(filepath.Join(dir, lower+".pli")); err == nil {
					return string(text), true
				}
			}
		}
	}

	return "", false
}

// pli137RunPart is a variant's expected file without what PLI said: its messages,
// if it gave any, end with its SUMMARY line, and its status's, if it shows one.
func pli137RunPart(text string) string {
	at := strings.Index(text, "%PLIG-I-SUMMARY,")
	if at < 0 {
		return text
	}

	rest := text[at:]
	for strings.HasPrefix(rest, "%PLIG-") {
		_, rest, _ = strings.Cut(rest, "\n")
	}

	return rest
}

// TestPLI137Procedure rehearses the VMS round on govax. PLIGRTL builds from its
// sources with no message; PCALC, both ways, builds with no message, prints each of
// fcalc's scripts' lines as TestPcalcMilestone holds them, writes the files
// testdata/fcalc/expected holds, and runs ONESHOT.COM as oneshot.out says; and each
// corpus program, module program, and variant prints what the corpus says it should,
// but for pli137FileDifferences, which it's held to as well.
func TestPLI137Procedure(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	log := pli137Log(t)
	sections := ftn86Sections(log)

	if _, ok := sections["END"]; !ok {
		t.Fatalf("the procedure didn't reach its end:\n%.2000s", log)
	}

	for line := range strings.SplitSeq(strings.TrimRight(sections["PLIGRTL"], "\n"), "\n") {
		if line != `  $STATUS == "%X10000001"` {
			t.Errorf("building PLIGRTL said: %s", line)
		}
	}

	for _, name := range pli137Sections(t) {
		if _, ok := sections[name]; !ok {
			t.Errorf("the procedure's %s section isn't in the log", name)
		}
	}

	checkPLI137Pcalc(t, sections)

	checked := 0
	used := map[string]bool{}

	for name, got := range sections {
		if name == "PLIGRTL" || name == "END" || strings.HasPrefix(name, "PCALC") {
			continue
		}

		want, ok := pli137Expected(t, name)
		if !ok {
			t.Errorf("%s has no expected output", name)

			continue
		}

		checked++

		same := maskCodeAddresses(got) == maskCodeAddresses(want)

		base := strings.TrimSuffix(name, "N")
		if _, ok := pli137FileDifferences[name]; ok {
			base = name
		}

		switch difference, differs := pli137FileDifferences[base]; {
		case differs && !same:
			used[base] = true

			if !difference.holds(maskCodeAddresses(got), maskCodeAddresses(want)) {
				t.Errorf("%s printed (%s):\n%s\nwant:\n%s", name, difference.why, got, want)
			}
		case !same:
			t.Errorf("%s printed:\n%s\nwant:\n%s", name, got, want)
		}
	}

	for name, difference := range pli137FileDifferences {
		if !used[name] {
			t.Errorf("%s printed its name.out, though pli137FileDifferences says: %s", name, difference.why)
		}
	}

	if checked < 300 {
		t.Errorf("only %d of the corpus's runs are in the log", checked)
	}

	t.Logf("%d runs of the corpus", checked)
}

// pli137PcalcBuilds are PCALC's directories in PLI137.COM: gen.go's modes.
var pli137PcalcBuilds = []string{"PCALC", "PCALCN"}

// checkPLI137Pcalc holds PCALC's sections of the procedure's log to fcalc's
// expected output, mapped as TestPcalcMilestone maps it.
func checkPLI137Pcalc(t *testing.T, sections map[string]string) {
	t.Helper()

	fcalc := filepath.Join(testdataDir, "fcalc")

	scripts, err := filepath.Glob(filepath.Join(fcalc, "*.in"))
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no scripts in %s (%v)", fcalc, err)
	}

	expected, err := filepath.Glob(filepath.Join(fcalc, "expected", "*"))
	if err != nil || len(expected) == 0 {
		t.Fatalf("no files in %s (%v)", filepath.Join(fcalc, "expected"), err)
	}

	oneshot, err := os.ReadFile(filepath.Join(fcalc, "oneshot.out"))
	if err != nil {
		t.Fatal(err)
	}

	for _, build := range pli137PcalcBuilds {
		if got := sections[build]; got != `  $STATUS == "%X10000001"`+"\n" {
			t.Errorf("building %s said:\n%s", build, got)
		}

		for _, script := range scripts {
			base := strings.TrimSuffix(script, ".in")
			name := strings.ToUpper(filepath.Base(base))

			want, err := os.ReadFile(base + ".file.out")
			if errors.Is(err, fs.ErrNotExist) {
				want, err = os.ReadFile(base + ".out")
			}

			if err != nil {
				t.Fatal(err)
			}

			got := fcalcTime.ReplaceAllString(sections[build+"."+name], fcalcTimeMask)
			if problems := comparePcalc(strings.ToLower(name), got, pcalcName(string(want))+`  $STATUS == "%X00000001"`+"\n"); problems != "" {
				t.Errorf("%s on %s.IN differs from fcalc's:\n%s", build, name, problems)
			}
		}

		for _, file := range expected {
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}

			name := strings.ToUpper(strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)))

			got := fcalcTime.ReplaceAllString(sections[build+"."+name], fcalcTimeMask)
			if problems := comparePcalc(filepath.Base(file), got, pcalcName(string(want))); problems != "" {
				t.Errorf("%s's %s differs from fcalc's:\n%s", build, filepath.Base(file), problems)
			}
		}

		got := fcalcTime.ReplaceAllString(sections[build+".ONESHOT"], fcalcTimeMask)
		if problems := comparePcalc("oneshot", got, pcalcName(string(oneshot))); problems != "" {
			t.Errorf("%s's @ONESHOT differs from fcalc's:\n%s", build, problems)
		}
	}
}

// pli137Sections are the names of the sections PLI137.COM writes, in order.
func pli137Sections(t *testing.T) []string {
	t.Helper()

	text, err := os.ReadFile(filepath.Join(testdataDir, "pli137", "pli137.com"))
	if err != nil {
		t.Fatal(err)
	}

	var names []string

	for line := range strings.SplitSeq(string(text), "\n") {
		if m := f90rSection.FindStringSubmatch(line); m != nil && !strings.Contains(m[1], "'") {
			names = append(names, m[1]+m[2])
		}

		if after, ok := strings.CutPrefix(line, "$ CALL LINKS "); ok {
			names = append(names, strings.Fields(after)[0])
		}
	}

	return slices.Clip(names)
}

