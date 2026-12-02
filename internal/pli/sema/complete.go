package sema

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// Completing attribute sets (PHASE-121's A.5).
//
// A merged set (attrs.go) holds what was written. Completing it does two
// things, in order:
//
//  1. The conflicts between fields (attrRules): a word that can't stand
//     with another (EXTERNAL BASED), a word that needs another (VARYING
//     without CHARACTER), a word a parameter or a descriptor can't have. A
//     set with a conflict is Broken and is not completed: what it should
//     have meant is anyone's guess.
//  2. The defaults (complete), Table 8-1 and the rules beside it, so that
//     every field a later pass asks about has its answer: the data type,
//     the precision and scale factor, the string's length, the storage
//     class, and the scope. Later passes never apply a default themselves.
//
// Then a few rules that need the completed set (READONLY with STATIC, a
// STATIC string's constant length) are checked.

// place is where an attribute set stands, which decides the defaults and
// what the set may hold: a name declared in a procedure or begin block, one
// declared outside every procedure (11.1.4), a parameter (13.1.8.1), or a
// parameter or returns descriptor (13.1.7, 13.1.8.1).
type place int

// The places.
const (
	inBlock place = iota
	outsideProcedures
	asParameter
	asDescriptor
	asReturns
)

// isDescriptor reports whether a place is a descriptor's.
func (p place) isDescriptor() bool { return p == asDescriptor || p == asReturns }

// ruleKind is what an attribute rule says of its word.
type ruleKind int

// The kinds of rule.
const (
	// conflicts: the word can't be given with any of the others.
	conflicts ruleKind = iota

	// needs: the word must be given with one of the others.
	needs
)

// attrRule is one row of the conflict table: a word, and the others it
// conflicts with or needs. A word is an attribute's full spelling, or one
// of the pseudo-words "parameter" (the set is a parameter's) and
// "descriptor" (the set is a parameter or returns descriptor's).
type attrRule struct {
	section string
	kind    ruleKind
	word    string
	others  []string

	// completed, on a needs rule, asks the completed set rather than the
	// words written: READONLY needs STATIC, which EXTERNAL implies.
	completed bool

	// notInDescriptor leaves descriptors out of the rule.
	notInDescriptor bool
}

// fileWords are a file's description attributes (Table 16-1).
var fileWords = []string{
	"INPUT", "OUTPUT", "UPDATE", "STREAM", "RECORD", "SEQUENTIAL", "DIRECT", "PRINT", "KEYED", "ENVIRONMENT",
}

func init() {
	for _, word := range fileWords {
		attrRules = append(attrRules, attrRule{section: "16.1", kind: needs, word: word, others: []string{"FILE"}})
	}
}

