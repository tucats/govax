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
// library's files and procedures, then its connections, or, with a file
// named, writes it.
//
// --connection loads the script with that connection (connection.go), as
// a run would: its CONNECT and DISCONNECT are checked, --expand shows
// their statements around the script's, labelled with the file's name,
// and the target is the connection's. A file named NAME.connection (or
// with a directory in its name and that type) is checked alone, as a
// connection, with a script of nothing.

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

	var cf *termscript.ConnectionFile

	switch {
	case hostScriptOptions.connection != "" && hostScriptOptions.target != "":
		return errors.New("script: --target is for a check without --connection, whose connection says its target")
	case hostScriptOptions.connection != "" && isConnectionFile(name):
		return errors.New("script: a connection file is checked alone, without --connection")
	case hostScriptOptions.connection != "":
		var err error
		if cf, err = findConnection(hostScriptOptions.connection); err != nil {
			return scriptFailure(err)
		}

		target = ""
	}

	var (
		sc  *termscript.Script
		err error
	)

	if isConnectionFile(name) {
		// A connection file, checked as a run would load it, with a
		// script of nothing.
		cf, err = readConnectionFile(name)
		if err != nil {
			return scriptFailure(err)
		}

		sc, err = parseScriptText("", "", "", cf)
	} else {
		sc, err = parseScriptFile(name, target, cf)
	}

	if err != nil {
		return err
	}

	if err := hostScriptOptions.choice.choose(name, sc); err != nil {
		return err
	}

	if hostScriptOptions.procedures {
		writeProcedures(hostOut, sc.Procedures())
	}

	statements := len(sc.Statements)

	if c := sc.Connection; c != nil {
		statements += len(c.Connect) + len(c.Disconnect) + len(c.Halted)
	}

	if hostScriptOptions.expand {
		sts := sc.Statements
		if c := sc.Connection; c != nil {
			sts = append(append(append(append([]*termscript.Statement(nil), c.Connect...), sts...), c.Disconnect...), c.Halted...)
		}

		writeExpansion(hostOut, sts)
	}

	warnings := sc.Warnings()

	for _, w := range warnings {
		msg := vmserrors.Wrap(vmserrors.GOVAX_SCRIPTWARN, vmserrors.Reason(w.Reason), name, w.Label)
		fmt.Fprintln(hostOut, "%"+msg.Error())
	}

	fmt.Fprintln(hostOut, "%"+vmserrors.New(vmserrors.GOVAX_SCRIPTCHECKED, name,
		counted(statements, "statement"), counted(len(warnings), "warning")).Error())

	return nil
}

// isConnectionFile says whether a file --check is given is a connection
// file: its type is .connection.
func isConnectionFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), termscript.ConnectionSuffix)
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
		hostScriptOptions.choice.given() || hostScriptOptions.connection != "":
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

	// The connections (docs/planning/PHASE-177 - connections.md, Decision
	// 3), each loaded as a run would load it, with how it reaches VMS.
	for _, name := range termscript.LibraryConnections() {
		cf, _ := termscript.LibraryConnection(name)

		sc, err := termscript.ParseWith("library", "", termscript.LoadOptions{Include: noIncludes, Connection: cf})
		if err != nil {
			return fmt.Errorf("script: the library's %s.connection doesn't load: %w", name, err)
		}

		c := sc.Connection
		transport := "TRANSPORT " + c.Transport
		if c.Transport == termscript.TransportCommand {
			transport += ` "` + strings.ReplaceAll(c.Written, `"`, `""`) + `"`
		}

		if c.URL != "" {
			transport += ` "` + c.URL + `"`
		}

		switch c.Exchange {
		case termscript.ExchangeContainer:
			transport += `, TARGET ` + c.Target + `, EXCHANGE CONTAINER "` + c.ExchangeDevice + `"`
		case termscript.ExchangeTyped:
			transport += ", TARGET " + c.Target + ", EXCHANGE TYPED"
		default:
			transport += ", TARGET " + c.Target
		}

		fmt.Fprintln(hostOut)
		fmt.Fprintln(hostOut, firstComment(cf.Src))
		fmt.Fprintf(hostOut, "    %s\n", transport)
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
