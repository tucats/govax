package sysman

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is DISKQUOTA, the disk quota utility of VMS before 7.1 moved
// its commands into SYSMAN, which VMS 7.1 still has as
// SYS$SYSTEM:DISKQUOTA.EXE (docs/planning/PHASE-164 - disk quotas.md,
// Decision 14). Its commands are SYSMAN's DISKQUOTA commands, carried out
// by the same code (diskquota.go); only its frame differs, as VMS 7.1's
// showed it (A.7's item 10):
//
//   - The prompt is "DISKQ>", with no space, and there is no banner and
//     no OPER needed.
//   - USE names the volume, SYS$DISK's until then; USE of a device that
//     doesn't exist says NOSUCHDEV at once, one that isn't a disk only
//     when a command uses it.
//   - A command that fails prints an operation line of DISKQ's, then its
//     cause with "%" and severity E: "%SYSTEM-E-QFNOTACT, ...".
//   - An owner that won't parse has no operation line: IVIDENT, or
//     NOSUCHID for a name the rights database hasn't.
//   - A command it doesn't know is INV_CMD over the word between
//     backslashes, and a syntax error SYNTAX over the line with the token
//     that failed between them ("SHOW\\" for a SHOW with no owner).
//   - SHOW of a wildcard prints a heading and a row for each entry,
//     without SYSMAN's title; SHOW of one owner, two lines of prose.

// diskqPrompt is DISKQUOTA's prompt.
const diskqPrompt = "DISKQ>"

// DISKQUOTA's table: the owner in 18 columns, the usage in 13, the quota
// in 18, the overdraft in 13 (62 columns, as VMS 7.1's rows).
const (
	diskqHeading = "     UIC          Usage        Permanent Quota   Overdraft Limit"
	diskqRow     = "%-18s%-13d%-18d%-13d"
)

// RunDiskquota runs DISKQUOTA with command, the rest of the line that
// started it. VMS 7.1 didn't carry a command on MCR DISKQUOTA's line out
// alone, but prompted on, and so does govax (it's ignored). It returns
// the condition value DCL is to leave in $STATUS, SS$_NORMAL as VMS 7.1
// left it.
func (u *Utility) RunDiskquota(string) uint32 {
	g, err := loadDiskquotaGrammar()
	if err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)

		return ssAbort
	}

	u.grammar = g
	u.bindDiskquota()

	for {
		line, ok := u.Read(diskqPrompt)
		if !ok || isExit(line) {
			return ssNormal
		}

		u.diskqCommand(line)
	}
}

// loadDiskquotaGrammar parses diskquota.dcl, govax's own copy.
func loadDiskquotaGrammar() (*dcl.Grammar, error) {
	return loadNamedGrammar("diskquota.dcl")
}

// diskqCommand parses and runs one of DISKQUOTA's command lines.
func (u *Utility) diskqCommand(line string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "!") {
		return
	}

	r, err := u.grammar.Parse(line)
	if err != nil {
		u.diskqParseFailure(line, err)

		return
	}

	if err := u.grammar.Dispatch(r); err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)
	}
}

