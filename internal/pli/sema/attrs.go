package sema

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// Attributes is the attribute set of one declared name, or of one
// parameter or returns descriptor (PHASE-121's A.5): a field for each
// group of Table 7-3's attributes, filled in from the words written, in any
// order and with any abbreviation. Two words for one field are a
// repetition (FIXED FIXED, reported ATTRTWICE) or a conflict (FIXED FLOAT,
// ATTRCONFLICT); either marks the set Broken. A field no word filled is
// its zero value: nothing here applies a default. Completing the set
// (Table 8-1) and the conflicts between fields (VARYING without CHARACTER,
// EXTERNAL with AUTOMATIC) come after the merge.
//
// The set is a struct rather than a list of words so that later passes
// ask a question of one field ("what storage class?") rather than search
// the words for each spelling of it.
type Attributes struct {
	// Pos is where the declared name (or the descriptor) stands.
	Pos source.Pos

	// Level is a structure level number, 0 if none; Dims the array bounds,
	// nil if none (10.1.1, 10.2.1).
	Level int
	Dims  []*ast.Bound

	// Data is the data type. For an arithmetic one, Scale and Base are
	// FIXED or FLOAT and BINARY or DECIMAL as written (either may be
	// missing), and Precision the (p) or (p,q) after any of the four words,
	// nil if none was written.
	Data      DataType
	Scale     Scale
	Base      Base
	Precision []ast.Expr

	// Complex is IBM's COMPLEX (CPLX), the mode of an arithmetic type
	// (a govax extension); REAL, the default, leaves it clear.
	Complex bool

	// Extent is CHARACTER's or BIT's length, or AREA's size, nil if not
	// written. It may be *, or an expression with REFER (ast.Refer).
	Extent ast.Expr

	// Varying is VARYING (CHARACTER's), Aligned ALIGNED (BIT's).
	Varying, Aligned bool

	// Picture is PICTURE's picture, the string's value, and PicturePos
	// where the string stands.
	Picture    string
	PicturePos source.Pos

	// Area is OFFSET's area reference, nil if none.
	Area ast.Expr

	// Params are ENTRY's parameter descriptors, nil if ENTRY has no list
	// (or there is no ENTRY), empty for ENTRY(); Returns RETURNS'
	// descriptor; Options OPTIONS' list, as OPTIONS(VARIABLE).
	Params  []*Attributes
	Returns *Attributes
	Options []*ast.Option

	// A file's description attributes (Table 16-1) and ENVIRONMENT's
	// options.
	Direction    Direction
	Transmission Transmission
	Access       Access
	Print, Keyed bool
	Environment  []*ast.Option

	// Storage is the storage class written. Locator is BASED's pointer
	// reference, DefinedOn DEFINED's base reference, and Position
	// POSITION's expression; each nil if not written.
	Storage   Storage
	Locator   ast.Expr
	DefinedOn ast.Expr
	Position  ast.Expr

	// Scope is INTERNAL or EXTERNAL; Global GLOBALDEF or GLOBALREF, with
	// GLOBALDEF's program section name in Psect ("" if none was given).
	Scope  Scope
	Global Global
	Psect  string

	// The attributes that stand alone.
	ReadOnly, Value, Variable, Builtin, Union bool

	// Initial is INITIAL's items, nil if there is no INITIAL; Like LIKE's
	// reference.
	Initial []*ast.InitItem
	Like    ast.Expr

	// Broken is set when a word of the set was reported: the set says
	// less than was written, and nothing should be built on it.
	Broken bool

	// Structure is set, before completion, on a major or minor
	// structure's set: it has members, so no data type (10.2.1).
	Structure bool

	// Completed is set on a set complete() filled in (complete.go): every
	// default applied, so a later pass reads its answer from a field.
	// Digits and Factor are an arithmetic type's precision and scale
	// factor; Length a CHARACTER or BIT string's constant length,
	// StarExtent set for *, RunTimeExtent for an expression the program
	// computes (Extent is then that expression). Defaulted is set when the
	// set had no data type and is 11.1.1's FIXED BINARY(31).
	Completed                 bool
	Digits, Factor            int
	Length                    int
	StarExtent, RunTimeExtent bool
	Defaulted                 bool

	// Bounds are a completed set's dimensions (arrays.go), nil for a
	// scalar: each dimension's bounds with the lower one filled in, or *.
	// RunTimeBounds is set when a bound is an expression the program
	// computes (Phase 125's).
	Bounds        []Bound
	RunTimeBounds bool

	// words is the word that filled each field, for messages naming it.
	words map[field]*ast.Attr

	// given is every word merged, in the order written.
	given []*ast.Attr
}

