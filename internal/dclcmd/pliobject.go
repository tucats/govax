package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/pli"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the PLI command's object (docs/planning/PHASE-132 - PLI
// compiler usability.md, subtask 3; Part A's A.6 and Decision 3).
//
// VAX-11 PL/I writes an object module by default (the 1983 manual's 3.2:
// /OBJECT "(default)"). govax's compiler writes MACRO-32, and an object
// written without MACRO would need an assembler of its own: the code
// generator's operands are MACRO's text (BEGINS.S+2(FP), G^PLIG$IO_BEGIN),
// among directives and a system macro. So the PLI command hands the
// compiler's lines to govax's MACRO in memory, the same assembler and the
// same object writer the MACRO command uses, and writes what it makes. The
// object is what MACRO would make of the MACRO file, but for its headers,
// which name the PL/I compiler and the PLI command.
//
// The compiler's MACRO assembles with no message: every test holds it to
// that (Phase 119's Decision 3). So a message from this assembly is the
// compiler's mistake, reported as COMPILERBUG, a fatal error, and nothing
// is written, neither the object nor a MACRO file /MACRO asked for.

// pliCompilerName is how the object's language processor header names the
// compiler, where VAX-11 PL/I's says "VAX-11 PL/I V2.0".
func pliCompilerName() string {
	return "GOVAX PL/I V" + BuildVersion
}

// assemblePLI assembles a compilation's MACRO in memory, before anything
// is written, so that a COMPILERBUG leaves no file, as any failed
// compilation leaves none. first is the first source, which the message
// names.
func (c *Context) assemblePLI(result pli.Result, first rms.FileLocation, listed bool) (*asm.Assembler, error) {
	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(&starletMacros{c: c})

	// /MACHINE_CODE's listing shows each line's offset and bytes, which
	// the assembler records only for a listing.
	a.SetListing(listed)

	_, asmErr := a.Assemble(strings.Join(result.MACRO, "\n") + "\n")

	var problems []error

	if asmErr != nil {
		problems = []error{asmErr}

		var list *asm.Errors
		if errors.As(asmErr, &list) {
			problems = list.List
		}
	}

	problems = append(problems, a.Warnings()...)

	if len(problems) > 0 {
		c.Printf("%s\n", diag.Make("COMPILERBUG", diag.Position{}, "MACRO: "+problems[0].Error()))

		return nil, vmserrors.New(vmserrors.CLI_PLIERRORS, 1, first.Name)
	}

	return a, nil
}

// writePLIObject writes the object of a's assembly to objLoc. written is
// the MACRO file /MACRO wrote, or nil: when there is one, the object's
// debugger records (under .ENABLE DEBUG) name it as their source, as
// MACRO's would, since it is the text their lines number.
func (c *Context) writePLIObject(a *asm.Assembler, objLoc rms.FileLocation, written *rms.FileLocation, opts PLIOptions) error {
	objOpts := asm.ObjectOptions{
		Language: pliCompilerName(),
		Source:   opts.CommandLine,
	}

	if written != nil {
		objOpts.SourceFile = sourceFile(c.ContainerSession, *written)
	}

	return c.writeObjectModule(a, objLoc, objOpts)
}
