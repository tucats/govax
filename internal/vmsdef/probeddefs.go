package vmsdef

// ProbedDefinitions are VMS's own names that neither VMS's definition
// files the generated tables come from (Symbols, LibrarySymbols) nor real
// MACRO's earlier probes held, with the values real VMS printed for them:
// $TRMDEF, the item codes and bits of the terminal driver's item-list
// read, as VMS 7.1 printed them in Phase 190's probe (testdata/get190,
// case S01; its defined.txt, which internal/bootdata/mkdefs makes
// $TRMDEF's macro from). They are VMS's names, not govax's own
// (GovaxDefinitions), so they're kept apart from those; TestTRMDEFValues
// holds them to the probe's list.
//
// They reach what VMS's definitions reach: the FORTRAN and PL/I
// definition modules (DefinitionValues, $TRMDEF in DefinitionFamilies)
// and LINK's symbol table (internal/dclcmd's GovaxSymbols).
var ProbedDefinitions = map[string]uint32{
	"TRM$K_EM_DEFAULT":    0x0,
	"TRM$K_EM_RDVERIFY":   0x1,
	"TRM$M_CV_ANY":        0x20,
	"TRM$M_CV_LOWER":      0x2,
	"TRM$M_CV_NUMERIC":    0x4,
	"TRM$M_CV_NUMPUNC":    0x8,
	"TRM$M_CV_PRINTABLE":  0x10,
	"TRM$M_CV_UPPER":      0x1,
	"TRM$M_TM_ARROWS":     0x80000,
	"TRM$M_TM_AUTO_TAB":   0x40000,
	"TRM$M_TM_CVTLOW":     0x100,
	"TRM$M_TM_DSABLMBX":   0x400,
	"TRM$M_TM_ESCAPE":     0x4000,
	"TRM$M_TM_NOCLEAR":    0x1000000,
	"TRM$M_TM_NOECHO":     0x40,
	"TRM$M_TM_NOEDIT":     0x8000,
	"TRM$M_TM_NOFILTR":    0x200,
	"TRM$M_TM_NORECALL":   0x10000,
	"TRM$M_TM_OTHERWAY":   0x800000,
	"TRM$M_TM_PURGE":      0x800,
	"TRM$M_TM_R_JUST":     0x20000,
	"TRM$M_TM_TERM_ARROW": 0x100000,
	"TRM$M_TM_TERM_DEL":   0x200000,
	"TRM$M_TM_TIMED":      0x80,
	"TRM$M_TM_TOGGLE":     0x400000,
	"TRM$M_TM_TRMNOECHO":  0x1000,
	"TRM$V_ST_FIELD_FULL": 0x0,
	"TRM$V_ST_OTHERWAY":   0x1,
	"TRM$_ALTECHSTR":      0x9,
	"TRM$_EDITMODE":       0x1,
	"TRM$_ESCTRMOVR":      0xa,
	"TRM$_FILLCHR":        0x7,
	"TRM$_INIOFFSET":      0x8,
	"TRM$_INISTRNG":       0x5,
	"TRM$_MODIFIERS":      0x0,
	"TRM$_PICSTRNG":       0x6,
	"TRM$_PROMPT":         0x4,
	"TRM$_TERM":           0x3,
	"TRM$_TIMEOUT":        0x2,
}
