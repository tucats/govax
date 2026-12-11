package console

import (
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/edt"
)

// edtRequest is EDIT/EDT's parameter and qualifiers, from the edit_edt
// syntax or a bare EDIT's (console.dcl).
func edtRequest(r *dcl.Result) dclcmd.EDTRequest {
	file := func(name string) edt.FileOption {
		return edt.FileOption{Given: given(r, name), Negated: r.Negated(name), Spec: r.String(name)}
	}

	return dclcmd.EDTRequest{
		Input:    r.String("SPEC"),
		Command:  file("COMMAND"),
		Journal:  file("JOURNAL"),
		Output:   file("OUTPUT"),
		NoCreate: given(r, "CREATE") && r.Negated("CREATE"),
		ReadOnly: readOnly(r),
		Recover:  given(r, "RECOVER") && !r.Negated("RECOVER"),
	}
}

// readOnly is /READ_ONLY given, not negated.
func readOnly(r *dcl.Result) bool { return given(r, "READ_ONLY") && !r.Negated("READ_ONLY") }
