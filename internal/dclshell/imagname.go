package dclshell

import (
	"strings"

	"github.com/tucats/govax/internal/dclcmd"
)

// The image a command runs on VMS, for a command govax does in Go
// (docs/planning/PHASE-159 - WHAT utility.md, D.7 and the probe's V.1).
//
// On VMS nearly every DCL command runs an image: DIRECTORY runs
// SYS$SYSTEM:DIRECTORY.EXE, SHOW SYSTEM runs SHOW.EXE, MACRO runs
// MACRO32.EXE. While it runs, the process's JPI$_IMAGNAME names that file,
// and Ctrl/T, SHOW PROCESS, F$GETJPI, and another user's WHAT see it. govax
// does most of those commands in Go, with no image at all; so that a
// process compiling with PLI doesn't look idle at DCL, the dispatcher
// gives it, for as long as the command runs, the name of the image VMS
// would have run (pseudoImage). A command DCL does itself on VMS
// (dclOwnCommands) gets none, as there.

// vmsImageOf is the image VMS 7.1 runs for a command whose image isn't
// named for its verb, by the grammar's name for the command's syntax
// (dcl.Result.Active). Every other command runs the image named for its
// verb (DIRECTORY, TYPE, COPY, SHOW, SET, INSTALL, REPLY, ...), as a CLD
// verb with no IMAGE clause does. The probe (testdata/what159) watched
// JPI$_IMAGNAME while VMS 7.1 ran each command: V.1 and V.8.
var vmsImageOf = map[string]string{
	"ANALYZE_IMAGE":              "ANALYZOBJ",
	"ANALYZE_OBJECT":             "ANALYZOBJ",
	"ANALYZE_RMS_FILE":           "ANALYZRMS",
	"APPEND":                     "COPY",
	"CREATE_FDL":                 "CREATEFDL",
	"DEFINE_CHARACTERISTIC":      "QUEMAN",
	"DELETE_CHARACTERISTIC":      "QUEMAN",
	"DELETE_ENTRY":               "QUEMAN",
	"DELETE_QUEUE":               "QUEMAN",
	"DIFFERENCES":                "DIFF",
	"EDIT":                       "TPU", // EVE, VMS's default editor: a bare EDIT that runs the host editor (vax.editor.default HOST; pseudoImage)
	"EDIT_EDT":                   "EDT", // installed, as VMS 7.1's was (testdata/edt166's S01)
	"EDIT_HOST":                  "TPU",
	"EDIT_SUM":                   "SUMSLP",
	"HELP":                       "VMSHELP",
	"INITIALIZE":                 "INIT",
	"INITIALIZE_QUEUE":           "QUEMAN",
	"LIBRARY":                    "LIBRARIAN",
	"MACRO":                      "MACRO32",
	"MOUNT":                      "VMOUNT",
	"PLI":                        "PLIG", // the author's; PL/I isn't on the probe's VAX
	"PRINT":                      "SUBMIT",
	"PURGE":                      "DELETE",
	"SET_ACL":                    "SETSHOSECUR",
	"SET_COMMAND":                "CDU",
	"SET_ENTRY":                  "QUEMAN",
	"SET_QUEUE":                  "QUEMAN",
	"SET_SECURITY":               "SETSHOSECUR",
	"SHOW_ACL":                   "SETSHOSECUR",
	"SHOW_ENTRY":                 "QUEMAN",
	"SHOW_QUEUE":                 "QUEMAN",
	"SHOW_QUEUE_CHARACTERISTICS": "QUEMAN",
	"SHOW_QUEUE_MANAGER":         "QUEMAN",
	"SHOW_SECURITY":              "SETSHOSECUR",
	"START_QUEUE":                "QUEMAN",
	"START_QUEUE_MANAGER":        "QUEMAN", // unprobed: START/QUEUE's, taken to be
	"STOP_QUEUE":                 "QUEMAN",
	"STOP_QUEUE_MANAGER":         "QUEMAN", // unprobed: STOP/QUEUE's, taken to be
	"SYNCHRONIZE":                "QUEMAN",
}

// uninstalledImages are the images whose JPI$_IMAGNAME VMS 7.1 gave with
// a version (";1"): those it doesn't install (V.2). An installed image's
// name, taken from its known file entry, has none (DIRECTORY, SHOW,
// COPY, ...). The compilers PL/I and FORTRAN weren't on the probe's VAX;
// they are taken to be uninstalled, as MACRO32 is (unconfirmed).
var uninstalledImages = map[string]bool{
	"ANALYZOBJ": true, "ANALYZRMS": true, "BACKUP": true, "CONVERT": true,
	"CREATE": true, "CREATEFDL": true, "DIFF": true, "DISMOUNT": true,
	"DUMP": true, "FORTRAN": true, "INIT": true, "LIBRARIAN": true,
	"MACRO32": true, "PLIG": true, "SUMSLP": true, "VMOUNT": true,
}

// pseudoImage is the image VMS would run for the command whose syntax is
// active: vmsImageOf's, or the verb's (the syntax's name up to its first
// "_": SHOW_SYSTEM is SHOW's).
func pseudoImage(active string) string {
	// A bare EDIT runs EDT when vax.editor.default names it.
	if active == "EDIT" && dclcmd.DefaultEditor() == dclcmd.EditorEDT {
		return vmsImageOf["EDIT_EDT"]
	}

	if image, ok := vmsImageOf[active]; ok {
		return image
	}

	verb, _, _ := strings.Cut(active, "_")

	return verb
}

// pseudoImageSpec is the file specification JPI$_IMAGNAME gives while the
// command whose syntax is active runs in Go: SYS$SYSTEM's file for
// pseudoImage's image, in the physical form the image activator gives a
// real image found there ("_DUA0:[SYSTEM.][SYSEXE]SHOW.EXE"), with ";1"
// for an image VMS doesn't install (uninstalledImages) and no version for
// one it does, though no such file is there. With no system volume (no
// SYS$SYSTEM) it is "SYS$SYSTEM:SHOW.EXE" (a govax choice).
func (c *Interpreter) pseudoImageSpec(active string) string {
	image := pseudoImage(active)

	version := ""
	if uninstalledImages[image] {
		version = "1"
	}

	if env := c.currentEnvironment(); env != nil && env.Session != nil && env.Session.SystemDirectoryDefined() {
		if _, physical, _ := env.Session.FindSystemImage(image); physical != "" {
			if at := strings.LastIndexByte(physical, ';'); at >= 0 {
				physical = physical[:at]
			}

			if version != "" {
				physical += ";" + version
			}

			return physical
		}
	}

	spec := "SYS$SYSTEM:" + image + ".EXE"
	if version != "" {
		spec += ";" + version
	}

	return spec
}
