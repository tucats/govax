package bootdata

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/help"
)

// HELP lists a topic's subtopics in the order its library holds them, as
// VMS's HELP does: it never sorts them. VMS's own libraries aren't always
// in alphabetical order (EDT's HELP RANGE lists BEGIN before BEFORE,
// testdata/edt171), so govax's HELP doesn't sort either, and the order is
// the help files'. TestHelpTopicOrder keeps govax's own files in order
// instead, by the rules a reader expects:
//
//   - A command's standard topics come in its library's order (see
//     standardOrder): Parameter (or Parameters), Description,
//     Restrictions, Qualifiers, Example (or Examples). A topic may have
//     any of them, and other topics may stand among them (LINK's
//     Shareable_Images before its Qualifiers).
//   - A command's qualifier forms, subtopics named "/NAME" (DELETE's
//     /SYMBOL, EDIT's /EDT), come after its standard topics, in
//     alphabetical order.
//   - A topic with no standard topics and no qualifier forms is a list of
//     keywords (SET's and SHOW's), all in alphabetical order.
//   - The qualifier lines of a topic ("/BRIEF" in column 1, under a
//     Qualifiers topic) are in alphabetical order.
//
// Alphabetical order ignores case and reads "_" as a break between words,
// so that /D_LINES comes before /DEBUG, as a reader looks for it.
func TestHelpTopicOrder(t *testing.T) {
	for _, dir := range HelpLibraries {
		if _, ok := helpOrderExempt[dir]; ok {
			continue
		}

		entries, err := HelpModules(FS, dir)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}

		for _, e := range entries {
			top := help.ParseModule(e.Records)
			if top == nil {
				continue // TestHelpModulesWellFormed reports it
			}

			checkTopicOrder(t, dir, top.Key, top)
		}
	}
}

// helpOrderExempt names what has an order of its own: a library, or a
// topic ("dir path", the path the topic's keys from its module's down),
// whose own list of subtopics and qualifier lines isn't checked. The
// topics below an exempt topic still are.
var helpOrderExempt = map[string]string{
	EDTHelpSourceDir: "VMS's EDT's order (testdata/edt171)",

	// Guides, whose topics are read in sequence.
	HelpSourceDir + " FCALC Commands":                "a guide",
	HelpSourceDir + " FCALC Functions":               "a guide",
	HelpSourceDir + " FCALC Vectors_and_matrices":    "a guide",
	HelpSourceDir + " FORTRAN Fortran_90":            "a guide",
	HelpSourceDir + " FORTRAN Fortran_90 Intrinsics": "a guide",
	HelpSourceDir + " GOVAX":                         "a guide",
	HelpSourceDir + " HINTS":                         "a guide",
	HelpSourceDir + " SYSTEM_VOLUME":                 "a guide",

	// VMS's DEBUG module lists its topics of explanation, then the
	// commands (testdata/disks/help90-vms's dbgv.dlg).
	DebugHelpSourceDir + " DEBUG":    "topics, then commands, as VMS's",
	DebugHelpSourceDir + " SYSDEBUG": "topics, then commands, as VMS's",

	// AUTHORIZE's commands list the qualifiers of a form after the
	// command's own: ADD/IDENTIFIER's /ATTRIBUTES and /VALUE after
	// /IDENTIFIER, LIST/RIGHTS after LIST/IDENTIFIER's /VALUE.
	UAFHelpSourceDir + " ADD Qualifiers":    "a form's qualifiers together",
	UAFHelpSourceDir + " MODIFY Qualifiers": "a form's qualifiers together",
	UAFHelpSourceDir + " LIST Qualifiers":   "a form's qualifiers together",
	UAFHelpSourceDir + " SHOW Qualifiers":   "a form's qualifiers together",
}

// standardOrder ranks a command's standard topics, by library. VMS's
// debugger puts Qualifiers before Description (dbgv.dlg's "Parameters
// Qualifiers Description Examples"); govax's other libraries put
// Description first.
func standardOrder(dir string) map[string]int {
	order := map[string]int{
		"PARAMETER": 1, "PARAMETERS": 1,
		"DESCRIPTION":  2,
		"RESTRICTIONS": 3,
		"QUALIFIERS":   4,
		"EXAMPLE":      5, "EXAMPLES": 5,
	}

	if dir == DebugHelpSourceDir {
		order["QUALIFIERS"] = 2
		order["DESCRIPTION"] = 3
		order["RESTRICTIONS"] = 4
	}

	return order
}

// checkTopicOrder checks the order of top's subtopics and qualifier
// lines, and of each subtopic's below it. path names top ("SET ENTRY").
func checkTopicOrder(t *testing.T, dir, path string, top *help.Topic) {
	t.Helper()

	_, exempt := helpOrderExempt[dir+" "+path]
	standardRank := standardOrder(dir)

	var (
		standard, slashes, keywords []string
		lastRank                    int
		lastStandard                string
	)

	for _, s := range top.Subtopics {
		checkTopicOrder(t, dir, path+" "+s.Key, s)

		if exempt {
			continue
		}

		key := strings.ToUpper(s.Key)

		switch rank, ok := standardRank[key]; {
		case ok:
			if len(slashes) > 0 {
				t.Errorf("%s: %s: %s comes after the qualifier form %s", dir, path, s.Key, slashes[len(slashes)-1])
			}

			if rank < lastRank {
				t.Errorf("%s: %s: %s comes after %s", dir, path, s.Key, lastStandard)
			}

			lastRank, lastStandard = rank, s.Key
			standard = append(standard, s.Key)
		case strings.HasPrefix(key, "/"):
			slashes = append(slashes, s.Key)
		default:
			keywords = append(keywords, s.Key)
		}
	}

	if exempt {
		return
	}

	checkSorted(t, dir, path, "qualifier form", slashes)

	if len(standard) == 0 && len(slashes) == 0 {
		checkSorted(t, dir, path, "subtopic", keywords)
	}

	var lines []string
	for _, s := range top.Slashes {
		lines = append(lines, s.Key)
	}

	checkSorted(t, dir, path, "qualifier", lines)
}

// checkSorted reports the first of keys out of alphabetical order.
func checkSorted(t *testing.T, dir, path, what string, keys []string) {
	t.Helper()

	for i := 1; i < len(keys); i++ {
		if helpOrderKey(keys[i]) < helpOrderKey(keys[i-1]) {
			t.Errorf("%s: %s: %s %s comes after %s", dir, path, what, keys[i], keys[i-1])

			return
		}
	}
}

// helpOrderKey is key as alphabetical order compares it: in upper case,
// with "_" a blank, which comes before every letter and digit.
func helpOrderKey(key string) string {
	return strings.ReplaceAll(strings.ToUpper(key), "_", " ")
}
