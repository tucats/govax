package console

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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
	// columns, the test terminal's), and 132 writing a file (PLI-MANUAL.md's OPEN), so LIST's items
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

// pli137Shards is how many pieces the tests split PLI137.COM into, each run on a volume
// of its own in a process of its own, so the pieces run side by side (the 30-second
// rule). Run whole, the procedure takes some 16 seconds alone and over 30 beside the
// rest of the console suite; each piece builds the volume and PLIGRTL (some 4
// seconds), then a third of the units.
const pli137Shards = 3

// pli137UnitStart is the first line of one of PLI137.COM's units, which run
// independently of each other, each in a directory of its own: a PCALC build's block,
// which starts with its bare name's section ("==== PCALCN"; its scripts' sections
// have a dot), or a program's run by ONE or LINKS.
var pli137UnitStart = regexp.MustCompile(`^\$ (WRITE SYS\$OUTPUT "==== PCALCN?"|CALL ONE |CALL LINKS )`)

// pli137ShardProcedure is shard's part of PLI137.COM (text): what comes before the
// first unit (PLIGRTL's build), the shard's units, and what comes after the last (END
// and the subroutines). The units are dealt to the shards in turn, PCALC's two builds,
// the longest, to the first two.
func pli137ShardProcedure(text string, shard int) string {
	lines := strings.Split(text, "\n")

	end := slices.Index(lines, `$ WRITE SYS$OUTPUT "==== END"`)
	first := slices.IndexFunc(lines, pli137UnitStart.MatchString)

	var starts []int

	for i := first; i < end; i++ {
		if pli137UnitStart.MatchString(lines[i]) {
			starts = append(starts, i)
		}
	}

	part := slices.Clone(lines[:first])

	for u, at := range starts {
		if u%pli137Shards != shard {
			continue
		}

		next := end
		if u+1 < len(starts) {
			next = starts[u+1]
		}

		part = append(part, lines[at:next]...)
	}

	part = append(part, lines[end:]...)

	return strings.Join(part, "\n")
}

// runPLI137Shard is a function that builds the volume as exchange.cmd does and runs
// shard's part of PLI137.COM on it, in PLI137.COM's place.
func runPLI137Shard(shard int) func(t *testing.T) (string, *Console, *Dispatcher) {
	return func(t *testing.T) (string, *Console, *Dispatcher) {
		t.Helper()

		text, err := os.ReadFile(filepath.Join(testdataDir, "pli137", "pli137.com"))
		if err != nil {
			t.Fatal(err)
		}

		host := filepath.Join(t.TempDir(), "pli137.com")
		if err := os.WriteFile(host, []byte(pli137ShardProcedure(string(text), shard)), 0o600); err != nil {
			t.Fatal(err)
		}

		// gen.go's headers and directories. The copy makes a new version of
		// PLI137.COM, which @PLI137 runs.
		return runVMSRound(t, "pli137", 200000, "PLI137", rms.ContainerSpace{Headers: 6000, Directories: 800},
			`COPY/QUIET "`+host+`"/HOST PLI137.COM`)
	}
}

// pli137ShardLog is shard's log, run once in a whole go test run (sharedRoundLog).
func pli137ShardLog(t *testing.T, shard int) string {
	t.Helper()

	return sharedRoundLog(t, fmt.Sprintf("pli137-%d", shard), runPLI137Shard(shard))
}

// runPLI137Shards runs PLI137.COM's shards side by side, each a subtest in a process
// of its own, and returns when all have finished; a test that reads the sections
// (pli137LogSections) calls it first and reads them in a subtest after it.
func runPLI137Shards(t *testing.T) {
	t.Helper()

	t.Run("shards", func(t *testing.T) {
		for shard := range pli137Shards {
			t.Run(fmt.Sprint(shard), func(t *testing.T) {
				if testproc.Isolate(t) {
					return
				}

				if _, ok := ftn86Sections(pli137ShardLog(t, shard))["END"]; !ok {
					t.Errorf("shard %d didn't reach the procedure's end", shard)
				}
			})
		}
	})
}

// pli137LogSections are the sections of PLI137.COM's log as one run of the whole
// procedure would write them, from its shards' logs. Each shard builds PLIGRTL and
// reaches END on its own, and must say there what the first did.
func pli137LogSections(t *testing.T) map[string]string {
	t.Helper()

	sections := map[string]string{}

	for shard := range pli137Shards {
		for name, text := range ftn86Sections(pli137Unglued(pli137ShardLog(t, shard))) {
			if before, ok := sections[name]; ok && before != text {
				t.Errorf("shard %d's %s section is:\n%s\nan earlier shard's:\n%s", shard, name, text, before)
			}

			sections[name] = text
		}
	}

	return sections
}

// pli137TypesPrintFiles are the programs whose print files the procedure types
// afterwards.
var pli137TypesPrintFiles = map[string]bool{
	"FILES": true, "PAYROLL": true, "PAGES": true, "PUTLIST": true, "RECID": true, "ONPAGE": true,
}

