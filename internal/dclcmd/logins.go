package dclcmd

import "github.com/tucats/govax/internal/vmserrors"

// SET LOGINS (docs/planning/PHASE-150 - operators and users.md, Decision
// 9): the interactive limit, the most interactive jobs the system takes
// at once, the console's login counted. SET LOGINS/INTERACTIVE=n sets it
// (OPER; 0 turns away every login but an OPER account's); SET LOGINS and
// SET LOGINS/INTERACTIVE with no value show it. Each form writes the
// limit as it now is, in VMS 7.1's words (testdata/opr150's L01 to L03):
//
//	%SET-I-INTSET, login interactive limit = 5, current interactive value = 1
//
// and $STATUS is that message's condition, inhibited (%X107781BB, as
// testdata/usr144 saw it).

// setIntSet is SET-I-INTSET's condition with STS$M_INHIB_MSG.
const setIntSet = 0x107781BB

// SetLogins is SET LOGINS, set and n being /INTERACTIVE=n's.
func (c *Context) SetLogins(n int, set bool) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	limit, current, err := c.RTL.SetLogins(n, set)
	if err != nil {
		return err
	}

	c.Printf("%%SET-I-INTSET, login interactive limit = %d, current interactive value = %d\n", limit, current)

	if c.SetStatus != nil {
		c.SetStatus(setIntSet)
	}

	return nil
}
