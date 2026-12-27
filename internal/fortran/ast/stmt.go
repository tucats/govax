package ast

import "github.com/tucats/govax/internal/fortran/diag"

// The statements: a node for every statement of VAX FORTRAN (the 1988
// manual's Table D-2), grouped as Figure 1-1 groups them. Where several
// statements share a grammar they share a node, and the StmtBase's Kind
// says which statement it was: DIMENSION and VIRTUAL are DimensionStmts;
// SAVE, EXTERNAL, INTRINSIC, VOLATILE, AUTOMATIC, and STATIC AttrStmts;
// PRINT, TYPE, ACCEPT, and READ f, list PrintStmts; READ, WRITE, and
// REWRITE with a control list TransferStmts; OPEN, CLOSE, INQUIRE, and
// the positioning statements AuxIOStmts.

// Program units' headers (sections 4.12, 6.2.2, 6.2.3, 4.1, 6.2.4).
type (
	// ProgramStmt is PROGRAM name.
	ProgramStmt struct {
		StmtBase
		Name string
	}

	// FunctionStmt is [type] FUNCTION name[*n] [([p[,p]...])]. Type is
	// nil when the statement names no type, and the function's type comes
	// from the declarations or the name's first letter; a length after
	// the name (CHARACTER FUNCTION F*10) is in Type's Len.
	FunctionStmt struct {
		StmtBase
		Type   *TypeSpec
		Name   string
		Params []*Name

		// Recursive is set if the statement says RECURSIVE, and Result is
		// RESULT's name, or nil (the HP Fortran manual's 8.5.1.1 and
		// 8.5.2.1; docs/planning/PHASE-89 - reentrant FORTRAN.md).
		Recursive bool
		Result    *Name

		// Pure and Elemental are Fortran 95's prefixes, PURE and ELEMENTAL
		// (the HP Fortran manual's 8.5.1.2 and 8.5.1.3; docs/planning/
		// PHASE-112 - Fortran 95.md).
		Pure, Elemental bool
	}

	// SubroutineStmt is SUBROUTINE name [([p[,p]...])]. A dummy written *
	// (an alternate return's place, section 6.1.1.5) is a Name whose Name
	// is "*".
	SubroutineStmt struct {
		StmtBase
		Name      string
		Params    []*Name
		Recursive bool // as FunctionStmt's
		Pure      bool // as FunctionStmt's
		Elemental bool // as FunctionStmt's
	}

	// BlockDataStmt is BLOCK DATA [name]; Name is "" without one.
	BlockDataStmt struct {
		StmtBase
		Name string
	}

	// ModuleStmt is Fortran 90's MODULE name (the standard's 11.3), a
	// module's header. Modules are Phase 106's to compile.
	ModuleStmt struct {
		StmtBase
		Name string
	}

	// EntryStmt is ENTRY name [([p[,p]...])], an alternate entry point
	// in a subprogram; its * dummies are as SubroutineStmt's.
	EntryStmt struct {
		StmtBase
		Name   string
		Params []*Name
		Result *Name // RESULT's name, as FunctionStmt's; nil without one
	}
)

