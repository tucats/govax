// Command mkdefs writes internal/bootdata/files/starletdef.mar: the
// $xxxDEF symbol definition macros of govax's own STARLET.MLB
// (docs/planning/PHASE-32.md, subtask 4). It's run by "go generate
// ./internal/bootdata", from that directory, before mkstarlet builds the
// library.
//
// Which names each macro defines, and their values, come from
// testdata/mar/rms/defined.txt: what real VAX MACRO made of govax's
// definition probes, one $xxxDEF and a .LONG of each candidate name
// (testdata/mar/rms/decode.go); and, since Phase 45, from
// testdata/mp/defs/defined.txt ($PRCDEF, $PQLDEF, $ACCDEF, and
// $MSGDEF; and since Phase 46 $SECDEF, $LCKDEF, $LKIDEF, $PSLDEF, and
// $DCDEF; from global symbol directories); and, since Phase 90,
// testdata/help90/defined.txt ($LBRDEF, $HLPDEF, $CREDEF, and $LHIDEF:
// the values VMS 7.1 printed for the probe's LBR90.MAR, and the offsets
// the Utility Routines manual gives); and, since Phase 98,
// testdata/bat98/defined.txt ($SJCDEF, $QUIDEF, and $JBCMSGDEF, the
// queue services' codes and the job controller's conditions, from the
// probe's objects); and, since Phase 113, testdata/svc113/defined.txt
// ($DIBDEF, the device information buffer of $GETCHN and $GETDEV); and,
// since Phase 114, testdata/for114/defined.txt ($CVTDEF, CVT$CONVERT_FLOAT's
// type codes and options, from the probe's object); and, since Phase 161,
// testdata/prt161/defined.txt ($LPDEF, the line printer's characteristics,
// from the third run's object); and, since Phase 164,
// testdata/dq164/defined.txt ($FIBDEF in full, with IO$_ACPCONTROL's
// quota functions, from the probe's fourth pass); and, since Phase 190,
// testdata/get190/defined.txt ($TRMDEF, the item-list read's codes, as
// VMS 7.1's TRMVAL printed them); and, since Phase 193,
// testdata/mnt193/defined.txt ($MNTDEF and $DMTDEF, $MOUNT's item codes
// and flags and $DISMOU's flags, as VMS 7.1's MACRO gave them to MN193);
// and, since Phase 197, testdata/tp197/defined.txt ($MTDEF and $MT2DEF,
// a tape drive's characteristics, as VMS 7.1's TPVAL printed them).
// The
// macros are generated from those lists, not written from VMS's own.
//
// A few families real MACRO's probes never covered come instead from
// the global symbol directory of STARLET.OLB's definition module of the
// same name, vmsdef.LibrarySymbols (libraryFamilies): $DSCDEF, the
// OpenVMS Calling Standard's descriptor names, which the FORTRAN
// compiler's MACRO files call, and $FORDEF, FORRTL's condition values
// (FOR$_) and their message numbers (FOR$K_), which FTNRTL's sources
// call.
//
// govax's own constants, names VMS never defined (vmsdef.GovaxDefinitions,
// SYI$_BUILD_TIME), are added last to the macro of their family
// (addGovaxDefinitions), so $SYIDEF defines govax's items with VMS's.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/vmsdef"
)

// defined are the lists of what real VAX MACRO defined, from
// internal/bootdata; a family in both is taken from the first. Phase
// 164's comes first: its $FIBDEF, every name the macro defines, is a
// superset of testdata/mar/rms's, with the same values.
var defined = []string{
	filepath.Join("..", "..", "testdata", "dq164", "defined.txt"),
	filepath.Join("..", "..", "testdata", "mar", "rms", "defined.txt"),
	filepath.Join("..", "..", "testdata", "mp", "defs", "defined.txt"),
	filepath.Join("..", "..", "testdata", "help90", "defined.txt"),
	filepath.Join("..", "..", "testdata", "bat98", "defined.txt"),
	filepath.Join("..", "..", "testdata", "svc113", "defined.txt"),
	filepath.Join("..", "..", "testdata", "for114", "defined.txt"),
	filepath.Join("..", "..", "testdata", "prt161", "defined.txt"),
	filepath.Join("..", "..", "testdata", "get190", "defined.txt"),
	filepath.Join("..", "..", "testdata", "mnt193", "defined.txt"),
	filepath.Join("..", "..", "testdata", "tp197", "defined.txt"),
}

