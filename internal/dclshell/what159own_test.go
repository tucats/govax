package dclshell_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestWhat159DCLOwnDataLines: the commands the Phase 159 probe moved
// across the line between DCL's own commands and images
// (docs/planning/PHASE-159 - WHAT utility.md, V.3, and SHOW VERSION, which
// part A's oracle found) do in a procedure what VMS does with the data
// line after them: after one of DCL's own, DCL reads it as a command
// (IVVERB); after an image, DCL skips it (SKPDAT).
func TestWhat159DCLOwnDataLines(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[O159]", "SET DEFAULT SYS$SYSDEVICE:[O159]")
	s.WriteText("[O159]A.TXT", "alpha")

	for _, c := range []struct {
		command string
		own     bool
	}{
		{"ALLOCATE NLA0:", true},
		{"DEALLOCATE NLA0:", true},
		{"CREATE/NAME_TABLE O159_TABLE", true},
		{"RECALL/ALL", true},
		{"SET PROTECTION=(S:RWED,O:RWED,G:RE,W:RE)/DEFAULT", true},
		{"SHOW VERSION", true},
		{"SET PROTECTION=(W:RE) A.TXT", false},
		{"SYNCHRONIZE/ENTRY=999999", false},
	} {
		s.WriteText("[O159]P.COM", "$ SET NOON", "$ "+c.command, "O159DATA", "$ WRITE SYS$OUTPUT \"O159END\"")

		out := s.Run("@P")

		ivverb := strings.Contains(out, "IVVERB") && strings.Contains(out, `\O159DATA\`)
		skpdat := strings.Contains(out, "SKPDAT")

		if c.own && (!ivverb || skpdat) || !c.own && (ivverb || !skpdat) || !strings.Contains(out, "O159END") {
			t.Errorf("%s (DCL's own: %v):\n%s", c.command, c.own, out)
		}
	}
}