// DataType is an attribute set's data type (A.5).
type DataType int

// The data types (8 and 9.5.1; ANY is a parameter descriptor's, 13.1.8.1).
const (
	NoData DataType = iota
	ArithmeticData
	PictureData
	CharacterData
	BitData
	PointerData
	OffsetData
	AreaData
	LabelData
	EntryData
	FileData
	AnyData

	// ConditionData is IBM's CONDITION, a programmer-named condition (a
	// govax extension, conditions.go).
	ConditionData
)

// Scale is FIXED or FLOAT.
type Scale int

// The scales.
const (
	NoScale Scale = iota
	FixedScale
	FloatScale
)

// Base is BINARY or DECIMAL.
type Base int

// The bases.
const (
	NoBase Base = iota
	BinaryBase
	DecimalBase
)

// Storage is a storage class (9): one written as an attribute, or, in a
// completed set, a parameter's (its argument's storage) or a constant's
// (an entry or file constant, which has no storage of its own to speak
// of). Neither of the last two is a word.
type Storage int

// The storage classes.
const (
	NoStorage Storage = iota
	AutomaticStorage
	StaticStorage
	BasedStorage
	ControlledStorage
	DefinedStorage
	ParameterStorage
	ConstantStorage
)

// Scope is INTERNAL or EXTERNAL (9.3, 9.4).
type Scope int

// The scopes.
const (
	NoScope Scope = iota
	InternalScope
	ExternalScope
)

// Global is GLOBALDEF or GLOBALREF (the User's Guide's 18.1.2).
type Global int

// The global kinds.
const (
	NoGlobal Global = iota
	GlobalDef
	GlobalRef
)

// Direction is a file's INPUT, OUTPUT, or UPDATE; Transmission its STREAM
// or RECORD; Access its SEQUENTIAL or DIRECT (Table 16-1).
type (
	Direction    int
	Transmission int
	Access       int
)

// The file description values.
const (
	NoDirection Direction = iota
	InputFile
	OutputFile
	UpdateFile
)

// The transmissions.
const (
	NoTransmission Transmission = iota
	StreamFile
	RecordFile
)

// The accesses.
const (
	NoAccess Access = iota
	SequentialFile
	DirectFile
)

// field is one place in an Attributes a word fills. The four arithmetic
// words share fieldData with each other (FIXED BINARY is one data type),
// and each has its own field besides (FIXED FLOAT is a conflict in
// fieldScale).
type field int

// The fields.
const (
	fieldData field = iota
	fieldScale
	fieldBase
	fieldPrecision
	fieldMode
	fieldVarying
	fieldAligned
	fieldReturns
	fieldOptions
	fieldDirection
	fieldTransmission
	fieldAccess
	fieldPrint
	fieldKeyed
	fieldEnvironment
	fieldStorage
	fieldPosition
	fieldScope
	fieldGlobal
	fieldReadOnly
	fieldValue
	fieldVariable
	fieldBuiltin
	fieldUnion
	fieldInitial
	fieldLike
	fieldDimension
)

