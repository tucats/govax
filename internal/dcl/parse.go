package dcl

import (
	"errors"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// Result holds everything DCLdump/DCLresults would have handed back after a
// successful Parse: which verb/syntax ended up active, and the value of every parameter/qualifier that was actually matched.
type Result struct {
	// joined is set on an element of a /joinable list that a "+" follows.
	joined bool

	Verb   string // the top-level verb name, before any /syntax= or keyword redirect
	Active string // the final active entry name (verb or a redirected-to syntax)

	// Image and Routine are the active entry's (Entry.Image, Entry.Routine:
	// a syntax that inherits keeps its verb's): the image DCL runs for the
	// command, and the routine CLI$DISPATCH calls.
	Image   string
	Routine string

	// entry is the active entry as the parse ended in it (merged with what
	// an Inherit syntax keeps), and g its grammar, for what is decided
	// after the parse (ApplyBatchDefaults, missingOptional).
	entry *Entry
	g     *Grammar

	values map[string]*matchedValue

	// typedCount counts the qualifiers typed so far (matchedValue.seq).
	typedCount int

	// paramValues holds the results of parameter-scoped qualifiers (Phase
	// 23) — a qualifier that was matched against one specific Parameter's
	// own Qualifiers list rather than the enclosing entry's. It's a nested
	// map (outer key: the parameter's name; inner key: the qualifier's
	// name) kept entirely separate from values above, on purpose: COPY
	// declares a qualifier named HOST under both its SOURCE and DESTINATION
	// parameters, and those two /HOST occurrences must be told apart
	// (ParamPresent("SOURCE", "HOST") vs. ParamPresent("DESTINATION",
	// "HOST")) rather than one overwriting the other in a single flat map,
	// and also kept apart from any qualifier that happens to share the same
	// name at the plain entry level.
	paramValues map[string]map[string]*matchedValue

	// items holds, for a list parameter with positional qualifiers, each
	// element's own qualifiers, by the parameter's name.
	items map[string][]*Result

	// opts are the caller's (ParseWith), for the values only it can
	// convert.
	opts *ParseOptions

	// Info are the informational messages the parse gave, the command
	// going on: CLI$_IGNQUAL for qualifiers a syntax change dropped
	// (dropQualifiers). DCL shows them before it runs the command.
	Info []error

	// line is the command as DCL keeps it for a program's $LINE
	// (Result.Line), and edits the values the parse converted, which
	// $LINE gives converted.
	line  string
	edits []lineEdit

	// triggers are the qualifiers that changed the syntax, which a later
	// change that drops the qualifiers before it drops without IGNQUAL
	// (dropQualifiers); paramsDropped says that a change to a syntax with
	// NOPARAMETERS came after a parameter was given, which is CLI$_MAXPARM
	// (VMS 7.1, the probe's S10).
	triggers      map[string]bool
	paramsDropped bool
}

type matchedValue struct {
	present   bool
	negated   bool
	isString  bool
	isKeyword bool
	str       string
	i         int64
	list      []string // every element of a /list value; nil otherwise
	// defaulted marks a qualifier the command line left out, which is
	// present only because its grammar gives a default.
	defaulted bool

	// keys are a keyword-typed value's keywords, in the order given, each
	// with its negation and its own value (Value.sub): what a keyword
	// path follows (entity.go).
	keys []Value

	// typed is a qualifier as the line gave it, "NO" and all, for the
	// segment of a DISALLOW's refusal (disallow.go); "" for a parameter.
	typed string

	// seq orders the qualifiers of a command line as they were typed: 1
	// for the first, and 0 for one that wasn't typed (Result.Last).
	seq int
}

// newMatched is the record of an entity given vals: present, negated as
// given, its value the first of vals, every one of them when it is a
// list, and its keywords.
func newMatched(negated bool, vals []Value, list bool) *matchedValue {
	first := vals[0]

	m := &matchedValue{
		present: true, negated: negated,
		isString: first.IsString, isKeyword: first.IsKeyword, str: first.Str, i: first.Int,
	}

	if list {
		m.list = make([]string, len(vals))
		for i, v := range vals {
			m.list[i] = v.Str
		}
	}

	for _, v := range vals {
		if v.IsKeyword {
			m.keys = append(m.keys, v)
		}
	}

	return m
}

func newResult() *Result {
	return &Result{values: map[string]*matchedValue{}, paramValues: map[string]map[string]*matchedValue{}, items: map[string][]*Result{}}
}

// Joined reports, for an element of a /joinable list (one of Items'), that
// a "+" and not a "," or the list's end follows it.
func (r *Result) Joined() bool { return r.joined }

// Items returns the positional qualifiers of each element of the list
// parameter name, in the list's order: element i's are read with
// Items(name)[i].Present, String, List, and so on. It's nil for a
// parameter with no positional qualifiers that isn't /joinable.
func (r *Result) Items(name string) []*Result {
	return r.items[upcase(name)]
}

// Defaulted reports whether the named qualifier is present only because
// its grammar gives it a default, the command line having left it out
// (DCL's CLI$_DEFAULTED, where CLI$PRESENT returns CLI$_PRESENT for one
// given explicitly).
func (r *Result) Defaulted(name string) bool {
	v, ok := r.values[upcase(name)]

	return ok && v.defaulted
}

// Present reports whether the named parameter or qualifier was supplied
// (matching DCLpresent).
func (r *Result) Present(name string) bool {
	v, ok := r.values[upcase(name)]

	return ok && v.present
}

// Negated reports whether the named qualifier was supplied in its "NO"
// form.
func (r *Result) Negated(name string) bool {
	v, ok := r.values[upcase(name)]

	return ok && v.negated
}

// Typed returns the named qualifier as the line typed it ("NODET" for
// /NODETACHED given so), "" if absent: what a command's own refusal of
// it names, as DCL's would.
func (r *Result) Typed(name string) string {
	if v, ok := r.values[upcase(name)]; ok {
		return strings.ToUpper(v.typed)
	}

	return ""
}

// String returns the string value of the named parameter or qualifier
// (matching DCLgetstring); "" if absent or the value is a keyword/integer.
func (r *Result) String(name string) string {
	v, ok := r.values[upcase(name)]
	if !ok || !v.isString || v.isKeyword {
		return ""
	}

	return v.str
}

// Int returns the integer value of the named $integer or $number
// parameter or qualifier (matching DCLgetinteger); 0 if absent or the
// value is a string or a keyword (whose name Keyword returns).
func (r *Result) Int(name string) int64 {
	v, ok := r.values[upcase(name)]
	if !ok || v.isKeyword {
		return 0
	}

	return v.i
}

// Keyword returns the name of the matched keyword for a keyword-typed
// parameter/qualifier (e.g. "SHOW MEMORY" -> Keyword("SHOW_TYPE") ==
// "MEMORY"); "" if absent or not a keyword value.
func (r *Result) Keyword(name string) string {
	v, ok := r.values[upcase(name)]
	if !ok || !v.isKeyword {
		return ""
	}

	return v.str
}

// List returns the elements of a /list parameter or qualifier, in the
// order given: the string values, or for a keyword type the matched
// keywords' names. For an item that isn't a list, or a list item filled
// from its /default=, it returns its one string value as a one-element
// list; nil if absent or not a string.
func (r *Result) List(name string) []string {
	v, ok := r.values[upcase(name)]
	if !ok || !v.present {
		return nil
	}

	if v.list != nil {
		return append([]string(nil), v.list...)
	}

	if !v.isString {
		return nil
	}

	return []string{v.str}
}

// KeywordTexts returns a keyword-typed /list parameter's or qualifier's
// keywords as the line gave them, each with its own value when it has
// one ("ACCESS=(FAILURE:READ,WRITE)", "MOUNT"), in the order given: what
// CLI$GET_VALUE gives of them (query.go's values). Nil if absent or not
// keyword-typed. SET AUDIT reads its events this way, their values being
// its own to check (corevms's audit.go).
func (r *Result) KeywordTexts(name string) []string {
	v, ok := r.values[upcase(name)]
	if !ok || len(v.keys) == 0 {
		return nil
	}

	return values(v)
}

// KeywordValue is one keyword of a keyword-typed parameter or qualifier
// as a command gave it: the keyword's full name (whatever abbreviation
// the line used), whether it was given with NO, and its own values. A
// value that is itself a keyword is that keyword's full name; any other
// is its text as given, for the command to check.
type KeywordValue struct {
	Name    string
	Negated bool
	Values  []string
}

// KeywordValues returns a keyword-typed parameter's or qualifier's
// keywords in the order given, each with its values (KeywordValue): for
// a command that reads keywords with values of its own, as SET
// FILE/ATTRIBUTES=(RFM:FIX,LRL:512) does. A keyword's value left out
// gives it no values, even where its type has a default. Nil if absent,
// negated, or not keyword-typed.
func (r *Result) KeywordValues(name string) []KeywordValue {
	v, ok := r.values[upcase(name)]
	if !ok || !v.present || v.negated || len(v.keys) == 0 {
		return nil
	}

	out := make([]KeywordValue, len(v.keys))

	for i, k := range v.keys {
		out[i] = KeywordValue{Name: k.Str, Negated: k.negated}

		sub := k.sub
		switch {
		case sub == nil || sub.defaulted:
		case len(sub.keys) > 0:
			for _, s := range sub.keys {
				out[i].Values = append(out[i].Values, s.Str)
			}
		case sub.list != nil:
			out[i].Values = append([]string(nil), sub.list...)
		case sub.isString:
			out[i].Values = []string{sub.str}
		default:
			out[i].Values = []string{strconv.FormatInt(sub.i, 10)}
		}
	}

	return out
}

// setList records a /list value: its elements, plus the first element as
// the item's plain String/Keyword value.
func (r *Result) setList(name string, vals []Value) {
	r.values[upcase(name)] = newMatched(false, vals, true)
}

func (r *Result) set(name string, negated bool, val Value) {
	r.values[upcase(name)] = newMatched(negated, []Value{val}, false)
}

func (r *Result) markPresent(name string, negated bool) {
	r.values[upcase(name)] = &matchedValue{present: true, negated: negated}
}

// synonymFor returns, for a negated switch qualifier a grammar SYNONYM
// pairs, its partner given plainly: /NOFULL is /BRIEF and /NOBRIEF is
// /FULL, as VMS's LOGOUT takes them. Any other qualifier comes back as
// it was, still negated.
func (e *Entry) synonymFor(q *Qualifier) (*Qualifier, bool) {
	for _, s := range e.Synonyms {
		var partner string

		switch q.Name {
		case s.Qual1:
			partner = s.Qual2
		case s.Qual2:
			partner = s.Qual1
		default:
			continue
		}

		if p, _, err := e.qualifier(partner); err == nil {
			return p, false
		}
	}

	return q, true
}

// forgetSynonyms drops what the command line said before of the qualifier
// a grammar SYNONYM pairs name with: the two are one setting, and the
// one given last counts (LOGOUT/FULL/BRIEF is brief). The handler sees
// only the qualifier it was last given, in the form it was given.
func (r *Result) forgetSynonyms(active *Entry, name string) {
	for _, s := range active.Synonyms {
		switch name {
		case s.Qual1:
			delete(r.values, s.Qual2)
		case s.Qual2:
			delete(r.values, s.Qual1)
		}
	}
}

// paramValue looks up the recorded match (if any) for a parameter-scoped
// qualifier, keyed first by the owning parameter's name and then by the
// qualifier's own name. Both names are upcased before lookup, matching every
// other name lookup in this package (grammar names are always compared
// upcased — see upcase in match.go).
func (r *Result) paramValue(paramName, qualName string) (*matchedValue, bool) {
	inner, ok := r.paramValues[upcase(paramName)]
	if !ok {
		return nil, false
	}

	v, ok := inner[upcase(qualName)]

	return v, ok
}

// setParam and markParamPresent are the parameter-scoped counterparts of set
// and markPresent above: they record a matched qualifier's value/presence
// under (paramName, qualName) in paramValues instead of under a single flat
// name in values, so that two identically-named qualifiers scoped to
// different parameters (COPY's /HOST under SOURCE and again under
// DESTINATION being the motivating case) don't collide.
func (r *Result) setParam(paramName, qualName string, negated bool, val Value) {
	paramName = upcase(paramName)

	inner, ok := r.paramValues[paramName]
	if !ok {
		inner = map[string]*matchedValue{}
		r.paramValues[paramName] = inner
	}

	inner[upcase(qualName)] = newMatched(negated, []Value{val}, false)
}

// setParamList is setParam for a /list value: every element, with the
// first as the plain ParamString value (BACKUP's input save set
// "/SELECT=(A,B)").
func (r *Result) setParamList(paramName, qualName string, negated bool, vals []Value) {
	r.setParam(paramName, qualName, negated, vals[0])
	r.paramValues[upcase(paramName)][upcase(qualName)] = newMatched(negated, vals, true)
}

func (r *Result) markParamPresent(paramName, qualName string, negated bool) {
	paramName = upcase(paramName)

	inner, ok := r.paramValues[paramName]
	if !ok {
		inner = map[string]*matchedValue{}
		r.paramValues[paramName] = inner
	}

	inner[upcase(qualName)] = &matchedValue{present: true, negated: negated}
}

// ParamPresent reports whether qualName was supplied on the command line
// scoped to paramName — the parameter-scoped mirror of Present above. For
// example, on "COPY FOO.TXT BAR.TXT/HOST", ParamPresent("DESTINATION",
// "HOST") is true and ParamPresent("SOURCE", "HOST") is false, even though
// both parameters' grammar declares a qualifier named HOST.
func (r *Result) ParamPresent(paramName, qualName string) bool {
	v, ok := r.paramValue(paramName, qualName)

	return ok && v.present
}

// ParamDefaulted reports whether qualName, scoped to paramName, is
// present only because its grammar gives it a default -- the
// parameter-scoped mirror of Defaulted above.
func (r *Result) ParamDefaulted(paramName, qualName string) bool {
	v, ok := r.paramValue(paramName, qualName)

	return ok && v.defaulted
}

// ParamNegated reports whether qualName, scoped to paramName, was supplied
// in its "NO" form — the parameter-scoped mirror of Negated above.
func (r *Result) ParamNegated(paramName, qualName string) bool {
	v, ok := r.paramValue(paramName, qualName)

	return ok && v.negated
}

// ParamString returns the string value of qualName scoped to paramName —
// the parameter-scoped mirror of String above; "" if absent or the value is
// a keyword/integer.
func (r *Result) ParamString(paramName, qualName string) string {
	v, ok := r.paramValue(paramName, qualName)
	if !ok || !v.isString || v.isKeyword {
		return ""
	}

	return v.str
}

// ParamList returns the elements of a /list qualifier scoped to
// paramName -- the parameter-scoped mirror of List above: the values in
// the order given, or a one-element list for a value given without
// parentheses or filled from its /default=; nil if absent or not a
// string.
func (r *Result) ParamList(paramName, qualName string) []string {
	v, ok := r.paramValue(paramName, qualName)
	if !ok || !v.present {
		return nil
	}

	if v.list != nil {
		return append([]string(nil), v.list...)
	}

	if !v.isString {
		return nil
	}

	return []string{v.str}
}

// ParamInt returns the integer value of qualName scoped to paramName — the
// parameter-scoped mirror of Int above; 0 if absent or the value is a
// string or a keyword.
func (r *Result) ParamInt(paramName, qualName string) int64 {
	v, ok := r.paramValue(paramName, qualName)
	if !ok || v.isKeyword {
		return 0
	}

	return v.i
}

// ParamKeyword returns the name of the matched keyword for a keyword-typed
// qualifier scoped to paramName — the parameter-scoped mirror of Keyword
// above; "" if absent or not a keyword value.
func (r *Result) ParamKeyword(paramName, qualName string) string {
	v, ok := r.paramValue(paramName, qualName)
	if !ok || !v.isKeyword {
		return ""
	}

	return v.str
}

// Parse parses one command line against the grammar — the Go equivalent of
// DCLparse, minus its interactive re-prompting for a missing required
// parameter: a required parameter still missing once the line is
// exhausted is reported as an error (CLI_MISSINGPARAMETER), as DCL
// reports it for a command read from a command procedure.
// ParsePrompting is the terminal's form, which asks for it.
func (g *Grammar) Parse(line string) (*Result, error) {
	return g.ParseWith(line, ParseOptions{})
}

// ErrCanceled is ParsePrompting's error when the user ends a parameter
// prompt with Ctrl/Z: DCL drops the command without a message (OpenVMS
// User's Manual, 2.2.2).
var ErrCanceled = errors.New("command canceled at a parameter prompt")

// ParsePrompting parses a command line typed at the terminal: a required
// parameter the line doesn't give is asked for, as DCL asks for it, with
// "_" and the parameter's /prompt= text and ": " (TYPE's "_File: ",
// OpenVMS User's Manual, 2.2.1). ask shows the prompt and reads a line
// from the terminal, ok false at its end of file (Ctrl/Z), which cancels
// the command (ErrCanceled). An empty reply asks again. The reply goes on
// the end of the line, where the missing parameter would have been typed
// (parameters are filled in order, so a missing one follows every one
// given), and the line is parsed again, which may ask for the next one
// (COPY's "_From: " and "_To: ").
func (g *Grammar) ParsePrompting(line string, ask func(prompt string) (reply string, ok bool)) (*Result, error) {
	return g.ParseWith(line, ParseOptions{Ask: ask})
}

// ParseWith parses a command line with what the caller gives in opts:
// with opts.Ask, as ParsePrompting; without it, as Parse. Its ParseTime
// and Evaluate convert the values only DCL can ($DATETIME, a DCL
// expression).
func (g *Grammar) ParseWith(line string, opts ParseOptions) (*Result, error) {
	asked := false
	ask := opts.Ask

	for {
		r, missing, err := g.parse(line, &opts)

		// Once a parameter has been asked for, an /optional one after it
		// is asked for too, an empty reply leaving it out.
		if missing == nil && err == nil && asked && ask != nil {
			if p := g.missingOptional(r); p != nil {
				text, ok := ask("_" + p.prompt() + ": ")
				if !ok {
					return nil, ErrCanceled
				}

				if reply := strings.TrimSpace(text); reply != "" {
					line = strings.TrimRight(line, " \t") + " " + reply

					continue
				}
			}
		}

		if missing == nil || ask == nil {
			return r, err
		}

		reply := ""

		for reply == "" {
			text, ok := ask("_" + missing.prompt() + ": ")
			if !ok {
				return nil, ErrCanceled
			}

			reply = strings.TrimSpace(text)
		}

		asked = true
		line = strings.TrimRight(line, " \t") + " " + reply
	}
}

// missingOptional is the first /optional parameter of r's command that it
// doesn't have, or nil.
func (g *Grammar) missingOptional(r *Result) *Parameter {
	e := r.entry
	if e == nil {
		return nil
	}

	for _, p := range e.Parameters {
		if p.Optional && (p.Prompt != "" || g.cld) && !r.Present(p.Name) {
			return p
		}
	}

	return nil
}

// parse is Parse, also returning the required parameter that was
// missing when that is its error.
func (g *Grammar) parse(line string, opts *ParseOptions) (*Result, *Parameter, error) {
	line = upcaseOutsideQuotes(line)

	pos := strings.TrimSpace(line)
	if pos == "" {
		return nil, nil, vmserrors.New(vmserrors.CLI_EMPTYCOMMAND)
	}

	// $LINE is made from the line as given; restAt is where a
	// $REST_OF_LINE value starts in it, whose quotation marks $LINE keeps.
	whole, restAt := pos, -1

	// A leading '@' is a verb by itself, as DCL reads "@FILE".
	var verbTok string
	if strings.HasPrefix(pos, "@") {
		verbTok, pos = "@", pos[1:]
	} else {
		verbTok, pos = readBareToken(pos)
	}

	verb, err := g.verbFor(verbTok, opts)
	if err != nil {
		return nil, nil, err
	}

	r := newResult()
	r.Verb = verb.Name
	r.opts = opts

	if opts != nil {
		opts.edits = &r.edits
	}

	active := verb
	nextParam := 0

	// lastParam remembers whichever Parameter was most recently filled in
	// on this command line (nil until the first one is), so that a "/name"
	// qualifier token encountered right after it can be checked against
	// that parameter's own private Qualifiers list first — see
	// parseQualifier and the Parameter.Qualifiers doc comment in
	// grammar.go. It's reset to nil whenever active itself changes (a
	// qualifier's or a keyword parameter's /syntax= redirect switches to a
	// different verb/syntax entry entirely), since a Parameter belonging to
	// the entry we just left has no business being consulted against the
	// new entry's command line.
	var lastParam *Parameter

	for {
		pos = strings.TrimLeft(pos, " \t")
		if pos == "" {
			break
		}

		// A '/' always introduces a qualifier, even once a REST_OF_LINE
		// parameter is due — qualifiers may precede it on the line. Only
		// once we're about to read a plain positional token does a due
		// REST_OF_LINE parameter greedily consume everything remaining
		// (qualifier slashes included) and end the parse, matching
		// DCLparse's fsm_allow_rest gate.
		if pos[0] == '/' {
			next, np, lp, rest, err := g.parseQualifier(r, active, nextParam, lastParam, pos[1:])

			// A qualifier the verb doesn't know may belong to a syntax
			// one of the verb's qualifiers switches to later on the line
			// (ANALYZE/GSD/OBJECT): switch now, and try it again.
			if err != nil && active == verb && errors.Is(err, vmserrors.New(vmserrors.CLI_UNRECOGNIZED)) {
				if target, without, ok := g.syntaxLater(r, verb, pos); ok {
					active, nextParam, lastParam, pos = target, 0, nil, without

					continue
				}
			}

			if err != nil {
				return nil, nil, err
			}

			active, nextParam, lastParam, pos = next, np, lp, rest

			continue
		}

		if nextParam < len(active.Parameters) && active.Parameters[nextParam].Type == TypeRestOfLine {
			p := active.Parameters[nextParam]
			val := strings.TrimSpace(pos)
			restAt = len(whole) - len(pos)

			// A CLD's value has its blanks compressed outside quotation
			// marks (VMS 7.1, the probe's T29).
			if g.cld {
				val = commandLine(val, true)
			}

			r.set(p.Name, false, Value{IsString: true, Str: val})
			lastParam = p //nolint:ineffassign
			nextParam++   //nolint:ineffassign
			pos = ""

			break
		}

		// An entry with /assignment= continues in that syntax when its
		// first positional token is "name=": SET NAME=value.
		if nextParam == 0 && lastParam == nil && active.Assignment != "" && isAssignment(pos) && !g.valueKeyword(active, pos) {
			active = g.entries[active.Assignment]

			continue
		}

		if nextParam >= len(active.Parameters) {
			return nil, nil, vmserrors.New(vmserrors.CLI_EXTRAPARAMETER, pos)
		}

		p := active.Parameters[nextParam]

		if isSecurityType(p.Type) {
			vals, rem, err := readSecurityValue(p.Type, pos)
			if err != nil {
				return nil, nil, err
			}

			if p.Type == TypeProtection {
				r.setList(p.Name, vals)
			} else {
				r.set(p.Name, false, vals[0])
			}

			pos = skipSeparator(rem, p.Separator)
			lastParam = p
			nextParam++

			continue
		}

		if (p.List && p.Joinable) || len(active.elementQualifiers(p)) > 0 {
			var (
				vals  []Value
				items []*Result
			)

			vals, items, pos, err = g.readItems(r, active, nextParam, p, pos)
			if err != nil {
				return nil, nil, err
			}

			if p.List {
				r.setList(p.Name, vals)
			} else {
				r.set(p.Name, false, vals[0])
			}

			r.items[p.Name] = items
			lastParam = p
			nextParam++

			continue
		}

		// A keyword type whose keywords take values of their own is read a
		// keyword at a time, each with its value.
		if t := g.valuedType(p.Type, p.TypeName); t != nil {
			vals, rem, err := g.readKeywords(t, pos, false, p.List, r.opts)
			if err != nil {
				return nil, nil, badParameter(err, p.Name)
			}

			pos = skipSeparator(rem, p.Separator)
			lastParam = p
			nextParam++

			if p.List {
				r.setList(p.Name, vals)

				continue
			}

			r.set(p.Name, vals[0].negated, vals[0])

			if kw, _, err := t.lookup(vals[0].Str); err == nil && kw.Syntax != "" {
				if target := g.entries[kw.Syntax]; target.Inherit {
					r.dropQualifiers(active, target, nil, vals[0].typed)
					r.noParametersAfter(target, nextParam)
					active, nextParam = enter(active, target, nextParam)
				} else {
					active, nextParam, lastParam = target, 0, nil
				}
			}

			continue
		}

		if p.List {
			tokens, rem, err := readList(pos, false, elementReader(p.Type))
			if err != nil {
				return nil, nil, badParameter(err, p.Name)
			}

			vals, err := g.resolveList(p.Type, p.TypeName, tokens, r.opts)
			if err != nil {
				return nil, nil, badParameter(err, p.Name)
			}

			pos = skipSeparator(rem, p.Separator)

			r.setList(p.Name, vals)
			lastParam = p
			nextParam++

			continue
		}

		// A keyword that takes a value (KEYWORD=value) ends at its "=".
		sep := p.Separator
		if t := g.types[p.TypeName]; p.Type == TypeKeyword && sep == 0 && t != nil && t.hasValueKeywords() {
			sep = '='
		}

		token, rem, err := readTypedValue(pos, p.Type, sep)
		if err != nil {
			return nil, nil, err
		}

		if p.Single {
			if err := singleValue(token); err != nil {
				return nil, nil, err
			}
		}

		pos = skipSeparator(rem, p.Separator)

		val, redirect, negated, err := g.resolveValue(p.Type, p.TypeName, token, r.opts)
		if err != nil {
			return nil, nil, badParameter(err, p.Name)
		}

		// Its value follows the "=", for the redirected syntax.
		valued, hadValue := p.Type == TypeKeyword && g.takesValue(p.TypeName, val.Str), false
		if valued {
			hadValue = strings.HasPrefix(strings.TrimLeft(pos, " \t"), "=")
			pos = skipSeparator(pos, '=')
		}

		r.set(p.Name, negated, val)
		lastParam = p

		nextParam++

		if target := g.entries[redirect]; target != nil && target.Inherit {
			// A CLD-style syntax goes on from the parameter after this one.
			r.dropQualifiers(active, target, nil, token)
			r.noParametersAfter(target, nextParam)
			active, nextParam = enter(active, target, nextParam)
		} else if redirect != "" {
			active = target
			nextParam = 0
			lastParam = nil

			// A /value keyword written without its "=" leaves the
			// value's parameter empty when its syntax has others after
			// it: SET PROTECTION file is a file with no code, where SET
			// PROTECTION=(code) file is both.
			if valued && !hadValue && len(active.Parameters) > 1 {
				nextParam = 1
			}
		}
	}

	r.entry, r.g = active, g

	if r.paramsDropped {
		return nil, nil, vmserrors.New(vmserrors.CLI_MAXPARM)
	}

	if missing, err := g.checkRequirements(active, r); err != nil {
		return nil, missing, err
	}

	r.Active = active.Name
	r.Image, r.Routine = active.Image, active.Routine
	r.line = buildLine(whole, restAt, r.edits)

	return r, nil, nil
}

// changeTo is parseQualifier's change from active to the syntax target,
// made by trigger, typed as typed: the entry to go on in, its next
// parameter, and the last parameter filled, which a CLD-style syntax
// (Inherit) keeps and a govax one forgets.
func changeTo(r *Result, active, target *Entry, nextParam int, lastParam *Parameter, trigger *Qualifier, typed string) (*Entry, int, *Parameter) {
	r.dropQualifiers(active, target, trigger, typed)

	if trigger != nil {
		if r.triggers == nil {
			r.triggers = map[string]bool{}
		}

		r.triggers[trigger.Name] = true
	}

	r.noParametersAfter(target, nextParam)

	next, np := enter(active, target, nextParam)
	if !target.Inherit {
		lastParam = nil
	}

	return next, np, lastParam
}

// defaultKeywords are the default keywords of the keyword type typeName
// (Keyword.PresentDefault), as values: an entity's value when it is given
// without one, or present by default.
func (g *Grammar) defaultKeywords(typeName string) []Value {
	t := g.types[upcase(typeName)]
	if t == nil {
		return nil
	}

	var vals []Value

	for _, k := range t.Keywords {
		if k.PresentDefault {
			vals = append(vals, Value{IsString: true, IsKeyword: true, Str: k.Name, defaulted: true})
		}
	}

	return vals
}

// defaultFor is the value q takes when it is given without one: its
// default, a $DATETIME default ("TODAY") converted to the absolute time
// it names, as a typed value is, so that an image reading the value with
// CLI$GET_VALUE gets a time $BINTIM reads. A default that won't convert
// is kept as written.
func defaultFor(q *Qualifier, opts *ParseOptions) Value {
	v := *q.Default
	if q.Type != TypeDateTime {
		return v
	}

	if text, err := convertDateTime(v.Str, opts); err == nil {
		v.Str = text
	}

	return v
}

// bareValues are the values a qualifier given without "=value" takes when
// its value is optional (ValueOptional): its default value, else its
// keyword type's default keywords, else none (nil).
func (g *Grammar) bareValues(q *Qualifier) []Value {
	if q.Default != nil {
		return []Value{*q.Default}
	}

	if q.Type == TypeKeyword {
		return g.defaultKeywords(q.TypeName)
	}

	return nil
}

// setBare records q, given (or present by default) without a value, in r
// (in scope's Result when it is a parameter's): with bareValues, or as
// present with no value.
func (g *Grammar) setBare(r *Result, scope *Parameter, q *Qualifier, negated bool) {
	vals := g.bareValues(q)

	switch {
	case scope != nil && vals == nil:
		r.markParamPresent(scope.Name, q.Name, negated)
	case scope != nil:
		r.setParamList(scope.Name, q.Name, negated, vals)
	case vals == nil:
		r.markPresent(q.Name, negated)
	default:
		r.setList(q.Name, vals)
		r.values[upcase(q.Name)].negated = negated
	}
}

// ApplyBatchDefaults makes each qualifier of the command's that is present
// by default in a batch job (Qualifier.Batch, CLD's BATCH clause) and that
// the command doesn't give present, defaulted, as DCL does for a command a
// batch job runs. The caller, which knows the process's mode, calls it.
func (r *Result) ApplyBatchDefaults() {
	if r.entry == nil || r.g == nil {
		return
	}

	for _, q := range r.entry.Qualifiers {
		if q.Batch && q.aliasRef == nil && !r.Present(q.Name) {
			r.g.setBare(r, nil, q, false)
			r.values[upcase(q.Name)].defaulted = true
		}
	}
}

// parseQualifier consumes one "/name" or "/name=value" qualifier (rest
// points just past the leading '/'), applying any /syntax= redirect, and
// returns the (possibly redirected) active entry, its next unfilled
// parameter index, the last-filled parameter to carry forward (unchanged
// unless a redirect happened, in which case it becomes nil — see Parse's own
// doc comment on lastParam), and the remaining unparsed text.
//
// lastParam is whichever positional parameter Parse most recently filled in,
// or nil if none has been filled yet on this command line. When it's non-nil,
// this function tries matching the "/name" token against that parameter's
// own private Qualifiers list first (Phase 23's parameter-scoped
// qualifiers); only when that lookup doesn't find anything does it fall back
// to matching against the active entry's own Qualifiers list, exactly as
// this function always worked before that addition. This ordering is what
// keeps the change purely additive: a grammar that declares no
// parameter-scoped qualifiers at all (every verb/syntax before Phase 23)
// always misses the first lookup and falls straight through to the second,
// unchanged.
func (g *Grammar) parseQualifier(r *Result, active *Entry, nextParam int, lastParam *Parameter, rest string) (
	_ *Entry, _ int, _ *Parameter, _ string, err error,
) {
	name, rest := readBareToken(rest)
	if name == "" {
		return nil, 0, nil, "", vmserrors.New(vmserrors.CLI_NEEDQUALIFIERNAME)
	}

	// scopeParam records which Parameter (if any) the matched qualifier
	// came from, so its matched value can be filed into Result under the
	// right (paramName, qualName) pair instead of the flat entry-level map.
	var (
		q          *Qualifier
		negated    bool
		scopeParam *Parameter
	)

	// The qualifier as typed is kept with what was recorded for it.
	defer func() {
		if err == nil && q != nil {
			r.noteTyped(scopeParam, q.Name, name)
		}
	}()

	if lastParam != nil {
		if q, negated, err = lastParam.qualifier(name); err == nil {
			scopeParam = lastParam
		}
	}

	// A syntax's NOQUALIFIERS takes none (VMS 7.1: %DCL-W-NOQUAL, the
	// qualifier its segment; the probe's S05), nor does a CLD's verb with
	// no QUALIFIER clauses (VMS 7.1's CLI$DCL_PARSE of SEARCH/EDIT, P01;
	// the CDU manual's second example).
	if q == nil && (active.NoQualifiers || g.cld) && len(active.Qualifiers) == 0 {
		return nil, 0, nil, "", vmserrors.NewSegment(vmserrors.CLI_NOQUAL, name)
	}

	if q == nil {
		if q, negated, err = g.matchQualifier(active.Qualifiers, name); err != nil {
			// A positional qualifier placed after the verb, not after one of
			// its parameter's elements, is the whole command's, as DCL has it
			// (MACRO/LIBRARY=(A,B) PROG): filed as an entry-level qualifier.
			pq, pn, perr := matchQualifier(active.positionalQualifiers(), name)
			if perr != nil {
				// One only a parameter takes is in the wrong place:
				// VMS 7.1's DIFFERENCES/CHANGE_BAR was %DCL-W-IVQLOC
				// (testdata/dif116's N49).
				if oq := active.parameterQualifier(name); oq != nil {
					return nil, 0, nil, "", vmserrors.NewSegment(vmserrors.CLI_IVQLOC, oq.Name)
				}

				return nil, 0, nil, "", err
			}

			q, negated = pq, pn
		}
	}

	if negated && q.NoNegate {
		return nil, 0, nil, "", g.notNegatable(q.Name, name)
	}

	// A local qualifier stands only after a parameter's value, where
	// readItems takes it; anywhere else it is out of place.
	if q.Placement == PlaceLocal && scopeParam == nil {
		return nil, 0, nil, "", vmserrors.NewSegment(vmserrors.CLI_IVQLOC, q.Name)
	}

	if q.aliasRef != nil {
		q = q.aliasRef
	}

	// DCL writes a qualifier's value after "=" or ":" (/AFTER=3, /AFTER:3);
	// the VMS debugger's commands favor the colon.
	if strings.HasPrefix(rest, ":") {
		rest = "=" + rest[1:]
	}

	var token string

	haveVal := false

	if strings.HasPrefix(rest, "=") && isSecurityType(q.Type) {
		vals, rem, err := readSecurityValue(q.Type, rest[1:])
		if err != nil {
			return nil, 0, nil, "", err
		}

		switch {
		case scopeParam != nil && q.Type == TypeProtection:
			r.setParamList(scopeParam.Name, q.Name, negated, vals)
		case scopeParam != nil:
			r.setParam(scopeParam.Name, q.Name, negated, vals[0])
		case q.Type == TypeProtection:
			r.setList(q.Name, vals)
			r.values[q.Name].negated = negated
		default:
			r.set(q.Name, negated, vals[0])
		}

		return active, nextParam, lastParam, rem, nil
	}

	if t := g.valuedType(q.Type, q.TypeName); t != nil && strings.HasPrefix(rest, "=") {
		return g.valuedQualifier(r, t, q, negated, scopeParam, active, nextParam, lastParam, rest[1:])
	}

	if strings.HasPrefix(rest, "=") && q.List && q.hasValue() {
		tokens, rem, err := readList(rest[1:], true, elementReader(q.Type))
		if err != nil {
			return nil, 0, nil, "", listError(err, q)
		}

		// A qualifier's list takes "," alone: a "+" is CLI$_NOPAREN, its
		// segment the element before it (VMS 7.1, the probe's A25).
		if g.cld {
			for _, tok := range tokens {
				if i := plusOutsideQuotes(tok); i >= 0 {
					return nil, 0, nil, "", vmserrors.NewSegment(vmserrors.CLI_NOPAREN, tok[:i])
				}
			}
		}

		vals, err := g.resolveList(q.Type, q.TypeName, tokens, r.opts)
		if err != nil {
			return nil, 0, nil, "", vmserrors.Wrap(vmserrors.CLI_BADQUALIFIER, err, q.Name)
		}

		if scopeParam == nil {
			r.setList(q.Name, vals)
			r.values[q.Name].negated = negated
		} else {
			r.setParamList(scopeParam.Name, q.Name, negated, vals)
		}

		// A list qualifier may switch to another syntax once its values
		// are recorded, as a single value's does (DELETE/ENTRY=(19,20)).
		if q.Syntax != "" {
			target, ok := g.entries[q.Syntax]
			if !ok {
				return nil, 0, nil, "", vmserrors.New(vmserrors.CLI_SYNTAXNOTFOUND, q.Name, q.Syntax)
			}

			next, np, lp := changeTo(r, active, target, nextParam, lastParam, q, name)

			return next, np, lp, rem, nil
		}

		return active, nextParam, lastParam, rem, nil
	}

	// A list in parentheses given a CLD's qualifier that takes one value
	// is CLI$_ONEVAL, its segment from the second value on ("\B)\" for
	// /VQ=(A,B): VMS 7.1, the probe's A17, E23); one value in them is
	// that value.
	if strings.HasPrefix(rest, "=(") && g.cld && q.Type != TypeParenthesized && q.Type != TypeACL {
		inner, after, more, ok := oneParenValue(rest[1:])
		if ok && more != "" {
			return nil, 0, nil, "", vmserrors.NewSegment(vmserrors.CLI_ONEVAL, more)
		}

		if ok {
			rest = "=" + inner + after
		}
	}

	if strings.HasPrefix(rest, "=") {
		token, rest, err = readTypedValue(rest[1:], q.Type, 0)
		if err != nil {
			return nil, 0, nil, "", err
		}

		// A file specification's "=" with nothing after it is NULFIL,
		// with no segment (VMS 7.3: DIRECTORY/OUTPUT=, testdata/msg157's
		// D03).
		if token == "" && q.Type == TypeFile {
			return nil, 0, nil, "", vmserrors.New(vmserrors.CLI_NULFIL)
		}

		haveVal = true
	}

	if !q.hasValue() {
		if haveVal {
			return nil, 0, nil, "", vmserrors.New(vmserrors.CLI_NOQUALIFIERVALUE, q.Name)
		}

		if scopeParam != nil {
			r.markParamPresent(scopeParam.Name, q.Name, negated)
		} else {
			if negated {
				q, negated = active.synonymFor(q)
			}

			r.markPresent(q.Name, negated)
			r.forgetSynonyms(active, q.Name)
		}

		if q.Syntax != "" {
			target, ok := g.entries[q.Syntax]
			if !ok {
				return nil, 0, nil, "", vmserrors.New(vmserrors.CLI_SYNTAXNOTFOUND, q.Name, q.Syntax)
			}

			next, np, lp := changeTo(r, active, target, nextParam, lastParam, q, name)

			return next, np, lp, rest, nil
		}

		return active, nextParam, lastParam, rest, nil
	}

	if !haveVal {
		if q.Default != nil {
			if scopeParam != nil {
				r.setParam(scopeParam.Name, q.Name, negated, defaultFor(q, r.opts))
			} else {
				r.set(q.Name, negated, defaultFor(q, r.opts))
			}

			return active, nextParam, lastParam, rest, nil
		}

		// A qualifier's /NO form takes no value, as in DCL: /NOLIBRARY,
		// /NOOUTPUT. It is present and negated, with no value.
		if negated {
			if scopeParam != nil {
				r.markParamPresent(scopeParam.Name, q.Name, true)
			} else {
				r.markPresent(q.Name, true)
			}

			return active, nextParam, lastParam, rest, nil
		}

		// One whose value may be left out is present without it, with its
		// type's default keywords if it has them, and may still change
		// the syntax.
		if q.ValueOptional {
			g.setBare(r, scopeParam, q, false)

			if q.Syntax != "" {
				target, ok := g.entries[q.Syntax]
				if !ok {
					return nil, 0, nil, "", vmserrors.New(vmserrors.CLI_SYNTAXNOTFOUND, q.Name, q.Syntax)
				}

				next, np, lp := changeTo(r, active, target, nextParam, lastParam, q, name)

				return next, np, lp, rest, nil
			}

			return active, nextParam, lastParam, rest, nil
		}

		// The segment is the qualifier as typed, as VMS 7.1 showed it
		// (testdata/sel139's F03, \EXPIRED\ for SET FILE's
		// /EXPIRATION_DATE).
		return nil, 0, nil, "", vmserrors.NewSegment(vmserrors.CLI_VALREQ, upcase(name))
	}

	val, redirect, kwNegated, err := g.resolveValue(q.Type, q.TypeName, token, r.opts)
	if err != nil {
		return nil, 0, nil, "", vmserrors.Wrap(vmserrors.CLI_BADQUALIFIER, err, q.Name)
	}

	if negated {
		kwNegated = negated
	}

	if scopeParam != nil {
		r.setParam(scopeParam.Name, q.Name, kwNegated, val)
	} else {
		r.set(q.Name, kwNegated, val)
	}

	// A keyword value, or the qualifier itself, may switch to another
	// syntax once the value is recorded.
	if redirect == "" {
		redirect = q.Syntax
	}

	if redirect != "" {
		target, ok := g.entries[redirect]
		if !ok {
			return nil, 0, nil, "", vmserrors.New(vmserrors.CLI_SYNTAXNOTFOUND, q.Name, redirect)
		}

		next, np, lp := changeTo(r, active, target, nextParam, lastParam, q, name)

		return next, np, lp, rest, nil
	}

	return active, nextParam, lastParam, rest, nil
}

// valuedQualifier is parseQualifier for a qualifier whose keyword type t
// has keywords that take values of their own: its value (s, after the
// "="), one keyword or a parenthesized list of them, each with its value,
// recorded as parseQualifier records any, and the syntax change a single
// keyword or the qualifier names.
func (g *Grammar) valuedQualifier(r *Result, t *Type, q *Qualifier, negated bool, scopeParam *Parameter,
	active *Entry, nextParam int, lastParam *Parameter, s string,
) (*Entry, int, *Parameter, string, error) {
	vals, rem, err := g.readKeywords(t, s, true, false, r.opts)
	if err != nil {
		return nil, 0, nil, "", err
	}

	if !q.List && len(vals) > 1 {
		return nil, 0, nil, "", vmserrors.NewSegment(vmserrors.CLI_ONEVAL, valuedListSegment(s, q.Name))
	}

	redirect := q.Syntax

	switch {
	case q.List && scopeParam != nil:
		r.setParamList(scopeParam.Name, q.Name, negated, vals)
	case q.List:
		r.setList(q.Name, vals)
		r.values[q.Name].negated = negated
	case scopeParam != nil:
		r.setParam(scopeParam.Name, q.Name, negated || vals[0].negated, vals[0])
	default:
		r.set(q.Name, negated || vals[0].negated, vals[0])
	}

	if !q.List {
		if kw, _, err := t.lookup(vals[0].Str); err == nil && kw.Syntax != "" {
			redirect = kw.Syntax
		}
	}

	if redirect == "" {
		return active, nextParam, lastParam, rem, nil
	}

	target, ok := g.entries[redirect]
	if !ok {
		return nil, 0, nil, "", vmserrors.New(vmserrors.CLI_SYNTAXNOTFOUND, q.Name, redirect)
	}

	next, np, lp := changeTo(r, active, target, nextParam, lastParam, q, q.Name)

	return next, np, lp, rem, nil
}

// resolveValue type-checks token against typ (and, for TypeKeyword,
// typeName's keyword list), returning the resulting Value and, for a
// matched keyword that itself carries /syntax=, the Entry name to redirect
// into.
func (g *Grammar) resolveValue(typ ValueType, typeName string, token string, opts *ParseOptions) (val Value, redirect string, negated bool, err error) {
	switch typ {
	case TypeInteger:
		n, err := parseDCLInteger(token)
		if err != nil {
			return Value{}, "", false, err
		}

		return Value{Int: n}, "", false, nil

	case TypeKeyword:
		t, ok := g.types[typeName]
		if !ok {
			return Value{}, "", false, vmserrors.New(vmserrors.CLI_UNKNOWNTYPE, typeName)
		}

		kw, neg, err := t.lookup(token)
		if err != nil {
			return Value{}, "", false, err
		}

		if neg && kw.NoNegate {
			return Value{}, "", false, g.notNegatable(kw.Name, token)
		}

		return Value{IsString: true, IsKeyword: true, Str: kw.Name, negated: neg, typed: token, text: token}, kw.Syntax, neg, nil

	case TypeNumber:
		n, err := parseNumber(token)
		if err != nil {
			return Value{}, "", false, err
		}

		text := strconv.FormatInt(n, 10)
		opts.edit(token, text)

		return Value{IsString: true, Str: text, Int: n}, "", false, nil

	case TypeDateTime, TypeDeltaTime, TypeDCLExpression:
		var text string

		switch typ {
		case TypeDateTime:
			text, err = convertDateTime(token, opts)
			opts.edit(token, text)
		case TypeDeltaTime:
			text, err = convertDeltaTime(token)
		default:
			text, err = convertExpression(token, opts)
		}

		if err != nil {
			return Value{}, "", false, err
		}

		return Value{IsString: true, Str: text}, "", false, nil

	case TypeFile:
		if !DirectoryClosed(token) {
			// The segment stops at a version's ";" (VMS 7.1: DELETE
			// DCL[X.TXT;1 showed \DCL[X.TXT\; testdata/err113's round 2).
			segment, _, _ := strings.Cut(upcase(token), ";")

			return Value{}, "", false, vmserrors.NewSegment(vmserrors.CLI_DIRECT, segment)
		}

		return Value{IsString: true, Str: token}, "", false, nil

	default: // TypeAny, TypeName, TypeString, TypeRestOfLine, TypeExpression, TypeSwitch
		return Value{IsString: true, Str: token}, "", false, nil
	}
}

// badParameter is err, a parameter's value DCL refused, as the command's
// error: CLI$_BADPARAMETER naming the parameter, but for a file
// specification's CLI$_DIRECT, which DCL gives alone (TypeFile).
func badParameter(err error, name string) error {
	var e vmserrors.VMSError
	if errors.As(err, &e) && e.Status == vmserrors.CLI_DIRECT {
		return err
	}

	return vmserrors.Wrap(vmserrors.CLI_BADPARAMETER, err, name)
}

// DirectoryClosed reports whether spec, a file specification, closes each
// directory it opens: a "[" (or "<") outside quotes has a "]" (or ">")
// after it. A quoted host name is taken as it is.
func DirectoryClosed(spec string) bool {
	quoted := false

	for i := 0; i < len(spec); i++ {
		switch c := spec[i]; {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '[' || c == '<':
			closer := byte(']')
			if c == '<' {
				closer = '>'
			}

			end := strings.IndexByte(spec[i+1:], closer)
			if end < 0 {
				return false
			}

			i += end + 1
		}
	}

	return true
}

// resolveList type-checks each element of a list value, as resolveValue
// does for a single one. A keyword element can't be negated, and can't
// redirect parsing (a /syntax= keyword in a list would be meaningless).
func (g *Grammar) resolveList(typ ValueType, typeName string, tokens []string, opts *ParseOptions) ([]Value, error) {
	vals := make([]Value, 0, len(tokens))

	for _, tok := range tokens {
		val, _, negated, err := g.resolveValue(typ, typeName, tok, opts)
		if err != nil {
			return nil, err
		}

		if negated {
			return nil, g.notNegatable(tok, tok)
		}

		vals = append(vals, val)
	}

	return vals, nil
}

// checkRequirements matches DCLcheck_requirements: every required
// parameter must have been seen, every qualifier present by default that
// the line leaves out is filled in, and no DISALLOW expression may be
// true (disallow.go).
func (g *Grammar) checkRequirements(active *Entry, r *Result) (*Parameter, error) {
	for _, p := range active.Parameters {
		if p.required() && !r.Present(p.Name) && (p.Unless == "" || !r.Present(p.Unless)) {
			return p, vmserrors.New(vmserrors.CLI_MISSINGPARAMETER, p.Name)
		}
	}

	for _, q := range active.Qualifiers {
		if q.aliasRef != nil {
			continue
		}

		if !r.Present(q.Name) && q.PresentDefault {
			g.setBare(r, nil, q, false)
			r.values[q.Name].defaulted = true
		}
	}

	// A CLD's parameter with VALUE(DEFAULT=) left out has that value,
	// defaulted (unconfirmed: the probe didn't ask).
	for _, p := range active.Parameters {
		if g.cld && !r.Present(p.Name) && p.Default != nil {
			r.set(p.Name, false, *p.Default)
			r.values[p.Name].defaulted = true
		}
	}

	// A keyword parameter present by default has its type's default
	// keywords.
	for _, p := range active.Parameters {
		if r.Present(p.Name) || !p.PresentDefault || p.Type != TypeKeyword {
			continue
		}

		if vals := g.defaultKeywords(p.TypeName); vals != nil {
			r.setList(p.Name, vals)
			r.values[p.Name].defaulted = true
		}
	}

	// Each parameter's own private qualifiers (Phase 23) get the same
	// missing-but-defaulted treatment as the entry-level ones just above,
	// just filed into the parameter-scoped side of Result instead.
	for _, p := range active.Parameters {
		for _, q := range p.Qualifiers {
			if q.aliasRef != nil {
				continue
			}

			if !r.ParamPresent(p.Name, q.Name) && q.PresentDefault && q.Default != nil {
				r.setParam(p.Name, q.Name, false, *q.Default)
				r.paramValues[upcase(p.Name)][upcase(q.Name)].defaulted = true
			}
		}
	}

	for _, d := range active.Disallows {
		if err := d.check(r); err != nil {
			return nil, err
		}
	}

	return nil, nil
}

// parseDCLInteger parses a $integer token, matching DCLatoi: decimal
// digits, an optional trailing K/M/G multiplier suffix, and any '-'
// character (not just a leading one) flips the sign of that multiplier —
// replicated as-is since this is the DCL engine's own tool-input parsing,
// not VAX ISA behavior.
func parseDCLInteger(token string) (int64, error) {
	if token == "" {
		return 0, nil
	}

	mult := int64(1)
	digits := token

	switch token[len(token)-1] {
	case 'K':
		mult = 1024
		digits = token[:len(token)-1]

	case 'M':
		mult = 1024000
		digits = token[:len(token)-1]

	case 'G':
		mult = 1024000000
		digits = token[:len(token)-1]
	}

	var v int64

	for i := 0; i < len(digits); i++ {
		ch := digits[i]

		switch {
		case ch == '-':
			mult = -mult

		case ch >= '0' && ch <= '9':
			v = v*10 + int64(ch-'0')

		default:
			return 0, vmserrors.New(vmserrors.CLI_BADINTEGER, token)
		}
	}

	return v * mult, nil
}

// upcaseOutsideQuotes upcases every character not inside a double-quoted
// substring. A prior version of this function also truncated the
// line at an unquoted ';', but the real DCLupcase does no such thing (it
// only tracks quote state and upcases outside it) -- that truncation was a
// plain porting bug, found while implementing docs/planning/PHASE-23 - Files-11
// console cmds.md's DELETE (subtask 6): unquoted ';' is exactly how an ODS-2
// file version is written (e.g. "FOO.TXT;1"), so it silently ate every file
// spec's version field before Parse ever saw it. Fixed to match the real C
// source exactly, per CLAUDE.md's bug-fixing policy (a clear, obvious logic
// error contradicting this function's own "direct port" doc comment, not an
// ISA/
// hardware fidelity question).
func upcaseOutsideQuotes(s string) string {
	var b strings.Builder

	inQuote := false

	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '"' {
			inQuote = !inQuote
		}

		if inQuote {
			b.WriteByte(ch)
		} else if ch >= 'a' && ch <= 'z' {
			b.WriteByte(ch - 32)
		} else {
			b.WriteByte(ch)
		}
	}

	return b.String()
}

