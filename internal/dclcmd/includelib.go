package dclcmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/fortran/sysdef"
	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/lnm"
	plisysdef "github.com/tucats/govax/internal/pli/sysdef"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the search FORTRAN's INCLUDE '(module)' and PL/I's
// %INCLUDE module; make for a text library's module. Both languages search
// the same way, in this order:
//
//  1. the libraries the compilation's + list names with /LIBRARY, in their
//     order, wherever they stand in the list;
//  2. the libraries the language's logical name names (FORT$LIBRARY,
//     PLI$LIBRARY), from the first of the process, job, group, and system
//     tables that defines it, each equivalence of a search list in turn;
//  3. the language's library in SYS$LIBRARY (FORSYSDEF.TLB, PLISYSDEF.TLB),
//     if there is one;
//  4. the modules built into govax, if the language has any.
//
// The 1983 PL/I manual's 3.3 gives PL/I's search; FORTRAN's is the same,
// unconfirmed (docs/planning/PHASE-83 - FORTRAN and VMS.md, Decision 2).
// What differs between the languages is moduleSearch, a row each.

// moduleSearch is what one language's search for a module needs.
type moduleSearch struct {
	// logical is the logical name of the language's default libraries,
	// and library the file in SYS$LIBRARY searched after them.
	logical string
	library string

	// builtin returns govax's own module of a name, if the language has
	// any, and builtinSpec names their library in a file's spec.
	builtin     func(name string) ([]string, bool)
	builtinSpec string
}

// fortranModuleSearch and pliModuleSearch are the two languages' rows.
// PL/I's built-in modules are internal/pli/sysdef's, which the system
// volume also has as SYS$LIBRARY:PLIGSYSDEF.TLB, a name of govax's own so
// that the search's third place, VMS's PLISYSDEF.TLB, is never govax's.
var (
	fortranModuleSearch = moduleSearch{
		logical:     "FORT$LIBRARY",
		library:     "FORSYSDEF.TLB",
		builtin:     sysdef.Module,
		builtinSpec: "FORSYSDEF.TLB (built into govax)",
	}
	pliModuleSearch = moduleSearch{
		logical:     "PLI$LIBRARY",
		library:     "PLISYSDEF.TLB",
		builtin:     plisysdef.Module,
		builtinSpec: "PLIGSYSDEF.TLB (built into govax)",
	}
)

// errNoModule says no library searched has a module.
var errNoModule = errors.New("no library has the module")

// textLibraries is one compilation's search for modules.
type textLibraries struct {
	c      *Context
	search *moduleSearch

	// named are the libraries /LIBRARY named, in order.
	named []*includeLibrary

	// defaults are the libraries found by name, read at the first module
	// that gets past named; searched says they have been.
	defaults []*includeLibrary
	searched bool
}

// includeLibrary is a text library a compilation has read.
type includeLibrary struct {
	lib   *lbr.Library
	found rms.FileLocation
}

// foundModule is a module's text: its spec, as LIB.TLB(NAME), its lines,
// and the Handle a file it includes is found relative to (nil for a
// built-in module: the including file's is the caller's to give).
type foundModule struct {
	spec string
	// shown is the module as a message names it, if not spec: in a
	// library that is a host file, the path in quotes (shownModule).
	shown  string
	lines  []string
	handle any
}

// find returns the first module of that name in the search, or an error
// wrapping errNoModule if no library has one. Any other error is a library
// that couldn't be read, or isn't a text library.
func (tl *textLibraries) find(name string) (*foundModule, error) {
	defaults, err := tl.defaultLibraries()
	if err != nil {
		return nil, err
	}

	for _, lib := range append(append([]*includeLibrary{}, tl.named...), defaults...) {
		found, err := lib.module(name)
		if err != nil {
			return nil, err
		}

		if found != nil {
			return found, nil
		}
	}

	if tl.search.builtin != nil {
		if lines, ok := tl.search.builtin(name); ok {
			return &foundModule{spec: tl.search.builtinSpec + "(" + strings.ToUpper(name) + ")", lines: lines}, nil
		}
	}

	return nil, fmt.Errorf("%w %s", errNoModule, name)
}

// readTextLibrary reads the text library at loc, of default type TLB.
func (c *Context) readTextLibrary(loc rms.FileLocation) (*includeLibrary, rms.FileLocation, error) {
	loc = loc.WithDefaultType(defaultTextLibraryType)

	data, found, err := c.ContainerSession.ReadRawFile(loc)
	if err != nil {
		return nil, found, FileFailure(err, loc.Name)
	}

	lib, err := openTextLibrary(data, found)
	if err != nil {
		return nil, found, err
	}

	return lib, found, nil
}

// openTextLibrary makes a library's bytes an includeLibrary, if it is a
// text library.
func openTextLibrary(data []byte, found rms.FileLocation) (*includeLibrary, error) {
	lib, err := lbr.Open(data)
	if err != nil {
		return nil, vmserrors.Wrap(vmserrors.CLI_LIBRARY, rms.ExplainOwn(err, false), found.Name)
	}

	if lib.Type != lbr.TypeText {
		err := vmserrors.Reason(fmt.Sprintf("%s is a %s library, not a text library", found.Name, lib.Type))

		return nil, vmserrors.Wrap(vmserrors.CLI_LIBRARY, rms.ExplainOwn(err, false), found.Name)
	}

	return &includeLibrary{lib: lib, found: found}, nil
}

// module returns the library's module of that name, or nil if it has none.
// A name is tried as written, then in capitals, as LIBRARY writes a name
// given without quotes.
func (il *includeLibrary) module(name string) (*foundModule, error) {
	rfa, ok := il.lib.Lookup(name)
	if !ok {
		name = strings.ToUpper(name)

		if rfa, ok = il.lib.Lookup(name); !ok {
			return nil, nil
		}
	}

	m, err := il.lib.Module(rfa)
	if err != nil {
		return nil, err
	}

	return &foundModule{spec: sourceSpec(il.found) + "(" + name + ")", shown: shownModule(il.found, name), lines: recordLines(m.Records), handle: il.found}, nil
}

// defaultLibraries finds the libraries searched after those /LIBRARY names:
// the logical name's, then SYS$LIBRARY's. A name that doesn't lead to a
// file adds nothing; one that leads to anything but a text library is an
// error, as a /LIBRARY's is.
func (tl *textLibraries) defaultLibraries() ([]*includeLibrary, error) {
	if tl.searched {
		return tl.defaults, nil
	}

	tl.searched = true

	s := tl.c.ContainerSession

	db := tl.c.Logicals
	if db == nil && s != nil {
		db = s.Logicals
	}

	if db != nil {
		for _, table := range []string{"LNM$PROCESS", "LNM$JOB", "LNM$GROUP", "LNM$SYSTEM"} {
			e, err := db.Translate(table, tl.search.logical, lnm.User, 0)
			if err != nil {
				continue
			}

			for _, equivalence := range e.Equivalences {
				loc, err := s.Locate(equivalence.Value, false)
				if err != nil {
					return nil, FileFailure(err, equivalence.Value)
				}

				lib, _, err := tl.c.readTextLibrary(loc)
				if err != nil {
					return nil, err
				}

				tl.defaults = append(tl.defaults, lib)
			}

			break
		}
	}

	data, found, err := tl.c.readLibraryFile("SYS$LIBRARY", tl.search.library)
	if err != nil {
		return nil, FileFailure(err, tl.search.library)
	}

	if data != nil {
		lib, err := openTextLibrary(data, found)
		if err != nil {
			return nil, err
		}

		tl.defaults = append(tl.defaults, lib)
	}

	return tl.defaults, nil
}