// Specification statements (chapter 4).
type (
	// TypeStmt is a type declaration: INTEGER I, A(10); CHARACTER*8
	// NAME, LINE*80 (sections 4.4.1, 4.4.2). It is also a field
	// declaration in a structure.
	//
	// In Fortran 90's form (the standard's R501) Colons is set: the
	// statement has a ::, and may have Attrs before it and an entity's
	// = Value after it, INTEGER, PARAMETER :: N = 10.
	TypeStmt struct {
		StmtBase
		Type     TypeSpec
		Attrs    []*AttrSpec
		Colons   bool
		Entities []*Declarator
	}

	// DimensionStmt is DIMENSION a(d)[,a(d)]... (section 4.5), and
	// VIRTUAL, which is the same statement under another name.
	// Colons is set for Fortran 90's DIMENSION :: A(10).
	DimensionStmt struct {
		StmtBase
		Colons   bool
		Entities []*Declarator
	}

	// ImplicitStmt is IMPLICIT typ(a[,a]...)[,typ(a[,a]...)]..., or
	// IMPLICIT NONE (section 4.8).
	ImplicitStmt struct {
		StmtBase
		None  bool
		Rules []*ImplicitRule
	}

	// ParameterStmt is PARAMETER (p=c[,p=c]...) (section 4.11), or
	// appendix A.4's form without parentheses, where Old is set: its
	// constants take their type from their values, not their names.
	ParameterStmt struct {
		StmtBase
		Old  bool
		Defs []*ParamDef
	}

	// CommonStmt is COMMON [/[cb]/]nlist[[,]/[cb]/nlist]... (section
	// 4.2), each block in the order written; a block named twice is
	// listed twice, as written.
	CommonStmt struct {
		StmtBase
		Blocks []*CommonBlock
	}

	// EquivalenceStmt is EQUIVALENCE (nlist)[,(nlist)]... (section 4.6):
	// each set's names, elements, and substrings share a place.
	EquivalenceStmt struct {
		StmtBase
		Sets [][]Expr
	}

	// DataStmt is DATA nlist/clist/[[,]nlist/clist/]... (section 4.3).
	DataStmt struct {
		StmtBase
		Sets []*DataSet
	}

	// AttrStmt is a statement that gives each name in its list an
	// attribute, which its Kind says: SAVE [a[,a]...] (section 4.14),
	// EXTERNAL v[,v]... (4.7), INTRINSIC v[,v]... (4.9), VOLATILE nlist
	// (4.16), and AUTOMATIC and STATIC (not in the 1988 manual: the HP
	// manual's 5.3). SAVE with no list has Items nil: everything.
	//
	// Fortran 90's attribute statements are AttrStmts too (the standard's
	// 5.2): INTENT (spec) [::] list, whose spec is Intent (IN, OUT, or
	// INOUT), OPTIONAL [::] list, and TARGET [::] list, each item of which
	// may have an array specification (Array, as AUTOMATIC's). Colons is set
	// for a statement written with ::, SAVE :: X.
	AttrStmt struct {
		StmtBase
		Colons bool
		Intent string
		Items  []*AttrItem
	}

	// NamelistStmt is NAMELIST /group/ list[[,]/group/ list]... (section
	// 4.10).
	NamelistStmt struct {
		StmtBase
		Groups []*NamelistGroup
	}

	// RecordStmt is RECORD /structure/ list[,/structure/ list]...
	// (section 4.13).
	RecordStmt struct {
		StmtBase
		Groups []*RecordGroup
	}

	// StructureStmt is a structure declaration (section 4.15.1):
	// STRUCTURE [/name/] [fields], its field declarations (type
	// statements, RECORD, PARAMETER, nested structures, and unions), and
	// END STRUCTURE, the last statement of Body (missing if the parser
	// reported it missing). Fields is a nested structure's field
	// namelist.
	StructureStmt struct {
		StmtBase
		Name   string
		Fields []*Declarator
		Body   []Stmt
	}

	// UnionStmt is a union declaration (section 4.15.3): UNION, its map
	// declarations, and END UNION, the last statement of Body.
	UnionStmt struct {
		StmtBase
		Body []Stmt
	}

	// MapStmt is a map declaration within a union: MAP, its field
	// declarations, and END MAP, the last statement of Body.
	MapStmt struct {
		StmtBase
		Body []Stmt
	}

	// EndBlockStmt is END STRUCTURE, END UNION, or END MAP, by its
	// Kind.
	EndBlockStmt struct {
		StmtBase
	}

	// DictionaryStmt is DICTIONARY 'cdd-path[/[NO]LIST]' (section 1.4.1),
	// which reads the Common Data Dictionary: Path is the string.
	DictionaryStmt struct {
		StmtBase
		Path string
	}
)

