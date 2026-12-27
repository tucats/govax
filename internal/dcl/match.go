package dcl

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

func upcase(s string) string { return strings.ToUpper(s) }

// ambiguousError/unrecognizedError match DCLkeysearch's/DCLqualsearch's own
// two distinct error messages ("unrecognized keyword %s" vs. "ambigious
// keyword %s") for an unmatched or ambiguous abbreviation.
func unrecognizedError(kind, token string) error {
	return vmserrors.New(vmserrors.CLI_UNRECOGNIZED, kind, token)
}

func ambiguousError(kind, token string) error {
	return vmserrors.New(vmserrors.CLI_AMBIGUOUS, kind, token)
}

// matchKeyword resolves token (already upcased) against keywords by
// unambiguous prefix, allowing a "NO" prefix to negate a match (unless the
// full, un-negated name is itself a better/unique match) — a direct port of
// DCLkeysearch's matching rule, minus its DCL_NONEGATE per-keyword flag
// (unused by any keyword in testdata/dcl/evax.dcl).
func matchKeyword(keywords []*Keyword, token string) (kw *Keyword, negated bool, err error) {
	var found *Keyword

	count := 0
	exact := false

	for _, k := range keywords {
		if strings.HasPrefix(k.Name, token) {
			if !exact {
				found, count = k, count+1
			}

			if k.Name == token {
				found, count, exact = k, 1, true
			}
		}
	}

	if count == 1 {
		return found, false, nil
	}

	if strings.HasPrefix(token, "NO") && len(token) > 2 {
		// The match found for the rest of the token is a negated one.
		// (This used to return the recursive call's negated=false
		// unchanged, losing the NO; fixed in docs/planning/PHASE-25 - logical
		// names.md subtask 5.)
		kw, _, err = matchKeyword(keywords, token[2:])
		if err == nil {
			return kw, true, nil
		}

		// A word no keyword matches, with or without its NO, is named
		// whole, as VMS 7.3 named it (SET NOSUCHOPTION is
		// \NOSUCHOPTION\: testdata/msg157's D06).
		if count > 0 || !isUnrecognized(err) {
			return nil, false, err
		}

		return nil, false, unrecognizedError("keyword", token)
	}

	if count == 0 {
		return nil, false, unrecognizedError("keyword", token)
	}

	return nil, false, ambiguousError("keyword", token)
}

// matchQualifier resolves token (already upcased, no leading "/") against an
// Entry's qualifiers by unambiguous prefix, with the same NO-prefix
// negation rule as matchKeyword — a direct port of DCLqualsearch.
func matchQualifier(quals []*Qualifier, token string) (q *Qualifier, negated bool, err error) {
	var found *Qualifier

	count := 0
	exact := false

	for _, cand := range quals {
		if strings.HasPrefix(cand.Name, token) {
			if !exact {
				found, count = cand, count+1
			}

			if cand.Name == token {
				found, count, exact = cand, 1, true
			}
		}
	}

	if count == 1 {
		return found, false, nil
	}

	if strings.HasPrefix(token, "NO") && len(token) > 2 {
		q, _, err = matchQualifier(quals, token[2:])
		if err == nil {
			return q, true, nil
		}

		if count > 0 || !isUnrecognized(err) {
			return nil, false, err
		}
	}

	if count > 1 {
		return nil, false, ambiguousError("qualifier", token)
	}

	// Nothing has the token as a prefix: the first four letters decide.
	q, err = fourLetterMatch(quals, token, func(q *Qualifier) string { return q.Name }, "qualifier")

	return q, false, err
}

// matchVerb resolves token (already upcased) against the grammar's
// top-level verbs by unambiguous prefix (no NO-prefix negation — a verb
// can't be negated), matching how DCLverb-created entries are looked up
// during DCLparse's "verb" FSM state.
func (g *Grammar) matchVerb(token string) (*Entry, error) {
	found, err := matchVerbIn(g.verbOrder, token, func(e *Entry) string { return e.Name }, g.cld)
	if err != nil {
		return nil, err
	}

	if found.aliasRef != nil {
		return found.aliasRef, nil
	}

	return found, nil
}

