package dcl

import (
	"maps"
	"sort"
)

// ValueType identifies the kind of value a parameter or qualifier accepts,
// matching dclrtl.h's DCL_ANY/DCL_NAME/DCL_STRING/DCL_INTEGER/DCL_KEYWORD
// datatype codes plus dcldef.h's DCL_KEYWORD__REST_OF_LINE — restricted to
// the subset testdata/dcl/console.dcl actually uses (see doc.go).
type ValueType int

// Value type constants. TypeSwitch marks a qualifier that takes no value at
// all (a plain on/off switch or a /SYNTAX= redirector).
const (
	TypeSwitch ValueType = iota
	TypeAny
	TypeName
	TypeString
	TypeInteger
	TypeRestOfLine
	TypeKeyword

	// TypeExpression (Phase 37) is a console address or value
	// expression, read whole by readExpression: blanks around an
	// operator, parentheses, and quoted strings are all part of it. Its
	// value is the expression's text, quotes kept, for the console's
	// expression evaluator; the grammar never evaluates it.
	TypeExpression

	// TypeProtection and TypeUIC (Phase 93) are a protection code and a
	// UIC, whose shape the grammar checks as DCL does and whose meaning
	// it leaves to the command (security.go). A protection code's value
	// is a list, one element per category.
	TypeProtection
	TypeUIC

	// TypeACL (Phase 93, subtask 11) is an access control list's text,
	// one entry in parentheses or a parenthesized list of them, read
	// whole to its closing parenthesis; the command reads the entries.
	TypeACL

	// TypeFile (Phase 113, subtask 13c) is a file specification, a string
	// whose directory DCL checks: a "[" or "<" with no closing bracket
	// after it is CLI$_DIRECT, the value its segment, before the command
	// runs (VMS 7.1's PURGE DCL[X.TXT, testdata/err113). The command reads
	// the rest of it.
	TypeFile

	// The value types CLD has that govax's grammars didn't
	// (docs/planning/PHASE-142 - DCL API support.md, Decision 12; the CDU
	// manual, 1.4.2.1). TypeDateTime is an absolute or combination time,
	// given as the absolute time it names; TypeDeltaTime a delta time, its
	// missing fields zeros; TypeQuotedString a string in quotation marks,
	// kept; TypeParenthesized a value in parentheses, kept; TypeNumber an
	// integer in decimal, or in octal or hexadecimal (%O, %X), given in
	// decimal; TypeDCLExpression a DCL expression, given as its value.
	// (TypeExpression is the console's, unevaluated.)
	TypeDateTime
	TypeDeltaTime
	TypeQuotedString
	TypeParenthesized
	TypeNumber
	TypeDCLExpression
)

// Keyword is one named value of a Type, matching a grammar "keyword"
// statement. A keyword whose grammar statement carried /syntax=X redirects
// parsing into that named Entry when matched, exactly as a Qualifier's own
// Syntax field does (see DCLkeysearch's shared redirect behavior, ported in
// parse.go).
type Keyword struct {
	Name   string
	Syntax string // target Entry name, or "" for no redirect

	// Label is the name a program asks about the keyword by (CLD's LABEL
	// clause, the grammar's /label=); "" means its name.
	Label string

	// PresentDefault marks a default keyword (CLD's KEYWORD ... DEFAULT,
	// the grammar's /present): the value of an entity of its type given
	// without one, and of one present by default (PresentDefault there).
	PresentDefault bool

	// NoNegate means the keyword can't be given with a NO prefix.
	NoNegate bool

	// Value is the grammar's /value: the keyword may be written
	// KEYWORD=value (SET PROMPT="text"), the value going to the first
	// parameter of the keyword's /syntax=. Spelled out in full, such a
	// keyword isn't taken for an entry's /assignment= form.
	Value bool

	// ValueType, when not TypeSwitch, is the type of the keyword's own
	// value (CLD's KEYWORD ... VALUE(TYPE=), the grammar's /type= on a
	// keyword): KEYWORD=value, kept with the keyword (a keyword path,
	// Q.K, names it), unlike /value's. ValueTypeName names a keyword
	// type, whose keywords may take values in turn. The value may be left
	// out unless ValueRequired (VALUE(REQUIRED), /required); left out, it
	// is ValueDefault (VALUE(DEFAULT=), /default=) if there is one, else a
	// keyword type's default keywords. ValueList (VALUE(LIST), /list)
	// takes a parenthesized list.
	ValueType     ValueType
	ValueTypeName string
	ValueRequired bool
	ValueList     bool
	ValueDefault  *Value

	valueTypeRef *Type // resolved by validate()
}

