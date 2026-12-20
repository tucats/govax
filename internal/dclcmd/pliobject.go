package dclcmd

import (
	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/rms"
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
	return buildver.Tool("PL/I", BuildVersion)
}

// assemblyProblems reports what MACRO found wrong with a compilation's
// assembly (assembleCompiled's problems): the first, as a COMPILERBUG, and
// the compilation's failure, ENDNOOBJ.
func (c *Context) assemblyProblems(problems []error) error {
	if len(problems) == 0 {
		return nil
	}

	c.Printf("%s\n", diag.Make("COMPILERBUG", diag.Position{}, "MACRO: "+problems[0].Error()))

	return pliCompilationEnd(true, true)
}

// writePLIObject writes the object of a's assembly to objLoc. written is
// the MACRO file /MACRO wrote, or nil (writeCompiledObject).
func (c *Context) writePLIObject(a *asm.Assembler, objLoc rms.FileLocation, written *rms.FileLocation, opts PLIOptions) error {
	return c.writeCompiledObject(a, objLoc, written, pliCompilerName(), opts.CommandLine)
}