// libraryFamilies are the families taken from STARLET.OLB's definition
// modules (vmsdef.LibrarySymbols), after the defined lists: each defines
// every name in that table with the family's prefix and a "$".
var libraryFamilies = []string{"DSC", "FOR"}

var (
	headerRE = regexp.MustCompile(`^# \$([A-Z0-9]+)DEF$`)
	valueRE  = regexp.MustCompile(`^([A-Z0-9_$.]+) = 0x([0-9a-f]+)$`)
)

// macro is one $xxxDEF macro: its family (FAB, SS, ...) and the names it
// defines with their values, in defined.txt's (sorted) order.
type macro struct {
	family string
	names  []string
	values []string
}

func main() {
	var macros []*macro

	seen := map[string]bool{}

	for _, path := range defined {
		list, err := readDefined(path)
		if err != nil {
			fail(err)
		}

		for _, m := range list {
			if !seen[m.family] {
				seen[m.family] = true
				macros = append(macros, m)
			}
		}
	}

	for _, family := range libraryFamilies {
		if !seen[family] {
			seen[family] = true
			macros = append(macros, libraryMacro(family))
		}
	}

	macros = addGovaxDefinitions(macros)

	var b strings.Builder

	b.WriteString(`; STARLETDEF.MAR: govax's $xxxDEF symbol definition macros.
;
; Generated by internal/bootdata/mkdefs from testdata/mar/rms/defined.txt
; (docs/planning/PHASE-32.md, subtask 4): each macro defines the names, and the
; values, real VAX MACRO showed its VMS 7.3 namesake defining ($DSCDEF's
; and $FORDEF's come from STARLET.OLB's definition modules of those
; names, and govax's own names, such as SYI$_BUILD_TIME, from
; vmsdef.GovaxDefinitions). Don't edit
; it: run "go generate ./internal/bootdata".
;
; $xxxDEF [GLOBAL]
;	Define the names, as local symbols, or as global ones when the
;	argument is GLOBAL. They are defined in the absolute psect $ABS$,
;	and the psect in use before is restored. A second call defines
;	nothing new. The names are defined under .ENABLE SUPPRESSION, so
;	that a listing's symbol table shows only the ones the program
;	used, as real MACRO's does (docs/planning/PHASE-29.md, subtask 6); MACRO
;	can't save .ENABLE's settings, so SUPPRESSION is left disabled.
;	They're defined under .NOCROSS too: real MACRO's cross reference
;	gives such a name no definition line, and leaves out one the
;	program never used (testdata/mar/vax/forth.lis); .CROSS turns
;	cross-referencing back on after them.
`)

	for _, m := range macros {
		if len(m.names) == 0 {
			continue
		}

		name := "$" + m.family + "DEF"
		guard := "$$$" + m.family + "DEF"

		fmt.Fprintf(&b, "\n\t.MACRO\t%s\tGBL\n", name)
		fmt.Fprintf(&b, "\t.IF\tNOT_DEFINED\t%s\n", guard)
		b.WriteString("\t.SAVE\tLOCAL_BLOCK\n\t.PSECT\t$ABS$,ABS\n\t.ENABLE\tSUPPRESSION\n\t.NOCROSS\n")
		b.WriteString("\t.IF\tIDENTICAL\t<GBL>,<GLOBAL>\n")

		for i, n := range m.names {
			fmt.Fprintf(&b, "%s == ^X%s\n", n, m.values[i])
		}

		b.WriteString("\t.IFF\n")

		for i, n := range m.names {
			fmt.Fprintf(&b, "%s = ^X%s\n", n, m.values[i])
		}

		b.WriteString("\t.ENDC\n")
		fmt.Fprintf(&b, "%s = 1\n", guard)
		b.WriteString("\t.CROSS\n\t.DISABLE\tSUPPRESSION\n\t.RESTORE\n\t.ENDC\n")
		fmt.Fprintf(&b, "\t.ENDM\t%s\n", name)
	}

	if err := os.WriteFile(filepath.Join("files", bootdata.StarletDefSource), []byte(b.String()), 0o644); err != nil {
		fail(err)
	}
}

