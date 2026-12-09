package dclcmd

import (
	"fmt"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// How a compilation with diagnostics ends (docs/planning/PHASE-157 -
// normalized messages.md, D.6). VAX FORTRAN closes one with the shared
// messages ENDDIAGS and ENDNOOBJ in its own facility:
//
//	%FORT-E-ENDNOOBJ, DUA1:[TOM]P.FOR;1 completed with 2 diagnostics - object deleted
//	%FORT-W-ENDDIAGS, DUA1:[TOM]P.FOR;1 completed with 1 diagnostic
//
// ENDNOOBJ when errors kept the object (or the MACRO file) from being
// written, ENDDIAGS when none was asked for or warnings alone were
// found, at the severity of the worst diagnostic; the count is every
// diagnostic the compilation showed. The VAX govax's probes run on has no
// compiler, so the severity's rule is govax's choice, unconfirmed. VAX
// PL/I closes a compilation with its own SUMMARY (Programming in VAX-11
// PL/I, 3.4), which govax's PLI shows; its status is ENDDIAGS or
// ENDNOOBJ in PLIG's facility all the same, not shown again.

// compilationEnd is the status a compilation with diagnostics ends with:
// ENDNOOBJ or ENDDIAGS (this file's opening comment) in facility, with
// the inhibit bit set, since the message is shown once, by whoever
// returns it. errors says the compilation found errors, object that it
// was to write an object or MACRO file.
func compilationEnd(facility uint32, errors, object bool) uint32 {
	number := vmsdef.LibrarySymbols["SHR$_ENDDIAGS"]
	if errors && object {
		number = vmsdef.LibrarySymbols["SHR$_ENDNOOBJ"]
	}

	severity := uint32(vmserrors.StatusWarning)
	if errors {
		severity = vmserrors.StatusError
	}

	return stsInhibitMsg | facility<<16 | number&^7 | severity
}

// compilationEndText is compilationEnd's message, without its leading
// "%": prefix is the facility's name ("FORT"), source the first source
// file, and diagnostics the number the compilation showed.
func compilationEndText(prefix string, status uint32, source rms.FileLocation, diagnostics int) string {
	ident, text := "ENDDIAGS", "completed with %d diagnostic%s"
	if status&0xFFF8 == vmsdef.LibrarySymbols["SHR$_ENDNOOBJ"]&0xFFF8 {
		ident, text = "ENDNOOBJ", text+" - object deleted"
	}

	plural := "s"
	if diagnostics == 1 {
		plural = ""
	}

	letter := map[uint32]string{vmserrors.StatusWarning: "W", vmserrors.StatusError: "E"}[status&7]

	return fmt.Sprintf("%s-%s-%s, %s "+text, prefix, letter, ident, compilerSourceName(source), diagnostics, plural)
}

// compilerSourceName is how a compiler's message names a source file:
// its full name, or a host file's path in quotes.
func compilerSourceName(source rms.FileLocation) string {
	if source.Host {
		return rms.QuoteHost(source.Name)
	}

	return source.Name
}
