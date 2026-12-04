package dcl

import "strings"

// A command's entities are its parameters, its qualifiers, and the
// keywords their values can hold. A program names one (in a DISALLOW
// expression, or asking CLI$PRESENT about it) by its label, or by its
// name when it has none, and a keyword by a keyword path: the names from
// the parameter or qualifier whose type holds it down to the keyword
// itself, "QUAL1.START", separated by periods, at most eight of them,
// with as many of the leading ones left out as still name only one
// keyword (the CDU manual, 1.4.4.1). A definition path, "<VERB>QUAL",
// names an entity of another verb or syntax.

// maxPathNames is the most names a keyword path has: the parameter or
// qualifier and seven keywords below it.
const maxPathNames = 8

// entityRef is one entity of an entry, as the definitions lead to it: a
// parameter or a qualifier, and the keywords down to the one it names
// when it names a keyword.
type entityRef struct {
	param *Parameter
	qual  *Qualifier

	// owner is the parameter a qualifier belongs to when it is that
	// parameter's own (the grammar's /parameter=); nil for an entry's.
	owner *Parameter

	keywords []*Keyword
}

// entityName is the name a parameter, qualifier, or keyword is asked
// about by: its label, or its name when it has none. Whether VMS also
// takes the name of an entity that has a label is unconfirmed until the
// probe (P2); the CDU manual says to use the label.
func entityName(name, label string) string {
	if label != "" {
		return label
	}

	return name
}

// names are the path's names, from its parameter or qualifier down.
func (e *entityRef) names() []string {
	var out []string

	if e.param != nil {
		out = append(out, entityName(e.param.Name, e.param.Label))
	} else {
		out = append(out, entityName(e.qual.Name, e.qual.Label))
	}

	for _, k := range e.keywords {
		out = append(out, entityName(k.Name, k.Label))
	}

	return out
}

// text is the path as a program writes it in full, "Q.K".
func (e *entityRef) text() string { return strings.Join(e.names(), ".") }

// valueType is the keyword type the path's last element takes as its
// value, or nil: where the path can go on.
func (e *entityRef) valueType() *Type {
	if n := len(e.keywords); n > 0 {
		k := e.keywords[n-1]
		if k.ValueType == TypeKeyword {
			return k.valueTypeRef
		}

		return nil
	}

	if e.param != nil {
		return e.param.typeRef
	}

	return e.qual.typeRef
}

// entityPaths lists every entity of e and every keyword path from one, in
// the order an ambiguous name is resolved by (the Utility Routines
// manual): the parameters, then the qualifiers, then each one's keyword
// paths, shortest first. owned adds the qualifiers the entry's
// parameters have of their own (/parameter=) after the entry's.
func (e *Entry) entityPaths(owned bool) []*entityRef {
	var level []*entityRef

	for _, p := range e.Parameters {
		level = append(level, &entityRef{param: p})
	}

	for _, q := range e.Qualifiers {
		if q.aliasRef == nil {
			level = append(level, &entityRef{qual: q})
		}
	}

	if owned {
		for _, p := range e.Parameters {
			for _, q := range p.Qualifiers {
				if q.aliasRef == nil {
					level = append(level, &entityRef{qual: q, owner: p})
				}
			}
		}
	}

	var out []*entityRef

	for depth := 1; depth <= maxPathNames && len(level) > 0; depth++ {
		out = append(out, level...)

		var next []*entityRef

		for _, ref := range level {
			t := ref.valueType()
			if t == nil {
				continue
			}

			for _, k := range t.Keywords {
				child := *ref
				child.keywords = append(append([]*Keyword(nil), ref.keywords...), k)
				next = append(next, &child)
			}
		}

		level = next
	}

	return out
}

// findEntities is every entity of e that ref (a name, label, or keyword
// path, upcased) names, in entityPaths' order: the paths whose last names
// are ref's. The entry's own qualifiers are looked at first; its
// parameters' own only when none of the entry's is named.
func (e *Entry) findEntities(ref string) []*entityRef {
	want := strings.Split(ref, ".")
	if len(want) > maxPathNames {
		return nil
	}

	match := func(owned bool) []*entityRef {
		var out []*entityRef

		for _, p := range e.entityPaths(owned) {
			if !owned && p.owner != nil || owned && p.owner == nil {
				continue
			}

			names := p.names()
			if len(names) >= len(want) && equalNames(names[len(names)-len(want):], want) {
				out = append(out, p)
			}
		}

		return out
	}

	if found := match(false); len(found) > 0 {
		return found
	}

	return match(true)
}

func equalNames(a, b []string) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// splitDefinitionPath splits a reference into its definition path's
// entry name and the rest, "<VERB>Q.K" into "VERB" and "Q.K"; the entry
// name is "" when there is none.
func splitDefinitionPath(ref string) (entry, rest string, ok bool) {
	if !strings.HasPrefix(ref, "<") {
		return "", ref, true
	}

	end := strings.IndexByte(ref, '>')
	if end < 2 || end == len(ref)-1 {
		return "", "", false
	}

	return ref[1:end], ref[end+1:], true
}

// occurrences are every matchedValue r holds for the entity e's
// parameter or qualifier: the parse's own, and for a qualifier each one a
// parameter's value carries (a local or positional one, whose every
// occurrence counts here), in the line's order.
func (r *Result) occurrences(e *entityRef) []*matchedValue {
	var out []*matchedValue

	if e.param != nil {
		if v, ok := r.values[e.param.Name]; ok {
			out = append(out, v)
		}

		return out
	}

	if e.owner != nil {
		if v, ok := r.paramValue(e.owner.Name, e.qual.Name); ok {
			out = append(out, v)
		}

		for _, item := range r.items[e.owner.Name] {
			if v, ok := item.values[e.qual.Name]; ok {
				out = append(out, v)
			}
		}

		return out
	}

	if v, ok := r.values[e.qual.Name]; ok {
		out = append(out, v)
	}

	for _, items := range r.items {
		for _, item := range items {
			if v, ok := item.values[e.qual.Name]; ok {
				out = append(out, v)
			}
		}
	}

	return out
}

// given reports whether the command line gives the entity e, negated or
// not as negated asks: an occurrence present not by default, and for a
// keyword path, the keywords along it in its value, the last negated or
// not as asked. typed is the entity as the line gave it: a qualifier's
// name or a keyword as typed, "NO" and all, else its name.
func (r *Result) given(e *entityRef, negated bool) (typed string, ok bool) {
	for _, v := range r.occurrences(e) {
		if !v.present || v.defaulted {
			continue
		}

		if len(e.keywords) == 0 {
			if v.negated == negated {
				return orName(v.typed, e.text(), negated), true
			}

			continue
		}

		if typed, ok := keywordGiven(v, e.keywords, negated); ok {
			return typed, true
		}
	}

	return "", false
}

// orName is typed, or when the line's text wasn't kept, the entity's name
// as it would be typed.
func orName(typed, name string, negated bool) string {
	switch {
	case typed != "":
		return typed
	case negated:
		return "NO" + name
	}

	return name
}

// keywordGiven follows path down v's keywords, returning the last as typed.
func keywordGiven(v *matchedValue, path []*Keyword, negated bool) (string, bool) {
	for _, k := range v.keys {
		if k.Str != path[0].Name || k.defaulted {
			continue
		}

		if len(path) == 1 {
			if k.negated == negated {
				return orName(k.typed, k.Str, negated), true
			}

			continue
		}

		if k.sub != nil {
			if typed, ok := keywordGiven(k.sub, path[1:], negated); ok {
				return typed, true
			}
		}
	}

	return "", false
}
