package dclshell

import "testing"

// TestPseudoImage: the image VMS 7.1 runs for a command govax does in Go,
// by the grammar's name for the command's syntax, as the what159 probe saw
// it (docs/planning/PHASE-159 - WHAT utility.md, V.1 and V.8).
func TestPseudoImage(t *testing.T) {
	t.Parallel()

	for active, want := range map[string]string{
		"DIRECTORY":        "DIRECTORY",
		"SHOW_SYSTEM":      "SHOW",
		"SET_TERMINAL":     "SET",
		"COPY":             "COPY",
		"APPEND":           "COPY",
		"PURGE":            "DELETE",
		"CREATE_DIRECTORY": "CREATE",
		"CREATE_FDL":       "CREATEFDL",
		"ANALYZE_IMAGE":    "ANALYZOBJ",
		"ANALYZE_RMS_FILE": "ANALYZRMS",
		"MACRO":            "MACRO32",
		"LIBRARY":          "LIBRARIAN",
		"HELP":             "VMSHELP",
		"MOUNT":            "VMOUNT",
		"SHOW_QUEUE":       "QUEMAN",
		"SHOW_SECURITY":    "SETSHOSECUR",
		"PRINT":            "SUBMIT",
		"SET_COMMAND":      "CDU",
		"EDIT_EDT":         "EDT",
		"EDIT_HOST":        "TPU",
		"EDIT":             "TPU", // with vax.editor.default unset, HOST
	} {
		if got := pseudoImage(active); got != want {
			t.Errorf("pseudoImage(%q) = %q, want %q", active, got, want)
		}
	}
}

// TestPseudoImageSpec: with no system volume, the name is SYS$SYSTEM's,
// with ";1" for an image VMS doesn't install and no version for one it
// does.
func TestPseudoImageSpec(t *testing.T) {
	t.Parallel()

	c, _ := newTestInterpreter(t)

	for active, want := range map[string]string{
		"SHOW_SYSTEM": "SYS$SYSTEM:SHOW.EXE",
		"MACRO":       "SYS$SYSTEM:MACRO32.EXE;1",
		"BACKUP":      "SYS$SYSTEM:BACKUP.EXE;1",
		"DIRECTORY":   "SYS$SYSTEM:DIRECTORY.EXE",
		"EDIT_EDT":    "SYS$SYSTEM:EDT.EXE",
	} {
		if got := c.pseudoImageSpec(active); got != want {
			t.Errorf("pseudoImageSpec(%q) = %q, want %q", active, got, want)
		}
	}
}
