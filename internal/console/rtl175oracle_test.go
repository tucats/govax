package console_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/dbgsym"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/sysvol"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestRTL175Oracle holds govax to testdata/rtl175, VMS 7.1's answers to
// how a condition inside a run-time library is reported
// (docs/planning/PHASE-175 - RTL images.md, B.14). It replays the
// probe's T cases (TB175's parts, each with its $STATUS) and D cases
// (the debugger sessions) on govax, twice over: with TB175 as govax's
// MACRO and LINK build it, and with VMS's own images of it
// (vax/tb175.exe, vax/tb175d.exe), linked on VMS against VMS's
// libraries, running against govax's.
//
// The libraries' code isn't VMS's, nor are their sizes, so the outputs
// are compared through normalize: an address in the main image is
// compared as it is; one in a library's transfer vector or data, by the
// library and its offset; one in a library's code, by the library alone;
// one in P1 (a frame) as P1. A PSL's FPD bit and condition codes are
// masked (A.8), and under the debugger its trace bit. What VMS shows that govax can't is listed, each with its
// reason (rtl175Differences); every other line must match. Relations
// hold the rest: the mechanism array's frame is the main routine's FP, a
// traceback row with no module has its rel PC equal to its abs PC, and
// FREP0VA is the page after the last image.
func TestRTL175Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	steps := readRTL175Log(t)

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "CREATE/DIRECTORY SYS$SYSDEVICE:[TEST.VMS]",
		"SET DEFAULT SYS$SYSDEVICE:[TEST]")

	src, err := os.ReadFile(filepath.Join(rtl175Dir, "tb175.mar"))
	if err != nil {
		t.Fatal(err)
	}

	s.WriteText("[TEST]TB175.MAR", strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")...)
	s.Quietly("MACRO TB175", "LINK TB175", "MACRO/DEBUG/OBJECT=TB175D TB175", "LINK/DEBUG TB175D")

	for _, image := range []string{"tb175", "tb175d"} {
		data, err := os.ReadFile(filepath.Join(rtl175Dir, "vax", image+".exe"))
		if err != nil {
			t.Fatal(err)
		}

		// The file came back from the exchange volume a few bytes past
		// its last whole block; an image is whole blocks.
		if rest := len(data) % 512; rest != 0 {
			data = append(data, make([]byte, 512-rest)...)
		}

		// Under its own name, which SHOW IMAGE and SHOW CALLS show.
		s.WriteFile("[TEST.VMS]"+strings.ToUpper(image)+".EXE", data, sysvol.Binary)
	}

	s.Quietly(`MK == "WRITE SYS$OUTPUT ""END""+""MARK"""`, `ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS"`)

	checkInstalls(t, s, steps["I01"])
	checkSections(t, s)

	vmsLayout := imageLayout(t, steps["D01"][1].out)
	compared := 0

	for _, build := range []struct{ name, tb, tbd string }{
		{"govax's TB175", "SYS$SYSDEVICE:[TEST]TB175", "SYS$SYSDEVICE:[TEST]TB175D"},
		{"VMS's TB175", "SYS$SYSDEVICE:[TEST.VMS]TB175", "SYS$SYSDEVICE:[TEST.VMS]TB175D"},
	} {
		s.Quietly("TB :== $"+build.tb, "TBD :== $"+build.tbd)

		// govax's layout, from a session that only looks.
		s.Run("TBD M")
		layout := imageLayout(t, splitOutput(s.Run("SHOW IMAGE")))
		s.Run("EXIT")

		for _, id := range rtl175Cases {
			atException := false

			for _, step := range steps[id] {
				if step.command == "MK" {
					continue
				}

				got := splitOutput(s.Run(step.command))
				want := step.out

				// A break on an exception: govax is paused in the
				// condition dispatcher, so SHOW CALLS and EXAMINE %PC
				// there show its frame and PC (debuggerDifferences).
				// EXIT's output is VMS's prompts.
				switch {
				case step.command == "GO":
					atException = strings.Contains(strings.Join(step.out, "\n"), "break on exception")
				case step.command == "EXIT",
					atException && (step.command == "SHOW CALLS" || step.command == "EXAMINE %PC"):
					continue
				}

				if diff, ok := rtl175Differences[id]; ok {
					want, got = diff(want, got)
				}

				debug := id[0] == 'D'
				checkRelations(t, build.name, id, step.command, got, layout, debug)

				g := normalize(got, layout, debug)
				w := normalize(want, vmsLayout, debug)

				compared++

				if strings.Join(g, "\n") != strings.Join(w, "\n") {
					t.Errorf("%s, %s, %s: %s\ngot:\n%s\nwant:\n%s\n(as govax wrote it:\n%s)",
						build.name, id, step.command, firstLineDifference(g, w),
						strings.Join(g, "\n"), strings.Join(w, "\n"), strings.Join(got, "\n"))
				}
			}
		}
	}

	// Each build replays every case; a log that parsed to nothing would
	// otherwise pass.
	if compared < 2*len(rtl175Cases) {
		t.Errorf("compared %d steps, want at least %d", compared, 2*len(rtl175Cases))
	}

}

