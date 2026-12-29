package asm

import (
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// assembleMACRO assembles source in the MACRO dialect, as the MACRO
// command does (a missing .END warned of), and returns every error it
// reported, each an *Error naming its line, and the assembler, for its
// warnings.
func assembleMACRO(t *testing.T, source ...string) ([]error, *Assembler) {
	t.Helper()

	a := New(false)
	a.SetDialect(DialectMACRO)
	a.SetRequireEnd(true)

	_, err := a.Assemble(strings.Join(source, "\n"))

	var list *Errors

	switch {
	case err == nil:
		return nil, a
	case errors.As(err, &list):
		return list.List, a
	default:
		return []error{err}, a
	}
}

// wantOneError checks that errs is a single error of code at line.
func wantOneError(t *testing.T, errs []error, code uint32, line int) {
	t.Helper()

	if len(errs) != 1 {
		t.Fatalf("got %d errors, want 1:\n%v", len(errs), errs)
	}

	var e *Error
	if !errors.As(errs[0], &e) || e.Line != line {
		t.Errorf("error = %v, want one at line %d", errs[0], line)
	}

	if code != 0 && !errors.Is(errs[0], vmserrors.New(code)) {
		t.Errorf("error = %v, want %s", errs[0], vmserrors.New(code))
	}
}

// wantNoWarnings checks that the assembly warned of nothing, in
// particular not of a missing .END.
func wantNoWarnings(t *testing.T, a *Assembler) {
	t.Helper()

	if w := a.Warnings(); len(w) != 0 {
		t.Errorf("warnings = %v, want none", w)
	}
}

// TestUndefinedLocalAtEnd checks a local label never defined, found when
// .END closes its block: it's reported once, on the line that used it
// (as real MACRO reports it, testdata/mar211's fixture G), and the .END
// still ends the assembly, so the line after it isn't read and the
// source isn't missing its .END.
func TestUndefinedLocalAtEnd(t *testing.T) {
	errs, a := assembleMACRO(t,
		"\t.PSECT\tCODE",
		"\tBRB\t10$", // 2: never defined, and reported here
		"\t.END",
		"\tBOGUS", // after .END: not read
	)

	wantOneError(t, errs, vmserrors.GOVAX_UNDEFSYM, 2)
	wantNoWarnings(t, a)
}

// TestUndefinedLocalAtLabel checks a local label never defined, found when
// a user-defined label closes its block: it's reported on the line that
// used it, the label that closed the block is still defined, and the new
// block's local labels are its own.
func TestUndefinedLocalAtLabel(t *testing.T) {
	errs, a := assembleMACRO(t,
		"\t.DISABLE GLOBAL", // so NEXT must be defined
		"\t.PSECT\tCODE",
		"\tBRB\t10$",      // 3: this block has no 10$; reported here
		"NEXT:\tBRB\t10$", // 4: the next block's 10$
		"10$:\tBRW\tNEXT",
		"\t.END",
	)

	wantOneError(t, errs, vmserrors.GOVAX_UNDEFSYM, 3)
	wantNoWarnings(t, a)
}

// TestUndefinedLocalAtRestore checks a local label never defined in a
// block .SAVE_PSECT LOCAL_BLOCK left: it's found at .RESTORE_PSECT and
// reported on the line that used it, and the saved block still comes
// back, so its own local labels resolve.
func TestUndefinedLocalAtRestore(t *testing.T) {
	errs, a := assembleMACRO(t,
		"\t.PSECT\tCODE",
		"10$:\tNOP",
		"\t.SAVE_PSECT LOCAL_BLOCK",
		"\t.PSECT\tDATA",
		"\t.LONG\t20$",     // 5: never defined in DATA's block; reported here
		"\t.RESTORE_PSECT", // 6: found here
		"\tBRB\t10$",       // CODE's block, back again
		"\t.END",
	)

	wantOneError(t, errs, vmserrors.GOVAX_UNDEFSYM, 5)
	wantNoWarnings(t, a)
}

// TestEndWithBadTransfer checks that an .END whose transfer address has
// an error still ends the assembly.
func TestEndWithBadTransfer(t *testing.T) {
	errs, a := assembleMACRO(t,
		"\t.PSECT\tCODE",
		"\tRSB",
		"\t.END\t(R1)", // 3: an expression can't use parentheses
		"\tBOGUS",      // after .END: not read
	)

	wantOneError(t, errs, 0, 3)
	wantNoWarnings(t, a)
}
