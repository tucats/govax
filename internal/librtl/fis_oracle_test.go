package librtl_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
)

// TestLib158FindImageSymbolOracle runs Phase 158's LIB$FIND_IMAGE_SYMBOL
// probes, testdata/lib158's LIB158 (round 1) and LIB158F (round 2), and
// holds their output to VMS 7.1's (vax/lib158-vax.txt, vax/lib158f-vax.txt)
// line for line (docs/planning/PHASE-158, V.1 to V.10, V.20 to V.22, V.37;
// D.6 and D.14). The programs and their shareable images are built as
// LIB158.COM and LIB158B.COM built them, in one directory.
//
// What can't read the same on two systems is evened out first:
//
//   - A signal's string argument is a descriptor on the stack, whose
//     address differs (B03, F01, F02's third longword).
//   - The file specifications in LIB$_ACTIMAGE's message name VMS's
//     device and system root, SIMVAX$DUA0: and [SYS0.SYSCOMMON.], where
//     govax's are _DUA0: and [SYSTEM.], and round 2's directory, [L158B].
//   - The census's offsets, for a library govax only stands for: with no
//     transfer vector in memory, the distance from LIB$GET_VM to another
//     entry isn't VMS's (D.6), so such a census line is held to whether
//     VMS found the name, and a name not found to VMS's line itself. A
//     library govax has an image of (internal/rtlimage: LIBRTL, since
//     docs/planning/PHASE-175 - RTL images.md) has VMS's vector, so its
//     lines are held to VMS's exactly, but for govax's own entries
//     (vmsdef.GovaxImageSymbols: LIB$GET_LOGICAL, D.10), which govax finds
//     and VMS 7.1 didn't.
//   - F03's first argument, the init coroutine, lies in the LIB$INITIALIZE
//     module, whose code is govax's own (V.37): it is at another offset
//     and starts another entry mask. Its value is held to govax's layout.
//
// The images are copied into memory, as they are with paging off;
// TestLib158FindImageSymbolPagingOracle maps them.
func TestLib158FindImageSymbolOracle(t *testing.T) {
	t.Parallel()

	findImageSymbolOracle(t)
}

// TestLib158FindImageSymbolPagingOracle is TestLib158FindImageSymbolOracle
// with paging on, so that each image LIB$FIND_IMAGE_SYMBOL activates is
// mapped from its file (internal/machine's imageMap). The setting is the
// whole process's, so the test runs in a process of its own.
func TestLib158FindImageSymbolPagingOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	settings.Set("vax.sysgen.paging.enable", "true")
	findImageSymbolOracle(t)
}

