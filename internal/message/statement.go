package message

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/message/section"
)

// The limits of the language. Each is VMS 7.1's, from the probe's sources
// E01 to E40, where it differs from the manual.
const (
	// maxSymbol is the longest symbol: a message's prefix and name
	// together, a literal's name, or a module's name.
	maxSymbol = 31

	// maxFacilityName is the longest facility name, and the longest
	// prefix that /PREFIX may give.
	maxFacilityName = 9

	// maxRecordName is how much of a message's name the section keeps.
	// The symbol keeps all of it.
	maxRecordName = 15

	// maxFacility and maxMessage are the greatest facility number and
	// message number.
	maxFacility = 2047
	maxMessage  = 4095

	// maxFAOCount is the greatest /FAO_COUNT. The manual says 255, which
	// VMS refuses. That 254 is accepted is unconfirmed.
	maxFAOCount = 254

	// maxUserValue is the greatest /USER_VALUE.
	maxUserValue = 255
)

// The bits of a condition value that the utility sets.
const (
	// facilitySpecific is bit 15, set in every value of a facility that
	// was not declared /SHARED.
	facilitySpecific = 0x8000

	// customerBit is the top bit of the 12-bit facility field (bit 27 of
	// a value), set for a facility that was not declared /SYSTEM.
	customerBit = 0x800
)

// noSeverity marks that no .SEVERITY directive is in effect.
const noSeverity = -1

// severityError is the severity that a message gets when none was given.
const severityError = 2

// The keywords of the language. A keyword may be shortened to any prefix
// that fits one keyword of its list only (.FAC, /PRE, INFO, W).
var (
	directives = []string{"TITLE", "IDENT", "FACILITY", "SEVERITY", "BASE", "END", "LITERAL", "PAGE"}

	facilityQualifiers = []string{"PREFIX", "SHARED", "SYSTEM"}

	definitionQualifiers = []string{
		"FAO_COUNT", "IDENTIFICATION", "USER_VALUE",
		"SUCCESS", "INFORMATIONAL", "WARNING", "ERROR", "SEVERE", "FATAL",
	}

	// severities maps each level to the severity bits of a value. SEVERE
	// and FATAL are one level.
	severities = map[string]int{
		"WARNING": 0, "SUCCESS": 1, "ERROR": 2, "INFORMATIONAL": 3, "SEVERE": 4, "FATAL": 4,
	}

	severityLevels = []string{"SUCCESS", "INFORMATIONAL", "WARNING", "ERROR", "SEVERE", "FATAL"}
)

// keyword finds the keyword of a list that a word names: the word itself,
// or the one keyword that the word is a prefix of.
func keyword(word string, list []string) (string, bool) {
	found := ""

	for _, k := range list {
		if k == word {
			return k, true
		}

		if strings.HasPrefix(k, word) {
			if found != "" {
				return "", false
			}

			found = k
		}
	}

	return found, found != ""
}

// facility is the facility that the definitions being read belong to.
type facility struct {
	// number is the facility's number as it goes into a value's facility
	// field: with the customer bit unless the facility is /SYSTEM.
	number uint16

	// prefix is what a definition's name is added to, to make its symbol.
	prefix string

	// shared is set by /SHARED: the facility-specific bit is left clear.
	shared bool
}

// parser holds the state of a compilation.
type parser struct {
	scanner

	result *Result

	// statement is the statement being read, and failed says that a
	// diagnostic has dropped it: nothing more of it is read.
	statement Statement
	failed    bool

	// facility is the facility in effect, or nil before the first
	// .FACILITY and after .END. severity is the level of the .SEVERITY in
	// effect, or noSeverity. number is the next message's number.
	facility *facility
	severity int
	number   uint32

	// symbols has every symbol defined so far, for expressions and for
	// the check against a second definition.
	symbols map[string]uint32

	// messages has the name of each message by its code (its value
	// without the severity), for the check against a second use of one
	// number.
	messages map[uint32]string

	// named has the name under which each facility number was first
	// declared.
	named map[uint16]string
}

// report records a diagnostic. at is the token that the listing's marker
// goes under, or nil for a diagnostic about the statement as a whole.
func (p *parser) report(status uint32, argument string, at *token) {
	d := Diagnostic{Status: status, Argument: argument, Line: p.last + 1}

	if at != nil {
		d.Line = at.line + 1
		d.Column = column(p.lines[at.line].Text, at.offset)
	}

	p.result.Diagnostics = append(p.result.Diagnostics, d)
	p.statement.Events = append(p.statement.Events, Event{Diagnostic: &d})

	if p.result.Status == StatusNormal || worse(status, p.result.Status) {
		p.result.Status = status
	}
}