// attrRules are the conflicts between attributes the 1983 manual states,
// each row citing its section. Two words for one field (FIXED FLOAT, STATIC
// AUTOMATIC, INPUT OUTPUT) are the merge's (attrs.go) and aren't here.
// Structures' rules (a data type on a structure name, a member's storage
// class, INITIAL on a structure) are structures.go's.
var attrRules = []attrRule{
	// The data types' companions (8.3, 8.4, 13.1.7, Table 7-3).
	{section: "8.3", kind: needs, word: "VARYING", others: []string{"CHARACTER"}},
	{section: "8.4", kind: needs, word: "ALIGNED", others: []string{"BIT"}},
	{section: "IBM's", kind: needs, word: "NONVARYING", others: []string{"CHARACTER", "BIT"}},
	{section: "13.1.7", kind: needs, word: "RETURNS", others: []string{"ENTRY"}},
	{section: "13.1.7", kind: needs, word: "OPTIONS", others: []string{"ENTRY"}},
	{section: "Table 7-3", kind: needs, word: "VARIABLE", others: []string{"ENTRY", "FILE", "LABEL"}},
	{section: "Table 7-3", kind: needs, word: "ANY", others: []string{"parameter", "descriptor"}},
	{section: "9.7", kind: needs, word: "POSITION", others: []string{"DEFINED"}},

	// External names (9.4; the User's Guide's 15.1.1, 15.2.2, and 18.1.2:
	// VALUE with GLOBALDEF from 15.2.2's example, TEMP GLOBALDEF FIXED
	// VALUE INITIAL(10), the page stating the rule being lost).
	{section: "9.4", kind: conflicts, word: "EXTERNAL", others: []string{"AUTOMATIC", "BASED", "CONTROLLED", "DEFINED"}},
	{section: "18.1.2", kind: conflicts, word: "INTERNAL", others: []string{"GLOBALDEF", "GLOBALREF"}},
	{section: "15.1.1", kind: conflicts, word: "GLOBALREF", others: []string{"INITIAL"}},
	{section: "15.2.2", kind: needs, word: "VALUE", others: []string{"GLOBALREF", "GLOBALDEF"}, notInDescriptor: true},
	{section: "Table 7-3", kind: needs, word: "READONLY", others: []string{"STATIC"}, completed: true},

	// BASED, CONTROLLED, and DEFINED variables (9.5.2, 9.6, 9.7).
	{section: "9.5.2", kind: conflicts, word: "BASED",
		others: []string{"EXTERNAL", "GLOBALDEF", "GLOBALREF", "INITIAL", "READONLY", "VALUE"}},
	{section: "9.6", kind: conflicts, word: "CONTROLLED",
		others: []string{"EXTERNAL", "GLOBALDEF", "GLOBALREF", "INITIAL", "READONLY", "VALUE"}},
	{section: "9.7", kind: conflicts, word: "DEFINED",
		others: []string{"EXTERNAL", "GLOBALDEF", "GLOBALREF", "INITIAL", "READONLY", "VALUE"}},

	// INITIAL (11.1.5).
	{section: "11.1.5", kind: conflicts, word: "INITIAL", others: []string{"ENTRY", "FILE", "LABEL"}},

	// Parameters (13.1.8.1) and descriptors (9.4, 13.1.8.1): a parameter's
	// storage is its argument's, and a descriptor describes only a type.
	{section: "13.1.8.1", kind: conflicts, word: "parameter",
		others: []string{"AUTOMATIC", "STATIC", "BASED", "CONTROLLED", "DEFINED", "EXTERNAL",
			"GLOBALDEF", "GLOBALREF", "INITIAL", "READONLY", "VALUE"}},
	{section: "13.1.8.1", kind: conflicts, word: "descriptor",
		others: []string{"AUTOMATIC", "STATIC", "BASED", "CONTROLLED", "DEFINED", "POSITION", "INTERNAL",
			"EXTERNAL", "GLOBALDEF", "GLOBALREF", "INITIAL", "READONLY", "BUILTIN"}},

	// Files (Table 16-2): PRINT is a stream output file's, and KEYED,
	// DIRECT, SEQUENTIAL, and UPDATE each imply RECORD. Each description
	// attribute needs FILE (16.1): those rows are made from fileWords.
	{section: "Table 16-2", kind: conflicts, word: "PRINT", others: []string{"RECORD", "INPUT", "UPDATE"}},
	{section: "Table 16-2", kind: conflicts, word: "STREAM", others: []string{"KEYED", "DIRECT", "SEQUENTIAL", "UPDATE"}},
}

// checkRules applies the conflict table to a set as written, reporting
// each conflict once, and marks the set Broken if any was found. who names
// the set in messages ("A", "the parameter P", "a parameter descriptor").
// Rules on the completed set are checkCompleted's.
func (a *analyzer) checkRules(who string, s *Attributes, where place) {
	reported := map[[2]string]bool{}

	for _, r := range attrRules {
		if r.completed || (r.notInDescriptor && where.isDescriptor()) {
			continue
		}

		pos, at, ok := s.has(r.word, where)
		if !ok {
			continue
		}

		switch r.kind {
		case needs:
			if !s.hasAny(r.others, where) {
				a.report("ATTRNEEDS", pos, who, r.word, orList(r.others))

				s.Broken = true
			}
		case conflicts:
			for _, other := range r.others {
				otherPos, otherAt, ok := s.has(other, where)
				if !ok {
					continue
				}

				key := [2]string{min(r.word, other), max(r.word, other)}
				if reported[key] {
					continue
				}

				reported[key] = true
				s.Broken = true

				a.reportConflict(who, r.word, pos, at, other, otherPos, otherAt)
			}
		}
	}
}