// findImageSymbolOracle builds and runs the probes and compares their
// output with VMS's.
func findImageSymbolOracle(t *testing.T) {
	t.Helper()

	read := func(name string) []string {
		t.Helper()

		data, err := os.ReadFile(consoletest.RepoPath(t, "testdata", "lib158", name))
		if err != nil {
			t.Fatal(err)
		}

		return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	}

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[L158]", "SET DEFAULT SYS$SYSDEVICE:[L158]")

	for _, name := range []string{
		"lib158.mar", "l158n.mar", "l158s.mar", "l158s.opt", "l158i.mar", "l158i.opt",
		"l158m.mar", "l158u.mar", "lib158f.mar", "l158j.mar", "l158j.opt", "l158k.mar", "l158k.opt",
	} {
		s.WriteText("[L158]"+strings.ToUpper(name), read(name)...)
	}

	build := func(commands ...string) {
		t.Helper()

		for _, command := range commands {
			if out := s.Run(command); out != "" {
				t.Fatalf("%s:\n%s", command, out)
			}
		}
	}

	run := func(image string) []string {
		return strings.Split(strings.TrimRight(s.Run("RUN "+image), "\n"), "\n")
	}

	// Round 1 (LIB158.COM).
	build(
		"MACRO/NOLIST L158S",
		"LINK/NOMAP/SHAREABLE L158S,L158S/OPTIONS",
		"MACRO/NOLIST L158I",
		"LINK/NOMAP/SHAREABLE L158I,L158I/OPTIONS",
		"MACRO/NOLIST LIB158",
		"MACRO/NOLIST L158N",
		"LINK/NOMAP LIB158,L158N",
		"DEFINE L158LOG SYS$SYSDEVICE:[L158]L158S.EXE",
	)

	// govax's own entries (LIB$GET_LOGICAL), which VMS 7.1's census
	// didn't find, govax's does: their lines are held to being found.
	census := read("vax/lib158-vax.txt")
	for i, line := range census {
		for name, sym := range vmsdef.GovaxImageSymbols {
			if prefix := "C " + sym.Image + " " + name + " "; strings.HasPrefix(line, prefix) {
				census[i] = prefix + "at (govax's own entry)"
			}
		}
	}

	compare(t, "LIB158", run("LIB158"), census)
	s.Quietly("DEASSIGN L158LOG")

	// Round 2's LIB158F (LIB158B.COM).
	build(
		"MACRO/NOLIST L158J",
		"LINK/NOMAP/SHAREABLE L158J,L158J/OPTIONS",
		"MACRO/NOLIST L158K",
		"LINK/NOMAP/SHAREABLE L158K,L158K/OPTIONS",
		"DEFINE L158S SYS$SYSDEVICE:[L158]L158S.EXE",
		"DEFINE L158J SYS$SYSDEVICE:[L158]L158J.EXE",
		"DEFINE L158K SYS$SYSDEVICE:[L158]L158K.EXE",
		"MACRO/NOLIST L158U",
		"MACRO/NOLIST/OBJECT=LIB158F L158M+LIB158F",
		"LINK/NOMAP LIB158F,L158U",
	)

	want := read("vax/lib158f-vax.txt")
	for i, line := range want {
		line = strings.ReplaceAll(line, "SIMVAX$DUA0:[L158B]", "_DUA0:[L158]")
		line = strings.ReplaceAll(line, "SIMVAX$DUA0:[SYS0.SYSCOMMON.]", "_DUA0:[SYSTEM.]")

		// F03: govax's LIB$INITIALIZE module puts CONTINUE, the init
		// coroutine, 0x51 into it (VMS's is 0x55 into its own), an entry
		// mask of ^X000C, R2 and R3, where VMS's saves none.
		switch {
		case strings.HasPrefix(line, "  JINIT argc=1 args "):
			line = "  JINIT argc=1 args ######## 55555555 55555555 55555555 55555555"
		case strings.HasPrefix(line, "  first argument: "):
			line = "  first argument: JINIT1617, LIB$FIND_IMAGE_SYMBOL########"
		case strings.HasPrefix(line, "  it points to "):
			line = "  it points to EFD0000C ######## ######## ########"
		}

		want[i] = line
	}

	got := run("LIB158F")
	for i, line := range got {
		switch {
		case strings.HasPrefix(line, "  JINIT argc=1 args "):
			got[i] = line[:len("  JINIT argc=1 args ")] + "########" + line[len("  JINIT argc=1 args ")+8:]
		case strings.HasPrefix(line, "  first argument: "):
			got[i] = firstArgument.ReplaceAllString(line, "${1}########")
		case strings.HasPrefix(line, "  it points to "):
			got[i] = line[:len("  it points to ")+8] + " ######## ######## ########"
		}
	}

	compare(t, "LIB158F", got, want)

	// The images it activated are on the process's image list, as SHOW
	// IMAGES and the debugger see it, in the order they were activated:
	// LIBRTL, which LIB158F itself was linked against, then L158J (F03),
	// L158K (F04), and L158S, which L158K needs, shared by F07's call for
	// it.
	var names []string
	for _, icb := range s.Console.ImageState(nil).ICBList[1:] {
		names = append(names, icb.Name)
	}

	if got, want := strings.Join(names, " "), "LIBRTL L158J L158K L158S"; got != want {
		t.Errorf("LIB158F's shareable images are %q, want %q", got, want)
	}
}

// firstArgument is F03's line naming the init coroutine: its offset from
// LIB$FIND_IMAGE_SYMBOL's entry in LIBRTL is a number of no meaning, the
// coroutine being in L158J's LIB$INITIALIZE module.
var firstArgument = regexp.MustCompile(`(LIB\$FIND_IMAGE_SYMBOL)-?\d+$`)

// signalString is a result line whose signal's third longword is a
// string descriptor on the stack: LIB$_ACTIMAGE's.
var signalString = regexp.MustCompile(`(sig=4 001512BA 00000001 )[0-9A-F]{8}`)

// hasVector reports whether census line w ("C image name at offset") is
// of a library govax has an image of, whose transfer vector is VMS's, and
// not govax's own entry there ("at (govax's own entry)").
func hasVector(w string) bool {
	fields := strings.Fields(w)
	_, image := rtlimage.Find(fields[1])

	return image && !strings.HasSuffix(w, "(govax's own entry)")
}

// compare holds program's output, got, to VMS's, want, line for line, after
// masking a signal's stack address. A census line ("C image name ...") is
// held to whether VMS found the name, and to VMS's line when it didn't.
func compare(t *testing.T, program string, got, want []string) {
	t.Helper()

	for i := range max(len(got), len(want)) {
		var g, w string
		if i < len(got) {
			g = signalString.ReplaceAllString(got[i], "${1}########")
		}

		if i < len(want) {
			w = signalString.ReplaceAllString(want[i], "${1}########")
		}

		if strings.HasPrefix(w, "C ") && strings.Contains(w, " at ") && !hasVector(w) {
			if name, _, ok := strings.Cut(w, " at "); ok && strings.HasPrefix(g, name+" at ") {
				continue
			}
		}

		if g != w {
			t.Errorf("%s line %d:\n\tgot  %q\n\twant %q", program, i+1, g, w)
		}
	}
}