// syntaxLater looks along line for a qualifier of verb that switches to
// another syntax (a value-less /syntax= qualifier, such as ANALYZE's
// /OBJECT). Real DCL applies such a qualifier to the whole command,
// wherever it is on the line; the parser, which reads left to right,
// switches only when it reaches it. When a qualifier before it is one only
// the new syntax knows, Parse calls this to switch early: it marks the
// switching qualifier present and returns its syntax and the line without
// it. Quoted text is skipped.
func (g *Grammar) syntaxLater(r *Result, verb *Entry, line string) (*Entry, string, bool) {
	inQuote := false

	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '"':
			inQuote = !inQuote

			continue
		case inQuote || line[i] != '/':
			continue
		}

		name, rest := readBareToken(line[i+1:])
		if name == "" || strings.HasPrefix(rest, "=") {
			continue
		}

		q, negated, err := matchQualifier(verb.Qualifiers, name)
		if err != nil || negated || q.Syntax == "" || q.hasValue() {
			continue
		}

		target, ok := g.entries[q.Syntax]
		if !ok {
			return nil, "", false
		}

		// A CLD-style syntax is changed to only where the line names it.
		if target.Inherit {
			continue
		}

		r.markPresent(q.Name, false)

		return target, line[:i] + rest, true
	}

	return nil, "", false
}

