package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmserrors"
)

// `govax script --check FILE` (docs/planning/PHASE-176 - script
// language.md, Decision 13): the script is loaded as a run would load it,
// includes, procedures, and loops expanded, and nothing runs. A syntax
// error is shown as SCRIPTSYNTAX, and the status is 1. Otherwise each of
// the lint's warnings is shown as SCRIPTWARN with its reason, then
// SCRIPTCHECKED, and the status is 0: a warning doesn't stop a run.
//
// --expand shows the statements as the script will run them, each with
// its label ("40.3" is line 3 of the procedure called at line 40);
// --procedures lists what the script can call, with the first line of
// each one's comment. --target says what IF TARGET tests (VMS unless it
// says GOVAX), and --case, --from, and --rerun are checked against the
// script's cases.

// checkScript is --check, reporting to hostOut.
func checkScript(name string, hostOut io.Writer) error {
	target := termscript.TargetVMS

	switch strings.ToUpper(hostScriptOptions.target) {
	case "", termscript.TargetVMS:
	case termscript.TargetGovax:
		target = termscript.TargetGovax
	default:
		return errors.New("script: --target is GOVAX or VMS")
	}

	sc, err := parseScriptFile(name, target)
	if err != nil {
		return err
	}

	if err := hostScriptOptions.choice.choose(name, sc); err != nil {
		return err
	}

	if hostScriptOptions.procedures {
		writeProcedures(hostOut, sc.Procedures())
	}

	if hostScriptOptions.expand {
		writeExpansion(hostOut, sc.Statements)
	}

	warnings := sc.Warnings()

	for _, w := range warnings {
		msg := vmserrors.Wrap(vmserrors.GOVAX_SCRIPTWARN, vmserrors.Reason(w.Reason), name, w.Label)
		fmt.Fprintln(hostOut, "%"+msg.Error())
	}

	count := fmt.Sprintf("%d warnings", len(warnings))
	if len(warnings) == 1 {
		count = "1 warning"
	}

	fmt.Fprintln(hostOut, "%"+vmserrors.New(vmserrors.GOVAX_SCRIPTCHECKED, name, len(sc.Statements), count).Error())

	return nil
}

// writeExpansion writes each statement with its label, the labels in a
// column as wide as the widest.
func writeExpansion(w io.Writer, sts []*termscript.Statement) {
	width := 0
	for _, st := range sts {
		width = max(width, len(st.Label))
	}

	for _, st := range sts {
		fmt.Fprintf(w, "%-*s  %s\n", width, st.Label, st.Text)
	}
}

// writeProcedures writes each procedure: its PROCEDURE line's words and
// where it is defined, then the first line of its comment, indented.
func writeProcedures(w io.Writer, procs []termscript.ProcedureInfo) {
	for _, p := range procs {
		fmt.Fprintf(w, "%s  (line %d of %s)\n", p.Header, p.Line, p.File)

		if p.Summary != "" {
			fmt.Fprintf(w, "    %s\n", p.Summary)
		}
	}
}