// reportConflict reports two words that can't stand together: ATTRNOTHERE
// when one is a pseudo-word (the parameter P can't be STATIC), else
// ATTRCONFLICT at the later word, naming the earlier first.
func (a *analyzer) reportConflict(who, word string, pos source.Pos, at int, other string, otherPos source.Pos, otherAt int) {
	switch {
	case at < 0:
		a.report("ATTRNOTHERE", otherPos, who, other)
	case otherAt < 0:
		a.report("ATTRNOTHERE", pos, who, word)
	case at < otherAt:
		a.report("ATTRCONFLICT", otherPos, who, word, other)
	default:
		a.report("ATTRCONFLICT", pos, who, other, word)
	}
}

// has reports whether a set has a word (or a pseudo-word), where the word
// stands, and its place among the words written (-1 for a pseudo-word).
func (s *Attributes) has(name string, where place) (source.Pos, int, bool) {
	switch name {
	case "parameter":
		return s.Pos, -1, where == asParameter
	case "descriptor":
		return s.Pos, -1, where.isDescriptor()
	}

	for i, attr := range s.given {
		if canonical(attr.Name) == name {
			return attr.Pos, i, true
		}
	}

	return source.Pos{}, 0, false
}

// hasAny reports whether a set has any of the words.
func (s *Attributes) hasAny(names []string, where place) bool {
	for _, name := range names {
		if _, _, ok := s.has(name, where); ok {
			return true
		}
	}

	return false
}

// orList is a list of words for a message: "ENTRY, FILE, or LABEL"; a
// pseudo-word reads as what it stands for.
func orList(names []string) string {
	words := make([]string, len(names))

	for i, name := range names {
		switch name {
		case "parameter":
			words[i] = "a parameter"
		case "descriptor":
			words[i] = "a descriptor"
		default:
			words[i] = name
		}
	}

	switch len(words) {
	case 1:
		return words[0]
	case 2:
		return words[0] + " or " + words[1]
	}

	return strings.Join(words[:len(words)-1], ", ") + ", or " + words[len(words)-1]
}

// complete checks a set's conflicts and returns its completed copy: the
// set as written with every default applied (Table 8-1 and the rules
// below). A set with a conflict, one already Broken, or one found wrong
// while completing it comes back as written, Broken. The set as written is
// left as it was.
//
// Table 8-1, the defaults for the data type, with 8.2.5's ranges:
//
//	written              completed               precision range
//	FIXED                FIXED BINARY(31,0)      1 to 31, -31 <= q <= p
//	BINARY               FIXED BINARY(31,0)
//	FLOAT                FLOAT BINARY(24)        1 to 113, no q
//	DECIMAL              FIXED DECIMAL(10,0)     1 to 31, 0 <= q <= p
//	FLOAT DECIMAL        FLOAT DECIMAL(7)        1 to 34, no q
//	BINARY(15)           FIXED BINARY(15,0)      (a precision with no scale
//	                                             word is FIXED's)
//	CHARACTER, BIT       length 1                0 to 32767
//	nothing              FIXED BINARY(31,0)      (11.1.1, with a warning)
//
// and, for a declared name (not a descriptor):
//
//   - storage: a parameter's is its argument's; ENTRY and FILE without
//     VARIABLE are constants; EXTERNAL, GLOBALDEF, and GLOBALREF imply
//     STATIC (9.2), as does a declaration outside every procedure (11.1.4);
//     anything else is AUTOMATIC (9.1);
//   - scope: INTERNAL, but EXTERNAL for entry and file constants (13.2.1.1,
//     16.1.1) and for GLOBALDEF and GLOBALREF (9.4);
//   - LABEL implies VARIABLE (14.6.2).
//
// A file's description attributes are completed at each opening, when the
// program runs (16.1.2.2): here they are only checked.
func (a *analyzer) complete(who string, s *Attributes, where place) *Attributes {
	c := *s

	a.checkRules(who, &c, where)

	if c.Broken {
		return &c
	}

	c.Completed = true

	a.completeData(who, &c, where)

	if !where.isDescriptor() {
		completeStorage(&c, where)
	}

	a.completeBounds(who, &c, where)

	a.checkCompleted(who, &c, where)

	// A set found wrong while it was completed comes back as written: a
	// half-completed set would show defaults for what was never meant.
	if c.Broken {
		b := *s
		b.Broken = true

		return &b
	}

	return &c
}