// fail reports a diagnostic that drops the statement.
func (p *parser) fail(status uint32, argument string, at *token) {
	p.report(status, argument, at)
	p.failed = true
}

// syntax reports that a token is not what the statement allows there. VMS
// names the word in its message. The end of a statement is an empty word,
// and its marker goes under the start of the line.
func (p *parser) syntax(t token) {
	if t.kind == tokenEnd {
		p.fail(StatusSyntax, "", nil)

		return
	}

	p.fail(StatusSyntax, t.upper, &t)
}

// value records the number that the listing prints beside the statement.
func (p *parser) value(v uint32) {
	p.statement.Events = append(p.statement.Events, Event{Value: v, HasValue: true})
}

// end checks that nothing is left of the statement.
func (p *parser) end() {
	if p.failed {
		return
	}

	if t := p.peek(); t.kind != tokenEnd {
		p.syntax(t)
	}
}

// define makes a global symbol. It refuses a name that is too long and a
// name that is already defined.
func (p *parser) define(name string, value uint32, at *token) bool {
	if len(name) > maxSymbol {
		p.fail(StatusSymTooLong, "", at)

		return false
	}

	if _, ok := p.symbols[name]; ok {
		p.fail(StatusDupSymbol, "", nil)

		return false
	}

	p.symbols[name] = value
	p.result.Symbols = append(p.result.Symbols, Symbol{Name: name, Value: value})

	return true
}

// parseStatement reads one statement: a directive, which starts with a
// period, or a message definition, which starts with the message's name. A
// line that is blank or all comment is a statement with nothing in it.
func (p *parser) parseStatement() {
	t := p.peek()

	switch {
	case t.kind == tokenEnd:
		return

	case t.is('.'):
		p.next()
		p.directive()

	case t.kind == tokenSymbol || t.kind == tokenNumber:
		p.definition()

	default:
		p.syntax(t)
	}
}

// directive reads a directive, after its period.
func (p *parser) directive() {
	t := p.next()

	name, ok := "", false
	if t.kind == tokenSymbol {
		name, ok = keyword(t.upper, directives)
	}

	if !ok {
		p.syntax(t)

		return
	}

	switch name {
	case "TITLE":
		p.title()

	case "IDENT":
		p.ident()

	case "FACILITY":
		p.facilityDirective()

	case "SEVERITY":
		level := p.next()

		word, ok := "", false
		if level.kind == tokenSymbol {
			word, ok = keyword(level.upper, severityLevels)
		}

		if !ok {
			p.syntax(level)

			return
		}

		p.end()

		if !p.failed {
			p.severity = severities[word]
		}

	case "BASE":
		v, ok := p.expression(nil)
		if !ok {
			return
		}

		p.end()

		if p.failed {
			return
		}

		if v < 0 || v > maxMessage {
			p.fail(StatusBadValue, "", nil)

			return
		}

		p.number = uint32(v)

	case "END":
		p.end()

		// The end of a facility's messages: what follows belongs to no
		// facility, has no severity, and is numbered from 1 again.
		p.facility, p.severity, p.number = nil, noSeverity, 1

	case "LITERAL":
		p.literal()

	case "PAGE":
		p.end()
		p.statement.Page = true
	}
}

// title reads .TITLE's module name and listing title. The title is the rest
// of the line as it stands: it has no comment and no continuation.
func (p *parser) title() {
	t := p.next()
	if t.kind != tokenSymbol && t.kind != tokenNumber {
		p.syntax(t)

		return
	}

	if len(t.upper) > maxSymbol {
		p.fail(StatusSymTooLong, "", &t)

		return
	}

	p.result.Module = t.upper
	p.result.Title = p.rest()

	p.statement.Titled = true
	p.statement.Module, p.statement.Title = p.result.Module, p.result.Title
}

// ident reads .IDENT's string: a word, or any text between apostrophes or
// quotation marks.
func (p *parser) ident() {
	t := p.next()

	switch {
	case t.is('\'') || t.is('"'):
		body, ok := p.delimited(t.text[0])
		if !ok {
			p.syntax(t)

			return
		}

		p.end()

		if !p.failed {
			p.result.Ident = body
		}

	case t.kind == tokenSymbol || t.kind == tokenNumber:
		if len(t.upper) > maxSymbol {
			p.fail(StatusSymTooLong, "", &t)

			return
		}

		p.end()

		if !p.failed {
			p.result.Ident = t.upper
		}

	default:
		p.syntax(t)
	}
}