// Type is a named list of keywords. This is used in the grammar to
// declare a set of legal values for a parameter or qualifier, and to
// implement the grammar's /value= syntax on a keyword statement.
type Type struct {
	Name     string
	Keywords []*Keyword

	// valued is set (by validate) when one of the keywords takes a value
	// of its own (Keyword.ValueType): the type's values are then read
	// with readKeywords, a keyword at a time with its value.
	valued bool
}

func (t *Type) lookup(name string) (kw *Keyword, negated bool, err error) {
	return matchKeyword(t.Keywords, name)
}

// hasValueKeywords reports whether any of t's keywords is a /value one.
func (t *Type) hasValueKeywords() bool {
	for _, k := range t.Keywords {
		if k.Value {
			return true
		}
	}

	return false
}

// Value holds a literal default (or matched) value for a Parameter or
// Qualifier: an integer (Int), a string (IsString, Str), or a keyword
// (IsString and IsKeyword, Str the matched keyword's name). IsKeyword
// tells a keyword from a genuine string, so that Result.String and
// Result.Keyword each return only the one asked for.
type Value struct {
	IsString  bool
	IsKeyword bool
	Str       string
	Int       int64

	// For a keyword: whether it was given with NO, whether it is there
	// only by default (a default keyword of its type), and its own value
	// when it takes one (Keyword.ValueType), nil when it has none.
	negated   bool
	defaulted bool
	sub       *matchedValue

	// typed is a keyword as the line gave it, "NO" and all, and text the
	// whole of it as given, its value too ("K3=5"): what CLI$GET_VALUE
	// gives of it (query.go).
	typed string
	text  string
}

// Parameter is one positional parameter of an Entry, matching a grammar
// "parameter" statement.
//
// Qualifiers holds this parameter's own, private list of qualifiers — a
// Phase 23 addition for commands like COPY, which needs to write the same
// switch name (/HOST) twice on one command line, once trailing each of its
// two file-spec parameters, with each occurrence meaning something different
// depending on which parameter it followed ("copy the source from the host
// filesystem" vs. "copy the destination to the host filesystem"). A
// grammar-definition "qualifier" statement is attached to a Parameter,
// instead of to the enclosing Entry the way every qualifier worked before
// this addition, only when its own statement explicitly carries a
// /parameter=<name> switch naming that parameter (see define.go's QUALIFIER
// case) — plain "qualifier" statements with no /parameter= switch are
// entirely unaffected and still land on the Entry as before. This field is
// nil (or empty) for the overwhelming majority of parameters, which declare
// no qualifiers of their own at all.
type Parameter struct {
	Name       string
	Type       ValueType
	TypeName   string // when Type == TypeKeyword, the referenced Type's name
	Prompt     string
	Default    *Value
	Qualifiers []*Qualifier

	// Label is the name a program asks about the parameter by (CLD's
	// LABEL clause, the grammar's /label=); "" means its name.
	Label string

	// Required marks a parameter the command must have. The grammar's
	// reader sets it for a parameter with a /prompt= and no /optional, as
	// govax's grammars always meant, or with /required; CLD's sets it from
	// VALUE(REQUIRED), apart from PROMPT.
	Required bool

	// Unless names a qualifier of the entry that, given, makes a Required
	// parameter one the command may leave out (the grammar's
	// /unless=QUALIFIER): BACKUP/LIST/JOURNAL needs no input, where
	// BACKUP alone asks "_From:" (docs/planning/PHASE-202 - image and
	// incremental backup.md, subtask 6). "" for none.
	Unless string

	// PresentDefault marks a keyword parameter present by default (CLD's
	// PARAMETER ... DEFAULT, the grammar's /present): left out, its value
	// is its type's default keywords.
	PresentDefault bool

	// List marks a parameter declared with /list: it accepts a
	// comma-separated list of values ("A,B", "A, B", or quoted elements
	// that themselves contain commas), read back with Result.List.
	List bool

	// Joinable marks a list parameter declared with /joinable, whose
	// elements may also be separated by "+", as VMS's compilers take
	// "A+B,C". readItems reads it, positional qualifiers or none, and an
	// element followed by "+" reports Joined.
	Joinable bool

	// Single marks a parameter declared with /single: one value, where a
	// list is DCL's %DCL-W-NOLIST, as VMS 7.1's SET SECURITY and SHOW
	// SECURITY refused one (docs/planning/PHASE-93 - file protection.md,
	// A.4). Without it a value's commas are its own.
	Single bool

	// Optional marks a parameter declared with /optional beside its
	// /prompt=: not required, and asked for only when the command has
	// already asked for a parameter before it, as VMS's DIFFERENCES asks
	// "_File 2:" only after "_File 1:" (docs/planning/PHASE-116 -
	// DIFFERENCES.md, A.4's answer 7).
	Optional bool

	// Separator, when nonzero, is a character that ends this parameter's
	// value (the grammar's /separator="c"): one is skipped, with blanks
	// around it, before the next parameter, so DEPOSIT X=5 reads as
	// DEPOSIT X 5 does.
	Separator byte

	typeRef *Type // resolved by validate()
}