// Fortran 90's derived types (the standard's 4.4.1; docs/planning/PHASE-105 -
// Fortran 90 derived types.md).
type (
	// TypeDefStmt is a derived type's definition: TYPE [[, access] ::] name,
	// then its Body, the statements up to and including its END TYPE (an
	// *EndTypeStmt, last; missing if the parser reported it missing):
	// SEQUENCE, PRIVATE, and component declarations, which are type
	// statements. Access is PUBLIC or PRIVATE, or "" for none.
	TypeDefStmt struct {
		StmtBase
		Name      string
		NamePos   diag.Position
		Access    string
		AccessPos diag.Position
		Body      []Stmt
	}

	// SequenceStmt is SEQUENCE, in a derived type's definition.
	SequenceStmt struct {
		StmtBase
	}

	// EndTypeStmt is END TYPE [name]; Name is "" without one.
	EndTypeStmt struct {
		StmtBase
		Name    string
		NamePos diag.Position
	}
)

// ImplicitRule is one type and its letters in an IMPLICIT statement:
// REAL*8 (A-H, O-Z).
type ImplicitRule struct {
	Type    TypeSpec
	Letters []LetterRange
}

// LetterRange is a letter, or a range of them, in an IMPLICIT statement:
// A, or A-H, where First and Last are the same for a single letter.
type LetterRange struct {
	First, Last byte
	Pos         diag.Position
}

// AttrSpec is one attribute in a Fortran 90 type declaration's list, before
// its :: (the standard's R503): its keyword (PARAMETER, DIMENSION, SAVE,
// INTENT, ...), DIMENSION's array specification, and INTENT's spec, IN, OUT,
// or INOUT.
type AttrSpec struct {
	Name   string
	Dims   []Bound
	Intent string
	Pos    diag.Position
}

// String is the attribute as the dump shows it: DIMENSION(10), INTENT(IN).
func (a *AttrSpec) String() string {
	switch {
	case a.Dims != nil:
		return a.Name + bounds(a.Dims)
	case a.Intent != "":
		return a.Name + "(" + a.Intent + ")"
	}

	return a.Name
}

// ParamDef is one p=c of a PARAMETER statement.
type ParamDef struct {
	Name  *Name
	Value Expr
}

// CommonBlock is one block's part of a COMMON statement: its name ("" for
// blank common) and the entities placed in it.
type CommonBlock struct {
	Name     string
	Pos      diag.Position
	Entities []*Declarator
}

// DataSet is one nlist/clist/ of a DATA statement: the names, array
// elements, substrings, and implied-DO lists, and the constants they
// get.
type DataSet struct {
	Names  []Expr
	Values []*DataValue
}

// DataValue is one item of a constant list, in a DATA statement or a
// type statement's initial values: c, or r*c, where r is a repeat count
// (an unsigned integer constant or a constant's name; nil without one)
// and c a constant, possibly signed, or a constant's name.
type DataValue struct {
	Repeat Expr
	Value  Expr
	Pos    diag.Position
}

// AttrItem is a name in an AttrStmt's list, or a common block's name
// between slashes (SAVE /BLK/), where Common is set.
type AttrItem struct {
	Name   string
	Common bool
	Pos    diag.Position

	// Array is an AUTOMATIC or STATIC item as a declarator, whose Dims are
	// an array specification if it has one: AUTOMATIC K(20). Nil in the
	// other statements' lists.
	Array *Declarator

	// Star is EXTERNAL's *name, appendix A.6's: a routine of the program's, not the
	// library's, under /NOF77.
	Star bool
}

// NamelistGroup is one group of a NAMELIST statement.
type NamelistGroup struct {
	Name  string
	Pos   diag.Position
	Items []*Name
}

// RecordGroup is one /structure/ list of a RECORD statement.
type RecordGroup struct {
	Structure string
	Pos       diag.Position
	Entities  []*Declarator
}

