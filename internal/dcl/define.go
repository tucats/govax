package dcl

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// ParseGrammar parses grammar-definition text. This is
// loosely based on the Digital Command Language (DCL)
// grammar specification, and is used by the bootdata
// files, such as "console.dcl" and "debug.dcl".
//
// The dialect supports "grammar", "verb", "syntax",
// "type", "keyword", "qualifier", "parameter", "disallow" (with
// "/conflict" after its expression for VMS's CLI$_CONFLICT), and
// "synonym" statements, and in a verb or syntax "noparameters",
// "noqualifiers", and "nodisallows" (CLD's NOPARAMETERS, NOQUALIFIERS,
// NODISALLOWS, which matter to a syntax with /inherit). A parameter's
// /unless=QUALIFIER makes a required one optional when the line gives
// that qualifier. It supports "!"
// for line comments, and "-" as a line-continuation operator.
func ParseGrammar(text string) (*Grammar, error) {
	var (
		g       *Grammar
		cur     *Entry
		curType *Type
	)

	lines := joinContinuations(text)
	for lineNo, stmt := range lines {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" || strings.HasPrefix(stmt, "!") {
			continue
		}

		directive, name, switches, err := tokenizeStatement(stmt)
		if err != nil {
			return nil, lineError(err, lineNo+1)
		}

		switch directive {
		case grammarTOKEN:
			g = newGrammar(name)
			cur, curType = nil, nil

		case endTOKEN:
			// No further statements expected; nothing to reset.

		case typeTOKEN:
			if g == nil {
				return nil, vmserrors.New(vmserrors.CLI_OUTSIDE, lineNo+1, "TYPE", "a grammar")
			}

			curType = &Type{Name: name}
			g.types[upcase(name)] = curType
			cur = nil

		case keywordTOKEN:
			if curType == nil {
				return nil, vmserrors.New(vmserrors.CLI_OUTSIDE, lineNo+1, "KEYWORD", "a TYPE")
			}

			kw := &Keyword{Name: upcase(name)}

			for k, v := range switches {
				switch k {
				case syntaxTOKEN:
					kw.Syntax = upcase(v)

				case nonegatableTOKEN:
					kw.NoNegate = true

				case negatableTOKEN:
					// A keyword here is negatable unless /nonegatable says
					// otherwise; /negatable says so (CLD's default is the
					// other way).

				case labelTOKEN:
					kw.Label = upcase(v)

				case presentTOKEN:
					kw.PresentDefault = true

				case valueTOKEN:
					kw.Value = true

				// A keyword's own value (CLD's KEYWORD ... VALUE(...)):
				// its type, a list, required, or its default.
				case typeTOKEN:
					kw.ValueType, kw.ValueTypeName = valueTypeNamed(v)

				case listTOKEN:
					kw.ValueList = true

				case requiredTOKEN:
					kw.ValueRequired = true

				case defaultTOKEN:
					kw.ValueDefault = defaultValue(v)

				default:
					err = vmserrors.New(vmserrors.CLI_BADSWITCH, "keyword", k)
				}

				if err != nil {
					return nil, lineError(err, lineNo+1)
				}
			}

			if err := checkKeywordValue(kw); err != nil {
				return nil, lineError(err, lineNo+1)
			}

			curType.Keywords = append(curType.Keywords, kw)

		case verbTOKEN, syntaxTOKEN:
			if g == nil {
				return nil, vmserrors.New(vmserrors.CLI_OUTSIDE, lineNo+1, directive, "a grammar")
			}

			e := &Entry{Name: upcase(name), IsVerb: directive == verbTOKEN}

			for k, v := range switches {
				switch k {
				case aliasTOKEN:
					e.Alias = upcase(v)

				case assignmentTOKEN:
					e.Assignment = upcase(v)

				case imageTOKEN:
					e.Image = v

				case inheritTOKEN:
					if e.IsVerb {
						err = vmserrors.Reason(fmt.Sprintf("verb %s: /inherit belongs to a syntax", e.Name))
					}

					e.Inherit = true

				default:
					err = vmserrors.New(vmserrors.CLI_BADSWITCH, directive, k)
				}

				if err != nil {
					return nil, lineError(err, lineNo+1)
				}
			}

			if _, exists := g.entries[e.Name]; exists {
				return nil, vmserrors.New(vmserrors.CLI_REDEFINED, lineNo+1, directive, e.Name)
			}

			g.entries[e.Name] = e
			if e.IsVerb {
				g.verbOrder = append(g.verbOrder, e)
			}

			cur, curType = e, nil

		case parameterTOKEN:
			if cur == nil {
				return nil, vmserrors.New(vmserrors.CLI_OUTSIDE, lineNo+1, parameterTOKEN, "a VERB/SYNTAX")
			}

			if err := checkSwitches("parameter", switches, parameterSwitches); err != nil {
				return nil, lineError(err, lineNo+1)
			}

			p := &Parameter{Name: upcase(name), Label: upcase(switches[labelTOKEN])}
			if err := applyValueSwitches(switches, &p.Type, &p.TypeName, &p.Default); err != nil {
				return nil, lineError(err, lineNo+1)
			}

			_, p.PresentDefault = switches[presentTOKEN]

			if prompt, ok := switches[promptTOKEN]; ok {
				p.Prompt = prompt
			}

			_, p.List = switches[listTOKEN]
			_, p.Joinable = switches[joinableTOKEN]
			_, p.Single = switches[singleTOKEN]
			_, p.Optional = switches[optionalTOKEN]

			// A parameter with a prompt is required unless /optional, as
			// govax's grammars have always had it; /required makes one
			// without a prompt required too (asked for by its name).
			_, required := switches[requiredTOKEN]
			p.Required = required || p.Prompt != "" && !p.Optional
			p.Unless = upcase(switches[unlessTOKEN])

			if sep, ok := switches[separatorTOKEN]; ok {
				if len(sep) != 1 {
					err := vmserrors.Reason(fmt.Sprintf("parameter %s: separator %q isn't one character", p.Name, sep))

					return nil, lineError(err, lineNo+1)
				}

				p.Separator = sep[0]
			}

			cur.Parameters = append(cur.Parameters, p)

		case qualifierTOKEN:
			if cur == nil {
				return nil, vmserrors.New(vmserrors.CLI_OUTSIDE, lineNo+1, qualifierTOKEN, "a VERB/SYNTAX")
			}

			if err := checkSwitches("qualifier", switches, qualifierSwitches); err != nil {
				return nil, lineError(err, lineNo+1)
			}

			q := &Qualifier{Name: upcase(name), Label: upcase(switches[labelTOKEN])}
			if err := applyValueSwitches(switches, &q.Type, &q.TypeName, &q.Default); err != nil {
				return nil, lineError(err, lineNo+1)
			}

			// /default= is a default value and presence by default, as it
			// always was here; /value_default= the value alone (CLD's
			// VALUE(DEFAULT=)), used when the qualifier is given bare.
			q.PresentDefault = q.Default != nil

			if v, ok := switches[valueDefaultTOKEN]; ok {
				if q.Default != nil {
					err := vmserrors.Reason(fmt.Sprintf("qualifier %s: /default= and /value_default= together", q.Name))

					return nil, lineError(err, lineNo+1)
				}

				q.Default = defaultValue(v)
			}

			_, present := switches[presentTOKEN]
			_, q.Batch = switches[batchTOKEN]
			_, q.ValueOptional = switches[optionalValueTOKEN]
			_, q.Handler = switches[handlerTOKEN]
			q.PresentDefault = q.PresentDefault || present

			if syn, ok := switches[syntaxTOKEN]; ok {
				q.Syntax = upcase(syn)
			}

			if alias, ok := switches[aliasTOKEN]; ok {
				q.Alias = upcase(alias)
			}

			if _, ok := switches[nonegatableTOKEN]; ok {
				q.NoNegate = true
			}

			_, q.List = switches[listTOKEN]

			if placement, ok := switches[placementTOKEN]; ok {
				switch upcase(placement) {
				case positionalTOKEN:
					q.Placement = PlacePositional
				case localTOKEN:
					q.Placement = PlaceLocal
				case globalTOKEN:
					q.Placement = PlaceGlobal
				default:
					err := vmserrors.Reason(fmt.Sprintf("qualifier %s: placement %q isn't GLOBAL, LOCAL, or POSITIONAL", q.Name, placement))

					return nil, lineError(err, lineNo+1)
				}
			}

			// /parameter=<name> is the opt-in marker for a Phase 23
			// parameter-scoped qualifier: instead of this qualifier landing
			// on the enclosing verb/syntax's own Qualifiers list (today's
			// only behavior, and still the default when /parameter= is
			// absent), it's attached to one specific, already-declared
			// Parameter of the current entry. This has to be an explicit
			// switch rather than something inferred from where the
			// "qualifier" statement sits in the file: plenty of existing
			// grammar text (e.g. DEFINE/DEVICE's "parameter name/prompt=..."
			// immediately followed by a long run of entry-level qualifiers)
			// already places a qualifier statement right after a parameter
			// statement without meaning to scope it to that parameter, so
			// mere adjacency can't be the signal.
			if paramName, ok := switches[parameterTOKEN]; ok {
				// A parameter's own qualifier stands after its values: a
				// positional one is each element's (Positional), any other
				// the parameter's.
				switch q.Placement {
				case PlacePositional:
					q.Positional = true
				case PlaceLocal:
				default:
					if _, given := switches[placementTOKEN]; given {
						err := vmserrors.Reason(fmt.Sprintf("qualifier %s: a parameter's qualifier can't be GLOBAL", q.Name))

						return nil, lineError(err, lineNo+1)
					}
				}

				q.Placement = PlaceGlobal

				target := findParameter(cur, upcase(paramName))
				if target == nil {
					err := vmserrors.New(vmserrors.CLI_PARAMNOTFOUND, q.Name, upcase(paramName))

					return nil, lineError(err, lineNo+1)
				}

				if q.Positional && !target.List {
					err := vmserrors.Reason(fmt.Sprintf("positional qualifier %s needs a list parameter", q.Name))

					return nil, lineError(err, lineNo+1)
				}

				target.Qualifiers = append(target.Qualifiers, q)
			} else {
				cur.Qualifiers = append(cur.Qualifiers, q)
			}

		case disallowTOKEN:
			if cur == nil {
				return nil, vmserrors.New(vmserrors.CLI_OUTSIDE, lineNo+1, disallowTOKEN, "a VERB/SYNTAX")
			}

			d, err := parseDisallow(name, true)
			if err != nil {
				return nil, lineError(err, lineNo+1)
			}

			// "disallow expr /conflict" refuses the command as VMS's CLDs
			// do, with CLI$_CONFLICT naming the expression's first true
			// entity, not the grammar's BADQUALIFIERCOMBO.
			for sw := range switches {
				if sw != "CONFLICT" {
					return nil, lineError(vmserrors.Reason("unknown disallow switch /"+sw), lineNo+1)
				}

				d.Conflict = true
			}

			cur.Disallows = append(cur.Disallows, d)

		case noParametersTOKEN, noQualifiersTOKEN, noDisallowsTOKEN:
			if cur == nil {
				return nil, vmserrors.New(vmserrors.CLI_OUTSIDE, lineNo+1, directive, "a VERB/SYNTAX")
			}

			switch directive {
			case noParametersTOKEN:
				cur.NoParameters = true
			case noQualifiersTOKEN:
				cur.NoQualifiers = true
			default:
				cur.NoDisallows = true
			}

		case synonymTOKEN:
			if cur == nil {
				return nil, vmserrors.New(vmserrors.CLI_OUTSIDE, lineNo+1, synonymTOKEN, "a VERB/SYNTAX")
			}

			s, err := parseSynonym(name)
			if err != nil {
				return nil, lineError(err, lineNo+1)
			}

			cur.Synonyms = append(cur.Synonyms, s)

		default:
			return nil, vmserrors.New(vmserrors.CLI_BADDIRECTIVE, lineNo+1, directive)
		}
	}

	if g == nil {
		return nil, vmserrors.New(vmserrors.CLI_NOGRAMMAR)
	}

	if err := g.validate(); err != nil {
		return nil, err
	}

	return g, nil
}