// completeData completes the data type and its precision or extent.
func (a *analyzer) completeData(who string, c *Attributes, where place) {
	switch c.Data {
	case NoData:
		// A structure's name, LIKE's copy, and BUILTIN have no data type of
		// their own; anything else is 11.1.1's default.
		if c.Builtin || c.Structure || c.Like != nil || c.Union || (c.Level > 0 && where.isDescriptor()) {
			return
		}

		c.Data, c.Scale, c.Base, c.Digits = ArithmeticData, FixedScale, BinaryBase, MaxBinary
		c.Defaulted = true
	case ArithmeticData:
		a.completeArithmetic(who, c)
	case CharacterData:
		a.completeExtent(who, c, "CHARACTER", where)
	case BitData:
		a.completeExtent(who, c, "BIT", where)
	case AreaData:
		a.completeArea(who, c, where)
	case LabelData:
		c.Variable = true
	case EntryData:
		a.completeEntry(c)
	}
}

// completeArithmetic completes an arithmetic data type: FIXED and BINARY
// if not written, the default precision if none was given, and the
// precision and scale factor checked against 8.2.5's ranges.
func (a *analyzer) completeArithmetic(who string, c *Attributes) {
	if c.Scale == NoScale {
		c.Scale = FixedScale
	}

	if c.Base == NoBase {
		c.Base = BinaryBase
	}

	limit, digits := MaxBinary, MaxBinary

	switch {
	case c.Scale == FloatScale && c.Base == BinaryBase:
		limit, digits = MaxFloatBinary, 24
	case c.Scale == FloatScale:
		limit, digits = MaxFloatDecimal, 7
	case c.Base == DecimalBase:
		limit, digits = MaxDecimal, 10
	}

	if c.Precision == nil {
		c.Digits = digits

		return
	}

	word := c.word(fieldPrecision)

	p, ok := integerConstant(c.Precision[0])
	if !ok || p < 1 || p > int64(limit) {
		a.reportUnlessBad(c.Precision[0], "BADPRECISION", word.Pos, who, limit)

		c.Broken = true

		return
	}

	c.Digits = int(p)

	// Without /G_FLOAT there is no H_floating (Table 8-3's note 2): a
	// larger precision is the largest D_floating holds, with a warning
	// (Phase 123's A.2; the User's Guide's FLTBPREC and FLTDPREC).
	if c.Scale == FloatScale && !a.gFloat {
		if most := floatLimit(c.Base == BinaryBase, false); c.Digits > most {
			a.report("FLOATPREC", word.Pos, who, c.Digits, most)

			c.Digits = most
		}
	}

	if len(c.Precision) < 2 {
		return
	}

	if c.Scale == FloatScale {
		a.report("FLOATSCALE", c.Precision[1].Position(), who)

		c.Broken = true

		return
	}

	low := int64(-MaxBinary)
	if c.Base == DecimalBase {
		low = 0
	}

	q, ok := integerConstant(c.Precision[1])
	if !ok || q < low || q > p {
		a.reportUnlessBad(c.Precision[1], "BADSCALE", c.Precision[1].Position(), who, low, p)

		c.Broken = true

		return
	}

	c.Factor = int(q)
}

// reportUnlessBad reports a message about a value unless the value is one
// the lexer or parser already reported.
func (a *analyzer) reportUnlessBad(e ast.Expr, ident string, pos source.Pos, args ...any) {
	if _, bad := e.(*ast.BadExpr); !bad {
		a.report(ident, pos, args...)
	}
}

// completeExtent completes a CHARACTER or BIT string's length: 1 if none
// was given (Table 8-1); a constant (an integer constant expression) from 0
// to 32767 (8.3, 8.4); * in a parameter or a descriptor only (8.3.2, 8.4.2);
// any other expression a run-time extent, allowed by storage class
// (checkCompleted).
func (a *analyzer) completeExtent(who string, c *Attributes, kind string, where place) {
	switch e := c.Extent.(type) {
	case nil:
		c.Length = 1
	case *ast.Star:
		if where != asParameter && !where.isDescriptor() {
			a.report("STAREXTENT", e.Pos, who)

			c.Broken = true

			return
		}

		c.StarExtent = true
	case *ast.BadExpr:
		c.Broken = true
	case *ast.Refer:
		c.RunTimeExtent = true
	default:
		n, ok := integerConstant(e)
		if !ok {
			c.RunTimeExtent = true

			return
		}

		if n < 0 || n > MaxLength {
			a.report("BADLENGTH", c.word(fieldData).Pos, kind, who, MaxLength)

			c.Broken = true

			return
		}

		c.Length = int(n)
	}
}