// diskqParseFailure reports a line the grammar refused: an unknown verb
// INV_CMD; anything else SYNTAX, over the line with the failing token
// between backslashes. A qualifier SHOW doesn't take fails at its "/"
// (VMS 7.1: "SHOW *\/\OUTPUT"), after SHOW has shown what the line asked
// before it, as VMS 7.1's did; a missing parameter fails at the end of
// the line, an empty token ("SHOW\\").
func (u *Utility) diskqParseFailure(line string, err error) {
	var ve vmserrors.VMSError
	if errors.As(err, &ve) && ve.Status == vmserrors.CLI_UNRECOGNIZED && len(ve.Arguments) == 2 {
		word := strings.TrimPrefix(fmt.Sprint(ve.Arguments[1]), "/")

		switch ve.Arguments[0] {
		case "verb":
			u.message("DISKQ", "INV_CMD")
			fmt.Fprintf(u.Out, "\\%s\\\n", strings.ToUpper(word))

			return
		case "qualifier":
			at := strings.Index(strings.ToUpper(line), "/"+strings.ToUpper(word))
			if at >= 0 {
				// SHOW, which takes no qualifier, does its work first.
				if verb, _, _ := strings.Cut(strings.ToUpper(line), " "); strings.HasPrefix("SHOW", verb) && len(verb) > 0 {
					u.diskqCommand(line[:at])
					u.syntax(line[:at] + `\/\` + line[at+1:])

					return
				}

				end := at + 1 + len(word)
				u.syntax(line[:at] + `\` + line[at:end] + `\` + line[end:])

				return
			}
		}
	}

	u.syntax(line + `\\`)
}

// syntax is DISKQUOTA's SYNTAX over the line given, which marks the
// failing token.
func (u *Utility) syntax(marked string) {
	u.message("DISKQ", "SYNTAX")
	fmt.Fprintln(u.Out, marked)
}

// diskqCause writes code as DISKQUOTA writes a cause: "%" and severity E,
// whatever its own.
func (u *Utility) diskqCause(code uint32) {
	fmt.Fprintln(u.Out, causeLine(code, "%", 'E'))
}

// diskqFailure writes the operation line ident, then the cause.
func (u *Utility) diskqFailure(ident string, code uint32) {
	u.message("DISKQ", ident)
	u.diskqCause(code)
}

// diskqOwner reads verb's owner as DISKQUOTA does, reporting one it
// can't as IVIDENT or NOSUCHID, and none at all as a syntax error at the
// end of the line ("SHOW\\", as VMS 7.1 said: it doesn't ask for one);
// ok is false then.
func (u *Utility) diskqOwner(verb, text string, wild bool) (rms.QuotaPattern, bool) {
	if strings.TrimSpace(text) == "" {
		u.syntax(verb + `\\`)

		return rms.QuotaPattern{}, false
	}

	p, err := u.parseOwner(text, wild)
	if err == nil {
		return p, true
	}

	code := vmsdef.Symbols["SS$_IVIDENT"]

	var missing security.ErrNoSuchIdentifier
	if errors.As(err, &missing) {
		code = vmsdef.Symbols["SS$_NOSUCHID"]
	}

	u.diskqCause(code)

	return rms.QuotaPattern{}, false
}

// diskqDevice is the volume DISKQUOTA's commands work on: USE's, or
// SYS$DISK's; or the status that says why there is none.
func (u *Utility) diskqDevice() (string, uint32) {
	return u.device(u.use)
}

// bindDiskquota binds DISKQUOTA's commands.
func (u *Utility) bindDiskquota() {
	g := u.grammar

	g.Bind("EXIT", func(*dcl.Result) error { return nil })
	g.Bind("HELP", func(r *dcl.Result) error { return u.help(r.String("TOPIC")) })
	g.Bind("USE", func(r *dcl.Result) error { return u.diskqUse(r.String("DEVICE")) })
	g.Bind("SHOW", func(r *dcl.Result) error { return u.diskqShow(r) })
	g.Bind("ADD", func(r *dcl.Result) error { return u.diskqEntry(r, "ADDERR") })
	g.Bind("MODIFY", func(r *dcl.Result) error { return u.diskqEntry(r, "MODIFYERR") })
	g.Bind("REMOVE", func(r *dcl.Result) error { return u.diskqEntry(r, "REMOVERR") })
	g.Bind("CREATE", func(*dcl.Result) error { return u.diskqVolume(dqCreate, "CREATERR") })
	g.Bind("ENABLE", func(*dcl.Result) error { return u.diskqVolume(dqEnable, "ACTERR") })
	g.Bind("DISABLE", func(*dcl.Result) error { return u.diskqVolume(dqDisable, "DACTERR") })
	g.Bind("REBUILD", func(*dcl.Result) error { return u.diskqVolume(dqRebuild, "REBUILDERR") })
}

// diskqUse is USE: the device, which must exist (NOSUCHDEV); whether it
// has a volume with quotas is the next command's to find out, as VMS
// 7.1's USE NLA0: said nothing.
func (u *Utility) diskqUse(text string) error {
	physical, err := rms.PhysicalDevice(u.Logicals, text)
	if err != nil {
		u.diskqCause(ssIVDEVNAM)

		return nil
	}

	if _, mounted := u.Mounts.Lookup(physical); !mounted && u.Device != nil {
		if exists, _ := u.Device(physical); !exists {
			u.diskqCause(ssNOSUCHDEV)

			return nil
		}
	}

	u.use = physical + ":"

	return nil
}

// diskqShow is SHOW: a wildcard's heading and rows, the heading first
// even when the walk fails (VMS 7.1's QFNOTACT and NOPRIV came after it);
// one owner's two lines, or EXAMINERR alone.
func (u *Utility) diskqShow(r *dcl.Result) error {
	p, ok := u.diskqOwner("SHOW", r.String("OWNER"), true)
	if !ok {
		return nil
	}

	device, st := u.diskqDevice()

	if !wildcard(p) {
		if st != 0 {
			u.diskqFailure("EXAMINERR", st)

			return nil
		}

		e, err := u.Mounts.ExamineQuota(u.credentials(), device, p.Owner)
		if err != nil {
			u.diskqFailure("EXAMINERR", rms.QuotaStatus(err))

			return nil
		}

		fmt.Fprintf(u.Out, "UIC %s has %d blocks used\nof %d authorized, %d permitted overdraft.\n",
			u.ownerText(e.Owner), e.Usage, e.PermQuota, e.Overdraft)

		return nil
	}

	fmt.Fprintln(u.Out, diskqHeading)

	if st != 0 {
		u.diskqFailure("EXAMINERR", st)

		return nil
	}

	entries, err := u.quotaEntries(device, p)
	for _, e := range entries {
		fmt.Fprintf(u.Out, diskqRow+"\n", u.ownerText(e.Owner), e.Usage, e.PermQuota, e.Overdraft)
	}

	if err != nil {
		u.diskqFailure("EXAMINERR", rms.QuotaStatus(err))
	}

	return nil
}

// diskqEntry is ADD, MODIFY, or REMOVE, failing with the operation line
// ident.
func (u *Utility) diskqEntry(r *dcl.Result, ident string) error {
	var limits rms.QuotaLimits

	if ident != "REMOVERR" {
		l, ok := u.diskqLimits(r)
		if !ok {
			return nil
		}

		limits = l
	}

	p, ok := u.diskqOwner(diskqVerbs[ident], r.String("OWNER"), false)
	if !ok {
		return nil
	}

	device, st := u.diskqDevice()
	if st != 0 {
		u.diskqFailure(ident, st)

		return nil
	}

	creds := u.credentials()

	switch ident {
	case "ADDERR":
		_, err := u.Mounts.AddQuota(creds, device, p.Owner, limits)
		u.diskqResult(ident, err)
	case "MODIFYERR":
		_, _, err := u.Mounts.ModifyQuota(creds, device, p, 0, rms.QuotaChange{QuotaLimits: limits})
		u.diskqResult(ident, err)
	default:
		_, _, err := u.Mounts.RemoveQuota(creds, device, p, 0)
		u.diskqResult(ident, err)
	}

	return nil
}

// diskqVerbs are the entry commands' verbs, by their operation lines.
var diskqVerbs = map[string]string{"ADDERR": "ADD", "MODIFYERR": "MODIFY", "REMOVERR": "REMOVE"}

// diskqResult reports err, if any, under the operation line ident.
func (u *Utility) diskqResult(ident string, err error) {
	if err != nil {
		u.diskqFailure(ident, rms.QuotaStatus(err))
	}
}

// diskqLimits reads /PERMQUOTA and /OVERDRAFT; a value that isn't a
// number, or is out of range, is a syntax error at it (unconfirmed: VMS
// 7.1's DISKQUOTA wasn't given one).
func (u *Utility) diskqLimits(r *dcl.Result) (rms.QuotaLimits, bool) {
	var l rms.QuotaLimits

	for _, q := range []struct {
		name  string
		value *uint32
		set   *bool
	}{
		{"PERMQUOTA", &l.PermQuota, &l.SetPermQuota},
		{"OVERDRAFT", &l.Overdraft, &l.SetOverdraft},
	} {
		if !r.Present(q.name) {
			continue
		}

		n, err := parseQuotaValue(r.String(q.name))
		if err != nil {
			u.syntax(`\` + strings.ToUpper(r.String(q.name)) + `\`)

			return l, false
		}

		*q.value, *q.set = n, true
	}

	return l, true
}

// diskqVolume is CREATE, ENABLE, DISABLE, or REBUILD, failing with the
// operation line ident. VMS 7.1's REBUILD wasn't seen failing: its line,
// REBUILDERR, is govax's (unconfirmed).
func (u *Utility) diskqVolume(which int, ident string) error {
	device, st := u.diskqDevice()
	if st == 0 {
		st = rmsStatus(u.volumeCommand(which, device))
	}

	if st != 0 {
		u.diskqFailure(ident, st)
	}

	return nil
}

// rmsStatus is 0 for no error, else rms.QuotaStatus's.
func rmsStatus(err error) uint32 {
	if err == nil {
		return 0
	}

	return rms.QuotaStatus(err)
}