// libraryMacro is a family's macro from vmsdef.LibrarySymbols: every
// name beginning with the family's prefix, sorted as defined.txt is.
func libraryMacro(family string) *macro {
	m := &macro{family: family}
	prefix := family + "$"

	for name := range vmsdef.LibrarySymbols {
		if strings.HasPrefix(name, prefix) {
			m.names = append(m.names, name)
		}
	}

	sort.Strings(m.names)

	for _, name := range m.names {
		m.values = append(m.values, fmt.Sprintf("%X", vmsdef.LibrarySymbols[name]))
	}

	return m
}

// addGovaxDefinitions adds govax's own constants (vmsdef.GovaxDefinitions,
// names VMS never defined, such as SYI$_BUILD_TIME) to the macro of their
// family, the name's prefix before its "$" (or the module
// vmsdef.DefinitionFamilies gives it: $HFSDEF holds HFI$_ too), in its
// sorted place, as if
// real MACRO had shown VMS's macro defining them; a family no list has gets
// a macro of its own. They are added here, never written into a
// defined.txt, which records only what VMS's MACRO printed.
func addGovaxDefinitions(macros []*macro) []*macro {
	names := make([]string, 0, len(vmsdef.GovaxDefinitions))
	for name := range vmsdef.GovaxDefinitions {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		family, _, ok := strings.Cut(name, "$")
		if !ok {
			fail(fmt.Errorf("govax's definition %s has no family prefix", name))
		}

		// A name whose module the compilers' families give is in the
		// macro of that module, so that HFI$_SIZE, say, is $HFSDEF's in
		// MACRO as in FORTRAN and PL/I.
		if module := vmsdef.DefinitionModuleOf(name); module != "" {
			family = strings.TrimSuffix(strings.TrimPrefix(module, "$"), "DEF")
		}

		var m *macro

		for _, candidate := range macros {
			if candidate.family == family {
				m = candidate

				break
			}
		}

		if m == nil {
			m = &macro{family: family}
			macros = append(macros, m)
		}

		i := sort.SearchStrings(m.names, name)
		if i < len(m.names) && m.names[i] == name {
			fail(fmt.Errorf("govax's definition %s is already one of VMS's, in $%sDEF", name, family))
		}

		value := fmt.Sprintf("%X", vmsdef.GovaxDefinitions[name])
		m.names = append(m.names[:i], append([]string{name}, m.names[i:]...)...)
		m.values = append(m.values[:i], append([]string{value}, m.values[i:]...)...)
	}

	return macros
}

// readDefined reads one list of definitions.
func readDefined(path string) ([]*macro, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var macros []*macro

	s := bufio.NewScanner(f)
	for s.Scan() {
		line := s.Text()

		if m := headerRE.FindStringSubmatch(line); m != nil {
			macros = append(macros, &macro{family: m[1]})

			continue
		}

		if m := valueRE.FindStringSubmatch(line); m != nil && len(macros) > 0 {
			cur := macros[len(macros)-1]
			cur.names = append(cur.names, m[1])
			cur.values = append(cur.values, strings.ToUpper(m[2]))
		}
	}

	return macros, s.Err()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mkdefs:", err)
	os.Exit(1)
}