// completeEntry completes an ENTRY's parameter and returns descriptors,
// each as a set of its own (13.1.7, 13.1.8.1).
func (a *analyzer) completeEntry(c *Attributes) {
	if c.Params != nil {
		params := make([]*Attributes, len(c.Params))

		for i, p := range c.Params {
			params[i] = a.complete("a parameter descriptor", p, asDescriptor)
			if params[i].Broken {
				c.Broken = true
			}
		}

		c.Params = params
	}

	if c.Returns != nil {
		r := c.Returns

		switch {
		case r.Dims != nil:
			a.report("ATTRNOTHERE", r.Pos, "the returns descriptor", "an array")
			r.Broken = true
		case r.Level > 0:
			a.report("ATTRNOTHERE", r.Pos, "the returns descriptor", "a structure")
			r.Broken = true
		case r.Data == AreaData:
			a.report("ATTRNOTHERE", r.word(fieldData).Pos, "the returns descriptor", "AREA")
			r.Broken = true
		}

		c.Returns = a.complete("the returns descriptor", r, asReturns)
		if c.Returns.Broken {
			c.Broken = true
		}
	}
}

// completeStorage completes a declared name's storage class and scope.
func completeStorage(c *Attributes, where place) {
	constant := (c.Data == EntryData || c.Data == FileData || c.Data == ConditionData) && !c.Variable

	switch {
	case where == asParameter:
		c.Storage = ParameterStorage
	case c.Storage != NoStorage:
	case constant:
		c.Storage = ConstantStorage
	case c.Scope == ExternalScope || c.Global != NoGlobal || where == outsideProcedures:
		c.Storage = StaticStorage
	default:
		c.Storage = AutomaticStorage
	}

	if c.Scope == NoScope {
		c.Scope = InternalScope

		if c.Global != NoGlobal || (constant && where != asParameter) {
			c.Scope = ExternalScope
		}
	}
}

// checkCompleted checks the rules that need a completed set: READONLY
// with STATIC (the table's completed rows), and a string's length, which
// must be a constant for a STATIC variable (9.2) and a constant or * for a
// parameter or a descriptor (13.1.8.1).
func (a *analyzer) checkCompleted(who string, c *Attributes, where place) {
	for _, r := range attrRules {
		if !r.completed {
			continue
		}

		pos, _, ok := c.has(r.word, where)
		if ok && !c.completedHasAny(r.others) {
			a.report("ATTRNEEDS", pos, who, r.word, orList(r.others))

			c.Broken = true
		}
	}

	if !c.RunTimeExtent {
		return
	}

	switch {
	case where == asParameter:
		a.report("EXTENTCONST", c.Extent.Position(), who, "a constant or *", "a parameter")
	case where.isDescriptor():
		a.report("EXTENTCONST", c.Extent.Position(), who, "a constant or *", "a descriptor")
	case c.Storage == StaticStorage:
		a.report("EXTENTCONST", c.Extent.Position(), who, "a constant", "STATIC")
	default:
		return
	}

	c.Broken = true
}

// completedHasAny reports whether a completed set has any of the storage
// classes named.
func (c *Attributes) completedHasAny(names []string) bool {
	classes := map[string]Storage{
		"AUTOMATIC": AutomaticStorage, "STATIC": StaticStorage, "BASED": BasedStorage,
		"CONTROLLED": ControlledStorage, "DEFINED": DefinedStorage,
	}

	for _, name := range names {
		if class, ok := classes[name]; ok && c.Storage == class {
			return true
		}
	}

	return false
}