// checkInstalls replays I01, each library as INSTALL LIST/FULL shows it.
// Compared are the file's name and its flags (Open Hdr Shar Prot Lnkbl),
// and its global section count. The device and directory line is each
// system's own, and the access and sharing counts are of the processes
// that ran before. UVMTHRTL is VMS's alone (not one of govax's
// libraries), and two counts differ (installDifferences).
func checkInstalls(t *testing.T, s *consoletest.System, steps []rtl175Step) {
	t.Helper()

	keep := func(name string, lines []string) []string {
		var out []string

		for _, line := range lines {
			switch trimmed := strings.TrimSpace(line); {
			case strings.HasSuffix(trimmed, "Lnkbl"):
				out = append(out, trimmed)
			case strings.HasPrefix(trimmed, "Global section count"):
				if count, ok := installDifferences[name]; ok {
					trimmed = "Global section count       = " + count
				}

				out = append(out, trimmed)
			}
		}

		return out
	}

	compared := 0

	for _, step := range steps {
		name, ok := strings.CutPrefix(step.command, "INSTALL LIST/FULL SYS$SHARE:")
		if !ok || name == "UVMTHRTL.EXE" {
			continue
		}

		got := keep(name, splitOutput(s.Run(step.command)))
		want := keep(name, step.out)
		compared++

		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("I01, %s: %s\ngot:\n%s\nwant:\n%s", step.command, firstLineDifference(got, want),
				strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	if compared != 8 {
		t.Errorf("I01: compared %d libraries, want 8", compared)
	}
}

// checkSections holds govax's TB175.EXE to X01, VMS's ANALYZE/IMAGE of
// the image VMS's LINK made (vax/tb175.anl): each image section's type,
// pages, flags set, and, for a library, its global section's name and
// ident. LINK records a library as VMS's image of it is, not as govax's
// smaller one (vmsdef.SharedImageSections), so they match.
func checkSections(t *testing.T, s *consoletest.System) {
	t.Helper()

	sectionLines := regexp.MustCompile(`section type|global section (name|major)|page count|ISD\$V_[A-Z]+ +1`)

	keep := func(lines []string) []string {
		var out []string

		for _, line := range lines {
			if sectionLines.MatchString(line) {
				out = append(out, strings.TrimSpace(line))
			}
		}

		return out
	}

	data, err := os.ReadFile(filepath.Join(rtl175Dir, "vax", "tb175.anl"))
	if err != nil {
		t.Fatal(err)
	}

	want := keep(strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n"))
	got := keep(splitOutput(s.Run("ANALYZE/IMAGE TB175.EXE")))

	if len(want) < 40 || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("X01, TB175.EXE's image sections: %s\ngot:\n%s\nwant:\n%s", firstLineDifference(got, want),
			strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// installDifferences are the libraries whose global section count is
// govax's own, with the count both are compared as. The count is the
// image's shared sections. SECURESHRP's three on VMS are protected
// sections of code and data that govax's, a vector over Go services,
// has one of; DECC$SHR's four are VMS's code split among clusters,
// govax's two the vector and the code. A program sees neither.
var installDifferences = map[string]string{
	"SECURESHRP.EXE": "<image's own>",
	"DECC$SHR.EXE":   "<image's own>",
}

// firstLineDifference describes where got and want first differ.
func firstLineDifference(got, want []string) string {
	for i := 0; i < len(got) && i < len(want); i++ {
		if got[i] != want[i] {
			return fmt.Sprintf("line %d is %q, want %q", i+1, got[i], want[i])
		}
	}

	return fmt.Sprintf("%d lines, want %d", len(got), len(want))
}

// rtl175Dir is the probe's directory.
var rtl175Dir = filepath.Join("..", "..", "testdata", "rtl175")

// rtl175Cases are the cases replayed: TB175's parts and the debugger
// sessions. S00, I01, and X01 look at VMS's files and installs, which
// the system tests of each library check on govax (syslibrtl_test.go).
var rtl175Cases = []string{"T01", "T02", "T03", "T04", "T05", "T06", "T07", "T08", "D01", "D02", "D03"}

// rtl175Step is one SEND of the probe's script and what VMS wrote back,
// its echo and prompts left out.
type rtl175Step struct {
	command string
	out     []string
}

// readRTL175Log reads vax/rtl175.raw: each case's steps, by case ID.
func readRTL175Log(t *testing.T) map[string][]rtl175Step {
	t.Helper()

	return readProbeLog(t, filepath.Join(rtl175Dir, "vax", "rtl175.raw"))
}

// readProbeLog reads a probe's record (a ttprobe log, or a capture) as
// each case's steps: the command each piece's keys typed (a capture's
// KEY, which spells out no keys, is left out) and the lines VMS wrote
// back, without the command's echo, CRs, NULs, and the character set and
// keypad sequences.
func readProbeLog(t *testing.T, path string) map[string][]rtl175Step {
	t.Helper()

	rec, err := termscript.ReadRecord(path)
	if err != nil {
		t.Fatal(err)
	}

	clean := strings.NewReplacer("\r", "", "\x00", "", "\x1b)0", "", "\x1b=", "")
	steps := map[string][]rtl175Step{}

	for _, c := range rec.Cases {
		for _, p := range c.Pieces {
			if p.Keys == "" {
				continue
			}

			command := strings.TrimSuffix(p.Keys, "\r")
			lines := splitOutput(clean.Replace(string(p.Output)))

			if len(lines) > 0 && lines[0] == command {
				lines = lines[1:] // the echo
			}

			steps[c.ID] = append(steps[c.ID], rtl175Step{command: command, out: lines})
		}
	}

	return steps
}

// splitOutput is text's lines, each trimmed on the right, without blank
// lines and prompts ("$ ", "DBG> ").
func splitOutput(text string) []string {
	var out []string

	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t\r")

		switch trimmed := strings.TrimSpace(line); {
		case trimmed == "", trimmed == "$", trimmed == "> $", strings.HasSuffix(trimmed, "DBG>"):
			continue
		}

		out = append(out, line)
	}

	return out
}

// layoutImage is one image of SHOW IMAGE's list.
type layoutImage struct {
	name       string
	base, end  uint32
	main       bool
	vectorSize uint32 // a library's vector and data, compared by offset
}

// imageLayout reads SHOW IMAGE's rows: each image, where it is, and the
// set one, which is the main image.
func imageLayout(t *testing.T, lines []string) []layoutImage {
	t.Helper()

	var images []layoutImage

	for _, line := range lines {
		f := strings.Fields(strings.TrimPrefix(line, "*"))
		if len(f) != 4 || (f[1] != "yes" && f[1] != "no") || debuggerImages[f[0]] {
			continue // VMS's debugger's own images aren't the program's
		}

		base, err1 := strconv.ParseUint(f[2], 16, 32)
		end, err2 := strconv.ParseUint(f[3], 16, 32)

		if err1 != nil || err2 != nil {
			continue
		}

		images = append(images, layoutImage{
			name: f[0], base: uint32(base), end: uint32(end),
			main: strings.HasPrefix(line, "*"), vectorSize: vectorSize(t, f[0]),
		})
	}

	if len(images) == 0 {
		t.Fatalf("no images in SHOW IMAGE's output:\n%s", strings.Join(lines, "\n"))
	}

	return images
}

// vectorSize is how much of library name's image, from its start, is
// its transfer vector and data, the same in govax's image as in VMS's:
// past its last relocatable global symbol, a longword or entry. 0 for an
// image govax has no library of.
func vectorSize(t *testing.T, name string) uint32 {
	data, ok := rtlimage.Image(name)
	if !ok {
		return 0
	}

	p, err := dbgsym.ReadGlobals(data, 0)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	size := uint32(0)

	for _, n := range p.GlobalOrder {
		if s, ok := p.Globals.Get(n); ok && s.Value < 0x10000 {
			size = max(size, s.Value+8)
		}
	}

	return size
}

// hexWord matches an address or longword as the outputs write it.
var hexWord = regexp.MustCompile(`\b[0-9A-F]{8}\b`)

// shareOffset matches the debugger's name of an address in an image
// whose symbols aren't set: SHARE$LIBRTL+11EDE.
var shareOffset = regexp.MustCompile(`SHARE\$([A-Z0-9$_]+)\+([0-9A-F]+)`)

// pslAfter matches a PSL in a message (PSL=0BC00000), and a handler's
// signal array's last word, the PSL.
var (
	pslAfter    = regexp.MustCompile(`PSL=([0-9A-F]{8})`)
	signalWords = regexp.MustCompile(`^HANDLER signal \d+ words:`)
)

// normalize writes lines with each address replaced by what is compared
// of it, under layout (VMS's or govax's).
func normalize(lines []string, layout []layoutImage, debug bool) []string {
	out := make([]string, 0, len(lines))

	for _, line := range lines {
		// FREP0VA and FP depend on the images' sizes and the stack's
		// place; checkRelations holds them to what they must be.
		if strings.HasPrefix(line, "FREP0VA ") {
			out = append(out, "FREP0VA <free>")

			continue
		}

		line = pslAfter.ReplaceAllStringFunc(line, func(m string) string { return "PSL=" + maskPSL(m[4:], debug) })

		if signalWords.MatchString(line) {
			if at := strings.LastIndexByte(line, ' '); at > 0 {
				line = line[:at+1] + maskPSL(line[at+1:], debug)
			}
		}

		line = shareOffset.ReplaceAllStringFunc(line, func(m string) string {
			sub := shareOffset.FindStringSubmatch(m)
			off, _ := strconv.ParseUint(sub[2], 16, 32)

			for _, img := range layout {
				if img.name == sub[1] && uint32(off) < img.vectorSize {
					return m
				}
			}

			return "SHARE$" + sub[1] + "+<code>"
		})

		line = hexWord.ReplaceAllStringFunc(line, func(word string) string {
			return classify(word, layout)
		})

		out = append(out, line)
	}

	return out
}

// classify is what is compared of the longword word: an address in the
// main image as it is; one in a library's vector or data as the library
// and offset; one in a library's code as the library; one in P1 as P1;
// any other value (a condition, a count) as it is.
func classify(word string, layout []layoutImage) string {
	v64, err := strconv.ParseUint(word, 16, 32)
	if err != nil {
		return word
	}

	v := uint32(v64)

	if v >= 0x7F000000 && v < 0x80000000 {
		return "<P1>"
	}

	for _, img := range layout {
		if v < img.base || v > img.end {
			continue
		}

		switch off := v - img.base; {
		case img.main:
			return word
		case off < img.vectorSize:
			return fmt.Sprintf("<%s+%X>", img.name, off)
		default:
			return "<" + img.name + ">"
		}
	}

	return word
}

// maskPSL is a PSL without its FPD bit and condition codes, which VMS's
// library code and govax's leave differently (A.8). Under the debugger
// the trace bit (T, 0x10) is left out too: VMS's debugger steps past a
// breakpoint's instruction with T set, so an exception there has it in
// its PSL; govax's debugger doesn't trace to do that.
func maskPSL(word string, debug bool) string {
	v, err := strconv.ParseUint(word, 16, 32)
	if err != nil {
		return word
	}

	mask := uint32(0x0800000F)
	if debug {
		mask |= 0x10
	}

	return fmt.Sprintf("%08X", uint32(v)&^mask)
}

// checkRelations checks what normalize leaves out of a step's govax
// output: the handler's mechanism frame is the main routine's FP; a
// traceback row with no module or routine has its rel PC equal to its abs
// PC; and, outside the debugger (whose own images VMS maps there),
// FREP0VA is the page after the last image.
func checkRelations(t *testing.T, build, id, command string, got []string, layout []layoutImage, debug bool) {
	t.Helper()

	fp := ""

	for _, line := range got {
		f := strings.Fields(line)

		switch {
		case len(f) == 2 && f[0] == "FP":
			fp = f[1]

		case strings.HasPrefix(line, "HANDLER mechanism frame ") && len(f) >= 4:
			if f[3] != fp {
				t.Errorf("%s, %s, %s: the mechanism frame is %s, the main routine's FP %s", build, id, command, f[3], fp)
			}

		case len(f) == 2 && strings.HasPrefix(line, "   ") && hexWord.MatchString(f[0]) && hexWord.MatchString(f[1]):
			if f[0] != f[1] {
				t.Errorf("%s, %s, %s: a library's traceback row has rel PC %s, abs PC %s", build, id, command, f[0], f[1])
			}

		case len(f) == 2 && f[0] == "FREP0VA" && !debug:
			end := uint32(0)
			for _, img := range layout {
				end = max(end, img.end)
			}

			if want := fmt.Sprintf("%08X", end+1); f[1] != want {
				t.Errorf("%s, %s, %s: FREP0VA is %s, want %s, after the last image", build, id, command, f[1], want)
			}
		}
	}
}

// rtl175Differences are the listed differences (B.14), each a function
// that takes out of VMS's lines (want) and govax's (got) what differs for
// a reason, which it gives.
var rtl175Differences = map[string]func(want, got []string) ([]string, []string){
	// LBR$INI_CONTROL's fault is two of LBRSHR's frames deep on VMS,
	// where the routine calls another of the library's to store the
	// index; govax's routine is one routine in Go, one frame deep (B.12).
	// The depth and VMS's second blank traceback row are left out.
	"T07": func(want, got []string) ([]string, []string) {
		var w []string

		blank := 0

		for _, line := range want {
			if strings.HasPrefix(line, "HANDLER mechanism frame ") {
				line = strings.Replace(line, "depth 2", "depth 1", 1)
			}

			if strings.HasPrefix(line, "     ") && len(strings.Fields(line)) == 2 {
				if blank++; blank == 2 {
					continue
				}
			}

			w = append(w, line)
		}

		return w, got
	},

	"D01": debuggerDifferences,
	"D02": debuggerDifferences,
	"D03": debuggerDifferences,
}

// debuggerImages are VMS's debugger's own images, which SHOW IMAGE lists
// with the program's: govax's debugger isn't in the program's P0.
var debuggerImages = map[string]bool{"DEBUG": true, "DBGSSISHR": true, "DBGTBKMSG": true, "VAXCMSG": true}

// debuggerDifferences are a debugger session's listed differences:
//
//   - The banner is govax's own ("GOVAX DEBUG"); only the language and
//     module line is compared.
//   - SHOW IMAGE's rows of VMS's debugger's own images, and its totals
//     line, whose count and bytes are of those images too.
//   - At a break on an exception, govax is paused in the condition
//     dispatcher, where its debugger takes the break: SHOW CALLS there
//     shows the dispatcher's frame, and EXAMINE %PC its PC. Those
//     steps' outputs aren't compared.
//   - EXIT's output, VMS's prompts.
func debuggerDifferences(want, got []string) ([]string, []string) {
	keep := func(lines []string) []string {
		var out []string

		for _, line := range lines {
			f := strings.Fields(strings.TrimPrefix(line, "*"))

			switch {
			case strings.Contains(line, "DEBUG Version"), strings.TrimSpace(line) == "GOVAX DEBUG":
				continue
			case len(f) > 0 && debuggerImages[f[0]]:
				continue
			case strings.HasPrefix(strings.TrimSpace(line), "total images:"):
				continue
			}

			out = append(out, line)
		}

		return out
	}

	return keep(want), keep(got)
}
