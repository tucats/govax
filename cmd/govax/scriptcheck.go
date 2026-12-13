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
// script's cases. --library, with no script named, lists the built-in
// library's files and procedures, or, with a file named, writes it.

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

	fmt.Fprintln(hostOut, "%"+vmserrors.New(vmserrors.GOVAX_SCRIPTCHECKED, name,
		counted(len(sc.Statements), "statement"), counted(len(warnings), "warning")).Error())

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

// checkLibrary is --check --library (Decision 10). With no file named it
// lists govax's built-in script library: each file, the first line of its
// comment, and its procedures as --procedures shows them. With a file
// named (dcl.inc) it writes the file's text, to read or to copy out and
// adapt: a copy beside a script is the one its INCLUDE reads.
func checkLibrary(params []string, hostOut io.Writer) error {
	switch {
	case len(params) > 1:
		return errors.New("script: --library shows one file of the library at a time")
	case hostScriptOptions.expand || hostScriptOptions.procedures || hostScriptOptions.target != "" ||
		hostScriptOptions.choice.given():
		return errors.New("script: --library is used with --check alone")
	case len(params) == 1:
		src, ok := termscript.LibraryFile(params[0])
		if !ok {
			return fmt.Errorf("script: %s isn't in the library, which has %s", params[0],
				strings.Join(termscript.LibraryFiles(), ", "))
		}

		_, err := io.WriteString(hostOut, src)

		return err
	}

	for i, name := range termscript.LibraryFiles() {
		// Each file is loaded as a script that includes it, which checks
		// it as a run would and lists its procedures. The Includer finds
		// nothing, so that the library's own file is read, never one of
		// the same name in the current directory.
		sc, err := termscript.ParseWith("library", fmt.Sprintf("INCLUDE %q\n", name),
			termscript.LoadOptions{Include: noIncludes})
		if err != nil {
			return fmt.Errorf("script: the library's %s doesn't load: %w", name, err)
		}

		if i > 0 {
			fmt.Fprintln(hostOut)
		}

		src, _ := termscript.LibraryFile(name)
		fmt.Fprintln(hostOut, firstComment(src))
		writeProcedures(hostOut, sc.Procedures())
	}

	return nil
}

// firstComment is the text of a file's first line, a comment, without
// its "!".
func firstComment(src string) string {
	line, _, _ := strings.Cut(src, "\n")

	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "!"))
}

// noIncludes is an Includer that finds no file, leaving every INCLUDE to
// the built-in library.
func noIncludes(name, _ string) (string, string, error) {
	return "", "", fmt.Errorf("the included file %s can't be read", name)
}

// counted says how many of a thing there are, the noun plural unless
// there is one: "1 warning", "29 statements", "0 warnings".
func counted(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}