// LoadGrammarFile reads and parses a grammar-definition file, matching
// DCLread.
func LoadGrammarFile(path string) (*Grammar, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return ParseGrammar(string(b))
}

// joinContinuations splits text into lines and joins a line ending in "-"
// with the following line (with a single space between them, and the
// trailing "-" removed) — DCLread's own continuation handling, run once
// over the whole file up front rather than the C source's read-one-record-
// at-a-time loop.
func joinContinuations(text string) []string {
	var (
		out     []string
		pending strings.Builder
	)

	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 0, 4096), 1<<20)

	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")

		trimmed := strings.TrimRight(line, " \t")
		if strings.HasSuffix(trimmed, "-") {
			pending.WriteString(" ")
			pending.WriteString(strings.TrimSuffix(trimmed, "-"))

			continue
		}

		pending.WriteString(line)
		out = append(out, pending.String())
		pending.Reset()
	}

	if pending.Len() > 0 {
		out = append(out, pending.String())
	}

	return out
}

// tokenizeStatement splits one grammar statement into its leading directive
// keyword, the name (if any) following it on the same word, and its
// "/switch" or "/switch=value" suffixes — quote-aware, since a switch value
// (e.g. /prompt="Name") may itself contain '/' or whitespace.
func tokenizeStatement(stmt string) (directive, name string, switches map[string]string, err error) {
	segments, err := splitUnquoted(stmt, '/')
	if err != nil {
		return "", "", nil, err
	}

	if len(segments) == 0 {
		return "", "", nil, vmserrors.New(vmserrors.CLI_EMPTYSTATEMENT)
	}

	head := strings.Join(strings.Fields(segments[0]), " ")
	fields := strings.SplitN(head, " ", 2)

	directive = upcase(fields[0])
	if directive == synonymTOKEN {
		if len(fields) < 2 {
			return "", "", nil, vmserrors.New(vmserrors.CLI_BADSYNONYM, "")
		}

		return directive, strings.TrimSpace(fields[1]), nil, nil
	}

	if directive == disallowTOKEN {
		if len(fields) < 2 {
			return "", "", nil, vmserrors.New(vmserrors.CLI_DISALLOWEXPR)
		}

		// A disallow's one switch, /CONFLICT, follows its expression.
		switches = map[string]string{}
		for _, seg := range segments[1:] {
			if seg = strings.TrimSpace(seg); seg != "" {
				switches[upcase(seg)] = ""
			}
		}

		return directive, strings.TrimSpace(fields[1]), switches, nil
	}

	if len(fields) == 2 {
		name = upcase(strings.TrimSpace(fields[1]))
	}

	switches = map[string]string{}

	for _, seg := range segments[1:] {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}

		eq := strings.IndexByte(seg, '=')
		if eq < 0 {
			switches[upcase(seg)] = ""

			continue
		}

		key := upcase(strings.TrimSpace(seg[:eq]))
		val := strings.TrimSpace(seg[eq+1:])
		val = strings.Trim(val, `"`)
		switches[key] = val
	}

	return directive, name, switches, nil
}