// Compilation control: OPTIONS (section 1.4.3), the CDEC$ directives
// (section 10.3), and FORMAT (chapter 8), which describes data rather
// than doing anything.
type (
	// OptionsStmt is OPTIONS /qualifier[/qualifier]...: each qualifier
	// as written, NOCHECK or CHECK=(BOUNDS,NOOVERFLOW).
	OptionsStmt struct {
		StmtBase
		Qualifiers []*Qualifier
	}

	// DirectiveStmt is a CDEC$ directive: Name is IDENT, TITLE,
	// SUBTITLE, PSECT, OPTIONS, or ENDOPTIONS. IDENT, TITLE, and SUBTITLE
	// have a string, Text (HasText says whether one was given); PSECT a
	// common block (Common, "" for blank common) and its attributes (LCL,
	// GBL, [NO]WRT, [NO]SHR, ALIGN=n), each a Qualifier; OPTIONS its options
	// in Attrs too (/ALIGN=(RECORDS=NATURAL) has the value "RECORDS=NATURAL").
	DirectiveStmt struct {
		StmtBase
		Name    string
		Text    string
		HasText bool
		Common  string
		Attrs   []*Qualifier

		// CommonPos is where a PSECT directive names its block.
		CommonPos diag.Position
	}

	// FormatStmt is FORMAT (spec) (chapter 8). Text is the specification
	// as written, parentheses and all: FTNRTL interprets formats, and
	// semantic analysis checks them (internal/fortran/format). Offset is
	// where Text starts in the statement's source text, so a message can
	// point into it. VFEs are its variable format expressions, parsed, in
	// the order they come in the text (section 8.3.2); the parser leaves a
	// format that isn't valid with none, for semantic analysis to report.
	FormatStmt struct {
		StmtBase
		Text   string
		Offset int
		VFEs   []Expr
	}
)

// Quotes reports whether the FORMAT statement was written under /F90, where a
// character constant in it may be between quotation marks
// (internal/fortran/format's Options.Quotes).
func (s *FormatStmt) Quotes() bool { return s.Source != nil && s.Source.F90 }

// Qualifier is one qualifier of an OPTIONS statement, or one attribute of
// a CDEC$ PSECT directive: its name as written (NOCHECK, G_FLOATING,
// NOWRT) and its values, if it has any (CHECK=(BOUNDS,OVERFLOW) has two,
// ALIGN=2 one).
type Qualifier struct {
	Name   string
	Values []string
	Pos    diag.Position
}