// twiceName is how ATTRTWICE names a field filled twice when the words
// differ in spelling only or the field has no word: "a precision" for
// FIXED(15) BINARY(31). Any other field is named by its word.
var twiceName = map[field]string{
	fieldPrecision: "a precision",
	fieldDimension: "a dimension",
}

// form is what may follow an attribute's keyword.
type form int

// The forms.
const (
	bare          form = iota // nothing
	optional1                 // [(e)]: CHARACTER's length, BASED's pointer
	required1                 // (e): POSITION's expression
	precision                 // [(p[,q])]
	entryList                 // [(descriptor, ...)]
	returnsOne                // (descriptor)
	optionList                // (option, ...)
	initialList               // (item, ...): the parser insists on it
	pictureString             // 'picture'
	likeName                  // reference
	definedRef                // reference or (reference)
	psectName                 // [(name)]
)

// formText is what an ATTRFORM message says of each form.
var formText = map[form]string{
	bare:          "takes nothing after it",
	optional1:     "takes at most one value, in parentheses",
	required1:     "must be followed by one value in parentheses",
	precision:     "takes a precision, and perhaps a scale factor, in parentheses",
	returnsOne:    "must be followed by one descriptor in parentheses",
	optionList:    "must be followed by a list of options in parentheses",
	pictureString: "must be followed by its picture, a string constant",
	likeName:      "must be followed by the name of a structure",
	definedRef:    "must be followed by a reference to the variable it is defined on",
	psectName:     "takes at most the name of a program section, in parentheses",
}

// word is one row of the attribute table: an attribute's keyword as
// Table 7-3 spells it in full, the field it fills, what may follow it, the
// data type it gives (NoData for a word that gives none), and set, which
// records its value in the set.
type word struct {
	name  string
	field field
	form  form
	data  DataType
	set   func(s *Attributes, a *ast.Attr)
}

// attributeWords is every attribute of Table 7-3, by every spelling the
// table gives it (the 1983 manual, pages 88 to 90). The dimension, the
// length, the precision, and parameter aren't words: they are written in
// parentheses after a name or a word, or come from a name's place.
var attributeWords = map[string]*word{}