// pli137PrintRecords is a section in which TYPE wrote a print file, as the procedure's
// test compares it with the program's name.out: its lines with no carriage return or
// form feed, the empty ones left out.
//
// A name.out has such a file as a terminal shows it, each record's carriage control
// carried out. The log has each record with the control that it had in the file, as
// VMS's TYPE writes one (testdata/fil211's T02 to T05), and COPY, which brings the log
// to the host, doesn't carry control out as a terminal does: a form feed before a
// record is gone, and lines are skipped at other places. So the test holds what the
// records say here, and TestPLI137Oracle holds the log's lines to VMS's as they are.
func pli137PrintRecords(text string) string {
	var lines []string

	for line := range strings.SplitSeq(text, "\n") {
		line = strings.NewReplacer("\r", "", "\f", "").Replace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}

	return strings.Join(lines, "\n")
}

// pli137Glued is a carriage return in the middle of a line of a log that COPY brought
// to the host.
var pli137Glued = regexp.MustCompile(`\r([^\n])`)

// pli137Unglued is a log with a line of its own for each record. TYPE writes a print
// file's records into the log with the carriage control that each has (testdata/fil211's
// T02 to T05), and COPY brings a record whose control ends in a carriage return and no
// line feed to the host with no end of line, so that the next record goes on in the same
// line: on VMS a command that SET VERIFY showed, on govax, which ran without it, the
// next output or the next section's heading. The line is broken after the carriage
// return, which stays.
func pli137Unglued(log string) string {
	return pli137Glued.ReplaceAllString(log, "\r\n$1")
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
//
// The procedure runs in shards (runPLI137Shards); the checks run in a subtest after
// them.
func TestPLI137Procedure(t *testing.T) {
	testproc.Parallel(t)
	runPLI137Shards(t)
	t.Run("check", checkPLI137Procedure)
}

// checkPLI137Procedure is TestPLI137Procedure's checks of the whole procedure's log.
func checkPLI137Procedure(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	sections := pli137LogSections(t)

	if _, ok := sections["END"]; !ok {
		t.Fatal("the procedure didn't reach its end")
	}

	rtlBuiltCleanly(t, "PLIGRTL", sections["PLIGRTL"])

	for _, name := range pli137Sections(t) {
		if _, ok := sections[name]; !ok {
			t.Errorf("the procedure's %s section isn't in the log", name)
		}
	}

	checkPLI137Pcalc(t, sections)

	// BLK137, RMS's block reads (testdata/pli137/blk137.mar), as govax's RMS does them.
	if want, err := os.ReadFile(filepath.Join(testdataDir, "pli137", "blk137.out")); err != nil {
		t.Error(err)
	} else if got := sections["BLK137"]; got != string(want) {
		t.Errorf("BLK137 printed:\n%s\nwant:\n%s", got, want)
	}

	checked := 0
	used := map[string]bool{}

	for name, got := range sections {
		if name == "PLIGRTL" || name == "BLK137" || name == "END" || strings.HasPrefix(name, "PCALC") {
			continue
		}

		want, ok := pli137Expected(t, name)
		if !ok {
			t.Errorf("%s has no expected output", name)

			continue
		}

		checked++

		if pli137TypesPrintFiles[strings.TrimSuffix(name, "N")] {
			got, want = pli137PrintRecords(got), pli137PrintRecords(want)
		}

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

// pli137VMSLines is a section of VMS's log as govax's run would print it: without what
// SET VERIFY showed (ftn86Lines: the commands, and an options file's lines as LINK read
// them), and for ONESHOT without the data lines DCL showed as PCALC read them.
func pli137VMSLines(t *testing.T, name, text string) string {
	t.Helper()

	var lines []string

	for line := range strings.SplitSeq(ftn86Lines(text), "\n") {
		if line != "PLIGRTL/SHAREABLE" {
			lines = append(lines, line)
		}
	}

	text = strings.Join(lines, "\n")
	if strings.HasSuffix(name, ".ONESHOT") {
		text = f90rVerifiedData(t, text)
	}

	return text
}

// pli137Round is the VMS run TestPLI137Oracle holds govax's to, testdata/pli137/vax's
// directory of it.
const pli137Round = "round3"

// pli137Message is a line of a PL/I condition's message: its identification, then its
// text, which on VMS is PLIMSG.EXE's and on govax govax's own (vmsdef/plimessages.go).
var pli137Message = regexp.MustCompile(`(?m)^([%-]PLI-[A-Z]-[A-Z0-9_]+), .*$`)

// pli137Compared is a section as the oracle compares it: a PL/I message by its
// identification alone, and without the frames VMS's traceback shows in shareable
// images, which have no traceback records (ftn86Lines's "(a frame in FTNRTL)": here
// PLIGRTL's, MTHRTL's, and LIBRTL's), of which govax's shows only PLIGRTL's.
func pli137Compared(text string) string {
	var lines []string

	for line := range strings.SplitSeq(pli137Message.ReplaceAllString(text, "$1"), "\n") {
		if line != "(a frame in FTNRTL)" {
			lines = append(lines, line)
		}
	}

	return strings.Join(lines, "\n")
}

// pli137VMSDifferences are the sections of VMS 7.1's log that aren't what the same
// procedure prints on govax, with why. A name without the N of a /NOOPTIMIZE build
// stands for both of the program's runs.
var pli137VMSDifferences = map[string]string{
	"M_VMSINFO": "TIMER calls FTN$SECNDS, govax's FTNRTL's (PLI-MANUAL.md's 12.5), which VMS hasn't: LINK leaves it undefined, and the call faults",
	"CTLERR":    "its ERROR's cause is GOVAX-I-NOGENERATION, govax's own message, which VMS's $PUTMSG doesn't know (NONAME-I-NOMSG)",
	"BLKTRACE":  "a traceback's routine names: govax's MACRO takes the compiler's (BEGIN%12, OUTER), VMS's the MACRO labels (BLKTRACE.OUTER.BEGIN$12)",
	"DEEPTRACE": "a traceback's routine names, as BLKTRACE's (B, VMS's DEEPTRACE.B)",
	"BITOVF":    "the trap is in PLIGRTL, which VMS maps at another address: the message's PC",
	"CHROVF":    "the trap is in PLIGRTL, which VMS maps at another address: the message's PC",

	"V_POWFMTS15": "OTS$POWHJ_R3's last bits (Phase 77's Decision 4; mth77 holds them within 3 of VMS's): 3**-5 is ...226 at 34 digits, VMS's ...225",
	"V_NUMFMTS21": "MTH$HSQRT(2)'s last bit (Phase 77's Decision 4): Newton's root is a bit off govax's, VMS's none",
}

// TestPLI137Oracle holds the procedure's run on govax to VMS 7.1's: PL/I programs
// govax's compiler made, assembled and linked by VMS's MACRO and LINK against a
// PLIGRTL built there from its sources, on a real VAX's instruction set and VMS's own
// RMS, condition handling, LIBRTL, MTHRTL, and messages.
//
// The procedure runs in shards (runPLI137Shards); the checks run in a subtest after
// them.
func TestPLI137Oracle(t *testing.T) {
	testproc.Parallel(t)
	runPLI137Shards(t)
	t.Run("check", checkPLI137Oracle)
}

// checkPLI137Oracle is TestPLI137Oracle's checks of the whole procedure's log.
func checkPLI137Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	vms, err := os.ReadFile(filepath.Join(testdataDir, "pli137", "vax", pli137Round, "pli137.log"))
	if err != nil {
		t.Fatal(err)
	}

	got := pli137LogSections(t)
	want := ftn86Sections(pli137Unglued(string(vms)))

	// VMS's last run of the round built PLIGRTL without PLIGMSG, the library's messages
	// (Phase 214): govax's run has one step more, a MESSAGE command.
	if a, b := ftn86Statuses(got["PLIGRTL"], rtlMessageStatus), ftn86Statuses(ftn86Lines(want["PLIGRTL"])); a != b {
		t.Errorf("building PLIGRTL ended with:\n%s\nVMS's:\n%s", a, b)
	}

	seen := map[string]bool{}

	for name, text := range got {
		if name == "PLIGRTL" {
			continue
		}

		vmsText, ok := want[name]
		if !ok {
			t.Errorf("%s isn't in VMS's log", name)

			continue
		}

		vmsText = pli137VMSLines(t, name, vmsText)
		if strings.HasPrefix(name, "PCALC") {
			text = fcalcTime.ReplaceAllString(text, fcalcTimeMask)
			vmsText = fcalcTime.ReplaceAllString(vmsText, fcalcTimeMask)
		}

		base := name
		if _, ok := pli137VMSDifferences[name]; !ok {
			base = strings.TrimSuffix(name, "N")
		}

		_, expected := pli137VMSDifferences[base]
		mine := pli137Compared(ftn86Lines(withoutTraceLines(text)))
		theirs := pli137Compared(vmsText)

		// VMS's log is of the MACRO the compiler wrote when the round was
		// run. /NOOPTIMIZE's code is the same today, so a /NOOPTIMIZE
		// build's messages and tracebacks are held to VMS's to the last
		// address. /OPTIMIZE's code has changed since (Phase 205's passes),
		// and where its code lies has changed with it, so an /OPTIMIZE
		// build (a section whose /NOOPTIMIZE twin, NAMEN, is in the log
		// too) is compared without its code addresses, as the corpus
		// compares the two builds (maskCodeAddresses), until a new round
		// is run on VMS with today's compiler
		// (docs/planning/PHASE-205 - PLI performance.md, "Where things
		// stand").
		if _, optimized := got[name+"N"]; optimized {
			mine, theirs = maskCodeAddresses(mine), maskCodeAddresses(theirs)
		}

		same := mine == theirs

		switch {
		case expected:
			seen[base] = seen[base] || !same
		case !same:
			t.Errorf("%s printed:\n%s\nVMS's:\n%s", name, mine, theirs)
		}
	}

	for name := range want {
		if _, ok := got[name]; !ok {
			t.Errorf("VMS's log has %s, govax's doesn't", name)
		}
	}

	for name := range pli137VMSDifferences {
		if !seen[name] {
			t.Errorf("%s now matches VMS: take it out of pli137VMSDifferences", name)
		}
	}
}