// Assignment and control statements (chapters 3 and 5).
type (
	// AssignStmt is an assignment, Target = Value (chapter 3). Target is
	// a *Name, an *Apply (an array element, or, if the name isn't an
	// array, a statement function's definition), a *Substring, or a
	// *FieldRef.
	AssignStmt struct {
		StmtBase
		Target Expr
		Value  Expr
	}

	// AssignLabelStmt is ASSIGN s TO v (section 3.5).
	AssignLabelStmt struct {
		StmtBase
		Target LabelRef
		Var    *Name
	}

	// CallStmt is CALL name [([a][,[a]]...)] (section 5.1). A nil
	// argument is a null one: CALL S(A,,B). An alternate return
	// specifier, *s or &s, is an *AltReturn.
	CallStmt struct {
		StmtBase
		Name    string
		NamePos diag.Position
		Args    []Expr
	}

	// GotoStmt is the unconditional GO TO s (section 5.6.1).
	GotoStmt struct {
		StmtBase
		Target LabelRef
	}

	// ComputedGotoStmt is GO TO (s[,s]...)[,] e (section 5.6.2).
	ComputedGotoStmt struct {
		StmtBase
		Targets []LabelRef
		Index   Expr
	}

	// AssignedGotoStmt is GO TO v [[,](s[,s]...)] (section 5.6.3);
	// Targets is nil without the list.
	AssignedGotoStmt struct {
		StmtBase
		Var     *Name
		Targets []LabelRef
	}

	// IfStmt is the logical IF, IF (Cond) Then (section 5.7.2). Then is
	// the statement executed when Cond is true; it has no label of its
	// own.
	IfStmt struct {
		StmtBase
		Cond Expr
		Then Stmt
	}

	// ArithIfStmt is the arithmetic IF, IF (Cond) s1, s2, s3 (section
	// 5.7.1): the labels for a negative, a zero, and a positive value.
	ArithIfStmt struct {
		StmtBase
		Cond    Expr
		Targets [3]LabelRef
	}

	// IfThenStmt is IF (Cond) THEN, which starts an IF block (section
	// 5.7.3).
	IfThenStmt struct {
		StmtBase
		Cond Expr
	}

	// ElseIfStmt is ELSE IF (Cond) THEN.
	ElseIfStmt struct {
		StmtBase
		Cond Expr
	}

	// ElseStmt is ELSE.
	ElseStmt struct {
		StmtBase
	}

	// EndIfStmt is END IF.
	EndIfStmt struct {
		StmtBase
	}

	// DoStmt is DO [s[,]] v = e1, e2 [, e3] (section 5.3.1). Target's
	// Label is 0 for a loop without a label, which END DO ends (5.4).
	// Step is nil when e3 is left out (it is 1). Fortran 90's DO [s] with
	// no loop control at all (the standard's R820) is a DoStmt with no Var,
	// Start, or Limit: Forever says so.
	DoStmt struct {
		StmtBase
		Target LabelRef
		Var    *Name
		Start  Expr
		Limit  Expr
		Step   Expr
	}

	// DoWhileStmt is DO [s[,]] WHILE (e) (section 5.3.2); Target's Label
	// is 0 without a label.
	DoWhileStmt struct {
		StmtBase
		Target LabelRef
		Cond   Expr
	}

	// EndDoStmt is END DO (section 5.4).
	EndDoStmt struct {
		StmtBase
	}

	// LoopExitStmt is Fortran 90's EXIT [name] or CYCLE [name] (the
	// standard's 8.1.4.4.3 and 8.1.4.4.4), told apart by Kind. Name is the
	// DO construct's name it gives, "" for none, at NamePos: the loop it
	// leaves or continues, not a construct name of its own (StmtBase's
	// Construct stays "").
	LoopExitStmt struct {
		StmtBase
		Name    string
		NamePos diag.Position
	}

	// AllocateStmt is Fortran 90's ALLOCATE (object[, object]...[, STAT=v])
	// or DEALLOCATE (object[, object]...[, STAT=v]) (the standard's 6.3.1 and
	// 6.3.3), told apart by Kind. Stat is STAT='s variable, nil without one.
	AllocateStmt struct {
		StmtBase
		Objects []*AllocObject
		Stat    Expr
	}

	// AllocObject is one object of ALLOCATE or DEALLOCATE: a name with the
	// bounds it is to have, (n) or (l:u) per dimension, as an array
	// declarator's are written (DEALLOCATE's have no Dims); or, if Component is
	// set, a component, HEAD%NEXT, whose Declarator holds only its text and
	// position (docs/planning/PHASE-107 - Fortran 90 pointers.md, finding 6).
	AllocObject struct {
		*Declarator
		Component *FieldRef
	}

	// PointerAssignStmt is Fortran 90's pointer assignment, Pointer => Target
	// (the standard's 7.5.2): Pointer a pointer's name or component, Target a
	// variable or a function's reference, both as the parser reads any
	// reference; which is allowed is semantic analysis's question.
	PointerAssignStmt struct {
		StmtBase
		Pointer, Target Expr
	}

	// NullifyStmt is Fortran 90's NULLIFY (object[, object]...) (the
	// standard's 6.3.2), each object a pointer's name or component.
	NullifyStmt struct {
		StmtBase
		Objects []Expr
	}

	// SelectCaseStmt is Fortran 90's SELECT CASE (Expr), the start of a
	// CASE construct (the standard's 8.1.3).
	SelectCaseStmt struct {
		StmtBase
		Expr Expr
	}

	// CaseStmt is CASE (range, ...) or CASE DEFAULT (Default set, no
	// Ranges), each with the construct name it may repeat in its base.
	CaseStmt struct {
		StmtBase
		Default bool
		Ranges  []CaseRange
	}

	// EndSelectStmt is END SELECT.
	EndSelectStmt struct {
		StmtBase
	}

	// ContinueStmt is CONTINUE (section 5.2).
	ContinueStmt struct {
		StmtBase
	}

	// StopStmt is STOP [disp] (section 5.10), and PAUSE [disp] (5.8),
	// by its Kind. Display is nil, a *CharConst, or an *IntConst of 1 to
	// 5 digits.
	StopStmt struct {
		StmtBase
		Display Expr
	}

	// ReturnStmt is RETURN [i] (section 5.9). Alt is the alternate
	// return's number, or nil.
	ReturnStmt struct {
		StmtBase
		Alt Expr
	}

	// EndStmt is END (section 5.5), every unit's last statement, or
	// Fortran 90's END PROGRAM [name], END FUNCTION [name], and the rest.
	// Unit is the kind of unit it says it ends, "" for plain END, and
	// BLOCK DATA written so; Name is the name it gives, "" for none. The
	// parser checks both against the unit it ends.
	EndStmt struct {
		StmtBase
		Unit    string
		Name    string
		NamePos diag.Position
	}
)