// facilityDirective reads
//
//	.FACILITY [/qualifier...] name[,]number [/qualifier...]
//
// with the qualifiers /PREFIX=prefix, /SHARED, and /SYSTEM.
func (p *parser) facilityDirective() {
	// The directive ends the facility before it, whatever becomes of this
	// one: the severity in effect is cancelled and the numbers start at 1.
	// (That a directive in error does so too is unconfirmed.)
	p.facility, p.severity, p.number = nil, noSeverity, 1

	var (
		prefix         string
		shared, system bool
	)

	qualifiers := func() {
		for !p.failed && p.peek().is('/') {
			p.next()

			word := p.next()

			name, ok := "", false
			if word.kind == tokenSymbol {
				name, ok = keyword(word.upper, facilityQualifiers)
			}

			switch {
			case !ok:
				p.syntax(word)

			case name == "SHARED":
				shared = true

			case name == "SYSTEM":
				system = true

			default: // PREFIX
				if eq := p.next(); !eq.is('=') && !eq.is(':') {
					p.syntax(eq)

					return
				}

				v := p.next()
				if v.kind != tokenSymbol && v.kind != tokenNumber {
					p.syntax(v)

					return
				}

				if len(v.upper) > maxFacilityName {
					p.fail(StatusSymTooLong, "", &v)

					return
				}

				prefix = v.upper
			}
		}
	}

	qualifiers()

	if p.failed {
		return
	}

	nameToken := p.next()
	if nameToken.kind != tokenSymbol && nameToken.kind != tokenNumber {
		p.syntax(nameToken)

		return
	}

	name := nameToken.upper
	if len(name) > maxFacilityName {
		p.fail(StatusSymTooLong, "", &nameToken)

		return
	}

	// The comma between the name and the number may be left out.
	if p.peek().is(',') {
		p.next()
	}

	v, ok := p.expression(facilityQualifiers)
	if !ok {
		return
	}

	qualifiers()
	p.end()

	if p.failed {
		return
	}

	if v < 0 || v > maxFacility {
		p.fail(StatusBadValue, "", nil)

		return
	}

	f := &facility{number: uint16(v), shared: shared}

	// A facility of a customer's has the customer bit. /SYSTEM leaves it
	// out, and so does /SHARED (the probe's MT source).
	if !system && !shared {
		f.number |= customerBit
	}

	f.prefix = prefix
	if prefix == "" {
		f.prefix = name + "_"
		if system {
			f.prefix = name + "$_"
		}
	}

	// VMS refuses /SHARED with facility numbers 1006 and 1007, and still
	// puts the facility into effect. That it accepts /SHARED with
	// facility 0, where the system's shared messages are, is unconfirmed.
	if shared && v != 0 {
		p.report(StatusSharedConf, "", nil)
	} else {
		p.value(uint32(f.number))
	}

	// A number that another name already has is a conflict, which VMS
	// reports after it has listed the line with its value. The facility
	// goes into effect all the same. One name with two numbers is
	// accepted.
	if first, ok := p.named[f.number]; ok && first != name {
		p.report(StatusConflictFac, "", nil)
	}

	if _, ok := p.named[f.number]; !ok {
		p.named[f.number] = name
		p.result.Section.Facilities = append(p.result.Section.Facilities,
			section.Facility{Number: f.number, Name: name})
	}

	// The facility's own symbol. A name that is declared a second time
	// keeps its first value, without a diagnostic (unconfirmed: VMS gives
	// none, and the probe has no object module to show the value).
	symbol := name + "$_FACILITY"
	if _, ok := p.symbols[symbol]; !ok {
		p.symbols[symbol] = uint32(f.number)
		p.result.Symbols = append(p.result.Symbols, Symbol{Name: symbol, Value: uint32(f.number)})
	}

	p.facility = f
}

