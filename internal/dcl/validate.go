package dcl

import (
	"fmt"

	"github.com/tucats/govax/internal/vmserrors"
)

// validate resolves every named cross-reference a grammar statement could
// only record as a string at definition time (a verb's /alias=, a
// qualifier's /syntax= or /alias=, a keyword's /syntax=, and any parameter/
// qualifier's /type= naming a user-defined Type) — matching DCLvalidate's
// role of catching dangling/forward references once a whole grammar has
// been read.
func (g *Grammar) validate() error {
	for _, e := range g.entries {
		if e.Alias != "" {
			target, ok := g.entries[e.Alias]
			if !ok {
				return vmserrors.New(vmserrors.CLI_ALIASNOTFOUND, e.Name, e.Alias)
			}

			e.aliasRef = target
		}

		if e.Assignment != "" {
			if _, ok := g.entries[e.Assignment]; !ok {
				return vmserrors.New(vmserrors.CLI_SYNTAXNOTFOUND, e.Name, e.Assignment)
			}
		}

		for _, p := range e.Parameters {
			if p.Type == TypeKeyword {
				t, ok := g.types[p.TypeName]
				if !ok {
					return vmserrors.New(vmserrors.CLI_TYPENOTFOUND, "Parameter", p.Name, p.TypeName)
				}

				p.typeRef = t
			}

			// A parameter's /unless= names one of the entry's own
			// qualifiers, spelled in full.
			if p.Unless != "" {
				if q, negated, err := e.qualifier(p.Unless); err != nil || negated || q.Name != p.Unless {
					return vmserrors.Reason(fmt.Sprintf("parameter %s: /unless=%s isn't a qualifier of %s", p.Name, p.Unless, e.Name))
				}
			}

			// A parameter's own private qualifier list (Phase 23's
			// parameter-scoped qualifiers, e.g. COPY's /HOST nested under
			// SOURCE and again under DESTINATION) needs exactly the same
			// cross-reference resolution as the entry's own top-level
			// qualifier list below — just resolved against that one
			// parameter's list instead of the whole entry's. validateQualifiers
			// is shared between both call sites so the two stay in lockstep.
			if err := validateQualifiers(g, p.Qualifiers); err != nil {
				return err
			}
		}

		if err := validateQualifiers(g, e.Qualifiers); err != nil {
			return err
		}

		// A synonym's two names must be the entry's own switch
		// qualifiers, spelled in full, since the parse forgets one by
		// the other's name.
		for _, s := range e.Synonyms {
			for _, name := range []string{s.Qual1, s.Qual2} {
				q, negated, err := e.qualifier(name)
				if err != nil || negated || q.Name != name || q.hasValue() || q.aliasRef != nil {
					return vmserrors.New(vmserrors.CLI_SYNONYMNOTFOUND, e.Name, name)
				}
			}
		}

	}

	for _, t := range g.types {
		for _, kw := range t.Keywords {
			if kw.Syntax != "" {
				if _, ok := g.entries[kw.Syntax]; !ok {
					return vmserrors.New(vmserrors.CLI_KEYWORDSYNTAXNOTFOUND, t.Name, kw.Name, kw.Syntax)
				}
			}

			if kw.ValueType != TypeSwitch {
				t.valued = true
			}

			if kw.ValueType == TypeKeyword {
				vt, ok := g.types[kw.ValueTypeName]
				if !ok {
					return vmserrors.New(vmserrors.CLI_TYPENOTFOUND, "Keyword", kw.Name, kw.ValueTypeName)
				}

				kw.valueTypeRef = vt
			}
		}
	}

	// A DISALLOW's entities, once every entry's and keyword's type is
	// resolved (a keyword path goes through them, and a definition path
	// into another entry).
	for _, e := range g.entries {
		for _, d := range e.Disallows {
			if err := g.resolveDisallow(e, d); err != nil {
				return err
			}
		}
	}

	return nil
}

// validateQualifiers resolves the named cross-references (/type=, /syntax=,
// /alias=) carried by one flat list of qualifiers — a helper shared by
// validate() between an Entry's own top-level Qualifiers list and each of
// its Parameters' private, parameter-scoped Qualifiers list (Phase 23),
// so both kinds of qualifier get identical validation. An /alias= is
// resolved against this same list (quals), not the whole entry: an
// entry-level qualifier can only alias another entry-level qualifier, and a
// parameter-scoped qualifier can only alias another qualifier declared on
// that same parameter — aliasing across scopes isn't supported, and no
// command this project defines needs it.
func validateQualifiers(g *Grammar, quals []*Qualifier) error {
	for _, q := range quals {
		if q.Type == TypeKeyword {
			t, ok := g.types[q.TypeName]
			if !ok {
				return vmserrors.New(vmserrors.CLI_TYPENOTFOUND, "Qualifier", q.Name, q.TypeName)
			}

			q.typeRef = t
		}

		if q.Syntax != "" {
			if _, ok := g.entries[q.Syntax]; !ok {
				return vmserrors.New(vmserrors.CLI_SYNTAXNOTFOUND, q.Name, q.Syntax)
			}
		}

		if q.Alias != "" {
			target, _, err := matchQualifier(quals, q.Alias)
			if err != nil {
				return vmserrors.New(vmserrors.CLI_QUALALIASNOTFOUND, q.Name, q.Alias)
			}

			q.aliasRef = target
		}
	}

	return nil
}