// Input and output (chapters 7 and 9, appendix A).
type (
	// PrintStmt is an I/O statement without a control list, keyword f
	// [, iolist], by its Kind: PRINT and TYPE (section 7.6), ACCEPT
	// (7.5), and READ f, list (7.2.1). A name as the format may be a
	// namelist group's (PRINT NL), which the declarations decide.
	PrintStmt struct {
		StmtBase
		Format FormatSpec
		Items  []Expr
	}

	// TransferStmt is READ, WRITE, or REWRITE with a control list
	// (sections 7.1.1, 7.2 to 7.4), by its Kind. The control list's
	// unit, format, namelist, and record are taken out of it whether
	// given by position or by keyword (WRITE (6, 10), WRITE (FMT=10,
	// UNIT=6), READ (1'5), READ (UNIT=1, REC=5)); Specs are the rest
	// (ERR=, END=, IOSTAT=, and the keyed READ's KEY= forms and KEYID=),
	// in order. Format is nil for unformatted I/O, Namelist nil unless
	// NML= gave one (a namelist given by position is the Format), Rec nil
	// for sequential access.
	TransferStmt struct {
		StmtBase
		Unit     UnitSpec
		Format   *FormatSpec
		Namelist *Name
		Rec      Expr
		Specs    []*IOSpec
		Items    []Expr

		// RecQuote says the record was written u'r, not REC=r.
		RecQuote bool
	}

	// CodeStmt is ENCODE or DECODE (c, f, b[,IOSTAT=ios][,ERR=s]) [list]
	// (appendix A.1), by its Kind: Count characters of Buffer under
	// Format.
	CodeStmt struct {
		StmtBase
		Count  Expr
		Format FormatSpec
		Buffer Expr
		Specs  []*IOSpec
		Items  []Expr
	}

	// AuxIOStmt is OPEN, CLOSE, INQUIRE (chapter 9), REWIND, BACKSPACE,
	// ENDFILE, UNLOCK, DELETE, or FIND (appendix A.3), by its Kind. Unit
	// is the unit, given by position or by UNIT= (or written alone, as
	// in REWIND 5), nil if none was (INQUIRE (FILE=...)); Rec the record
	// of DELETE's and FIND's u'r or REC=; Specs the other specifiers in
	// order.
	AuxIOStmt struct {
		StmtBase
		Unit  *UnitSpec
		Rec   Expr
		Specs []*IOSpec
		Items []Expr // INQUIRE (IOLENGTH=n)'s output list
	}

	// DefineFileStmt is DEFINE FILE u(m,n,U,v)[,u(m,n,U,v)]... (appendix
	// A.2).
	DefineFileStmt struct {
		StmtBase
		Files []*FileDef
	}
)

// IOSpec is one keyword=value specifier of a control list or an OPEN,
// CLOSE, or INQUIRE statement: Keyword is the keyword as written (ERR,
// IOSTAT, FILE, ...). A label's specifier (ERR=, END=) has Label set; one
// with no value (OPEN's READONLY, SHARED, NOSPANBLOCKS) has neither; the
// rest have a Value (OPEN's KEY= a *KeyList).
type IOSpec struct {
	Keyword string
	Value   Expr
	Label   *LabelRef
	Pos     diag.Position
}

// FileDef is one file of a DEFINE FILE statement: its unit, number of
// records, record length in 16-bit words, form (always U, unformatted),
// and associated variable.
type FileDef struct {
	Unit    Expr
	Records Expr
	Length  Expr
	Var     *Name
	Pos     diag.Position
}