// splitUnquoted splits s on sep, ignoring any sep byte that falls inside a
// double-quoted substring.
func splitUnquoted(s string, sep byte) ([]string, error) {
	var (
		out []string
		cur strings.Builder
	)

	inQuote := false

	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '"' {
			inQuote = !inQuote
		}

		if ch == sep && !inQuote {
			out = append(out, cur.String())
			cur.Reset()

			continue
		}

		cur.WriteByte(ch)
	}

	if inQuote {
		return nil, vmserrors.New(vmserrors.CLI_UNTERMQUOTE, s)
	}

	out = append(out, cur.String())

	return out, nil
}

// The switches a parameter and a qualifier statement take. Any other is
// CLI_BADSWITCH, as on a keyword or a verb: among them /id=, which eVAX's
// grammars gave every statement and govax no longer reads
// (docs/planning/PHASE-142 - DCL API support.md, Decision 2).
var (
	parameterSwitches = []string{
		typeTOKEN, defaultTOKEN, promptTOKEN, listTOKEN, joinableTOKEN,
		singleTOKEN, optionalTOKEN, separatorTOKEN, labelTOKEN, requiredTOKEN,
		presentTOKEN, unlessTOKEN,
	}
	qualifierSwitches = []string{
		typeTOKEN, defaultTOKEN, syntaxTOKEN, aliasTOKEN, nonegatableTOKEN,
		listTOKEN, placementTOKEN, parameterTOKEN, labelTOKEN, presentTOKEN,
		batchTOKEN, optionalValueTOKEN, valueDefaultTOKEN, negatableTOKEN,
		handlerTOKEN,
	}
)

