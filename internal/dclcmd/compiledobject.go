package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/rms"
)

// This file is what the FORTRAN and PLI commands share to write an object
// module (docs/planning/PHASE-132 - PLI compiler usability.md, Decision 3;
// docs/planning/PHASE-138 - FORTRAN object by default.md).
//
// Both compilers write MACRO-32, and an object written without MACRO would
// need an assembler of its own: the code generators' operands are MACRO's
// text (8(AP), G^FOR$WRITE_SL), among directives and system macros. So each
// command hands its compiler's lines to govax's MACRO in memory, the same
// assembler and the same object writer the MACRO command uses, and writes
// what it makes. The object is what MACRO would make of the MACRO file but
// for its headers, which name the compiler and its command.
//
// A compiler's MACRO assembles with no message: every test holds it to
// that. So a message from this assembly is the compiler's mistake, which
// the command reports as its COMPILERBUG, a fatal error, writing nothing.

// assembleCompiled assembles a compiler's MACRO lines in memory, and
// returns the assembler and every message it had, errors then warnings;
// the assembler is of no use if there are any. listed asks for what a
// listing needs: each line's offset and bytes.
func (c *Context) assembleCompiled(lines []string, listed bool) (*asm.Assembler, []error) {
	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(&starletMacros{c: c})
	a.SetListing(listed)

	_, asmErr := a.Assemble(strings.Join(lines, "\n") + "\n")

	var problems []error

	if asmErr != nil {
		problems = []error{asmErr}

		// An assembly with several errors returns them together; each is
		// its own problem.
		var list *asm.Errors
		if errors.As(asmErr, &list) {
			problems = list.List
		}
	}

	return a, append(problems, a.Warnings()...)
}

// writeCompiledObject writes the object of a's assembly to objLoc, its
// language processor header naming the compiler (language) and its source
// header the command (commandLine). written is the MACRO file the command
// wrote, or nil: when there is one, the object's debugger records (under
// .ENABLE DEBUG) name it as their source, as MACRO's would, since it is
// the text their lines number.
func (c *Context) writeCompiledObject(a *asm.Assembler, objLoc rms.FileLocation, written *rms.FileLocation, language, commandLine string) error {
	objOpts := asm.ObjectOptions{
		Language: language,
		Source:   commandLine,
	}

	if written != nil {
		objOpts.SourceFile = sourceFile(c.ContainerSession, *written)
	}

	return c.writeObjectModule(a, objLoc, objOpts)
}
