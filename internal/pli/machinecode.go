package pli

import (
	"strings"

	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/pli/listing"
)

// Assembly is what the command learned assembling the MACRO, which the
// listing shows: the object's program sections, and each MACRO line's
// code (its offset and bytes, by the line's number from 1). Either may be
// missing: a compilation not assembled has neither.
type Assembly struct {
	Psects []listing.Psect
	Code   func(macroLine int) (offset uint32, bytes []byte, ok bool)
}

// machineGroups are the MACRO file's code lines grouped by the PL/I line
// they belong to, in the file's order (/MACHINE_CODE). A source line's
// comment, or a repeat mark (dbgtable.PLILine), starts a line's code; it
// runs to the next one, or to the end of the routine: a storage map, a
// directive other than .ENTRY, or a direct assignment. Comments and blank
// lines aren't code.
func machineGroups(macro []string, code func(int) (uint32, []byte, bool)) []listing.MachineGroup {
	var groups []listing.MachineGroup

	current := 0

	for i, record := range macro {
		if n, ok := dbgtable.PLILine(record); ok {
			current = n

			continue
		}

		text, _, _ := strings.Cut(record, ";")
		fields := strings.Fields(text)

		switch {
		case len(fields) == 0:
			if strings.HasPrefix(record, "; Storage map") {
				current = 0
			}

			continue
		case strings.HasPrefix(fields[0], ".") && fields[0] != ".ENTRY",
			strings.Contains(text, "="):
			current = 0

			continue
		case current == 0:
			continue
		}

		line := listing.MachineLine{Text: strings.TrimLeft(record, " ")}
		if code != nil {
			line.Offset, line.Bytes, line.Known = code(i + 1)
		}

		if len(groups) == 0 || groups[len(groups)-1].Line != current {
			groups = append(groups, listing.MachineGroup{Line: current})
		}

		last := &groups[len(groups)-1]
		last.Code = append(last.Code, line)
	}

	return groups
}
