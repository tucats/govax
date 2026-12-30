package vmsdef

import (
	"sort"
	"strings"
	"sync"
)

// This file sorts VMS's constants into definition modules, the families
// VMS's definition files group them in ($SSDEF holds the SS$_ codes,
// $IODEF the $QIO function codes, ...). Both compilers give a program
// these modules when no text library has one: FORTRAN's INCLUDE
// '($SSDEF)' as PARAMETER statements (internal/fortran/sysdef), PL/I's
// %INCLUDE $SSDEF; as %REPLACE statements (internal/pli/sysdef). One
// table serves both, so a family added here reaches both
// (docs/planning/PHASE-130 - PLI and VMS.md, A.3).

// DefinitionFamilies are the modules of constants, each with the name
// prefixes its names begin with. A name belongs to the module with its
// longest matching prefix, so that LIB$_ is $LIBDEF's and LIB$K_DCF
// $LIBDCFDEF's, and no name is in two modules.
var DefinitionFamilies = map[string][]string{
	"$ACCDEF":    {"ACC$"},
	"$ATRDEF":    {"ATR$"},
	"$BRKDEF":    {"BRK$"},
	"$CHFDEF":    {"CHF$"},
	"$CLIDEF":    {"CLI$"},
	"$CLIMSGDEF": {"CLI$_"},
	"$DCDEF":     {"DC$", "DT$"},
	"$DEVDEF":    {"DEV$"},
	"$DMTDEF":    {"DMT$"}, // from Phase 193's probe (ProbedDefinitions)
	"$DIBDEF":    {"DIB$"},
	"$DSCDEF":    {"DSC$"},
	"$DVIDEF":    {"DVI$"},
	"$FABDEF":    {"FAB$"},
	"$FIBDEF":    {"FIB$"},
	"$FORDEF":    {"FOR$"},
	"$HFSDEF":    {"HFS$", "HFI$"}, // govax's own: HFSRTL's (GovaxDefinitions)
	"$IODEF":     {"IO$"},
	"$JSONDEF":   {"JSON$"}, // govax's own: JSONRTL's (GovaxDefinitions)
	"$JBCMSGDEF": {"JBC$_"},
	"$JPIDEF":    {"JPI$"},
	"$LCKDEF":    {"LCK$"},
	"$LIBCLIDEF": {"LIB$K_CLI", "LIB$M_CLI", "LIB$V_CLI", "LIB$S_CLI"},
	"$LIBDCFDEF": {"LIB$B_DCF", "LIB$K_DCF", "LIB$M_DCF", "LIB$S_DCF", "LIB$S_LIB$B_DCF", "LIB$V_DCF"},
	"$LIBDEF":    {"LIB$_"},
	"$LIBDTDEF":  {"LIB$K_", "LIB$M_", "LIB$S_DT", "LIB$V_"},
	"$LIBVMDEF":  {"LIB$K_VM", "LIB$M_VM"},
	"$LKIDEF":    {"LKI$", "LKISND$", "LKIUSR$"},
	"$LNMDEF":    {"LNM$"},
	"$LPDEF":     {"LP$"},
	"$MNTDEF":    {"MNT$", "MNT2$"}, // from Phase 193's probe (ProbedDefinitions)
	"$MT2DEF":    {"MT2$"},          // from Phase 197's probe (ProbedDefinitions)
	"$MTDEF":     {"MT$"},           // the same
	"$MSGDEF":    {"MSG$"},
	"$MTHDEF":    {"MTH$"},
	"$NAMDEF":    {"NAM$"},
	"$OPCDEF":    {"OPC$"},
	"$OTSDEF":    {"OTS$"},
	"$PQLDEF":    {"PQL$"},
	"$PRCDEF":    {"PRC$"},
	"$PRTDEF":    {"PRT$"},
	"$PRVDEF":    {"PRV$"},
	"$PSLDEF":    {"PSL$"},
	"$QUIDEF":    {"QUI$"},
	"$RABDEF":    {"RAB$"},
	"$RMSDEF":    {"RMS$"},
	"$SECDEF":    {"SEC$"},
	"$SHRDEF":    {"SHR$"},
	"$SJCDEF":    {"SJC$"},
	"$SMGDEF":    {"SMG$"},
	"$SSDEF":     {"SS$"},
	"$STATEDEF":  {"SCH$C_"},
	"$STRDEF":    {"STR$"},
	"$STSDEF":    {"STS$"},
	"$SYIDEF":    {"SYI$"},
	"$TRMDEF":    {"TRM$"}, // from Phase 190's probe (ProbedDefinitions)
	"$TT2DEF":    {"TT2$"},
	"$TTDEF":     {"TT$"},
	"$XABDEF":    {"XAB$"},
}

// maxDefinitionName is the longest name a module holds: the most
// characters a FORTRAN symbolic name or a PL/I identifier may have.
const maxDefinitionName = 31

// DefinitionConstant is one name in a definition module and its value.
type DefinitionConstant struct {
	Name  string
	Value uint32
}

// DefinitionValues is every definition govax knows, in one table:
// LibrarySymbols (STARLET.OLB's), Symbols, ProbedDefinitions, and
// GovaxDefinitions. The first two differ in a few end-of-list markers,
// where Symbols, from the later definitions, wins. It is a new map each call, the caller's to keep.
func DefinitionValues() map[string]uint32 {
	values := make(map[string]uint32, len(LibrarySymbols)+len(Symbols)+len(ProbedDefinitions)+len(GovaxDefinitions))

	for name, value := range LibrarySymbols {
		values[name] = value
	}

	for name, value := range Symbols {
		values[name] = value
	}

	for name, value := range ProbedDefinitions {
		values[name] = value
	}

	for name, value := range GovaxDefinitions {
		values[name] = value
	}

	return values
}

// DefinitionConstants returns each module of DefinitionFamilies with its
// constants, in order of name. The names are in capitals: names differing
// only in case are one name to both languages, and the sort puts capitals
// first, so TT$_PRO_SERIES stays and TT$_Pro_Series goes. A name longer
// than 31 characters is in no module. The table is made once and shared,
// so a caller mustn't change it.
func DefinitionConstants() map[string][]DefinitionConstant {
	return definitionConstants()
}

var definitionConstants = sync.OnceValue(func() map[string][]DefinitionConstant {
	values := DefinitionValues()

	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}

	sort.Strings(names)

	owners := prefixOwners()
	modules := map[string][]DefinitionConstant{}
	seen := map[string]bool{}

	for _, name := range names {
		upper := strings.ToUpper(name)
		if len(name) > maxDefinitionName || seen[upper] {
			continue
		}

		if module := owners.moduleOf(name); module != "" {
			seen[upper] = true
			modules[module] = append(modules[module], DefinitionConstant{upper, values[name]})
		}
	}

	return modules
})

// DefinitionModuleOf is the module of DefinitionFamilies a name belongs
// to ("$HFSDEF" for HFI$_SIZE), or "" if none has it.
func DefinitionModuleOf(name string) string {
	return prefixOwners().moduleOf(name)
}

// prefixTable says which module owns each prefix.
type prefixTable map[string]string

// prefixOwners makes the table from DefinitionFamilies.
func prefixOwners() prefixTable {
	owners := prefixTable{}

	for module, prefixes := range DefinitionFamilies {
		for _, prefix := range prefixes {
			owners[prefix] = module
		}
	}

	return owners
}

// moduleOf is the module with the longest prefix of name, or "" if none
// has one.
func (t prefixTable) moduleOf(name string) string {
	for length := len(name); length > 0; length-- {
		if module, ok := t[name[:length]]; ok {
			return module
		}
	}

	return ""
}