// required reports whether this parameter must be supplied (Required).
func (p *Parameter) required() bool { return p.Required }

// prompt is the text DCL asks for the parameter with: its /prompt=, or
// its label or name when it has none (CLD: "If you do not specify a
// prompt string and a required parameter is missing, DCL uses the
// parameter name"; VMS 7.1 asked an optional one by its label,
// "_TARGET: ", Part B's B.9).
func (p *Parameter) prompt() string {
	switch {
	case p.Prompt != "":
		return p.Prompt
	case p.Label != "":
		return p.Label
	}

	return p.Name
}

// qualifier resolves name (an unambiguous prefix, "NO"-negation allowed)
// against this parameter's own private qualifier list — the parameter-scoped
// mirror of Entry.qualifier below, used by Parse when it's trying to match a
// "/name" token against whichever parameter was most recently filled in on
// the current command line.
func (p *Parameter) qualifier(name string) (q *Qualifier, negated bool, err error) {
	return matchQualifier(p.Qualifiers, name)
}

// positional returns the parameter's positional qualifiers, which each
// element of its list can carry.
func (p *Parameter) positional() []*Qualifier {
	var out []*Qualifier

	for _, q := range p.Qualifiers {
		if q.Positional {
			out = append(out, q)
		}
	}

	return out
}

// positionalQualifiers are every positional qualifier of the entry's
// parameters, which may also be given after the verb for the whole command.
func (e *Entry) positionalQualifiers() []*Qualifier {
	var out []*Qualifier

	for _, p := range e.Parameters {
		out = append(out, p.positional()...)
	}

	return out
}

// parameterQualifier finds name among the qualifiers the entry's
// parameters take for themselves (/parameter=, not positional), or nil.
func (e *Entry) parameterQualifier(name string) *Qualifier {
	for _, p := range e.Parameters {
		if q, _, err := p.qualifier(name); err == nil && !q.Positional {
			return q
		}
	}

	return nil
}

// Qualifier is one /-prefixed switch of an Entry, matching a grammar
// "qualifier" statement.
type Qualifier struct {
	Name     string
	Type     ValueType // TypeSwitch if the qualifier takes no value
	TypeName string    // when Type == TypeKeyword, the referenced Type's name
	Syntax   string    // target Entry name to redirect to when matched, or ""
	Alias    string    // name of another qualifier in the same Entry this stands in for
	NoNegate bool
	Default  *Value

	// List marks a qualifier declared with /list: its value is either one
	// value or a parenthesised, comma-separated list of them
	// ("/X=(A,B)"), read back with Result.List.
	List bool

	// Positional marks a qualifier declared with /placement=positional
	// on a list parameter (/parameter=): it belongs to the one element it
	// follows, as LINK's /LIBRARY does in "LINK MAIN,MYLIB/LIBRARY", and
	// is read back through Result.Items.
	Positional bool

	// Placement is where an entry's own qualifier may stand (CLD's
	// PLACEMENT clause, the grammar's /placement= without /parameter=):
	// PlaceGlobal anywhere, for the whole command; PlaceLocal only after
	// a parameter's value, for that value; PlacePositional either, for
	// the whole command after the verb and for the value after one. A
	// local or positional qualifier after a value goes into that value's
	// own Result (Result.Items).
	Placement Placement

	// Label is the name a program asks about the qualifier by (CLD's
	// LABEL clause, the grammar's /label=); "" means its name.
	Label string

	// ValueOptional marks a typed qualifier whose value may be left out
	// (CLD's VALUE without REQUIRED, the grammar's /optional_value): given
	// bare, it is present with its default value if it has one, else with
	// its type's default keywords, else with none.
	ValueOptional bool

	// PresentDefault marks a qualifier present by default (CLD's DEFAULT
	// clause, the grammar's /present, and /default=, which gives the value
	// too); Batch one present by default in a batch job only (CLD's BATCH
	// clause, the grammar's /batch: Result.ApplyBatchDefaults).
	PresentDefault bool
	Batch          bool

	// Handler marks a qualifier that only the command's Go handler can
	// carry out (the grammar's /handler): given, the command runs the
	// handler even when its image is there (Result.NeedsHandler). No
	// command's qualifier is one now; TYPE/HOST was, until TYPE.EXE read
	// host files itself.
	Handler bool

	typeRef  *Type      // resolved by validate()
	aliasRef *Qualifier // resolved by validate()
}