// integerConstant is the value of an integer constant expression: an
// integer constant, perhaps signed, or such constants joined by +, -, and *
// (10.1.1's restricted integer expression, but for DIVIDE). ok is false for
// anything else, or a value past 2³¹.
func integerConstant(e ast.Expr) (int64, bool) {
	const limit = 1 << 31

	var v int64

	switch e := e.(type) {
	case *ast.Number:
		if e.Token.Kind != lex.Number {
			return 0, false
		}

		n, ok := smallInteger(e.Token.Value, e.Token.Scale)
		if !ok {
			return 0, false
		}

		v = int64(n)
	case *ast.Prefix:
		n, ok := integerConstant(e.Operand)
		if !ok {
			return 0, false
		}

		switch e.Op {
		case lex.Plus:
			v = n
		case lex.Minus:
			v = -n
		default:
			return 0, false
		}
	case *ast.Infix:
		x, ok1 := integerConstant(e.Left)
		y, ok2 := integerConstant(e.Right)

		if !ok1 || !ok2 {
			return 0, false
		}

		switch e.Op {
		case lex.Plus:
			v = x + y
		case lex.Minus:
			v = x - y
		case lex.Star:
			v = x * y
		default:
			return 0, false
		}
	case *ast.Apply:
		// DIVIDE(x, y, p[, 0]), which a restricted integer expression
		// may use (10.1.1): a FIXED quotient of scale 0, truncated toward
		// zero, as Go's / is.
		name, ok := e.Fn.(*ast.Name)
		if !ok || name.Name != "DIVIDE" || len(e.Args) < 3 || len(e.Args) > 4 {
			return 0, false
		}

		args := make([]int64, len(e.Args))

		for i, arg := range e.Args {
			n, isConst := integerConstant(arg)
			if !isConst {
				return 0, false
			}

			args[i] = n
		}

		if args[1] == 0 || len(args) == 4 && args[3] != 0 {
			return 0, false
		}

		v = args[0] / args[1]
	default:
		return 0, false
	}

	if v >= limit || v < -limit {
		return 0, false
	}

	return v, true
}

// dataKey is the part of a completed set every declaration of an EXTERNAL
// name must agree on (9.4, A.5's equality): its dimensions, data type, and
// extents, never its storage class. Two sets agree when their keys are the
// same.
func dataKey(c *Attributes) string {
	var parts []string

	if c.Dims != nil {
		bounds := make([]string, len(c.Dims))

		for i, b := range c.Dims {
			switch {
			case b.Star:
				bounds[i] = "*"
			case b.Lower == nil:
				bounds[i] = "1:" + ast.Expression(b.Upper)
			default:
				bounds[i] = ast.Expression(b.Lower) + ":" + ast.Expression(b.Upper)
			}
		}

		parts = append(parts, "("+strings.Join(bounds, ",")+")")
	}

	parts = append(parts, c.dataText()...)

	if c.Varying {
		parts = append(parts, "VARYING")
	}

	if c.Aligned {
		parts = append(parts, "ALIGNED")
	}

	if c.Returns != nil {
		parts = append(parts, "RETURNS("+c.Returns.String()+")")
	}

	if c.Options != nil {
		parts = append(parts, "OPTIONS("+ast.OptionsText(c.Options)+")")
	}

	// "All declarations of the variable must specify the VALUE attribute"
	// (the User's Guide's 15.2.2).
	if c.Value {
		parts = append(parts, "VALUE")
	}

	return strings.Join(parts, " ")
}

// agreeExternals checks that every declaration of each EXTERNAL name in the
// compilation has the same data type, dimensions, and extents as the first
// that gave attributes (9.4), and, for one with INITIAL, the same initial
// values ("If a variable is declared as EXTERNAL STATIC INITIAL, all blocks
// that declare the variable must initialize the variable with the same
// value"). The kind of each was checked as it was declared (external).
// Separate compilations' agreement is the linker's, and isn't checked.
func (a *analyzer) agreeExternals() {
	for _, name := range a.externalOrder {
		var first, defined *Symbol

		for _, sym := range a.externalDecls[name] {
			set := sym.Attributes
			if set == nil || !set.Completed {
				continue
			}

			// One declaration of a program defines a GLOBALDEF name (the
			// User's Guide's 15.1.1); two in one compilation would define
			// its symbol twice.
			if set.Global == GlobalDef {
				if defined != nil {
					a.report("GLOBALTWICE", sym.Pos, name, defined.Pos.Line.Number)
				} else {
					defined = sym
				}
			}

			if first == nil {
				first = sym

				continue
			}

			if first.Class != sym.Class {
				continue // EXTDIFFER, already
			}

			if want, got := symbolKey(first), symbolKey(sym); want != got {
				a.report("EXTDISAGREE", sym.Pos, name, want, first.Pos.Line.Number, got)

				continue
			}

			if initialText(first.Attributes) != initialText(set) {
				a.report("EXTINITIAL", sym.Pos, name, first.Pos.Line.Number)
			}
		}
	}
}

// initialText is a set's INITIAL items as text, "" if it has none.
func initialText(c *Attributes) string {
	if c.Initial == nil {
		return ""
	}

	return fmt.Sprintf("(%s)", ast.InitialText(c.Initial))
}