// valueKeyword reports whether s, the rest of a command line, starts
// with "KEYWORD=" for a /value keyword of active's first parameter's
// type, spelled out in full: SET PROMPT="text" is the PROMPT keyword, not
// an assignment to a symbol named PROMPT (while SET P=1 still is one).
func (g *Grammar) valueKeyword(active *Entry, s string) bool {
	if len(active.Parameters) == 0 || active.Parameters[0].Type != TypeKeyword {
		return false
	}

	name, _ := readBareToken(strings.TrimLeft(s, " \t"))

	t := g.types[active.Parameters[0].TypeName]
	if t == nil {
		return false
	}

	for _, k := range t.Keywords {
		if k.Value && k.Name == name {
			return true
		}
	}

	return false
}

// takesValue reports whether keyword name of type typeName is a /value
// keyword.
func (g *Grammar) takesValue(typeName, name string) bool {
	t := g.types[typeName]
	if t == nil {
		return false
	}

	for _, k := range t.Keywords {
		if k.Name == name {
			return k.Value
		}
	}

	return false
}

// readBareToken reads a run of characters up to the next '=', ':', '/',
// whitespace, or end of string — used for verb and qualifier names, which
// are never quoted.
func readBareToken(s string) (token, rest string) {
	i := 0
	for i < len(s) {
		switch s[i] {
		case '=', ':', '/', ',', ' ', '\t':
			return s[:i], s[i:]
		}

		i++
	}

	return s, ""
}

