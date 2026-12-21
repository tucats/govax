package dclcmd

import (
	"errors"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SetUIC is SET UIC uic: the process's UIC changed, which its protection
// checks and its group logical name table follow. VMS 7.3-1's DCL
// Dictionary lists the command among the obsolete ones, "not replaced";
// VMS 7.1 has it (testdata/ans199's S02). It needs CMKRNL, as changing
// the process's control block from kernel mode does. The UIC is "[g,m]"
// or an identifier the rights database has ("[SYSTEM]", "SYSTEM").
func (c *Context) SetUIC(text string) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	lookup := func(name string) (uint32, bool) {
		v, status := c.RTL.IdentifierValue(name)

		return v, status == 0
	}

	uic, err := security.ParseUIC(text, lookup)
	if err != nil {
		var missing security.ErrNoSuchIdentifier
		if errors.As(err, &missing) {
			return statusFailure(vmsdef.Symbols["SS$_NOSUCHID"])
		}

		return statusFailure(vmsdef.Symbols["SS$_IVIDENT"])
	}

	if st := c.RTL.CommandPrivilege("SET UIC"); st != 0 {
		return statusFailure(st)
	}

	c.RTL.SetProcessUIC(uint32(uic))

	return nil
}