func init() {
	rows := []struct {
		names []string
		w     word
	}{
		// Arithmetic: each sets its own field and shares fieldData.
		{[]string{"FIXED"}, word{field: fieldScale, form: precision, data: ArithmeticData,
			set: func(s *Attributes, _ *ast.Attr) { s.Scale = FixedScale }}},
		{[]string{"FLOAT"}, word{field: fieldScale, form: precision, data: ArithmeticData,
			set: func(s *Attributes, _ *ast.Attr) { s.Scale = FloatScale }}},
		{[]string{"BINARY", "BIN"}, word{field: fieldBase, form: precision, data: ArithmeticData,
			set: func(s *Attributes, _ *ast.Attr) { s.Base = BinaryBase }}},
		{[]string{"DECIMAL", "DEC"}, word{field: fieldBase, form: precision, data: ArithmeticData,
			set: func(s *Attributes, _ *ast.Attr) { s.Base = DecimalBase }}},

		// IBM's mode attributes, a govax extension (PHASE-136's A.2):
		// COMPLEX makes an arithmetic type complex, REAL is the default.
		{[]string{"COMPLEX", "CPLX"}, word{field: fieldMode, form: bare, data: ArithmeticData,
			set: func(s *Attributes, _ *ast.Attr) { s.Complex = true }}},
		{[]string{"REAL"}, word{field: fieldMode, form: bare, data: ArithmeticData,
			set: func(s *Attributes, _ *ast.Attr) { s.Complex = false }}},

		// The other data types.
		{[]string{"PICTURE", "PIC"}, word{field: fieldData, form: pictureString, data: PictureData,
			set: func(s *Attributes, a *ast.Attr) {
				s.Picture, s.PicturePos = a.Then.(*ast.String).Token.Value, a.Then.Position()
			}}},
		{[]string{"CHARACTER", "CHAR"}, word{field: fieldData, form: optional1, data: CharacterData,
			set: func(s *Attributes, a *ast.Attr) { s.Extent = firstArg(a) }}},
		{[]string{"BIT"}, word{field: fieldData, form: optional1, data: BitData,
			set: func(s *Attributes, a *ast.Attr) { s.Extent = firstArg(a) }}},
		{[]string{"POINTER", "PTR"}, word{field: fieldData, form: bare, data: PointerData}},
		{[]string{"OFFSET"}, word{field: fieldData, form: optional1, data: OffsetData,
			set: func(s *Attributes, a *ast.Attr) { s.Area = firstArg(a) }}},
		{[]string{"AREA"}, word{field: fieldData, form: optional1, data: AreaData,
			set: func(s *Attributes, a *ast.Attr) { s.Extent = firstArg(a) }}},
		{[]string{"LABEL"}, word{field: fieldData, form: bare, data: LabelData}},
		{[]string{"ENTRY"}, word{field: fieldData, form: entryList, data: EntryData}}, // descriptors: merger.entry
		{[]string{"FILE"}, word{field: fieldData, form: bare, data: FileData}},
		{[]string{"CONDITION", "COND"}, word{field: fieldData, form: bare, data: ConditionData}},
		{[]string{"ANY"}, word{field: fieldData, form: bare, data: AnyData}},

		// What goes with a data type.
		{[]string{"VARYING", "VAR"}, word{field: fieldVarying, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Varying = true }}},
		{[]string{"ALIGNED"}, word{field: fieldAligned, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Aligned = true }}},

		// IBM's names for VAX-11 PL/I's defaults, a govax extension:
		// UNALIGNED (any computational data; only a bit string's
		// alignment differs) and NONVARYING (a string of fixed length).
		{[]string{"UNALIGNED", "UNAL"}, word{field: fieldAligned, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Aligned = false }}},
		{[]string{"NONVARYING", "NONVAR"}, word{field: fieldVarying, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Varying = false }}},
		{[]string{"RETURNS"}, word{field: fieldReturns, form: returnsOne}}, // merger.returns
		{[]string{"OPTIONS"}, word{field: fieldOptions, form: optionList,
			set: func(s *Attributes, a *ast.Attr) { s.Options = a.Options }}},

		// A file's description (Table 16-1).
		{[]string{"INPUT"}, word{field: fieldDirection, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Direction = InputFile }}},
		{[]string{"OUTPUT"}, word{field: fieldDirection, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Direction = OutputFile }}},
		{[]string{"UPDATE"}, word{field: fieldDirection, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Direction = UpdateFile }}},
		{[]string{"STREAM"}, word{field: fieldTransmission, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Transmission = StreamFile }}},
		{[]string{"RECORD"}, word{field: fieldTransmission, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Transmission = RecordFile }}},
		{[]string{"SEQUENTIAL", "SEQ"}, word{field: fieldAccess, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Access = SequentialFile }}},
		{[]string{"DIRECT"}, word{field: fieldAccess, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Access = DirectFile }}},
		{[]string{"PRINT"}, word{field: fieldPrint, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Print = true }}},
		{[]string{"KEYED"}, word{field: fieldKeyed, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Keyed = true }}},
		{[]string{"ENVIRONMENT", "ENV"}, word{field: fieldEnvironment, form: optionList,
			set: func(s *Attributes, a *ast.Attr) { s.Environment = a.Options }}},

		// Storage classes (9).
		{[]string{"AUTOMATIC", "AUTO"}, word{field: fieldStorage, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Storage = AutomaticStorage }}},
		{[]string{"STATIC"}, word{field: fieldStorage, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Storage = StaticStorage }}},
		{[]string{"BASED"}, word{field: fieldStorage, form: optional1,
			set: func(s *Attributes, a *ast.Attr) { s.Storage, s.Locator = BasedStorage, firstArg(a) }}},
		{[]string{"CONTROLLED", "CTL"}, word{field: fieldStorage, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Storage = ControlledStorage }}},
		{[]string{"DEFINED", "DEF"}, word{field: fieldStorage, form: definedRef,
			set: func(s *Attributes, a *ast.Attr) { s.Storage, s.DefinedOn = DefinedStorage, thenOrArg(a) }}},
		{[]string{"POSITION", "POS"}, word{field: fieldPosition, form: required1,
			set: func(s *Attributes, a *ast.Attr) { s.Position = firstArg(a) }}},

		// Scope (9.3, 9.4; the User's Guide's 18.1.2).
		{[]string{"INTERNAL", "INT"}, word{field: fieldScope, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Scope = InternalScope }}},
		{[]string{"EXTERNAL", "EXT"}, word{field: fieldScope, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Scope = ExternalScope }}},
		{[]string{"GLOBALDEF"}, word{field: fieldGlobal, form: psectName,
			set: func(s *Attributes, a *ast.Attr) {
				s.Global = GlobalDef

				if n, ok := firstArg(a).(*ast.Name); ok {
					s.Psect = n.Name
				}
			}}},
		{[]string{"GLOBALREF"}, word{field: fieldGlobal, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Global = GlobalRef }}},

		// The rest.
		{[]string{"READONLY"}, word{field: fieldReadOnly, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.ReadOnly = true }}},
		{[]string{"VALUE"}, word{field: fieldValue, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Value = true }}},
		{[]string{"VARIABLE"}, word{field: fieldVariable, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Variable = true }}},
		{[]string{"BUILTIN"}, word{field: fieldBuiltin, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Builtin = true }}},
		{[]string{"UNION"}, word{field: fieldUnion, form: bare,
			set: func(s *Attributes, _ *ast.Attr) { s.Union = true }}},
		{[]string{"INITIAL", "INIT"}, word{field: fieldInitial, form: initialList,
			set: func(s *Attributes, a *ast.Attr) { s.Initial = a.Initial }}},
		{[]string{"LIKE"}, word{field: fieldLike, form: likeName,
			set: func(s *Attributes, a *ast.Attr) { s.Like = a.Then }}},
	}

	for _, row := range rows {
		w := row.w
		w.name = row.names[0]

		for _, name := range row.names {
			attributeWords[name] = &w
		}
	}
}

