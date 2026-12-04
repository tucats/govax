package dcl

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
)

// The query layer: what CLI$PRESENT and CLI$GET_VALUE answer about a
// parsed command (the Utility Routines manual, 4.3;
// docs/planning/PHASE-142 - DCL API support.md, Decision 5 and Part B's
// B.2). A Query is kept with the parse it asks about, since the answers
// depend on what was asked before: each list has a position, and a local
// qualifier answers for the parameter value fetched last. It knows nothing
// of VAX memory; LIBRTL's routines copy its answers there.
//
// An entity is named by its label, or by its name when it has none (a
// label replaces the name: VMS 7.1 didn't know P1 by that name once it had
// a label), never abbreviated, in any case; a keyword by a keyword path,
// "Q.K", its leading names left out as far as one is still named, an
// ambiguous one being the first in the table's order (entity.go). $VERB is
// the verb's first four letters as the table spells it, and $LINE the
// command as DCL keeps it (Result.Line).

// The statuses a query returns: VMS's CLI$ ones, and SS$_NORMAL for a
// list's last value.
var (
	StatusPresent   = vmsdef.LibrarySymbols["CLI$_PRESENT"]
	StatusNegated   = vmsdef.LibrarySymbols["CLI$_NEGATED"]
	StatusLocPres   = vmsdef.LibrarySymbols["CLI$_LOCPRES"]
	StatusLocNeg    = vmsdef.LibrarySymbols["CLI$_LOCNEG"]
	StatusDefaulted = vmsdef.LibrarySymbols["CLI$_DEFAULTED"]
	StatusAbsent    = vmsdef.LibrarySymbols["CLI$_ABSENT"]
	StatusComma     = vmsdef.LibrarySymbols["CLI$_COMMA"]
	StatusConcat    = vmsdef.LibrarySymbols["CLI$_CONCAT"]
	StatusNormal    = vmsdef.Symbols["SS$_NORMAL"]

	// StatusEntityNotFound is CLI$_ENTNF, the condition a query of an
	// entity the command's table doesn't have signals beneath
	// StatusSyntax.
	StatusEntityNotFound = vmsdef.LibrarySymbols["CLI$_ENTNF"]
)

// StatusSyntax is what a query of an entity the table doesn't have
// returns and signals, "%CLI-F-SYNTAX, error parsing 'NAME'": the shared
// message SHR$_SYNTAX in CLI's facility, severe (VMS 7.1: %X000310FC, the
// probe's A35), with StatusEntityNotFound after it.
const StatusSyntax = 3<<16 | 0x10F8 | 4

// lineEdit is a value the parse converted: typed as from, given as to.
type lineEdit struct {
	from, to string
}

// Line is the command as DCL keeps it for a program's $LINE: uppercased
// and its blanks compressed outside quotation marks, which are removed
// (but in a $REST_OF_LINE value, which keeps them), a comment gone, and
// the values DCL converts ($NUMBER's, $DATETIME's) as converted; the rest
// as typed (VMS 7.1, the probe's A36, A37, T02, T07, T29).
func (r *Result) Line() string { return r.line }

// buildLine makes $LINE from whole, the line as given (trimmed), with its
// $REST_OF_LINE value starting at restAt (-1 for none), and the parse's
// conversions.
func buildLine(whole string, restAt int, edits []lineEdit) string {
	head, rest := whole, ""
	if restAt >= 0 && restAt <= len(whole) {
		head, rest = whole[:restAt], whole[restAt:]
	}

	line := commandLine(head, false)
	if rest != "" {
		if line != "" {
			line += " "
		}

		line += commandLine(rest, true)
	}

	at := 0

	for _, e := range edits {
		i := strings.Index(line[at:], e.from)
		if i < 0 {
			continue
		}

		i += at
		line = line[:i] + e.to + line[i+len(e.from):]
		at = i + len(e.to)
	}

	return line
}

// commandLine is s as DCL keeps a command: uppercased outside quotation
// marks, blanks and tabs there compressed to one, a "!" comment there
// dropped, trimmed; the quotation marks removed ("" inside standing for
// one) unless keepQuotes.
func commandLine(s string, keepQuotes bool) string {
	var b strings.Builder

	quoted, blank := false, false

	for i := 0; i < len(s); i++ {
		c := s[i]

		switch {
		case c == '"' && quoted && i+1 < len(s) && s[i+1] == '"':
			b.WriteByte('"')

			if keepQuotes {
				b.WriteByte('"')
			}

			i++

			continue

		case c == '"':
			if !quoted && blank && b.Len() > 0 {
				b.WriteByte(' ')
			}

			quoted, blank = !quoted, false

			if keepQuotes {
				b.WriteByte(c)
			}

			continue

		case quoted:
			b.WriteByte(c)

			continue

		case c == '!':
			i = len(s)

			continue

		case c == ' ' || c == '\t':
			blank = true

			continue
		}

		if blank && b.Len() > 0 {
			b.WriteByte(' ')
		}

		blank = false

		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}

		b.WriteByte(c)
	}

	return b.String()
}

