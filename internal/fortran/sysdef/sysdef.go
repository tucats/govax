// Package sysdef is govax's own definition modules for FORTRAN: what a program
// gets from INCLUDE '($SSDEF)' when no text library has such a module. VAX
// FORTRAN's come from SYS$LIBRARY:FORSYSDEF.TLB, a library that comes with the
// compiler; govax makes its from the values internal/vmsdef already holds, as
// FORTRAN source, when a compilation first asks for one
// (docs/planning/PHASE-83 - FORTRAN and VMS.md, Decision 3).
//
// Most modules are a family of constants, the names VMS's definition file of
// that name defines. Each name is declared and given its value in two
// statements, so the module means the same under /NOI4 and IMPLICIT NONE:
//
//	      INTEGER*4 SS$_ABORT
//	      PARAMETER (SS$_ABORT = '0000002C'X)
//
// A module is a set of name prefixes, and a name belongs to the module with its
// longest matching prefix, so that LIB$_ is $LIBDEF's and LIB$K_DCF $LIBDCFDEF's
// and no name is in two modules; the table is vmsdef's DefinitionFamilies,
// which PL/I's modules share. Three modules are made differently:
//
//   - $SYSSRVNAM declares each system service an INTEGER*4 function, from
//     vmsdef's vector of them.
//   - $FORIOSDEF has each FOR$_ name's number, what IOSTAT= returns for that
//     error (for an end of file, -1 instead), as FOR$IOS_ names. There is no
//     FORSYSDEF to read, so those names are unconfirmed.
//   - $CHFDEF has structures as well as constants: the handler's argument list,
//     signal array, and mechanism array.
//   - $HFSDEF, govax's own (docs/planning/PHASE-156 - host file system
//     library.md, D.12), has HFSRTL's constants and conditions and then its
//     routines, each an INTEGER*4 function, as $SYSSRVNAM declares the
//     services, so that ISTAT = HFS$OPEN(...) needs nothing more.
//
// A program pays nothing for the names it doesn't use. A PARAMETER makes no
// code or storage, and an EXTERNAL from a text library's module makes no .EXTRN
// unless the unit uses the name (sema's Symbol.Linked).
package sysdef

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/tucats/govax/internal/vmsdef"
)

// The modules made some other way than by prefix.
const (
	serviceModule = "$SYSSRVNAM"
	iostatModule  = "$FORIOSDEF"
	handlerModule = "$CHFDEF"
	hfsModule     = "$HFSDEF"

	// forPrefix and iostatPrefix are the condition names $FORIOSDEF reads, and
	// what it calls the same names.
	forPrefix    = "FOR$_"
	iostatPrefix = "FOR$IOS_"

)

// constant is one name and its value.
type constant = vmsdef.DefinitionConstant

// built is every module's text, made the first time one is asked for: most
// compilations ask for none.
var built = sync.OnceValue(func() map[string][]string {
	values := vmsdef.DefinitionValues()
	modules := map[string][]string{}

	for module, list := range vmsdef.DefinitionConstants() {
		modules[module] = constantLines(module, list)
	}

	modules[handlerModule] = append(modules[handlerModule], handlerStructures()...)
	modules[hfsModule] = append(modules[hfsModule], hfsRoutineLines()...)
	modules[serviceModule] = serviceLines()
	modules[iostatModule] = constantLines(iostatModule, iostatConstants(values))

	return modules
})

// Module returns the text of the module named name, in any case, and whether
// there is one. The lines are shared, so a caller mustn't change them.
func Module(name string) ([]string, bool) {
	lines, ok := built()[strings.ToUpper(name)]

	return lines, ok
}