// readValueToken reads one parameter/qualifier value: a double-quoted
// string (returned with quotes stripped, case preserved by
// upcaseOutsideQuotes having skipped it) or a bare token running up to the
// next '/', whitespace, or end of string.
func readValueToken(s string) (token, rest string, err error) {
	s = strings.TrimLeft(s, " \t")
	if strings.HasPrefix(s, `"`) {
		// Two quotation marks inside stand for one (VMS 7.1, the probe's
		// T28).
		var b strings.Builder

		for i := 1; i < len(s); i++ {
			if s[i] != '"' {
				b.WriteByte(s[i])

				continue
			}

			if i+1 < len(s) && s[i+1] == '"' {
				b.WriteByte('"')
				i++

				continue
			}

			return b.String(), s[i+1:], nil
		}

		// A string with no closing quotation mark runs to the end of
		// the line, as in DCL: COPY "T.TXT Y.TXT is one parameter, and
		// DCL asks for the second (VMS 7.3, testdata/msg157's D08).
		return b.String(), "", nil
	}

	i := 0
	for i < len(s) {
		switch s[i] {
		case '/', ' ', '\t':
			return s[:i], s[i:], nil
		}

		i++
	}

	return s, "", nil
}

// readList reads a comma-separated list value from s: elements separated
// by commas, with optional whitespace on either side of each comma. Each
// element is a double-quoted string (quotes stripped, so it may contain
// commas, slashes, or spaces) or a bare token running up to the next
// ',', '/', whitespace, or end of string.
//
// When paren is set (a qualifier value), s may instead start with "(",
// in which case the list runs to the matching ")", ')' also ends a bare
// element, and whitespace may follow "(" or precede ")". Without "(" a
// qualifier's value is a single element, as in DCL, where "/X=A,B" means
// /X=A followed by a second parameter-list element.
func readList(s string, paren bool, element elementFunc) (tokens []string, rest string, err error) {
	orig := s
	s = strings.TrimLeft(s, " \t")

	if paren {
		if !strings.HasPrefix(s, "(") {
			tok, rem, err := element(s, false)
			if err != nil {
				return nil, "", err
			}

			if tok == "" {
				return nil, "", vmserrors.New(vmserrors.CLI_EMPTYELEMENT, orig)
			}

			return []string{tok}, rem, nil
		}

		s = s[1:]
	}

	for {
		s = strings.TrimLeft(s, " \t")

		tok, rem, err := element(s, paren)
		if err != nil {
			return nil, "", err
		}

		if tok == "" && !strings.HasPrefix(s, `""`) {
			return nil, "", vmserrors.New(vmserrors.CLI_EMPTYELEMENT, orig)
		}

		tokens = append(tokens, tok)

		after := strings.TrimLeft(rem, " \t")
		if strings.HasPrefix(after, ",") {
			s = after[1:]

			continue
		}

		if paren {
			if !strings.HasPrefix(after, ")") {
				return nil, "", vmserrors.New(vmserrors.CLI_NEEDPAREN)
			}

			return tokens, after[1:], nil
		}

		return tokens, rem, nil
	}
}