// Placement is where a qualifier may stand on the command line.
type Placement int

// The placements (CLD's PLACEMENT clause).
const (
	PlaceGlobal Placement = iota
	PlaceLocal
	PlacePositional
)

// elementQualifiers are the qualifiers a parameter's values may each carry:
// the parameter's own positional ones (/parameter=) and the entry's local
// and positional ones.
func (e *Entry) elementQualifiers(p *Parameter) []*Qualifier {
	out := p.positional()

	for _, q := range e.Qualifiers {
		if q.Placement != PlaceGlobal {
			out = append(out, q)
		}
	}

	return out
}

// hasValue reports whether this qualifier expects a "=value" suffix: any
// typed qualifier requires a value (defaulted or explicit) once specified. A typed
// qualifier with /syntax= takes its value and then switches to its syntax
// (CREATE/FDL=file, whose file parameter is optional); an untyped one only
// switches.
func (q *Qualifier) hasValue() bool { return q.Type != TypeSwitch }

// Disallow is one DISALLOW clause: an expression over the command's
// entities that, true, makes the command illegal (the CDU manual, 1.4.4).
// Each entity is true when the command line gives it, not negated: one
// present only by default is false, and a local qualifier counts wherever
// on the line it stands. NEG is true for an entity given negated.
type Disallow struct {
	// Text is the expression as the grammar wrote it.
	Text string
	Expr *DisallowExpr

	// Conflict makes a command the expression refuses DCL's CLI$_CONFLICT
	// (the CLD reader's every DISALLOW). Without it, the grammar's own
	// form, the refusal names two of the entities that made the expression
	// true, as govax's grammars always have (CLI_BADQUALIFIERCOMBO), or is
	// CLI$_CONFLICT when there aren't two.
	Conflict bool

	// noPrefix marks a DISALLOW of the grammar's own dialect, where an
	// entity "NOX" that the entry doesn't have is NEG X.
	noPrefix bool
}

// DisallowOp is a DISALLOW expression node's operator.
type DisallowOp int

// The operators (the CDU manual's Table 1-1), and an entity.
const (
	DisEntity DisallowOp = iota
	DisNeg
	DisNot
	DisAnd
	DisOr
	DisAny2
)

// DisallowExpr is a node of a DISALLOW expression: an entity (DisEntity,
// DisNeg), named by Ref, a name or label, a keyword path ("Q.K"), or
// either after a definition path ("<VERB>Q"); or an operator over Args.
type DisallowExpr struct {
	Op   DisallowOp
	Ref  string
	Args []*DisallowExpr

	entity *entityRef // resolved by validate()
}

// Synonym records one grammar "synonym" statement, "synonym A NOB": the
// switch qualifiers A and B are two ways of giving one setting, /A meaning
// /NOB (LOGOUT's /BRIEF and /FULL). Unlike a DISALLOW pair, both may be on
// a command line, and the last one given is the one that counts: the
// other is forgotten, so "LO*GOUT := LOGOUT/FULL" followed by "LO/BRIEF"
// is a brief logout, as on VMS, where the CLD makes them one value. A
// negated one is its partner given plainly (/NOFULL is /BRIEF), so a
// handler sees only the positive form that came last.
type Synonym struct {
	Qual1 string
	Qual2 string // the qualifier /Qual1 is the negation of
}