// The WHERE statements (Fortran 90's 7.5.3; docs/planning/PHASE-102 -
// Fortran 90 array expressions.md).
type (
	// WhereStmt is the WHERE statement, WHERE (Mask) Then: Then is the
	// assignment it masks, which has no label of its own.
	WhereStmt struct {
		StmtBase
		Mask Expr
		Then Stmt
	}

	// WhereBlockStmt is WHERE (Mask) alone, which starts a WHERE construct.
	WhereBlockStmt struct {
		StmtBase
		Mask Expr
	}

	// ElseWhereStmt is ELSEWHERE. Mask is nil but for Fortran 95's
	// ELSEWHERE (mask), which the parser reads for semantic analysis to
	// refuse. A construct name after it (Fortran 95's R745) is its base's
	// Construct, as END DO's is.
	ElseWhereStmt struct {
		StmtBase
		Mask Expr
	}

	// EndWhereStmt is END WHERE, its construct name (Fortran 95's R746) its
	// base's Construct.
	EndWhereStmt struct {
		StmtBase
	}
)

// The FORALL statements (Fortran 95's 7.5.4; the HP Fortran manual's 4.2.5;
// docs/planning/PHASE-112 - Fortran 95.md).
type (
	// ForallStmt is the FORALL statement, FORALL (header) Then: Then is the
	// assignment or pointer assignment it controls, which has no label of
	// its own.
	ForallStmt struct {
		StmtBase
		Header ForallHeader
		Then   Stmt
	}

	// ForallBlockStmt is FORALL (header) alone, which starts a FORALL
	// construct; a construct name before it is its base's Construct.
	ForallBlockStmt struct {
		StmtBase
		Header ForallHeader
	}

	// EndForallStmt is END FORALL, its construct name its base's Construct.
	EndForallStmt struct {
		StmtBase
	}
)

// ForallHeader is a FORALL's parenthesized header (R750's forall-header): its
// index triplets, and the mask after them, nil if none.
type ForallHeader struct {
	Indexes []*ForallIndex
	Mask    Expr
}

// ForallIndex is one index-name = lower : upper [: stride] of a FORALL's
// header (R751): Stride is nil if none.
type ForallIndex struct {
	Name                 string
	Pos                  diag.Position
	Lower, Upper, Stride Expr
}

// Fortran 90's procedures (docs/planning/PHASE-103 - Fortran 90 procedures and
// interfaces.md).
type (
	// ContainsStmt is CONTAINS, which ends a unit's executable part; the
	// internal procedures after it are the unit's Contains.
	ContainsStmt struct {
		StmtBase
	}

	// InterfaceBlock is an interface block (the standard's R1201): the
	// INTERFACE statement (the block's StmtBase), with its generic
	// specification, the interface bodies (each a unit with a header,
	// declarations, and END, but no executable part), the MODULE PROCEDURE
	// statements, and End, the END INTERFACE statement (nil if it never
	// came, which the parser reported).
	InterfaceBlock struct {
		StmtBase
		Generic          GenericSpec
		Bodies           []*Unit
		ModuleProcedures []*ModuleProcedureStmt
		End              Stmt
	}

	// ModuleProcedureStmt is MODULE PROCEDURE name-list, in an interface
	// block (R1205).
	ModuleProcedureStmt struct {
		StmtBase
		Names []*Name
	}

	// EndInterfaceStmt is END INTERFACE, with Fortran 95's generic
	// specification after it (R1203), which must be its INTERFACE's; its Kind
	// is NoGeneric without one.
	EndInterfaceStmt struct {
		StmtBase
		Generic GenericSpec
	}
)

// Fortran 90's modules (docs/planning/PHASE-106 - Fortran 90 modules.md).
type (
	// UseStmt is USE module [, rename-list] or USE module, ONLY: [only-list]
	// (the standard's R1107): Module, where its name is, whether ONLY was
	// given, and the list's items in order. ONLY: with nothing after it is an
	// empty list, which gives the unit nothing but the module's dependence.
	UseStmt struct {
		StmtBase
		Module    string
		ModulePos diag.Position
		Only      bool
		Items     []*UseItem
	}

	// AccessStmt is PUBLIC or PRIVATE, with or without :: and a list of names
	// and generic specifications (R522). Access is PUBLIC or PRIVATE; a
	// statement with no Items sets its module's default.
	AccessStmt struct {
		StmtBase
		Access string
		Items  []*AccessItem
	}
)