// readListElement reads one element of a list for readList.
//
// Inside a value's parentheses an element can't open parentheses of its
// own: VMS answers /PARAMETERS=(A,(D=1,E=2)) with %DCL-W-VALREQ.
func readListElement(s string, paren bool) (token, rest string, err error) {
	if strings.HasPrefix(s, `"`) {
		return readValueToken(s)
	}

	if paren && strings.HasPrefix(s, "(") {
		return "", "", bareError{vmserrors.New(vmserrors.CLI_VALREQ)}
	}

	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ',', '/', ' ', '\t':
			return s[:i], s[i:], nil

		case ')':
			if paren {
				return s[:i], s[i:], nil
			}
		}
	}

	return s, "", nil
}

// bareError is a refusal of a qualifier's value that VMS reports alone,
// not under %DCL-E-BADQUALIFIER.
type bareError struct{ error }

// Unwrap gives the refusal itself.
func (e bareError) Unwrap() error { return e.error }

// listError is readList's refusal of qualifier q's value: under
// %DCL-E-BADQUALIFIER, or alone when it's a bareError.
func listError(err error, q *Qualifier) error {
	var bare bareError
	if errors.As(err, &bare) {
		return bare.error
	}

	return vmserrors.Wrap(vmserrors.CLI_BADQUALIFIER, err, q.Name)
}