// literal reads
//
//	.LITERAL symbol[=value][,...]
//
// A symbol with no value gets 1 if it is the directive's first, and
// otherwise 1 more than the symbol before it.
func (p *parser) literal() {
	last := int32(0)

	for {
		t := p.next()
		if t.kind != tokenSymbol {
			p.syntax(t)

			return
		}

		v := last + 1

		if p.peek().is('=') {
			p.next()

			var ok bool
			if v, ok = p.expression(nil); !ok {
				return
			}
		}

		if !p.define(t.upper, uint32(v), &t) {
			return
		}

		last = v

		if !p.peek().is(',') {
			break
		}

		p.next()
	}

	p.end()
}

// definition reads a message definition:
//
//	name[/qualifier...] <text>[/qualifier...]
//
// The text is between angle brackets or quotation marks. The qualifiers are
// /FAO_COUNT=n, /IDENTIFICATION=name, /USER_VALUE=n, and the six severity
// levels.
func (p *parser) definition() {
	nameToken := p.next()
	name := nameToken.upper

	prefix := ""
	if p.facility != nil {
		prefix = p.facility.prefix
	}

	symbol := prefix + name
	if len(symbol) > maxSymbol {
		p.fail(StatusSymTooLong, "", &nameToken)

		return
	}

	var (
		text     string
		haveText bool
		faoCount int32
		user     int32
		ident    = name
		severity = noSeverity
	)

	for !p.failed {
		t := p.next()

		if t.kind == tokenEnd {
			break
		}

		switch {
		case t.is('/'):
			word := p.next()

			q, ok := "", false
			if word.kind == tokenSymbol {
				q, ok = keyword(word.upper, definitionQualifiers)
			}

			if !ok {
				p.syntax(word)

				return
			}

			if level, isLevel := severities[q]; isLevel {
				// Of two severity qualifiers the last one wins.
				severity = level

				continue
			}

			if eq := p.next(); !eq.is('=') && !eq.is(':') {
				p.syntax(eq)

				return
			}

			switch q {
			case "IDENTIFICATION":
				v := p.next()
				if v.kind != tokenSymbol && v.kind != tokenNumber {
					p.syntax(v)

					return
				}

				ident = v.upper

			case "FAO_COUNT":
				v, ok := p.expression(definitionQualifiers)
				if !ok {
					return
				}

				if v < 0 || v > maxFAOCount {
					p.fail(StatusBadValue, "", nil)

					return
				}

				faoCount = v

			case "USER_VALUE":
				v, ok := p.expression(definitionQualifiers)
				if !ok {
					return
				}

				if v < 0 || v > maxUserValue {
					p.fail(StatusBadValue, "", nil)

					return
				}

				user = v
			}

		case (t.is('<') || t.is('"')) && !haveText:
			closing := byte('>')
			if t.is('"') {
				closing = '"'
			}

			body, ok := p.delimited(closing)
			if !ok {
				p.syntax(t)

				return
			}

			if len(body) > section.MaxText {
				p.fail(StatusBadValue, "", nil)

				return
			}

			text, haveText = body, true

		default:
			p.syntax(t)

			return
		}
	}

	if p.failed {
		return
	}

	if !haveText {
		p.syntax(token{kind: tokenEnd})

		return
	}

	if severity == noSeverity {
		severity = p.severity
	}

	if severity == noSeverity {
		// VMS reports the missing severity and goes on with ERROR: the
		// message is defined.
		p.report(StatusNoSeverity, "", nil)

		severity = severityError
	}

	// The message's code: its value without the severity.
	var code uint32
	if p.facility != nil {
		code = uint32(p.facility.number) << 16
	}

	if p.facility == nil || !p.facility.shared {
		code |= facilitySpecific
	}

	code |= p.number << 3

	if _, ok := p.symbols[symbol]; ok {
		p.fail(StatusDupSymbol, "", nil)

		return
	}

	if first, ok := p.messages[code]; ok {
		p.fail(StatusDupMessage, fmt.Sprintf("%08X already assigned to %s", code|uint32(severity), first), nil)

		return
	}

	value := code | uint32(severity)

	p.symbols[symbol] = value
	p.result.Symbols = append(p.result.Symbols, Symbol{Name: symbol, Value: value})
	p.messages[code] = name

	if len(ident) > maxRecordName {
		ident = ident[:maxRecordName]
	}

	p.result.Section.Messages = append(p.result.Section.Messages, section.Message{
		Code:      code,
		Name:      ident,
		FAOCount:  uint8(faoCount),
		UserValue: uint8(user),
		Text:      text,
	})

	p.value(value)

	// The number after 4095 is 0 (the probe's E31).
	p.number = (p.number + 1) & maxMessage
}