// firstArg is an attribute's one expression in parentheses, or nil if it
// had none.
func firstArg(a *ast.Attr) ast.Expr {
	if len(a.Args) == 0 {
		return nil
	}

	return a.Args[0]
}

// thenOrArg is DEFINED's reference, written after it or in parentheses.
func thenOrArg(a *ast.Attr) ast.Expr {
	if a.Then != nil {
		return a.Then
	}

	return firstArg(a)
}

// canonical is an attribute word's full spelling: CHARACTER for CHAR. A
// name that is no attribute is itself.
func canonical(name string) string {
	if w := attributeWords[name]; w != nil {
		return w.name
	}

	return name
}

// fits reports whether what follows an attribute's keyword is its word's
// form.
func fits(f form, a *ast.Attr) bool {
	noList := a.Initial == nil && a.Descriptors == nil && a.Options == nil

	switch f {
	case bare:
		return !a.Parens && a.Then == nil
	case optional1, psectName:
		if f == psectName && len(a.Args) == 1 {
			if _, ok := a.Args[0].(*ast.Name); !ok {
				return false
			}
		}

		return noList && a.Then == nil && (!a.Parens || len(a.Args) == 1)
	case required1:
		return noList && a.Then == nil && a.Parens && len(a.Args) == 1
	case precision:
		return noList && a.Then == nil && (!a.Parens || len(a.Args) == 1 || len(a.Args) == 2)
	case entryList:
		return a.Then == nil && (!a.Parens || a.Descriptors != nil)
	case returnsOne:
		return a.Then == nil && len(a.Descriptors) == 1
	case optionList:
		return a.Then == nil && a.Options != nil
	case initialList:
		return a.Initial != nil
	case pictureString:
		_, ok := a.Then.(*ast.String)

		return !a.Parens && ok
	case likeName:
		return !a.Parens && a.Then != nil
	case definedRef:
		return (a.Then != nil && !a.Parens) || (a.Then == nil && noList && len(a.Args) == 1)
	}

	return false
}