// MatchVerbName is the name of names a command's first word, token
// (uppercase), means, by the rule a grammar matches its verbs by: the
// name itself, else the one name it abbreviates, else past four letters
// the one name whose first four are its first four. A process's command
// table, its own verbs and the system's, is matched by it
// (internal/dclshell's SET COMMAND).
//
// Past four letters, where more than one name has the token's first four,
// the first of them in names' order is taken, as VMS 7.1 took QAZZX for
// the first of QAZZ1 and QAZZ2 (the probe's R13).
func MatchVerbName(names []string, token string) (string, error) {
	return matchVerbIn(names, token, func(n string) string { return n }, true)
}

// matchVerbIn is matchVerb's rule over cands, each named by name; first
// takes the first of several names alike in four letters (a CLD's table's
// rule, and a process's), where govax's own grammars call that ambiguous.
func matchVerbIn[T any](cands []T, token string, name func(T) string, first bool) (T, error) {
	var (
		found T
		zero  T
	)

	count := 0
	exact := false

	for _, c := range cands {
		n := name(c)
		if strings.HasPrefix(n, token) {
			if !exact {
				found, count = c, count+1
			}

			if n == token {
				found, count, exact = c, 1, true
			}
		}
	}

	if count > 1 {
		return zero, ambiguousError("verb", token)
	}

	if count == 0 {
		// Nothing has the token as a prefix: the first four letters
		// decide.
		if first && len(token) > 4 {
			for _, c := range cands {
				if n := name(c); len(n) >= 4 && n[:4] == token[:4] {
					return c, nil
				}
			}
		}

		return fourLetterMatch(cands, token, name, "verb")
	}

	return found, nil
}

// HasVerb reports whether word names one of the grammar's verbs, by the
// same rule a command line's first word is matched: any unambiguous
// prefix, or past four letters its first four, in any case. The debugger uses it to tell a console command
// typed at its prompt from a plain typing mistake.
func (g *Grammar) HasVerb(word string) bool {
	_, err := g.matchVerb(strings.ToUpper(word))

	return err == nil
}

// VerbName is the name of the verb word names, matched as HasVerb
// matches it, an alias's own verb for an alias; ok is false for none.
// DCL uses it to know a RECALL that its grammar then refuses.
func (g *Grammar) VerbName(word string) (name string, ok bool) {
	e, err := g.matchVerb(strings.ToUpper(word))
	if err != nil {
		return "", false
	}

	return e.Name, true
}

// fourLetterMatch is DCL's second way of matching a qualifier or a verb,
// for a token no name has as a prefix: one typed longer than its name, or
// past its fourth letter with others after it, is matched on its first
// four letters alone, so /FULLXYZ is /FULL, /PROTXYZ /PROTECTION,
// /EXPIRATION DIRECTORY's /EXPIRED, and DIREX DIRECTORY, as VMS 7.1's DCL
// took them (testdata/sel139's round 2, M01 to M14). A keyword isn't
// matched so: matchKeyword has no such rule. A token of four letters or
// fewer has only the prefix rule.
func fourLetterMatch[T any](cands []T, token string, name func(T) string, kind string) (T, error) {
	var (
		found T
		zero  T
		count int
	)

	if len(token) > 4 {
		for _, c := range cands {
			if n := name(c); len(n) >= 4 && n[:4] == token[:4] {
				found, count = c, count+1
			}
		}
	}

	switch count {
	case 0:
		return zero, unrecognizedError(kind, token)
	case 1:
		return found, nil
	default:
		return zero, ambiguousError(kind, token)
	}
}

// isUnrecognized reports whether err is the unrecognized-name error, not
// an ambiguous one.
func isUnrecognized(err error) bool {
	return errors.Is(err, vmserrors.New(vmserrors.CLI_UNRECOGNIZED))
}