// UseItem is one item of a USE statement's list (R1108, R1109): a rename,
// local => remote, or in an ONLY list a name alone (Local is "" then) or a
// generic specification, OPERATOR(op) or ASSIGNMENT(=) (Generic's Kind is
// GenericOp or GenericAssign, and Remote is ""). A generic name in an ONLY list
// is a name alone, as the standard reads it. Pos is where the item starts.
type UseItem struct {
	Local, Remote string
	Generic       GenericSpec
	Pos           diag.Position
}

// Name is the name the item gives in the using unit: its local name, or the
// module's own if it isn't renamed, or the generic specification's text.
func (it *UseItem) Name() string {
	switch {
	case it.Generic.Kind != NoGeneric:
		return it.Generic.String()
	case it.Local != "":
		return it.Local
	}

	return it.Remote
}

// AccessItem is one item of an access statement's list (R523): a name (Name,
// Generic's Kind NoGeneric) or a generic specification, OPERATOR(op) or
// ASSIGNMENT(=). A generic name is a name. Pos is where it is.
type AccessItem struct {
	Name    string
	Generic GenericSpec
	Pos     diag.Position
}

// Text is the item as written: the name, or the generic specification.
func (it *AccessItem) Text() string {
	if it.Generic.Kind != NoGeneric {
		return it.Generic.String()
	}

	return it.Name
}

// GenericKind is what an interface block's INTERFACE statement names
// (R1207's generic-spec).
type GenericKind int

// The kinds of generic specification.
const (
	NoGeneric      GenericKind = iota // INTERFACE alone: specific interfaces only
	GenericName                       // INTERFACE SWAP
	GenericOp                         // INTERFACE OPERATOR(.CROSS.), OPERATOR(+)
	GenericAssign                     // INTERFACE ASSIGNMENT(=)
)

// GenericSpec is an INTERFACE statement's generic specification: Name for a
// generic name, Op for an operator (an intrinsic one in its dotted spelling,
// .EQ. for ==, since the standard makes them one operator; a defined one as
// written). Pos is where it is.
type GenericSpec struct {
	Kind GenericKind
	Name string
	Op   string
	Pos  diag.Position
}

// String is the specification as written in the INTERFACE statement: SWAP,
// OPERATOR(.CROSS.), ASSIGNMENT(=), or "" for none.
func (g GenericSpec) String() string {
	switch g.Kind {
	case GenericName:
		return g.Name
	case GenericOp:
		return "OPERATOR(" + g.Op + ")"
	case GenericAssign:
		return "ASSIGNMENT(=)"
	}

	return ""
}

// PendingStmt is a Fortran 90 statement, or a Fortran 90 form of an older
// one, that the parser recognizes but doesn't parse
// (docs/planning/PHASE-99 - Fortran 90.md, subtask 5): semantic analysis
// reports it NOTIMPL, naming What ("the :: form of a type declaration"), or
// the statement by its kind if What is "", at WhatPos (the statement's
// start if zero). The parser makes none at present, since every statement has
// a node of its own.
//
// Inner holds the statements a derived type definition gathers, its
// components (up to END TYPE), which would mislead semantic analysis in the
// unit's own list as declarations of variables. They are parsed, and their
// syntax errors reported, but not analyzed. (CONTAINS and interface blocks
// gathered theirs here too until Phase 103 gave them nodes of their own.)
type PendingStmt struct {
	StmtBase
	What    string
	WhatPos diag.Position
	Inner   []Stmt
}

// BadStmt is a statement with an error the parser or the lexer reported.
// It keeps the statement's label and kind, so that a jump to it isn't
// reported again, and an END IF with an error still closes its block.
type BadStmt struct {
	StmtBase
}

// CaseRange is one case value range of a CASE statement (the standard's
// R814): a single value (Low, no Colon), low: (Low, Colon), :high (High,
// Colon), or low:high (both). Pos is where it starts.
type CaseRange struct {
	Low, High Expr
	Colon     bool
	Pos       diag.Position
}

// Forever reports whether the DO statement has no loop control (Fortran
// 90's DO, or DO 10, with nothing after it): it runs until something
// leaves it.
func (s *DoStmt) Forever() bool { return s.Var == nil }