// merger builds one attribute set from its words, reporting through the
// analyzer. who is how messages name what is declared: the name, or "a
// parameter descriptor".
type merger struct {
	a   *analyzer
	who string
	set *Attributes
}

// mergeAttributes makes the attribute set of a declared name (or a
// descriptor), who, at pos, from its level, its dimensions (each list in
// the order applied: a name's own, then each factored list's around it),
// and its words in the order they apply (11.1.3: a name's own, then the
// factored lists' outward). Each word fills its field; a field filled
// twice is reported at the second word, and the set marked Broken.
func (a *analyzer) mergeAttributes(who string, pos source.Pos, level int, dims []dimsAt, attrs []*ast.Attr) *Attributes {
	m := &merger{a: a, who: who, set: &Attributes{Pos: pos, Level: level, words: map[field]*ast.Attr{}}}

	for _, d := range dims {
		if m.claim(fieldDimension, &ast.Attr{Name: "dimension", Pos: d.pos}, "dimension") {
			m.set.Dims = d.bounds
		}
	}

	for _, attr := range attrs {
		m.word(attr)
	}

	return m.set
}

// dimsAt is one list of array bounds and where it stands.
type dimsAt struct {
	pos    source.Pos
	bounds []*ast.Bound
}

// word merges one attribute word into the set.
func (m *merger) word(attr *ast.Attr) {
	w := attributeWords[attr.Name]
	if w == nil {
		m.a.report("NOTATTR", attr.Pos, attr.Name)
		m.set.Broken = true

		return
	}

	if !fits(w.form, attr) {
		m.a.report("ATTRFORM", attr.Pos, w.name, formText[w.form])
		m.set.Broken = true

		return
	}

	if w.data != NoData && !m.claimData(w, attr) {
		return
	}

	if w.field != fieldData && !m.claim(w.field, attr, w.name) {
		return
	}

	// A second precision is reported, but the word still fills its own
	// field: FIXED(15) BINARY(31) is FIXED BINARY, given a precision twice.
	if w.form == precision && attr.Parens && m.claim(fieldPrecision, attr, w.name) {
		m.set.Precision = attr.Args
	}

	m.set.given = append(m.set.given, attr)

	switch w.form {
	case entryList:
		if attr.Descriptors != nil {
			m.set.Params = make([]*Attributes, len(attr.Descriptors))

			for i, d := range attr.Descriptors {
				m.set.Params[i] = m.a.descriptor("a parameter descriptor", d)
			}
		}
	case returnsOne:
		m.set.Returns = m.a.descriptor("the returns descriptor", attr.Descriptors[0])
	}

	if w.set != nil {
		w.set(m.set, attr)
	}
}

// claimData fills the set's data type with a word's. The arithmetic words
// may share it with each other (FIXED BINARY); any other second data type
// is a conflict, or a repetition if the word is the same.
func (m *merger) claimData(w *word, attr *ast.Attr) bool {
	old := m.set.words[fieldData]
	if old != nil && w.data == ArithmeticData && m.set.Data == ArithmeticData {
		return true
	}

	if !m.claim(fieldData, attr, w.name) {
		return false
	}

	m.set.Data = w.data

	return true
}