// checkSwitches returns CLI_BADSWITCH for the first switch, in
// alphabetical order so the message is always the same one, that a
// statement of kind doesn't take.
func checkSwitches(kind string, switches map[string]string, allowed []string) error {
	keys := make([]string, 0, len(switches))
	for k := range switches {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	for _, k := range keys {
		if !slices.Contains(allowed, k) {
			return vmserrors.New(vmserrors.CLI_BADSWITCH, kind, k)
		}
	}

	return nil
}

// findParameter looks up an already-declared Parameter of entry e by its
// (already-upcased) name, used to resolve a qualifier statement's
// /parameter=<name> switch. Returns nil if no such parameter has been
// declared yet — a qualifier's /parameter= switch must name a parameter that
// appears earlier in the same verb/syntax block, matching how every other
// name-based cross-reference in this file works (declare first, refer to it
// after).
func findParameter(e *Entry, name string) *Parameter {
	for _, p := range e.Parameters {
		if p.Name == name {
			return p
		}
	}

	return nil
}

// applyValueSwitches interprets the /type=/default= switches shared by
// PARAMETER and QUALIFIER statements, matching DCLdefine_element's handling
// of DCL_QUALIFIER_TYPE/DCL_QUALIFIER_DEFAULT for both kinds of items.
func applyValueSwitches(switches map[string]string, typ *ValueType, typeName *string, def **Value) error {
	if t, ok := switches[typeTOKEN]; ok {
		*typ, *typeName = valueTypeNamed(t)
	}

	if d, ok := switches[defaultTOKEN]; ok {
		*def = defaultValue(d)
	}

	return nil
}

// builtinTypes are the grammar's built-in value types by their names in
// a /type= switch. $expression is the console's (unevaluated);
// $dcl_expression is CLD's $EXPRESSION, a DCL expression DCL evaluates.
var builtinTypes = map[string]ValueType{
	"$ANY":                 TypeAny,
	"$NAME":                TypeName,
	"$STRING":              TypeString,
	"$FILE":                TypeFile,
	"$INTEGER":             TypeInteger,
	"$REST_OF_LINE":        TypeRestOfLine,
	"$EXPRESSION":          TypeExpression,
	"$PROTECTION":          TypeProtection,
	"$UIC":                 TypeUIC,
	"$ACL":                 TypeACL,
	"$DATETIME":            TypeDateTime,
	"$DELTATIME":           TypeDeltaTime,
	"$QUOTED_STRING":       TypeQuotedString,
	"$PARENTHESIZED_VALUE": TypeParenthesized,
	"$NUMBER":              TypeNumber,
	"$DCL_EXPRESSION":      TypeDCLExpression,
}

// valueTypeNamed is the value type a /type= names: a built-in one, else
// the keyword type of that name.
func valueTypeNamed(name string) (ValueType, string) {
	if t, ok := builtinTypes[upcase(name)]; ok {
		return t, ""
	}

	return TypeKeyword, upcase(name)
}

// defaultValue is a /default= (or /value_default=) text as a value: an
// integer if it reads as one (its text kept too, for a program asking
// for it), else a string.
func defaultValue(d string) *Value {
	if n, err := strconv.ParseInt(d, 10, 64); err == nil {
		return &Value{Int: n, Str: d}
	}

	return &Value{IsString: true, Str: d}
}

// checkKeywordValue refuses a keyword's value switches that don't go
// together: /list, /required, or /default= without /type=; /required with
// /default= (the CDU manual: "mutually exclusive"); and /type= with
// /value, whose value is the keyword's syntax's, not the keyword's own.
func checkKeywordValue(kw *Keyword) error {
	typed := kw.ValueType != TypeSwitch

	switch {
	case !typed && (kw.ValueList || kw.ValueRequired || kw.ValueDefault != nil):
		return vmserrors.Reason(fmt.Sprintf("keyword %s: /list, /required, and /default= need /type=", kw.Name))
	case kw.ValueRequired && kw.ValueDefault != nil:
		return vmserrors.Reason(fmt.Sprintf("keyword %s: /required and /default= together", kw.Name))
	case typed && kw.Value:
		return vmserrors.Reason(fmt.Sprintf("keyword %s: /type= and /value together", kw.Name))
	}

	return nil
}

// parseSynonym parses a SYNONYM statement's text, "Q1 NOQ2": two
// qualifier names, the second in its NO form, since a synonym says that
// one qualifier is the other's negation. (Two names for the same
// meaning are a qualifier's /alias=.)
func parseSynonym(expr string) (*Synonym, error) {
	fields := strings.Fields(upcase(expr))
	if len(fields) != 2 || strings.HasPrefix(fields[0], "/") {
		return nil, vmserrors.New(vmserrors.CLI_BADSYNONYM, expr)
	}

	q2, negated := splitNegated(fields[1])
	if !negated || q2 == fields[0] {
		return nil, vmserrors.New(vmserrors.CLI_BADSYNONYM, expr)
	}

	return &Synonym{Qual1: fields[0], Qual2: q2}, nil
}

func splitNegated(name string) (string, bool) {
	if strings.HasPrefix(name, "NO") && len(name) > 2 {
		return name[2:], true
	}

	return name, false
}

// lineError is err, what is wrong with line of a grammar, as CLI_LINEERR's
// message. A grammar's own errors are sentences written for whoever
// writes a grammar, so one that is no message already is shown under it
// as a Reason.
func lineError(err error, line int) error {
	var (
		reason  vmserrors.Reason
		message vmserrors.VMSError
	)

	if !errors.As(err, &reason) && !errors.As(err, &message) {
		err = vmserrors.Reason(err.Error())
	}

	return vmserrors.Wrap(vmserrors.CLI_LINEERR, err, line)
}
