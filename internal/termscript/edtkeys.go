package termscript

import "strings"

// This file is EDT's names for the keypad's keys (docs/planning/PHASE-170
// - EDT keypad mode.md, subtask 9): with SET KEYNAMES EDT, a KEY word may
// name an EDT keypad function, as the EDT Reference Manual's examples do
// (KEY FNDNXT, KEY GOLD PAGE, KEY COMMAND), and KEY types the VT100 keys
// that do it. A GOLD function is GOLD and its key: FIND is PF1 PF3. A
// name the manual writes with a blank (DEL L, OPEN LINE) is written with
// a hyphen (DEL-L, OPEN-LINE), so that a KEY word stays one word.
//
// Three names are the LK201's keys as well (FIND, HELP, SELECT), which
// is why EDT's names are a mode: under SET KEYNAMES VT100, the default,
// KEY's words are the VT100's (and the LK201's) only.

// edtKeys are EDT's keypad functions at a VT100, by name, each the
// VT100 keys that do it (the manual's keypad diagram).
var edtKeys = map[string][]string{
	"GOLD": {"PF1"}, "HELP": {"PF2"}, "FNDNXT": {"PF3"}, "DEL-L": {"PF4"},
	"PAGE": {"KP7"}, "SECT": {"KP8"}, "APPEND": {"KP9"}, "DEL-W": {"KPMINUS"},
	"ADVANCE": {"KP4"}, "BACKUP": {"KP5"}, "CUT": {"KP6"}, "DEL-C": {"KPCOMMA"},
	"WORD": {"KP1"}, "EOL": {"KP2"}, "CHAR": {"KP3"}, "ENTER": {"ENTER"},
	"LINE": {"KP0"}, "SELECT": {"KPPERIOD"},

	"FIND": {"PF1", "PF3"}, "UND-L": {"PF1", "PF4"},
	"COMMAND": {"PF1", "KP7"}, "FILL": {"PF1", "KP8"}, "REPLACE": {"PF1", "KP9"},
	"UND-W": {"PF1", "KPMINUS"}, "BOTTOM": {"PF1", "KP4"}, "TOP": {"PF1", "KP5"},
	"PASTE": {"PF1", "KP6"}, "UND-C": {"PF1", "KPCOMMA"}, "CHNGCASE": {"PF1", "KP1"},
	"DEL-EOL": {"PF1", "KP2"}, "SPECINS": {"PF1", "KP3"}, "SUBS": {"PF1", "ENTER"},
	"OPEN-LINE": {"PF1", "KP0"}, "RESET": {"PF1", "KPPERIOD"},
}

// isEDTKey reports whether name (in capitals) is one of EDT's names.
func isEDTKey(name string) bool {
	_, ok := edtKeys[strings.ToUpper(name)]

	return ok
}

// keyNames is the VT100 keys a KEY word types once: under SET KEYNAMES
// EDT, an EDT name's keys; otherwise the word itself.
func (s *Session) keyNames(name string) []string {
	if s.edtKeyNames {
		if names, ok := edtKeys[name]; ok {
			return names
		}
	}

	return []string{name}
}