// Query answers CLI$PRESENT and CLI$GET_VALUE about one parse.
type Query struct {
	r *Result

	// params is each parameter's position in its list: a parameter's
	// values are given once, never starting again (A42, A45).
	params map[*Parameter]int

	// last names the entity whose values GetValue gave last, and next its
	// position: the values of a qualifier or a keyword path start again
	// when another entity's were fetched in between
	// (A41), two names for one entity being one (A27).
	last string
	next int

	// elem is the parameter value GetValue gave last, whose local and
	// positional qualifiers a query of one answers for (A07, A09); nil
	// before any.
	elem *Result
}

// NewQuery is a Query about r, nothing asked yet.
func NewQuery(r *Result) *Query {
	return &Query{r: r, params: map[*Parameter]int{}}
}

// ForeignQuery is what an image a foreign command runs is told (a command
// whose verb is a symbol whose value is "$image"): the last command DCL
// parsed, prev's (nil for none), whose entities it answers for, but with
// the foreign command's own $LINE, text being the command with its symbol
// replaced by the image's name. DCL doesn't parse a foreign command: VMS
// 7.1 gave such an image the procedure's last WRITE command's $VERB and
// entities, and $LINE "CLI142$DIR:CLIQ ABC/X" (the probe's I03 and I04).
func ForeignQuery(prev *Query, text string) *Query {
	r := newResult()
	if prev != nil {
		kept := *prev.r
		r = &kept
	}

	r.line = commandLine(text, false)

	return NewQuery(r)
}

// The special entities.
const (
	verbEntity = "$VERB"
	lineEntity = "$LINE"
)

// find is the entity name names, or nil.
func (q *Query) find(name string) *entityRef {
	if q.r.entry == nil {
		return nil
	}

	found := q.r.entry.findEntities(upcase(strings.TrimSpace(name)))
	if len(found) == 0 {
		return nil
	}

	return found[0]
}

// FailedName is the part of name, an entity the command's table doesn't
// have, that CLI$_SYNTAX's message names: the first name of a keyword path
// from the left that names nothing ("K5" of "KQ.K5", whose KQ is a
// qualifier and K5 not one of its keywords, as VMS 7.1 named it: the
// probe's A26, A29); name itself when no part of it names anything.
func (q *Query) FailedName(name string) string {
	parts := strings.Split(strings.TrimSpace(name), ".")

	for i := range parts {
		if q.find(strings.Join(parts[:i+1], ".")) == nil {
			if i == 0 {
				return name
			}

			return parts[i]
		}
	}

	return name
}

// VerbText is $VERB: the verb's first four letters as the table spells it (a
// synonym's verb's: QB for QBSYN, A38).
func (r *Result) VerbText() string {
	if len(r.Verb) > 4 {
		return r.Verb[:4]
	}

	return r.Verb
}

// Present is CLI$PRESENT's answer about the entity name: CLI$_PRESENT,
// CLI$_NEGATED, or CLI$_DEFAULTED for the command; CLI$_LOCPRES or
// CLI$_LOCNEG for a local or positional qualifier the parameter value
// fetched last has; CLI$_ABSENT; or StatusSyntax for an entity the
// command's table doesn't have.
func (q *Query) Present(name string) uint32 {
	switch upcase(strings.TrimSpace(name)) {
	case verbEntity, lineEntity:
		return StatusPresent
	}

	e := q.find(name)
	if e == nil {
		return StatusSyntax
	}

	v, local := q.occurrence(e)
	if v == nil || !v.present {
		return StatusAbsent
	}

	negated, defaulted := v.negated, v.defaulted

	if len(e.keywords) > 0 {
		k := findKeyword(v, e.keywords)
		if k == nil {
			return StatusAbsent
		}

		negated, defaulted = k.negated, defaulted || k.defaulted
	}

	switch {
	case local && negated:
		return StatusLocNeg
	case local:
		return StatusLocPres
	case negated && e.param == nil:
		return StatusNegated
	case defaulted:
		return StatusDefaulted
	}

	return StatusPresent
}

