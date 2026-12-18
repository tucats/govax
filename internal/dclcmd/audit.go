package dclcmd

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET AUDIT and SHOW AUDIT (docs/planning/PHASE-192 - device
// security.md, Decision 9): the security alarms and audits the system
// raises. The settings and their rules are corevms's (audit.go,
// auditset.go); here are the commands' qualifiers and output.

// AuditOptions are SET AUDIT's and SHOW AUDIT's qualifiers: /ALARM,
// /AUDIT, SHOW's /ALL, /CLASS, and /ENABLE's and /DISABLE's keywords,
// each as typed with its value ("ACCESS=(FAILURE:READ)").
type AuditOptions struct {
	Alarm, Audit, All     bool
	Class                 string
	Enable, Disable       []string
	HasEnable, HasDisable bool

	// Output is SHOW AUDIT's /OUTPUT file, "" for SYS$OUTPUT, and
	// NoOutput /NOOUTPUT.
	Output   string
	NoOutput bool
}

// SetAudit is SET AUDIT/ALARM and /AUDIT with /ENABLE, /DISABLE, and
// /CLASS. It needs SECURITY (%SYSTEM-F-NOSECURITY). /ENABLE or /DISABLE
// without /ALARM or /AUDIT is %CLI-W-INSFPRM (unconfirmed: the DCL
// Dictionary says one is required, not what is said without). /AUDIT's
// settings are kept, and %GOVAX-I-NOJOURNAL says no journal is written.
func (c *Context) SetAudit(o AuditOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	if (o.HasEnable || o.HasDisable) && !o.Alarm && !o.Audit {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	// Without SECURITY: the message, and $STATUS %X10002934, as VMS
	// 7.1's image refused TESTER (testdata/dev192's H07).
	if err := c.intrusionPrivilege("SET AUDIT"); err != nil {
		return err
	}

	if err := c.RTL.SetAudit(corevms.AuditChange{
		Alarm: o.Alarm, Audit: o.Audit, Class: o.Class,
		Enable: o.Enable, Disable: o.Disable, HasEnable: o.HasEnable, HasDisable: o.HasDisable,
	}); err != nil {
		return err
	}

	if o.Audit && (o.HasEnable || o.HasDisable) {
		c.Printf("%%%s\n", vmserrors.New(vmserrors.GOVAX_NOJOURNAL))
	}

	// $STATUS is SS$_NORMAL, as VMS 7.1's SET AUDIT left it
	// (testdata/dev192's H02, H05, H06, H08).
	return c.normalStatus(nil)
}

// ShowAudit is SHOW AUDIT[/ALARM][/AUDIT][/ALL][/OUTPUT], in VMS 7.1's
// layout (testdata/dev192's S00, H01). It needs SECURITY.
func (c *Context) ShowAudit(o AuditOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	if err := c.intrusionPrivilege("SET AUDIT"); err != nil {
		return err
	}

	lines, err := c.RTL.ShowAudit(o.Alarm, o.Audit, o.All)
	if err != nil {
		return err
	}

	switch {
	case o.NoOutput:
		return nil
	case o.Output != "":
		return c.writeShowListing(o.Output, lines)
	}

	for _, l := range lines {
		c.Printf("%s\n", l)
	}

	return nil
}
