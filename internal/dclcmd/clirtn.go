package dclcmd

import (
	"fmt"
	"io/fs"
	"sync"
	"time"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/link"
)

// The CLI$ routines' module (docs/planning/PHASE-142 - DCL API support.md,
// Decision 6). VMS's LINK takes CLI$PRESENT and the rest from STARLET.OLB's
// CLI$INTERFACE, which asks DCL through SYS$CLI's request blocks, which
// govax doesn't decode; govax's, assembled from internal/bootdata's
// clirtn.mar, its entries stubs of internal/librtl's shims, is offered
// before the system libraries for these names (the author, 2026-12-03),
// so a program linked with VMS's STARLET.OLB still gets govax's.

// clirtnSource is a symbol source with one module, govax's CLI$INTERFACE.
type clirtnSource struct{}

// clirtnFile is the module's source, and clirtnName the file a link names
// it by (the map's, and LINK-E-ERRORS's).
const (
	clirtnFile = "clirtn.mar"
	clirtnName = "CLI$INTERFACE (built into govax)"
)

// clirtnEntries are the names the module defines.
var clirtnEntries = map[string]bool{
	"CLI$PRESENT":   true,
	"CLI$GET_VALUE": true,
	"CLI$DCL_PARSE": true,
	"CLI$DISPATCH":  true,
	"CLI$NEXT_QUAL": true,
}

// clirtnModule is the module, assembled once.
var clirtnModule = sync.OnceValues(func() (*link.Input, error) {
	text, err := fs.ReadFile(bootdata.FS, clirtnFile)
	if err != nil {
		return nil, err
	}

	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)

	if _, err := a.Assemble(string(text)); err != nil {
		return nil, fmt.Errorf("%s: %w", clirtnFile, err)
	}

	m, err := a.Object(asm.ObjectOptions{Created: time.Date(2026, time.December, 3, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", clirtnFile, err)
	}

	return &link.Input{File: clirtnName, Module: m, System: true}, nil
})

// Lookup implements link.SymbolSource: the CLI$ routines alone.
func (clirtnSource) Lookup(name string) (link.Definition, bool, error) {
	if !clirtnEntries[name] {
		return link.Definition{}, false, nil
	}

	in, err := clirtnModule()
	if err != nil {
		return link.Definition{}, false, err
	}

	return link.Definition{Module: in}, true, nil
}

// Image implements link.SymbolSource: it describes no shareable image.
func (clirtnSource) Image(string) (link.SharedImage, bool) { return link.SharedImage{}, false }
