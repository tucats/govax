package dcl

// NeedsHandler reports whether the command r must run its Go handler
// rather than the image its table names, for a command that has both
// (docs/planning/PHASE-154 - native TYPE.md, Question 2): when a
// qualifier marked /handler in the grammar is given, and not in its
// negated form, the qualifier being one only the Go handler can carry
// out. A positional qualifier given after one element of a list counts
// too (that element's own Result, Items).
//
// TYPE was the one command with both until its image read host files
// itself (docs/planning/PHASE-156 - host file system library.md, D.13):
// its /HOST was /handler, and a $file value on the host sent the
// command to the handler too. Neither is so now; the mechanism stays for
// a later command's qualifier that only Go can carry out.
func (r *Result) NeedsHandler() bool {
	if r == nil || r.entry == nil {
		return false
	}

	for _, q := range r.entry.Qualifiers {
		if q.Handler && r.Present(q.Name) && !r.Negated(q.Name) {
			return true
		}
	}

	for _, p := range r.entry.Parameters {
		for _, q := range p.Qualifiers {
			if q.Handler && r.ParamPresent(p.Name, q.Name) && !r.ParamNegated(p.Name, q.Name) {
				return true
			}

			for _, item := range r.Items(p.Name) {
				if q.Handler && item.Present(q.Name) && !item.Negated(q.Name) {
					return true
				}
			}
		}
	}

	return false
}