// GetValue is CLI$GET_VALUE's answer about the entity name: its next
// value, with SS$_NORMAL for the last of a list (or its only one),
// CLI$_COMMA or CLI$_CONCAT when another follows a "," or a "+"; "" and
// CLI$_ABSENT when it has none, or none left; or name and StatusSyntax for
// an entity the command's table doesn't have.
func (q *Query) GetValue(name string) (string, uint32) {
	upper := upcase(strings.TrimSpace(name))

	// $VERB and $LINE are given each time they're asked for (VMS 7.1
	// gave a dispatched routine $VERB again after the routine before it
	// had fetched it: the probe's P01).
	switch upper {
	case verbEntity:
		return q.r.VerbText(), StatusNormal
	case lineEntity:
		return q.r.line, StatusNormal
	}

	e := q.find(name)
	if e == nil {
		return name, StatusSyntax
	}

	v, _ := q.occurrence(e)

	// A parameter's values, each with what follows it.
	if e.param != nil && len(e.keywords) == 0 {
		p := e.param
		vals := values(v)
		i := q.params[p]
		q.last = "param " + p.Name

		if i >= len(vals) {
			return "", StatusAbsent
		}

		q.params[p] = i + 1
		q.elem = nil

		items := q.r.items[p.Name]
		if i < len(items) {
			q.elem = items[i]
		}

		switch {
		case i == len(vals)-1:
			return vals[i], StatusNormal
		case i < len(items) && items[i].joined:
			return vals[i], StatusConcat
		}

		return vals[i], StatusComma
	}

	var vals []string

	if len(e.keywords) == 0 {
		vals = values(v)
	} else if k := findKeyword(v, e.keywords); k != nil {
		vals = values(k.sub)
	}

	return q.single(fmt.Sprintf("%s@%p", e.text(), v), vals)
}

// single gives the next of vals, the values of the entity named key, as
// a qualifier's are given: from the first when another entity's were
// fetched last.
func (q *Query) single(key string, vals []string) (string, uint32) {
	if key != q.last {
		q.last, q.next = key, 0
	}

	if q.next >= len(vals) {
		return "", StatusAbsent
	}

	i := q.next
	q.next++

	if i == len(vals)-1 {
		return vals[i], StatusNormal
	}

	return vals[i], StatusComma
}

// occurrence is what the command recorded of entity e that a query
// answers by, and whether it is a parameter value's own (a local or
// positional qualifier after the value fetched last). A local qualifier
// the value doesn't have, or asked about before any value, is absent; a
// positional one is then the command's, given after the verb (A07, A09,
// A10).
func (q *Query) occurrence(e *entityRef) (*matchedValue, bool) {
	r := q.r

	switch {
	case e.param != nil:
		return r.values[e.param.Name], false
	case e.owner != nil:
		v, _ := r.paramValue(e.owner.Name, e.qual.Name)

		return v, false
	}

	if e.qual.Placement != PlaceGlobal && q.elem != nil {
		if v, ok := q.elem.values[e.qual.Name]; ok {
			return v, true
		}
	}

	if e.qual.Placement == PlaceLocal {
		return nil, false
	}

	return r.values[e.qual.Name], false
}

// findKeyword follows path down v's keywords, the last's record or nil.
func findKeyword(v *matchedValue, path []*Keyword) *Value {
	if v == nil {
		return nil
	}

	for i := range v.keys {
		k := &v.keys[i]
		if k.Str != path[0].Name {
			continue
		}

		if len(path) == 1 {
			return k
		}

		if found := findKeyword(k.sub, path[1:]); found != nil {
			return found
		}
	}

	return nil
}

// values are the values v holds, as a program is given them: a keyword
// type's keywords as typed, with their values ("K3=5", "NOK2"; A26), or
// their names when present by default; a list's elements; a value's text.
// A negated entity has none (A23).
func values(v *matchedValue) []string {
	if v == nil || !v.present || v.negated {
		return nil
	}

	if len(v.keys) > 0 {
		out := make([]string, len(v.keys))

		for i, k := range v.keys {
			switch {
			case k.text != "":
				out[i] = k.text
			case k.negated:
				out[i] = "NO" + k.Str
			default:
				out[i] = k.Str
			}
		}

		return out
	}

	if v.list != nil {
		return append([]string(nil), v.list...)
	}

	if v.isString {
		return []string{v.str}
	}

	return nil
}
