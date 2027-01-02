package multitest_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestDcl211bOracle holds govax to testdata/dcl211b, the second round
// of VMS 7.1's answers about DCL (docs/planning/PHASE-211 - deviations
// round.md, subtasks 17a and 18b): which of two qualifiers counts where
// VMS allows both, the element that a refused combination names, a
// mailbox closed or written with no reader, two volumes of one label
// mounted privately, beside a system volume, and beside one marked for
// dismount, and a few rules of procedures. VMS's queue manager was
// running, so govax's is started.
//
// VMS's capture is in two parts. The first run stopped at M13, whose
// WRITE to a mailbox with no reader never came back, to Ctrl/Y or to
// anything else typed, and the author ended the run there
// (vax/dcl211b-1.capture). The cases after the mailbox's were then run
// on their own. M14 was begun as the run was ended and shows nothing,
// so it isn't compared.
func TestDcl211bOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:        "dcl211b",
		queues:      true,
		skip:        []string{"S00", "M14"},
		normalize:   dcl211bNormalize,
		differences: dcl211bDifferences,
	}.run(t)
}

// dcl211bDifferences are the cases whose output differs from VMS's,
// with the reason for each.
var dcl211bDifferences = map[string]string{
	"K07": "govax's DUMP has no /DECIMAL, /HEXADECIMAL, or /OCTAL (IVQUAL); VMS's refused the three together, " +
		"CONFLICT \\DECIMAL\\ (DEVIATIONS.md, [Phase 211])",
	"K08": "as K07's: VMS's CONFLICT \\OCTAL\\ for /OCTAL/DECIMAL",
	"K09": "govax's DUMP has no /BYTE, /WORD, or /LONGWORD (IVQUAL); VMS's CONFLICT \\WORD\\",
	"K15": "govax's DUMP has no /ALLOCATED (IVQUAL); VMS's CONFLICT \\RECORDS\\ with /RECORDS",
	"K16": "govax's DUMP has no /PRINTER (IVQUAL); VMS's CONFLICT \\PRINTER\\ with /OUTPUT",
	"K20": "govax has no key definitions (DEFINE/KEY is IVQUAL); VMS defined PF4 with /NOECHO/NOTERMINATE " +
		"(PLAN.md's candidate, key definitions)",
	"K21": "govax's MOUNT has no /EXTENSION (IVQUAL); VMS's CONFLICT \\FOREIGN\\ with /FOREIGN",
	"K22": "govax's MOUNT has no /WINDOWS (IVQUAL); VMS's CONFLICT \\FOREIGN\\ with /FOREIGN",
	"K25": "as K20's: DELETE/KEY/ALL with a key's name is VMS's MAXPARM \\PF4\\",
	"K99": "as K20's: SHOW KEY/ALL shows the key that K20 defined",
	"M13": "WRITE to a mailbox with no reader waits on both. VMS's DCL then takes no Ctrl/Y: the terminal " +
		"echoed Interrupt thirteen times and never prompted. govax's WRITE gives up its wait at a Ctrl/Y, " +
		"on purpose: a terminal that can't be got back is nothing to copy (DEVIATIONS.md, [Phase 151])",
}

var (
	// dcl211bMinute is a date with a time to the minute, as BACKUP/LIST
	// writes a file's.
	dcl211bMinute = regexp.MustCompile(`[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d`)

	// dcl211bClock is the time of day on REPLY's line.
	dcl211bClock = regexp.MustCompile(`\d\d:\d\d:\d\d$`)

	// dcl211bOn is the node's name in REPLY's line.
	dcl211bOn = regexp.MustCompile(`received on (?:SIMVAX|GOVAX) from`)

	// dcl211bCreator is LIBRARY/LIST's creator: "Librarian T09-20" on
	// VMS 7.1, govax's own name here.
	dcl211bCreator = regexp.MustCompile(`Creator:  .*$`)

	// dcl211bDeleted is LIBRARY/LIST's count of blocks that a
	// compression would give back.
	dcl211bDeleted = regexp.MustCompile(`Recoverable deleted blocks: +\d+`)

	// dcl211bSystem is BACKUP/LIST's line for the system that wrote
	// the save set, and dcl211bBuffers its buffer count.
	dcl211bSystem  = regexp.MustCompile(`^Operating system:  OpenVMS VAX version V\d\.\d.*$`)
	dcl211bBuffers = regexp.MustCompile(`^Buffer count: +\d+$`)
)

// dcl211bNormalize is dcl211Normalize, with what else belongs to each
// system taken out of a command's output:
//
//   - REPLY's line: the node's name and the time of day.
//   - LIBRARY/LIST's creator, and its count of recoverable deleted
//     blocks, 3 on VMS and 5 on govax after a module was replaced twice
//     (DEVIATIONS.md, [Phase 211]).
//   - BACKUP/LIST's heading for a save set that each system wrote
//     itself: the release of VMS, the buffer count (VMS 7.1's 10,
//     govax's 8), and the CPU's ID, a line that govax's save sets,
//     whose ID is 0, don't have.
func dcl211bNormalize(id string, lines []string) []string {
	lines = dcl211Normalize(id, lines)
	out := make([]string, 0, len(lines))

	for _, line := range lines {
		if strings.HasPrefix(line, "CPU ID register:") {
			continue
		}

		line = dcl211bMinute.ReplaceAllLiteralString(line, "<time>")
		line = dcl211bOn.ReplaceAllLiteralString(line, "received on NODE from")
		line = dcl211bCreator.ReplaceAllLiteralString(line, "Creator:  <the librarian>")
		line = dcl211bDeleted.ReplaceAllLiteralString(line, "Recoverable deleted blocks:  <n>")
		line = dcl211bSystem.ReplaceAllLiteralString(line, "Operating system:  <the release>")
		line = dcl211bBuffers.ReplaceAllLiteralString(line, "Buffer count:  <n>")

		if strings.HasPrefix(strings.TrimPrefix(line, "\a"), "Reply received on") {
			line = dcl211bClock.ReplaceAllLiteralString(line, "<clock>")
		}

		out = append(out, line)
	}

	return out
}