// splitJoinedValue splits s, what follows a positional qualifier's name in a
// /joinable list, at a + that ends its plain value ("=M05+SUMA" is "=M05"
// and "+SUMA"); a value in parentheses or quotes, or one that a /, a comma,
// or a blank ends first, comes back whole, with "".
func splitJoinedValue(s string) (string, string) {
	if !strings.HasPrefix(s, "=") || strings.HasPrefix(s, "=(") || strings.HasPrefix(s, `="`) {
		return s, ""
	}

	if end := strings.IndexAny(s, "+/, \t"); end > 0 && s[end] == '+' {
		return s[:end], s[end:]
	}

	return s, ""
}

// readItems reads a list parameter whose elements can each carry
// positional qualifiers ("MAIN,MYLIB/LIBRARY,OPTS/OPTIONS"). Each
// element's positional qualifiers go into its own Result. Any other
// qualifier between elements is parsed as parseQualifier would parse it
// after the parameter, so "A/MAP,B" works as DCL allows; one that switches
// to another syntax there is an error.
func (g *Grammar) readItems(r *Result, active *Entry, nextParam int, p *Parameter, s string) ([]Value, []*Result, string, error) {
	var (
		tokens []string
		items  []*Result
	)

	orig := s
	positional := active.elementQualifiers(p)

	// A keyword type whose keywords take values is read a keyword at a
	// time, with its value, into valued.
	valuedType := g.valuedType(p.Type, p.TypeName)

	var valued []Value

	for {
		s = strings.TrimLeft(s, " \t")

		// A parameter that isn't a list has one value, read as any
		// single value is; a list's elements end at a comma too.
		var (
			tok, rem string
			err      error
		)

		switch {
		case valuedType != nil:
			var v Value

			if v, rem, err = g.readKeyword(valuedType, s, false, r.opts); err == nil {
				valued = append(valued, v)
				tok = v.Str
			}
		case p.List:
			tok, rem, err = readListElement(s, false)
		default:
			tok, rem, err = readTypedValue(s, p.Type, p.Separator)
		}

		if err != nil {
			return nil, nil, "", err
		}

		// In a /joinable list a bare element ends at a "+" too. (A quoted
		// one has ended at its closing quote.)
		if plus := strings.IndexByte(tok, '+'); p.Joinable && valuedType == nil && plus >= 0 && !strings.HasPrefix(s, `"`) {
			tok, rem = tok[:plus], s[plus:]
		}

		if tok == "" && !strings.HasPrefix(s, `""`) {
			return nil, nil, "", vmserrors.New(vmserrors.CLI_EMPTYELEMENT, orig)
		}

		item := newResult()
		item.opts = r.opts

		for {
			after := strings.TrimLeft(rem, " \t")
			if !strings.HasPrefix(after, "/") {
				break
			}

			name, _ := readBareToken(after[1:])

			// In a /joinable list a + ends the qualifier and joins the next
			// element: MACRO LIB/LIBRARY+PROG.
			if plus := strings.IndexByte(name, '+'); p.Joinable && plus >= 0 {
				name = name[:plus]
			}

			if q, negated, err := g.matchQualifier(positional, name); err == nil {
				// In a /joinable list a + ends a plain value too and joins
				// the next element: MACRO SUMP/UPDATE=M05+SUMA.
				value, held := after[1+len(name):], ""
				if p.Joinable {
					value, held = splitJoinedValue(value)
				}

				if rem, err = g.itemQualifier(item, q, negated, value, name); err != nil {
					return nil, nil, "", err
				}

				if v, ok := item.values[q.Name]; ok {
					v.typed = name
				}

				rem += held

				continue
			}

			next, _, _, rest, err := g.parseQualifier(r, active, nextParam, p, after[1:])
			if err != nil {
				return nil, nil, "", err
			}

			if next != active {
				return nil, nil, "", vmserrors.New(vmserrors.CLI_BADQUALIFIER, name)
			}

			rem = rest
		}

		tokens = append(tokens, tok)
		items = append(items, item)

		after := strings.TrimLeft(rem, " \t")
		item.joined = p.Joinable && strings.HasPrefix(after, "+")

		if !p.List || !strings.HasPrefix(after, ",") && !item.joined {
			if valuedType != nil {
				return valued, items, rem, nil
			}

			vals, err := g.resolveList(p.Type, p.TypeName, tokens, r.opts)
			if err != nil {
				return nil, nil, "", badParameter(err, p.Name)
			}

			return vals, items, rem, nil
		}

		s = after[1:]
	}
}

