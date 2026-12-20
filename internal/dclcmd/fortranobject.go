package dclcmd

import (
	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/fortran/diag"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the FORTRAN command's object (docs/planning/PHASE-138 -
// FORTRAN object by default.md).
//
// VAX FORTRAN writes an object module by default. govax's compiler writes
// MACRO-32, which the FORTRAN command assembles in memory
// (compiledobject.go), as the PLI command does, and writes the object of.
// The compiler's MACRO assembles with no message: every test holds it to
// that. So a message from this assembly is the compiler's mistake,
// reported as COMPILERBUG, a fatal error, and nothing is written: neither
// the object nor a MACRO file /MACRO asked for.

// fortranCompilerName is how the object's language processor header names
// the compiler, where VAX FORTRAN's says "VAX FORTRAN V5.n".
func fortranCompilerName() string {
	return buildver.Tool("FORTRAN", BuildVersion)
}

// assembleFortran assembles a compilation's MACRO in memory, before
// anything is written, so that a COMPILERBUG leaves no file, as any failed
// compilation leaves none. found is the first source, which the message
// names.
func (c *Context) assembleFortran(lines []string, found rms.FileLocation) (*asm.Assembler, error) {
	// The assembly runs offloaded, the machine going on meanwhile
	// (context.go).
	var (
		a        *asm.Assembler
		problems []error
	)

	c.offload(func() { a, problems = c.assembleCompiled(lines, false) })

	if len(problems) > 0 {
		var messages diag.List

		c.Printf("%s\n", messages.Report("COMPILERBUG", diag.Position{}, "MACRO: "+problems[0].Error()))

		status := compilationEnd(vmsdef.FORTFacility, true, true)

		return nil, vmserrors.ConditionError{Status: status, Text: compilationEndText("FORT", status, found, 1)}
	}

	return a, nil
}