// claim fills a field with a word, named name; if the field is already
// filled it reports the second word, as a repetition or a conflict, and
// returns false.
func (m *merger) claim(f field, attr *ast.Attr, name string) bool {
	old := m.set.words[f]
	if old == nil {
		m.set.words[f] = attr

		return true
	}

	m.set.Broken = true

	switch first := canonical(old.Name); {
	case twiceName[f] != "":
		m.a.report("ATTRTWICE", attr.Pos, m.who, twiceName[f])
	case first == name:
		m.a.report("ATTRTWICE", attr.Pos, m.who, name)
	default:
		m.a.report("ATTRCONFLICT", attr.Pos, m.who, first, name)
	}

	return false
}

// descriptor makes a parameter or returns descriptor's attribute set
// (13.1.8.1), merged as a declaration's is.
func (a *analyzer) descriptor(who string, d *ast.Descriptor) *Attributes {
	var dims []dimsAt
	if d.Dims != nil {
		dims = []dimsAt{{d.Pos, d.Dims}}
	}

	return a.mergeAttributes(who, d.Pos, d.Level, dims, d.Attrs)
}

// word returns the word that filled a field, nil if none did.
func (s *Attributes) word(f field) *ast.Attr {
	return s.words[f]
}

// String is the set as PL/I would write it, in one order whatever order
// the words came in, each word in its full spelling: FIXED BINARY(15)
// STATIC EXTERNAL INITIAL(3). A set as merged shows nothing that wasn't
// written; a completed one shows every default too, a precision as (p,q)
// for FIXED (FIXED BINARY(31,0) AUTOMATIC INTERNAL). The golden tests
// compare sets by it.
func (s *Attributes) String() string {
	var parts []string

	add := func(text string) { parts = append(parts, text) }

	if s.Level > 0 {
		add(fmt.Sprint(s.Level))
	}

	switch {
	case s.Completed && s.Bounds != nil:
		add(boundsText(s.Bounds))
	case s.Dims != nil:
		add(ast.BoundsText(s.Dims))
	}

	for _, part := range s.dataText() {
		add(part)
	}

	if s.Varying {
		add("VARYING")
	}

	if s.Aligned {
		add("ALIGNED")
	}

	if s.Returns != nil {
		add("RETURNS(" + s.Returns.String() + ")")
	}

	if s.Options != nil {
		add("OPTIONS(" + ast.OptionsText(s.Options) + ")")
	}

	for _, part := range s.fileText() {
		add(part)
	}

	for _, part := range s.storageText() {
		add(part)
	}

	flags := []struct {
		on   bool
		text string
	}{
		{s.ReadOnly, "READONLY"}, {s.Value, "VALUE"}, {s.Variable, "VARIABLE"},
		{s.Builtin, "BUILTIN"}, {s.Union, "UNION"},
	}

	for _, f := range flags {
		if f.on {
			add(f.text)
		}
	}

	if s.Like != nil {
		add("LIKE " + ast.Expression(s.Like))
	}

	if s.Initial != nil {
		add("INITIAL(" + ast.InitialText(s.Initial) + ")")
	}

	if s.Broken {
		add("(broken)")
	}

	return strings.Join(parts, " ")
}

