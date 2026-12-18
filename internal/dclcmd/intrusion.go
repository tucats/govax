package dclcmd

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmserrors"
)

// SHOW INTRUSION and DELETE/INTRUSION_RECORD (docs/planning/PHASE-184 -
// web terminal milestone.md, Decision 2): the break-in database the
// listeners keep (corevms's intrusion.go), in VMS 7.1's form
// (testdata/fit184's I01 to I03):
//
//	Intrusion       Type       Count        Expiration         Source
//	--------------  ---------  -----  -----------------------  --------------------
//	   NETWORK      INTRUDER      6   14-DEC-2026 20:57:32.93  192.168.1.20::
//	   NETWORK      SUSPECT       1   14-DEC-2026 20:57:02.95  192.168.1.20::ALICE
//
// /TYPE=SUSPECT or INTRUDER shows only that type (ALL, the default,
// both); /OUTPUT writes the lines to a file and nothing to the terminal.
// No record to show is SHOW-F-NOINTRUDERS. /OLD, VAX's kernel-mode
// database before VMS 6.1, shows the same records: govax has one
// database. SHOW needs SECURITY; DELETE needs SECURITY and CMKRNL.
//
// DELETE/INTRUSION_RECORD takes a record's source as SHOW writes it, and
// says nothing when it deletes one. When it can't, it says why
// (SECSRV-E-NOSUCHINTRUDER, or SECSRV-E-CIADBEMPTY for an empty
// database), and $STATUS is still success, as VMS 7.1 left it.

// IntrusionOptions are SHOW INTRUSION's qualifiers.
type IntrusionOptions struct {
	// Type is /TYPE's keyword: ALL (or ""), SUSPECT, or INTRUDER.
	Type string

	Output   string // /OUTPUT's file, "" for SYS$OUTPUT
	NoOutput bool   // /NOOUTPUT
}

// The SHOW INTRUSION report's heading lines.
const (
	intrusionColumns = "Intrusion       Type       Count        Expiration         Source"
	intrusionDashes  = "--------------  ---------  -----  -----------------------  --------------------"
)

// showNoIntruders is SHOW-F-NOINTRUDERS, VMS 7.1's $STATUS after it
// (testdata/fit184's I03).
const showNoIntruders = 0x107880BC

// ShowIntrusion is SHOW INTRUSION (see this file's opening comment).
func (c *Context) ShowIntrusion(opts IntrusionOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	if err := c.intrusionPrivilege("SHOW INTRUSION"); err != nil {
		return err
	}

	var lines []string

	for _, r := range c.RTL.System.Intrusions() {
		if intrusionTypeShown(opts.Type, r.Intruder) {
			lines = append(lines, IntrusionLine(r))
		}
	}

	if len(lines) == 0 {
		return vmserrors.ConditionError{Status: showNoIntruders,
			Text: "SHOW-F-NOINTRUDERS, no intrusion records match specification"}
	}

	lines = append([]string{intrusionColumns, intrusionDashes}, lines...)

	switch {
	case opts.NoOutput:
		return nil
	case opts.Output != "":
		return c.writeShowListing(opts.Output, lines)
	}

	for _, line := range lines {
		c.Printf("%s\n", line)
	}

	return nil
}

// intrusionTypeShown reports whether /TYPE=kind shows a record that is
// an intruder or a suspect.
func intrusionTypeShown(kind string, intruder bool) bool {
	switch strings.ToUpper(kind) {
	case "SUSPECT":
		return !intruder
	case "INTRUDER":
		return intruder
	}

	return true
}

// IntrusionLine is one record's line in SHOW INTRUSION's report: the
// class, the type, the count right-aligned, the expiration as an
// absolute time to the hundredth, and the source.
func IntrusionLine(r corevms.Intrusion) string {
	kind := "SUSPECT"
	if r.Intruder {
		kind = "INTRUDER"
	}

	expires := strings.ToUpper(r.Expires.Local().Format("_2-Jan-2006 15:04:05.00"))

	return fmt.Sprintf("   %-13s%-9s%6d   %23s  %s", r.Class, kind, r.Count, expires, r.Source)
}

// DeleteIntrusionRecord is DELETE/INTRUSION_RECORD source (see this
// file's opening comment).
func (c *Context) DeleteIntrusionRecord(source string) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	if err := c.intrusionPrivilege("DELETE/INTRUSION_RECORD"); err != nil {
		return err
	}

	if err := c.intrusionPrivilege("DELETE/INTRUSION_RECORD/CMKRNL"); err != nil {
		return err
	}

	switch c.RTL.System.DeleteIntrusionRecord(source) {
	case corevms.NoSuchIntruder:
		c.Printf("%%SECSRV-E-NOSUCHINTRUDER, no intruder or suspect matches your specification\n")
	case corevms.IntrusionsEmpty:
		c.Printf("%%SECSRV-E-CIADBEMPTY, no intruders or suspects currently exist\n")
	case corevms.IntrusionDeleted:
	}

	// SS$_NORMAL itself, as VMS 7.1's image left it, not DCL's
	// CLI$_NORMAL.
	if c.SetStatus != nil {
		c.SetStatus(ssNormal)
	}

	return nil
}

// intrusionPrivilege asks the privilege gate about command, refused as
// VMS 7.1's images refused it: the message shown, and $STATUS the status
// with the bit that says so (%X10002934 for SS$_NOSECURITY,
// testdata/fit184's I02, and SET and SHOW AUDIT's, testdata/dev192's
// H07).
func (c *Context) intrusionPrivilege(command string) error {
	if c.RTL == nil {
		return nil
	}

	if st := c.RTL.CommandPrivilege(command); st != 0 {
		return vmserrors.ConditionError{Status: st | stsInhibitMsg, Text: strings.TrimPrefix(ConditionLine(st), "-")}
	}

	return nil
}
