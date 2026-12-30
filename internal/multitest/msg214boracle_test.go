package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestMsg214bOracle holds the message services to testdata/msg214b, VMS
// 7.1's answers (docs/planning/PHASE-214 - message utility.md): where
// $GETMSG finds the text of a condition value and in what order, what
// $PUTMSG and LIB$SIGNAL print, what DCL shows of an image's final
// status, and what SET MESSAGE changes. It runs the probe itself at
// govax, as `govax probe` runs it through the govax connection.
//
// Each case's commands and their output must match VMS's capture,
// vax/msg214b.capture, line for line, but for what msg214bNormalize
// takes out. The cases that differ are msg214bDifferences'.
//
// It runs twice:
//
//   - "built", at a single-user govax, where the probe runs in process 1
//     at the console's own DCL. govax compiles the message sources and
//     links every image.
//   - "vms", at a multiuser govax, where the probe runs in the console's
//     session, a process whose DCL runs from its stub. The message
//     files, the shareable image, and the programs are VMS's own, which
//     VMS's MESSAGE and LINK made (vax/*.exe): MSG214B.COM compiles and
//     links nothing.
func TestMsg214bOracle(t *testing.T) {
	testproc.Parallel(t)

	t.Run("built", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		probe211{
			name:        "msg214b",
			skip:        []string{"S00", "Z99"},
			normalize:   msg214bNormalize,
			differences: msg214bDifferences,
		}.run(t)
	})

	t.Run("vms", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		probe211{
			name:        "msg214b",
			probe:       msg214bVMSImages(t),
			dialog:      true,
			skip:        []string{"S00", "Z99"},
			normalize:   msg214bNormalize,
			differences: msg214bDifferences,
		}.run(t)
	})
}

// msg214bDir holds the probe.
var msg214bDir = filepath.Join("..", "..", "testdata", "msg214b")

// msg214bImages are the files of VMS's run that the "vms" run sends in
// place of govax's own: the three message files, the shareable image,
// MB214 linked seven ways, and BA.OBJ, the object module that case M06
// gives to SET MESSAGE. MBF.EXE is not among them. It was linked with
// VMS's FORTRAN library, which govax doesn't have.
var msg214bImages = []string{
	"bafile.exe", "bbfile.exe", "bofile.exe", "mbshr.exe",
	"mb0.exe", "mb1.exe", "mb1r.exe", "mb2.exe", "mbo.exe", "mbp.exe", "mbq.exe",
	"ba.obj",
}

// msg214bVMSImages makes a copy of the probe that runs VMS's images:
// each image sent with the probe's other files, MSG214B.COM without its
// MESSAGE, MACRO, and LINK commands, and nothing fetched. It returns the
// copy's probe file.
func msg214bVMSImages(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "msg214b")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(msg214bDir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}

		return string(data)
	}

	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var com []string

	for _, line := range strings.SplitAfter(read("msg214b.com"), "\n") {
		switch {
		case strings.HasPrefix(line, "$ MESSAGE/"), strings.HasPrefix(line, "$ MACRO/"), strings.HasPrefix(line, "$ LINK/"):
		default:
			com = append(com, line)
		}
	}

	var probe []string

	for _, line := range strings.SplitAfter(read("msg214b.probe"), "\n") {
		switch {
		case strings.HasPrefix(line, "    FETCH"):
			// Nothing is made, so nothing is brought back.
		case strings.HasPrefix(line, `    SEND "msg214b.com"`):
			probe = append(probe, line)

			for _, image := range msg214bImages {
				probe = append(probe, `    SEND "`+image+`" AS "`+strings.ToUpper(image)+`" BINARY`+"\n")
			}
		case strings.HasPrefix(line, "    SEND"):
			// The sources aren't compiled.
		default:
			probe = append(probe, line)
		}
	}

	write("msg214b.probe", strings.Join(probe, ""))
	write("msg214b.script", read("msg214b.script"))
	write("msg214b.com", strings.Join(com, ""))

	for _, image := range msg214bImages {
		// An image is whole blocks, and one that came back from an
		// exchange volume may end a few bytes past its last whole block.
		data := read("vax/" + image)
		if rest := len(data) % 512; rest != 0 {
			data += strings.Repeat("\x00", 512-rest)
		}

		write(image, data)
	}

	return filepath.Join(dir, "msg214b.probe")
}

// msg214bDifferences are the cases whose output differs from VMS's, with
// the reason for each. A case that comes to match fails the test.
var msg214bDifferences = map[string]string{
	"R01": msg214bPLIText, "R02": msg214bFORRTL, "R03": msg214bVMSFiles,

	"T01": msg214bPointers, "T02": msg214bPointers, "T03": msg214bPointers, "T04": msg214bPointers,
}

// The reasons of msg214bDifferences.
//
// The R cases ask where VMS keeps the messages of its own libraries.
// govax answers as VMS does for the FOR, MTH, OTS, STR, and LIB values:
// each has its text with no image running. What still differs is not
// the mechanism.
const (
	// The texts of the PLI facility are govax's own
	// (docs/planning/PHASE-119 - PLI support.md, Decision 16). VMS's
	// text for PLI$_ERROR ends with a period, and govax's does not.
	msg214bPLIText = "the PLI facility's texts are govax's own: VMS's \"PL/I ERROR condition.\" has a period"

	// MBF.EXE is the probe program linked with VMS's FORTRAN library,
	// which govax does not have, so the commands that run it fail.
	msg214bFORRTL = "MBF.EXE is linked with VMS's FORRTL, which govax doesn't have"

	// SHRIMGMSG.EXE and PLIMSG.EXE are VMS's own message files.
	msg214bVMSFiles = "SYS$MESSAGE has no SHRIMGMSG or PLIMSG at govax: they are VMS's files"

	// Still to do.
	msg214bPointers = "message pointers are subtask 11"
)

// The two things in a case's output that belong to the system that ran
// it (msg214bNormalize).
var (
	msg214bFound  = regexp.MustCompile(`^(FIND R0 00000001 VALUE) [0-9A-F]{8}$`)
	msg214bSystem = regexp.MustCompile(`(error activating image) \S+(\[SYSLIB\]NOSUCH214\.EXE;)$`)
)

// msg214bNormalize takes out of a case's output what belongs to each
// system:
//
//   - The address of the routine that LIB$FIND_IMAGE_SYMBOL found (H02),
//     which is where the activator put the shareable image.
//   - The system disk's name and root in the specification of an image
//     that SYS$SHARE doesn't have (H02): SIMVAX$DUA0:[SYS0.SYSCOMMON.]
//     at the VAX.
func msg214bNormalize(_ string, lines []string) []string {
	out := make([]string, len(lines))

	for i, line := range lines {
		line = msg214bFound.ReplaceAllString(line, "$1 (address)")
		line = msg214bSystem.ReplaceAllString(line, "$1 (system)$2")
		out[i] = line
	}

	return out
}