// itemQualifier records a positional qualifier (rest is what follows its
// name) in its element's Result, and returns what follows it.
func (g *Grammar) itemQualifier(item *Result, q *Qualifier, negated bool, rest, typed string) (string, error) {
	if negated && q.NoNegate {
		return "", g.notNegatable(q.Name, typed)
	}

	if !strings.HasPrefix(rest, "=") {
		switch {
		case !q.hasValue():
			item.markPresent(q.Name, negated)
		case q.Default != nil:
			item.set(q.Name, negated, defaultFor(q, item.opts))
		case negated:
			// A /NO form takes no value (parseQualifier).
			item.markPresent(q.Name, true)
		case q.ValueOptional:
			g.setBare(item, nil, q, false)
		default:
			return "", vmserrors.NewSegment(vmserrors.CLI_VALREQ, q.Name)
		}

		return rest, nil
	}

	if !q.hasValue() {
		return "", vmserrors.New(vmserrors.CLI_NOQUALIFIERVALUE, q.Name)
	}

	if isSecurityType(q.Type) {
		vals, rem, err := readSecurityValue(q.Type, rest[1:])
		if err != nil {
			return "", err
		}

		if q.Type == TypeProtection {
			item.setList(q.Name, vals)
			item.values[q.Name].negated = negated
		} else {
			item.set(q.Name, negated, vals[0])
		}

		return rem, nil
	}

	if t := g.valuedType(q.Type, q.TypeName); t != nil {
		vals, rem, err := g.readKeywords(t, rest[1:], true, false, item.opts)
		if err != nil {
			return "", err
		}

		if !q.List && len(vals) > 1 {
			return "", vmserrors.NewSegment(vmserrors.CLI_ONEVAL, valuedListSegment(rest[1:], q.Name))
		}

		if q.List {
			item.setList(q.Name, vals)
			item.values[q.Name].negated = negated
		} else {
			item.set(q.Name, negated || vals[0].negated, vals[0])
		}

		return rem, nil
	}

	if q.List {
		tokens, rem, err := readList(rest[1:], true, elementReader(q.Type))
		if err != nil {
			return "", listError(err, q)
		}

		vals, err := g.resolveList(q.Type, q.TypeName, tokens, item.opts)
		if err != nil {
			return "", vmserrors.Wrap(vmserrors.CLI_BADQUALIFIER, err, q.Name)
		}

		item.setList(q.Name, vals)
		item.values[q.Name].negated = negated

		return rem, nil
	}

	// An entry's local or positional qualifier's value ends at a comma
	// too, which ends the element it follows ("X/LP=V1,W"), as CLD's
	// placements have it. A parameter's own (/parameter=) reads its value
	// as any other, so a file specification's "[1,4]" stays whole there
	// (FORTRAN A/OBJECT=...).
	read := readListElement
	if q.Positional {
		read = func(s string, _ bool) (string, string, error) { return readTypedValue(s, q.Type, 0) }
	}

	token, rem, err := read(rest[1:], false)
	if err != nil {
		return "", err
	}

	val, _, _, err := g.resolveValue(q.Type, q.TypeName, token, item.opts)
	if err != nil {
		return "", vmserrors.Wrap(vmserrors.CLI_BADQUALIFIER, err, q.Name)
	}

	item.set(q.Name, negated, val)

	return rem, nil
}