// Names returns every module's name, sorted.
func Names() []string {
	names := make([]string, 0, len(built()))
	for name := range built() {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// constantLines is a module of constants as FORTRAN source.
func constantLines(module string, list []constant) []string {
	lines := make([]string, 0, 2*len(list)+1)
	lines = append(lines, "C     "+module+": govax's definitions, from its tables of VMS's values")

	for _, c := range list {
		lines = append(lines, "      INTEGER*4 "+c.Name, fmt.Sprintf("      PARAMETER (%s = '%08X'X)", c.Name, c.Value))
	}

	return lines
}

// iostatConstants is $FORIOSDEF's names. A FOR$_ condition value's message
// number is the number IOSTAT= returns for it.
func iostatConstants(values map[string]uint32) []constant {
	var list []constant

	for name, value := range values {
		if strings.HasPrefix(name, forPrefix) {
			list = append(list, constant{Name: iostatPrefix + name[len(forPrefix):], Value: iostatNumber(value)})
		}
	}

	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })

	return list
}

// iostatNumber is a condition value's message number: bits 3 to 14, above the
// severity and below the facility's flag bit.
func iostatNumber(condition uint32) uint32 {
	return condition >> 3 & 0xFFF
}

// serviceLines is $SYSSRVNAM: each service an INTEGER*4 function named in an
// EXTERNAL statement. Left out of vmsdef's vector are what no program calls by
// name: its data cells, its spare entries, the second halves of services with
// two (SYS$QIOW_2), and SYS$SRCHANDLER, reached by a JMP. The services VMS
// puts in shareable images (vmsdef.ImageServices: SECURESHR's, $MOUNT,
// $DISMOU) are declared with them, as VMS's module declares them.
func serviceLines() []string {
	var names []string

	for _, entry := range vmsdef.P1VectorTable {
		if !entry.DataCell() && !entry.Jmp && !strings.HasSuffix(entry.Name, "_2") && !strings.Contains(entry.Name, "SPARE") {
			names = append(names, entry.Name)
		}
	}

	names = append(names, vmsdef.ImageServiceNames()...)

	sort.Strings(names)

	lines := make([]string, 0, 2*len(names)+1)
	lines = append(lines, "C     "+serviceModule+": the system services, from govax's table of them")

	for _, name := range names {
		lines = append(lines, "      INTEGER*4 "+name, "      EXTERNAL "+name)
	}

	return lines
}

// hfsRoutineLines is $HFSDEF's second part: each of HFSRTL's routines an
// INTEGER*4 function named in an EXTERNAL statement.
func hfsRoutineLines() []string {
	lines := make([]string, 0, 2*len(vmsdef.HFSRoutines)+1)
	lines = append(lines, "C     HFSRTL's routines, each an INTEGER*4 function returning a condition value")

	for _, name := range vmsdef.HFSRoutines {
		lines = append(lines, "      INTEGER*4 "+name, "      EXTERNAL "+name)
	}

	return lines
}

// handlerStructure is one of $CHFDEF's structures: its name, the constant that
// says its size, and its longwords' names, "" for one with no name.
type handlerStructure struct {
	name   string
	size   string
	fields []string
}

// handlerLayouts are a handler's own argument list (its count, then the two
// arrays' addresses), its signal array, and its mechanism array, which VSI's
// LIB$MATCH_COND example reads the depth from. A test holds each field to
// vmsdef's offset.
var handlerLayouts = []handlerStructure{
	{"CHFDEF", "CHF$S_CHFDEF", []string{"", "CHF$L_SIGARGLST", "CHF$L_MCHARGLST"}},
	{"CHFDEF1", "CHF$S_CHFDEF1", []string{"CHF$L_SIG_ARGS", "CHF$L_SIG_NAME", "CHF$L_SIG_ARG1"}},
	{"CHFDEF2", "CHF$S_CHFDEF2", []string{"CHF$L_MCH_ARGS", "CHF$L_MCH_FRAME", "CHF$L_MCH_DEPTH", "CHF$L_MCH_SAVR0", "CHF$L_MCH_SAVR1"}},
}

// handlerStructures is $CHFDEF's structure declarations. Field names have a
// structure's own name space, so each may also be the PARAMETER giving its
// offset.
func handlerStructures() []string {
	var lines []string

	for _, s := range handlerLayouts {
		lines = append(lines, "      STRUCTURE /"+s.name+"/")

		for _, field := range s.fields {
			if field == "" {
				field = "%FILL"
			}

			lines = append(lines, "        INTEGER*4 "+field)
		}

		lines = append(lines, "      END STRUCTURE")
	}

	return lines
}