// Entry is a verb or a syntax — a verb is a grammar-top-level "verb" statement;
// a syntax is a "syntax" statement, reachable only via a Qualifier's or Keyword's
// Syntax redirect.
type Entry struct {
	Name   string
	IsVerb bool
	Alias  string // e.g. "quit" is an alias for "exit"

	// Assignment names the syntax a command line continues in when its
	// first positional token is a name followed by "=" (the grammar's
	// /assignment=): SET NAME=value is recognized
	// before it looks for any SET keyword.
	Assignment string

	Parameters []*Parameter
	Qualifiers []*Qualifier
	Disallows  []*Disallow
	Synonyms   []*Synonym

	// Image is the image the command runs once parsed (CLD's IMAGE
	// clause, the grammar's /image=), and Routine the routine
	// CLI$DISPATCH calls (CLD's ROUTINE clause). A syntax that has none
	// keeps its verb's (Inherit).
	Image   string
	Routine string

	// Inherit marks a syntax that follows CLD's rules for a syntax change
	// (the CLD reader's every syntax, the grammar's /inherit): it keeps the
	// parameters, qualifiers, and disallows of the entry that changed to
	// it unless it gives its own or says NoParameters, NoQualifiers, or
	// NoDisallows; the parameters already filled count toward its own, so
	// its P2 follows the command's P1; and the parser changes to it only
	// on reaching the entity that names it, not looking ahead on the line
	// as it does for a govax syntax (syntaxLater). A syntax without it
	// starts afresh: its parameters from its first, its own qualifiers
	// only.
	Inherit      bool
	NoParameters bool
	NoQualifiers bool
	NoDisallows  bool

	aliasRef *Entry // resolved by validate()
}

// enter is the entry the parser goes on in when it changes from "from" to
// the syntax "to", with nextParam, the next parameter it fills: to itself
// and 0 for a govax syntax; for an Inherit one, to merged with what it
// keeps of from (a copy: the grammar's own entries never change), and
// nextParam as it was.
func enter(from, to *Entry, nextParam int) (*Entry, int) {
	if !to.Inherit {
		return to, 0
	}

	merged := *to

	if len(to.Parameters) == 0 && !to.NoParameters {
		merged.Parameters = from.Parameters
	}

	if len(to.Qualifiers) == 0 && !to.NoQualifiers {
		merged.Qualifiers, merged.Synonyms = from.Qualifiers, from.Synonyms
	}

	if len(to.Disallows) == 0 && !to.NoDisallows {
		merged.Disallows = from.Disallows
	}

	if merged.Image == "" {
		merged.Image = from.Image
	}

	if merged.Routine == "" {
		merged.Routine = from.Routine
	}

	return &merged, nextParam
}

func (e *Entry) qualifier(name string) (q *Qualifier, negated bool, err error) {
	return matchQualifier(e.Qualifiers, name)
}

// Handler is a routine bound to an Entry name via Grammar.Bind, called by
// Grammar.Dispatch with the Result of the parse, from which it reads the
// command's parameters and qualifiers by name. A handler bound to more
// than one entry tells them apart by Result.Active.
type Handler func(r *Result) error

// Grammar is a parsed DCL-style grammar: the named verbs/syntaxes it
// defines, its named keyword Types, and any Handlers bound to an Entry name.
type Grammar struct {
	Name string

	entries   map[string]*Entry // by upcased name, verbs and syntaxes together
	verbOrder []*Entry          // verbs only, in declaration order
	types     map[string]*Type

	handlers map[string]Handler

	// cld marks a grammar ParseCLD made from a command definition file,
	// whose commands DCL parses by VMS's rules where they differ from
	// govax's own grammars' (a NO given to an entity that can't be negated
	// is CLI$_NOTNEG; an optional parameter is asked for by its label).
	cld bool
}

func newGrammar(name string) *Grammar {
	return &Grammar{
		Name:     name,
		entries:  map[string]*Entry{},
		types:    map[string]*Type{},
		handlers: map[string]Handler{},
	}
}

// Verbs returns the grammar's verb names in declaration order, with
// whether each is an alias of another verb (QUIT is an alias of EXIT, S of
// STEP). A caller checking that every command has documentation wants the
// real verbs; an alias shares its target's topic.
func (g *Grammar) Verbs() (names []string, alias []bool) {
	for _, e := range g.verbOrder {
		names = append(names, e.Name)
		alias = append(alias, e.aliasRef != nil)
	}

	return names, alias
}

// Bind registers a handler to be called by Dispatch when the named
// verb or syntax entry (case-insensitive) ends up active after a Parse.
// The handler is called with the Result of the parse. If there is no
// binding for a given verb or grammar, it does not cause an error until
// the Dispatch call is made, at which point an error is returned.
func (g *Grammar) Bind(name string, h Handler) {
	g.handlers[upcase(name)] = h
}