// dataText is the data type's words.
func (s *Attributes) dataText() []string {
	var parts []string

	extent := func(name string, e ast.Expr) string {
		switch {
		case s.Completed && s.StarExtent:
			return name + "(*)"
		case s.Completed && !s.RunTimeExtent && (s.Data == CharacterData || s.Data == BitData):
			return fmt.Sprintf("%s(%d)", name, s.Length)
		case e == nil:
			return name
		}

		return name + "(" + ast.Expression(e) + ")"
	}

	switch s.Data {
	case ArithmeticData:
		names := map[Scale]string{FixedScale: "FIXED", FloatScale: "FLOAT"}
		bases := map[Base]string{BinaryBase: "BINARY", DecimalBase: "DECIMAL"}

		if s.Complex {
			parts = append(parts, "COMPLEX")
		}

		for _, name := range []string{names[s.Scale], bases[s.Base]} {
			if name != "" {
				parts = append(parts, name)
			}
		}

		switch {
		case s.Completed && s.Scale == FixedScale:
			parts[len(parts)-1] += fmt.Sprintf("(%d,%d)", s.Digits, s.Factor)
		case s.Completed:
			parts[len(parts)-1] += fmt.Sprintf("(%d)", s.Digits)
		case s.Precision != nil:
			args := make([]string, len(s.Precision))
			for i, e := range s.Precision {
				args[i] = ast.Expression(e)
			}

			parts[len(parts)-1] += "(" + strings.Join(args, ",") + ")"
		}

	case PictureData:
		parts = append(parts, "PICTURE '"+s.Picture+"'")
	case CharacterData:
		parts = append(parts, extent("CHARACTER", s.Extent))
	case BitData:
		parts = append(parts, extent("BIT", s.Extent))
	case PointerData:
		parts = append(parts, "POINTER")
	case OffsetData:
		parts = append(parts, extent("OFFSET", s.Area))
	case AreaData:
		parts = append(parts, extent("AREA", s.Extent))
	case LabelData:
		parts = append(parts, "LABEL")
	case FileData:
		parts = append(parts, "FILE")
	case ConditionData:
		parts = append(parts, "CONDITION")
	case AnyData:
		parts = append(parts, "ANY")
	case EntryData:
		text := "ENTRY"

		if s.Params != nil {
			params := make([]string, len(s.Params))
			for i, p := range s.Params {
				params[i] = p.String()
			}

			text += "(" + strings.Join(params, ", ") + ")"
		}

		parts = append(parts, text)
	}

	return parts
}

// fileText is a file's description words.
func (s *Attributes) fileText() []string {
	var parts []string

	directions := map[Direction]string{InputFile: "INPUT", OutputFile: "OUTPUT", UpdateFile: "UPDATE"}
	transmissions := map[Transmission]string{StreamFile: "STREAM", RecordFile: "RECORD"}
	accesses := map[Access]string{SequentialFile: "SEQUENTIAL", DirectFile: "DIRECT"}

	for _, text := range []string{directions[s.Direction], transmissions[s.Transmission], accesses[s.Access]} {
		if text != "" {
			parts = append(parts, text)
		}
	}

	if s.Print {
		parts = append(parts, "PRINT")
	}

	if s.Keyed {
		parts = append(parts, "KEYED")
	}

	if s.Environment != nil {
		parts = append(parts, "ENVIRONMENT("+ast.OptionsText(s.Environment)+")")
	}

	return parts
}

// storageText is the storage class's and scope's words.
func (s *Attributes) storageText() []string {
	var parts []string

	switch s.Storage {
	case AutomaticStorage:
		parts = append(parts, "AUTOMATIC")
	case StaticStorage:
		parts = append(parts, "STATIC")
	case BasedStorage:
		if s.Locator != nil {
			parts = append(parts, "BASED("+ast.Expression(s.Locator)+")")
		} else {
			parts = append(parts, "BASED")
		}
	case ControlledStorage:
		parts = append(parts, "CONTROLLED")
	case DefinedStorage:
		parts = append(parts, "DEFINED("+ast.Expression(s.DefinedOn)+")")
	}

	if s.Position != nil {
		parts = append(parts, "POSITION("+ast.Expression(s.Position)+")")
	}

	switch s.Scope {
	case InternalScope:
		parts = append(parts, "INTERNAL")
	case ExternalScope:
		parts = append(parts, "EXTERNAL")
	}

	switch s.Global {
	case GlobalDef:
		if s.Psect != "" {
			parts = append(parts, "GLOBALDEF("+s.Psect+")")
		} else {
			parts = append(parts, "GLOBALDEF")
		}
	case GlobalRef:
		parts = append(parts, "GLOBALREF")
	}

	return parts
}
