package console

import (
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// The file selection qualifiers' binding (docs/planning/PHASE-139 - file
// selection qualifiers.md): every command that takes /EXCLUDE, /BY_OWNER,
// /SINCE, /BEFORE, and the four date kinds reads them here, into the
// dclcmd.SelectionQualifiers its handler takes, and /CONFIRM with them
// for the commands that have it (not DIRECTORY or SHOW SECURITY).

// qualifierScope is where a command's qualifiers are in its parse: the
// verb's own (param ""), or those that follow one of its parameters, as
// BACKUP's input file-selection qualifiers follow its input specifier.
type qualifierScope struct {
	r     *dcl.Result
	param string
}

// verbScope is the verb's own qualifiers; paramScope those param scopes.
func verbScope(r *dcl.Result) qualifierScope { return qualifierScope{r: r} }

func paramScope(r *dcl.Result, param string) qualifierScope {
	return qualifierScope{r: r, param: param}
}

// given reports whether the qualifier was typed, and not in its NO form.
func (q qualifierScope) given(name string) bool {
	if q.param == "" {
		return q.r.Present(name) && !q.r.Negated(name) && !q.r.Defaulted(name)
	}

	return q.r.ParamPresent(q.param, name) && !q.r.ParamNegated(q.param, name) && !q.r.ParamDefaulted(q.param, name)
}

// str is the qualifier's value.
func (q qualifierScope) str(name string) string {
	if q.param == "" {
		return q.r.String(name)
	}

	return q.r.ParamString(q.param, name)
}

// list is the qualifier's list of values, without the empty value a
// list given no value has.
func (q qualifierScope) list(name string) []string {
	if q.param == "" {
		return nonEmpty(q.r.List(name))
	}

	return nonEmpty(q.r.ParamList(q.param, name))
}

// selectionDates are the qualifiers that choose the date /SINCE and
// /BEFORE test, each with its rms.DateKind.
var selectionDates = []struct {
	name string
	kind rms.DateKind
}{
	{"CREATED", rms.DateCreated},
	{"MODIFIED", rms.DateModified},
	{"EXPIRED", rms.DateExpired},
	{"BACKUP", rms.DateBackup},
}

// selectionQualifiers reads the file selection qualifiers in scope q,
// the date kind defaultDate when none is given (rms.DateCreated for the
// DCL commands, rms.DateModified for BACKUP). Two date kinds are
// CLI-F-BADQUALIFIERCOMBO, as two of BACKUP's were (what VMS says is
// unconfirmed: the phase's probe).
func selectionQualifiers(q qualifierScope, defaultDate rms.DateKind) (dclcmd.SelectionQualifiers, error) {
	sel := dclcmd.SelectionQualifiers{
		Exclude: q.list("EXCLUDE"),
		Date:    defaultDate,
		Confirm: q.given("CONFIRM"),
	}

	if q.given("SINCE") {
		sel.Since = q.str("SINCE")
	}

	if q.given("BEFORE") {
		sel.Before = q.str("BEFORE")
	}

	if q.given("BY_OWNER") {
		owner := q.str("BY_OWNER")
		sel.ByOwner = &owner
	}

	chosen := ""

	for _, d := range selectionDates {
		if !q.given(d.name) {
			continue
		}

		if chosen != "" {
			return sel, vmserrors.New(vmserrors.CLI_BADQUALIFIERCOMBO, "/"+chosen, "/"+d.name)
		}

		chosen, sel.Date = d.name, d.kind
	}

	return sel, nil
}
