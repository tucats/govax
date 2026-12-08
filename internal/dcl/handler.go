package dcl

// NeedsHandler reports whether the command r must run its Go handler
// rather than the image its table names, for a command that has both
// (docs/planning/PHASE-154 - native TYPE.md, Question 2): an image can
// reach only what RMS gives a VAX program, and RMS gives it no host
// files. So the handler runs when
//
//   - a qualifier marked /handler in the grammar is given (TYPE/HOST),
//     and not in its negated form; or
//   - a value of a $file parameter is one that host, the caller's rule
//     for where a name refers to, says is a host file (TYPE A.TXT with
//     the default directory on the host).
//
// A positional qualifier given after one element of a list counts too
// (that element's own Result, Items).
func (r *Result) NeedsHandler(host func(name string) bool) bool {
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

		if p.Type != TypeFile || host == nil {
			continue
		}

		for _, name := range r.List(p.Name) {
			if host(name) {
				return true
			}
		}
	}

	return false
}
