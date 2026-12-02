package dclcmd

import (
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
// /OBJECT "(default)"). govax's compiler writes MACRO-32, which the PLI
// command assembles in memory (compiledobject.go) and writes the object
// of. The compiler's MACRO assembles with no message: every test holds it
// to that (Phase 119's Decision 3). So a message from this assembly is the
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
// names. listed asks for /MACHINE_CODE's listing: each line's offset and
// bytes, which the assembler records only for a listing.
func (c *Context) assemblePLI(result pli.Result, first rms.FileLocation, listed bool) (*asm.Assembler, error) {
	a, problems := c.assembleCompiled(result.MACRO, listed)
	if len(problems) > 0 {
		c.Printf("%s\n", diag.Make("COMPILERBUG", diag.Position{}, "MACRO: "+problems[0].Error()))

		return nil, vmserrors.New(vmserrors.CLI_PLIERRORS, 1, first.Name)
	}

	return a, nil
}

// writePLIObject writes the object of a's assembly to objLoc. written is
// the MACRO file /MACRO wrote, or nil (writeCompiledObject).
func (c *Context) writePLIObject(a *asm.Assembler, objLoc rms.FileLocation, written *rms.FileLocation, opts PLIOptions) error {
	return c.writeCompiledObject(a, objLoc, written, pliCompilerName(), opts.CommandLine)
}
