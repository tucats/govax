package dcl

import (
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// A keyword can take a value of its own (CLD's KEYWORD ... VALUE(...),
// the grammar's /type= on a keyword): "/Q=(START=5,END=10)", "/Q=K=(A,B)",
// and the value can itself be keywords of another type that take values,
// to eight names deep (keyword paths, entity.go). A value of a type with
// such keywords (Type.valued) is read a keyword at a time, each with its
// value, by readKeywords; a type without them is read as it always was.

// readKeywords reads a value of the keyword type t whose keywords may take
// values. With paren (a qualifier's or a keyword's value) it may be a
// parenthesized list; with list (a list parameter) it may be keywords
// separated by commas without parentheses; else it is one keyword.
func (g *Grammar) readKeywords(t *Type, s string, paren, list bool, opts *ParseOptions) ([]Value, string, error) {
	s = strings.TrimLeft(s, " \t")

	if paren && strings.HasPrefix(s, "(") {
		var vals []Value

		s = s[1:]

		for {
			v, rest, err := g.readKeyword(t, s, true, opts)
			if err != nil {
				return nil, "", err
			}

			vals = append(vals, v)

			after := strings.TrimLeft(rest, " \t")

			switch {
			case strings.HasPrefix(after, ","):
				s = after[1:]
			case strings.HasPrefix(after, ")"):
				return vals, after[1:], nil
			default:
				return nil, "", vmserrors.New(vmserrors.CLI_NEEDPAREN)
			}
		}
	}

	var vals []Value

	for {
		v, rest, err := g.readKeyword(t, s, false, opts)
		if err != nil {
			return nil, "", err
		}

		vals = append(vals, v)

		after := strings.TrimLeft(rest, " \t")
		if !list || !strings.HasPrefix(after, ",") {
			return vals, rest, nil
		}

		s = after[1:]
	}
}

// readKeyword reads one keyword of t, with its value when it is given
// one ("K=5" or "K:5") or has a default; inParen is set inside a
// parenthesized list, where ")" also ends it. A keyword that takes no
// value given one is CLI$_NOVALU, and one whose value is required given
// none CLI$_VALREQ, each with the keyword as its segment.
func (g *Grammar) readKeyword(t *Type, s string, inParen bool, opts *ParseOptions) (Value, string, error) {
	s = strings.TrimLeft(s, " \t")

	end := 0
	for end < len(s) && strings.IndexByte("=:,)/ \t(", s[end]) < 0 {
		end++
	}

	name, rest := s[:end], s[end:]
	if name == "" {
		return Value{}, "", vmserrors.New(vmserrors.CLI_EMPTYELEMENT, s)
	}

	kw, negated, err := t.lookup(name)
	if err != nil {
		return Value{}, "", err
	}

	if negated && kw.NoNegate {
		return Value{}, "", g.notNegatable(kw.Name, name)
	}

	v := Value{IsString: true, IsKeyword: true, Str: kw.Name, negated: negated, typed: name, text: name}

	if strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, ":") {
		if kw.ValueType == TypeSwitch || negated {
			return Value{}, "", vmserrors.NewSegment(vmserrors.CLI_NOVALU, name)
		}

		sub, after, err := g.readKeywordValue(kw, rest[1:], inParen, opts)
		if err != nil {
			return Value{}, "", err
		}

		v.sub = sub
		v.text = strings.TrimSpace(s[:len(s)-len(after)])

		return v, after, nil
	}

	if kw.ValueType == TypeSwitch || negated {
		return v, rest, nil
	}

	if kw.ValueRequired {
		return Value{}, "", vmserrors.NewSegment(vmserrors.CLI_VALREQ, name)
	}

	// Left out: its default value, or its keyword type's default keywords.
	var defaults []Value

	switch {
	case kw.ValueDefault != nil:
		d := *kw.ValueDefault
		d.defaulted = true
		defaults = []Value{d}
	case kw.ValueType == TypeKeyword:
		defaults = g.defaultKeywords(kw.ValueTypeName)
	}

	if defaults != nil {
		v.sub = newMatched(false, defaults, kw.ValueList)
		v.sub.defaulted = true
	}

	return v, rest, nil
}

// readKeywordValue reads the value of kw after its "=": keywords of
// another type, a parenthesized list (of one value unless ValueList), or
// one value of its type.
func (g *Grammar) readKeywordValue(kw *Keyword, s string, inParen bool, opts *ParseOptions) (*matchedValue, string, error) {
	if kw.ValueType == TypeKeyword && kw.valueTypeRef != nil && kw.valueTypeRef.valued {
		vals, rest, err := g.readKeywords(kw.valueTypeRef, s, true, false, opts)
		if err != nil {
			return nil, "", err
		}

		if !kw.ValueList && len(vals) > 1 {
			return nil, "", vmserrors.NewSegment(vmserrors.CLI_ONEVAL, kw.Name)
		}

		return newMatched(false, vals, kw.ValueList), rest, nil
	}

	// A value in parentheses is a list (a $PARENTHESIZED_VALUE or a DCL
	// expression keeps its own), which only a list keyword takes more
	// than one of.
	read := elementReader(kw.ValueType)
	trimmed := strings.TrimLeft(s, " \t")

	if strings.HasPrefix(trimmed, "(") && kw.ValueType != TypeParenthesized && kw.ValueType != TypeDCLExpression {
		tokens, rest, err := readList(trimmed, true, read)
		if err != nil {
			return nil, "", err
		}

		if !kw.ValueList && len(tokens) > 1 {
			return nil, "", vmserrors.NewSegment(vmserrors.CLI_ONEVAL, kw.Name)
		}

		vals, err := g.resolveList(kw.ValueType, kw.ValueTypeName, tokens, opts)
		if err != nil {
			return nil, "", err
		}

		return newMatched(false, vals, kw.ValueList), rest, nil
	}

	token, rest, err := read(trimmed, inParen)
	if err != nil {
		return nil, "", err
	}

	val, _, negated, err := g.resolveValue(kw.ValueType, kw.ValueTypeName, token, opts)
	if err != nil {
		return nil, "", err
	}

	return newMatched(negated, []Value{val}, kw.ValueList), rest, nil
}

// valuedType is the keyword type typ and typeName name when it is one
// whose keywords take values (readKeywords reads it), else nil.
func (g *Grammar) valuedType(typ ValueType, typeName string) *Type {
	if typ != TypeKeyword {
		return nil
	}

	if t := g.types[typeName]; t != nil && t.valued {
		return t
	}

	return nil
}