// singleValue refuses a /single parameter's value that is a list: a comma
// outside quotes is DCL's %DCL-W-NOLIST, its segment the value up to the
// comma and the name that follows it, as VMS 7.1 showed one:
//
//	%DCL-W-NOLIST, list of parameter values not allowed - check use of comma (,)
//	 \PROT93$DISK:[PROT93.ACE]L1.DAT,PROT93$DISK\
func singleValue(token string) error {
	quoted := false

	for i := 0; i < len(token); i++ {
		switch token[i] {
		case '"':
			quoted = !quoted
		case ',':
			if quoted {
				continue
			}

			end := i + 1
			for end < len(token) && isSymbolChar(token[end]) {
				end++
			}

			return vmserrors.NewSegment(vmserrors.CLI_NOLIST, strings.ToUpper(token[:end]))
		}
	}

	return nil
}

// isSymbolChar reports whether c can be part of a name in DCL's segment
// of a value: a letter, a digit, "$", or "_".
func isSymbolChar(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '$' || c == '_'
}

// notNegatable is the refusal of an entity that can't be negated given
// with NO, typed as typed: in a CLD's table VMS's CLI$_NOTNEG, its
// segment as typed (VMS 7.1, Part B's B.2, 11); in govax's own grammars
// their CLI_NONEGATE, naming it.
func (g *Grammar) notNegatable(name, typed string) error {
	if g.cld {
		return vmserrors.NewSegment(vmserrors.CLI_NOTNEG, typed)
	}

	return vmserrors.New(vmserrors.CLI_NONEGATE, name)
}

// noteTyped keeps the qualifier name as typed with what the parse recorded
// for it, in the command's values or, scope not nil, that parameter's.
func (r *Result) noteTyped(scope *Parameter, name, typed string) {
	var (
		v  *matchedValue
		ok bool
	)

	if scope != nil {
		v, ok = r.paramValue(scope.Name, name)
	} else {
		v, ok = r.values[upcase(name)]
	}

	if ok {
		v.typed = typed

		r.typedCount++
		v.seq = r.typedCount
	}
}

// Last returns which of the named qualifiers of the command (not a
// parameter's) the line gave last, "" if it gave none of them: for a
// command whose qualifiers are one setting, the last one typed counting
// (DEFINE/PROCESS/JOB is /JOB, as VMS 7.1 took it: testdata/dcl211's
// C04 to C08). A negated one counts as typed.
func (r *Result) Last(names ...string) string {
	last, seq := "", 0

	for _, name := range names {
		if v, ok := r.values[upcase(name)]; ok && v.present && !v.defaulted && v.seq > seq {
			last, seq = upcase(name), v.seq
		}
	}

	return last
}

// dropQualifiers is a CLD-style syntax change's effect on the qualifiers
// given before it: when the syntax "to" replaces "from"'s qualifiers (it
// has its own, or NOQUALIFIERS), those the line gave before the change,
// but trigger, the one that made it, are forgotten, and the parse goes on
// with CLI$_IGNQUAL, its segment the item that changed the syntax as typed
// (VMS 7.1: the probe's K04, S04, S06; Part B's B.4). A govax syntax
// (without Inherit) keeps them, as it always has.
func (r *Result) dropQualifiers(from, to *Entry, trigger *Qualifier, typed string) {
	if !to.Inherit || len(to.Qualifiers) == 0 && !to.NoQualifiers {
		return
	}

	dropped := false

	for _, q := range from.Qualifiers {
		if q == trigger || trigger != nil && q == trigger.aliasRef {
			continue
		}

		if v, ok := r.values[q.Name]; ok && v.present && !v.defaulted {
			delete(r.values, q.Name)

			// One that changed the syntax itself goes without a word (VMS
			// 7.1: QS/XI/XQ/C, the probe's S11).
			dropped = dropped || !r.triggers[q.Name]
		}
	}

	if dropped {
		r.Info = append(r.Info, vmserrors.NewSegment(vmserrors.CLI_IGNQUAL, typed))
	}
}

// verbFor is the entry a line's first word, token, means: opts.Verb's when
// the caller matched it already, else the grammar's match.
func (g *Grammar) verbFor(token string, opts *ParseOptions) (*Entry, error) {
	if opts == nil || opts.Verb == "" {
		return g.matchVerb(token)
	}

	e, ok := g.entries[upcase(opts.Verb)]
	if !ok || !e.IsVerb {
		return nil, unrecognizedError("verb", token)
	}

	if e.aliasRef != nil {
		return e.aliasRef, nil
	}

	return e, nil
}

// plusOutsideQuotes is the index of the first "+" in s outside quotation
// marks, or -1.
func plusOutsideQuotes(s string) int {
	quoted := false

	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			quoted = !quoted
		case '+':
			if !quoted {
				return i
			}
		}
	}

	return -1
}

// valuedListSegment is CLI$_ONEVAL's segment for s, a list of keywords
// with values given a qualifier that takes one: from the second
// keyword's value on, as VMS 7.1 named it ("\1)\" for SET
// MAGTAPE/SKIP=(FILES:1,BLOCK:1): testdata/mag202's K04), or from the
// second keyword on when it has no value ("\B)\", as a CLD's qualifier
// names it). name, the qualifier's, when s isn't such a list.
func valuedListSegment(s, name string) string {
	_, _, more, ok := oneParenValue(strings.TrimLeft(s, " \t"))
	if !ok || more == "" {
		return name
	}

	if i := strings.IndexAny(more, ":="); i >= 0 && i < strings.IndexAny(more, ",)") {
		return more[i+1:]
	}

	return more
}

// oneParenValue reads s, a value in parentheses: its first element (to a
// comma at its own depth, or its ")"), what follows the ")", and, when
// there are more elements, the text from the second to the ")" ("B)" of
// "(A,B)"). ok is false when the ")" isn't there.
func oneParenValue(s string) (first, after, more string, ok bool) {
	end, found := matchingParen(s)
	if !found {
		return "", "", "", false
	}

	depth, quoted := 0, false

	for i := 1; i < end; i++ {
		switch c := s[i]; {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ',' && depth == 0:
			return s[1:i], s[end+1:], s[i+1 : end+1], true
		}
	}

	return s[1:end], s[end+1:], "", true
}

// matchQualifier resolves name among quals, by the rule of the grammar's
// kind: govax's own grammars' (any unambiguous abbreviation,
// matchQualifier's), or in a CLD's table VMS's, where a name of four
// letters or more is matched by its first four alone, the first such
// qualifier in the table's order taken (VMS 7.1 took /ABCDF for ABCDE, the
// probe's E05), NO before it negating.
func (g *Grammar) matchQualifier(quals []*Qualifier, name string) (*Qualifier, bool, error) {
	if !g.cld || len(name) < 4 {
		return matchQualifier(quals, name)
	}

	four := func(token string) *Qualifier {
		if len(token) < 4 {
			return nil
		}

		for _, q := range quals {
			if len(q.Name) >= 4 && q.Name[:4] == token[:4] {
				return q
			}
		}

		return nil
	}

	if q := four(name); q != nil {
		return q, false, nil
	}

	if rest, ok := strings.CutPrefix(name, "NO"); ok {
		if q := four(rest); q != nil {
			return q, true, nil
		}
	}

	return matchQualifier(quals, name)
}

// noParametersAfter notes a change to the syntax "to" that takes no
// parameters (NOPARAMETERS) after nextParam of them were given: the
// command is then CLI$_MAXPARM, with no segment (Result.paramsDropped).
func (r *Result) noParametersAfter(to *Entry, nextParam int) {
	if to.Inherit && to.NoParameters && nextParam > 0 {
		r.paramsDropped = true
	}
}