// WithOwnHandlers returns a copy of g that shares its verbs, syntaxes,
// and types (which a parse only reads) but has a handler table of its
// own, starting with g's bindings. Two front ends that bind the same
// grammar's names to handlers of their own (two debugger sessions, each
// a process's) each take a copy, so neither's Bind replaces the other's.
func (g *Grammar) WithOwnHandlers() *Grammar {
	c := *g
	c.handlers = maps.Clone(g.handlers)

	return &c
}

// Bound returns, sorted, the names that handlers are bound to (Bind).
func (g *Grammar) Bound() []string {
	names := make([]string, 0, len(g.handlers))

	for name := range g.handlers {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// Missing returns, sorted, the names that handlers are bound to (Bind)
// for which the grammar has no verb or syntax: the commands a program
// expects of its grammar that this one lacks, as an older or edited copy
// of a program's grammar file may (docs/planning/PHASE-87 - system volume.md,
// Decision 4). A grammar the program was built with has none.
func (g *Grammar) Missing() []string {
	var missing []string

	for name := range g.handlers {
		if _, ok := g.entries[name]; !ok {
			missing = append(missing, name)
		}
	}

	sort.Strings(missing)

	return missing
}

// HasHandler reports whether a handler is bound (Bind) to the entry name.
func (g *Grammar) HasHandler(name string) bool {
	_, ok := g.handlers[upcase(name)]

	return ok
}

// Unhandled returns, sorted, the commands the grammar parses that Dispatch
// can only refuse (CLI$_NOHANDLER), each as its entry's name and what
// leaves it active: a syntax no handler is bound to (Bind), aliases left
// out; and for a verb with no handler, the verb alone when no keyword
// parameter must carry it on, each keyword of its parameters with no
// syntax of its own ("SHOW EXPAND"), and each of its qualifiers with none
// ("SHOW /X"). A grammar whose every command has a handler has none
// (TestNoCommandWithoutHandler, in internal/console and internal/debugger).
// An entry that names an image (Entry.Image) is handled: DCL runs the
// image, or, when the image isn't there, the handler bound to the entry
// (docs/planning/PHASE-154 - native TYPE.md, D.1).
func (g *Grammar) Unhandled() []string {
	var unhandled []string

	for name, e := range g.entries {
		if _, ok := g.handlers[name]; ok || e.Alias != "" || e.Image != "" {
			continue
		}

		if !e.IsVerb {
			unhandled = append(unhandled, name)

			continue
		}

		carried := false

		for _, p := range e.Parameters {
			if p.Type != TypeKeyword {
				continue
			}

			if p.Default == nil {
				carried = true
			}

			if t := g.types[upcase(p.TypeName)]; t != nil {
				for _, k := range t.Keywords {
					if k.Syntax == "" {
						unhandled = append(unhandled, name+" "+upcase(k.Name))
					}
				}
			}
		}

		if !carried {
			unhandled = append(unhandled, name)
		}

		for _, q := range e.Qualifiers {
			if q.Syntax == "" {
				unhandled = append(unhandled, name+" /"+upcase(q.Name))
			}
		}
	}

	sort.Strings(unhandled)

	return unhandled
}

// Qualifiers returns the names of every qualifier a command starting with
// verb can take, sorted: the verb's own, its parameters', and those of
// each syntax a qualifier or a keyword of its switches to (CREATE/FDL's,
// SET's keywords'), so a check that a command's help covers its qualifiers
// sees them all. An alias's are its target's; an unknown verb has none.
func (g *Grammar) Qualifiers(verb string) []string {
	e, ok := g.entries[upcase(verb)]
	if !ok {
		return nil
	}

	if e.aliasRef != nil {
		e = e.aliasRef
	}

	seen := map[string]bool{}
	visited := map[*Entry]bool{}

	var walk func(e *Entry)

	follow := func(name string) {
		if t, ok := g.entries[upcase(name)]; ok && name != "" {
			walk(t)
		}
	}

	qualifiers := func(qs []*Qualifier) {
		for _, q := range qs {
			seen[upcase(q.Name)] = true
			follow(q.Syntax)

			if t := g.types[upcase(q.TypeName)]; t != nil {
				for _, k := range t.Keywords {
					follow(k.Syntax)
				}
			}
		}
	}

	walk = func(e *Entry) {
		if visited[e] {
			return
		}

		visited[e] = true

		qualifiers(e.Qualifiers)

		for _, p := range e.Parameters {
			qualifiers(p.Qualifiers)

			if t := g.types[upcase(p.TypeName)]; t != nil {
				for _, k := range t.Keywords {
					follow(k.Syntax)
				}
			}
		}
	}

	walk(e)

	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}

	sort.Strings(names)

	return names
}
