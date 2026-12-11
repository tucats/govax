package sysman

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
)

// This file is the DISKQUOTA commands' work, over rms's quota API, which
// SYSMAN's DISKQUOTA commands and DISKQUOTA.EXE share, and SYSMAN's
// words for it (A.7's item 5): a command that works prints nothing but
// SHOW's display; one that fails prints
//
//	%SYSMAN-I-NODERR, error returned from node GOVAX
//	-SYSTEM-F-QFNOTACT, disk quotas not enabled on this volume

// Statuses the commands report.
var (
	ssQFNOTACT    = vmsdef.Symbols["SS$_QFNOTACT"]
	ssNOSUCHDEV   = vmsdef.Symbols["SS$_NOSUCHDEV"]
	ssILLIOFUNC   = vmsdef.Symbols["SS$_ILLIOFUNC"]
	ssDEVNOTMOUNT = vmsdef.Symbols["SS$_DEVNOTMOUNT"]
	ssIVDEVNAM    = vmsdef.Symbols["SS$_IVDEVNAM"]
)

// maxQuotaValue is the largest quota or overdraft taken: VMS 7.1 refused
// 4294967295 and -1 (A.7's item 5); where between it draws the line is
// unconfirmed, and govax's is the largest positive longword.
const maxQuotaValue = 0x7FFFFFFF

// credentials are what a DISKQUOTA command is checked with: the
// process's, its privileges the profile's once SET PROFILE has set them.
func (u *Utility) credentials() security.Credentials {
	creds := u.Credentials
	if u.havePrivileges {
		creds.Privileges = u.profilePrivileges
	}

	return creds
}

// device is the mounted device a command works on: text (its /DEVICE),
// or else the profile's directory's device, or else SYS$DISK's; and 0,
// or the status that says why there is none. A device with no volume is
// NOSUCHDEV if it doesn't exist and ILLIOFUNC if it isn't a disk, as
// VMS 7.1 said for DUA9: and NLA0:, and a disk with none DEVNOTMOUNT
// (unconfirmed). Without a default volume (SYS$DISK untranslated, the
// default directory the host's) there are no quotas, QFNOTACT.
func (u *Utility) device(text string) (string, uint32) {
	defaulted := text == ""

	if defaulted {
		text = u.profileDirectory
	}

	if text == "" {
		text = "SYS$DISK:"
	}

	physical, err := rms.PhysicalDevice(u.Logicals, text)
	if err != nil {
		return "", ssIVDEVNAM
	}

	if _, mounted := u.Mounts.Lookup(physical); mounted {
		return physical, 0
	}

	if defaulted && physical == "SYS$DISK" {
		return "", ssQFNOTACT
	}

	exists, disk := false, false
	if u.Device != nil {
		exists, disk = u.Device(physical)
	}

	switch {
	case !exists:
		return "", ssNOSUCHDEV
	case !disk:
		return "", ssILLIOFUNC
	}

	return "", ssDEVNOTMOUNT
}

// lookup is the rights database as security.ParseUIC's lookup.
func (u *Utility) lookup() security.IdentifierLookup {
	if u.IdentifierValue == nil {
		return nil
	}

	return u.IdentifierValue
}

// parseOwner reads an owner: a UIC in any of its forms, or an
// identifier's name (a user's, or a resource identifier's). With wild,
// "*", "[*,*]", "[g,*]", and "[*,m]" are wildcards too. It returns the
// pattern, or security.ParseUIC's error.
func (u *Utility) parseOwner(text string, wild bool) (rms.QuotaPattern, error) {
	text = strings.TrimSpace(text)

	if wild && text == "*" {
		return rms.QuotaPattern{AllMembers: true, AllGroups: true}, nil
	}

	parse := security.ParseUIC
	if wild {
		parse = security.ParseUICPattern
	}

	id, err := parse(text, u.lookup())
	if err != nil {
		return rms.QuotaPattern{}, err
	}

	p := rms.QuotaPattern{Owner: uint32(id)}

	if !security.IsGeneral(uint32(id)) && wild {
		if id.Group() == security.WildGroup {
			p.AllGroups = true
		}

		if id.Member() == security.WildMember {
			p.AllMembers = true
		}
	}

	return p, nil
}

// wildcard reports whether p picks more than one owner.
func wildcard(p rms.QuotaPattern) bool { return p.AllGroups || p.AllMembers }

// errBadValue is a quota or overdraft that isn't a number, and
// errValueRange one out of range.
var (
	errBadValue   = errors.New("not a number")
	errValueRange = errors.New("out of range")
)

// parseQuotaValue reads a quota or an overdraft as DCL writes a number:
// decimal, or with %D, %O, or %X before it.
func parseQuotaValue(text string) (uint32, error) {
	text = strings.ToUpper(strings.TrimSpace(text))
	base := 10

	if len(text) > 2 && text[0] == '%' {
		switch text[1] {
		case 'D':
			base = 10
		case 'O':
			base = 8
		case 'X':
			base = 16
		default:
			return 0, errBadValue
		}

		text = text[2:]
	}

	n, err := strconv.ParseInt(text, base, 64)
	if err != nil {
		var ne *strconv.NumError
		if errors.As(err, &ne) && errors.Is(ne.Err, strconv.ErrRange) {
			return 0, errValueRange
		}

		return 0, errBadValue
	}

	if n < 0 || n > maxQuotaValue {
		return 0, errValueRange
	}

	return uint32(n), nil
}

// quotaEntries are the entries p picks in device's quota file, in the
// file's order, and the error that stopped the walk before its end, if
// any (an entry the process may not see, ErrNoPrivilege). No entry at
// all for a single owner is ErrNoQuotaEntry; for a wildcard it is no
// entries and no error.
func (u *Utility) quotaEntries(device string, p rms.QuotaPattern) ([]rms.QuotaEntry, error) {
	creds := u.credentials()

	if !wildcard(p) {
		e, err := u.Mounts.ExamineQuota(creds, device, p.Owner)
		if err != nil {
			return nil, err
		}

		return []rms.QuotaEntry{e}, nil
	}

	var (
		entries []rms.QuotaEntry
		context uint32
	)

	for {
		e, next, err := u.Mounts.FindQuota(creds, device, p, context)
		if errors.Is(err, rms.ErrNoQuotaEntry) {
			return entries, nil
		}

		if err != nil {
			return entries, err
		}

		entries = append(entries, e)
		context = next
	}
}

// ownerText is an owner as SHOW shows it: by its identifier's name where
// it has one ([SYSTEM], [PROT93,TESTER], DQ164ID), else in octal or, for
// a general identifier, hexadecimal.
func (u *Utility) ownerText(owner uint32) string {
	return security.IdentifierText(owner, rightsNames{u})
}

// rightsNames is the rights database as security.Names.
type rightsNames struct{ u *Utility }

func (n rightsNames) IdentifierValue(name string) (uint32, bool) {
	if n.u.IdentifierValue == nil {
		return 0, false
	}

	return n.u.IdentifierValue(name)
}

func (n rightsNames) IdentifierName(id uint32) (string, bool) {
	if n.u.IdentifierName == nil {
		return "", false
	}

	return n.u.IdentifierName(id)
}

// nodeError is SYSMAN's report of a failed command: NODERR, then the
// cause.
func (u *Utility) nodeError(code uint32) {
	u.message("SYSMAN", "NODERR", u.Node)
	u.cause(code, "-")
}

// invalidUIC is SYSMAN's report of an owner it can't read.
func (u *Utility) invalidUIC() {
	u.message("SYSMAN", "NODERR", u.Node)
	fmt.Fprintln(u.Out, u.messageLine("-", "SMI", "INVUIC"))
}

// limits reads /PERMQUOTA and /OVERDRAFT, reporting a fault as VMS 7.1's
// SYSMAN did: a value that isn't a number DCL's NUMBER, one out of range
// INVPERMQUOTA or INVOVERQUOTA under NODERR. ok is false after a fault.
func (u *Utility) limits(r *dcl.Result) (rms.QuotaLimits, bool) {
	var l rms.QuotaLimits

	for _, q := range []struct {
		name, ident string
		value       *uint32
		set         *bool
	}{
		{"PERMQUOTA", "INVPERMQUOTA", &l.PermQuota, &l.SetPermQuota},
		{"OVERDRAFT", "INVOVERQUOTA", &l.Overdraft, &l.SetOverdraft},
	} {
		if !r.Present(q.name) {
			continue
		}

		text := r.String(q.name)

		n, err := parseQuotaValue(text)
		if errors.Is(err, errBadValue) {
			u.cliError("NUMBER", strings.ToUpper(text))

			return l, false
		}

		if err != nil {
			u.message("SYSMAN", "NODERR", u.Node)
			fmt.Fprintln(u.Out, u.messageLine("-", "SYSMAN", q.ident))

			return l, false
		}

		*q.value, *q.set = n, true
	}

	return l, true
}

// dqAdd is DISKQUOTA ADD.
func (u *Utility) dqAdd(r *dcl.Result) error {
	limits, ok := u.limits(r)
	if !ok {
		return nil
	}

	p, err := u.parseOwner(r.String("OWNER"), false)
	if err != nil {
		u.invalidUIC()

		return nil
	}

	device, st := u.device(r.String("DEVICE"))
	if st != 0 {
		u.nodeError(st)

		return nil
	}

	if _, err := u.Mounts.AddQuota(u.credentials(), device, p.Owner, limits); err != nil {
		u.nodeError(rms.QuotaStatus(err))
	}

	return nil
}

// dqModify is DISKQUOTA MODIFY. A quota below the usage is taken without
// a word, as VMS 7.1's was.
func (u *Utility) dqModify(r *dcl.Result) error {
	limits, ok := u.limits(r)
	if !ok {
		return nil
	}

	p, err := u.parseOwner(r.String("OWNER"), false)
	if err != nil {
		u.invalidUIC()

		return nil
	}

	device, st := u.device(r.String("DEVICE"))
	if st != 0 {
		u.nodeError(st)

		return nil
	}

	if _, _, err := u.Mounts.ModifyQuota(u.credentials(), device, p, 0, rms.QuotaChange{QuotaLimits: limits}); err != nil {
		u.nodeError(rms.QuotaStatus(err))
	}

	return nil
}

// dqRemove is DISKQUOTA REMOVE and DELETE.
func (u *Utility) dqRemove(r *dcl.Result) error {
	p, err := u.parseOwner(r.String("OWNER"), false)
	if err != nil {
		u.invalidUIC()

		return nil
	}

	device, st := u.device(r.String("DEVICE"))
	if st != 0 {
		u.nodeError(st)

		return nil
	}

	if _, _, err := u.Mounts.RemoveQuota(u.credentials(), device, p, 0); err != nil {
		u.nodeError(rms.QuotaStatus(err))
	}

	return nil
}

// The volume commands.
const (
	dqCreate = iota
	dqEnable
	dqDisable
	dqRebuild
)

// volumeCommand carries out CREATE, ENABLE, DISABLE, or REBUILD on
// device, for creds: rms's error, or nil.
func (u *Utility) volumeCommand(which int, device string) error {
	creds := u.credentials()

	switch which {
	case dqCreate:
		return u.Mounts.CreateQuotaFile(creds, device)
	case dqEnable:
		return u.Mounts.EnableQuotasAs(creds, device)
	case dqDisable:
		return u.Mounts.DisableQuotasAs(creds, device)
	}

	return u.Mounts.RebuildQuotas(creds, device)
}

// dqVolume is DISKQUOTA CREATE, ENABLE, DISABLE, or REBUILD.
func (u *Utility) dqVolume(r *dcl.Result, which int) error {
	device, st := u.device(r.String("DEVICE"))
	if st != 0 {
		u.nodeError(st)

		return nil
	}

	if err := u.volumeCommand(which, device); err != nil {
		u.nodeError(rms.QuotaStatus(err))
	}

	return nil
}

// SHOW's table, as VMS 7.1's SYSMAN laid it out: the owner in 26
// columns, the usage in 13, the quota in 18, the overdraft in 13 (a row
// 70 columns wide, trailing spaces and all: testdata/dq164/vax).
const (
	sysmanHeading = "     UIC                  Usage        Permanent Quota   Overdraft Limit"
	sysmanRow     = "%-26s%-13d%-18d%-13d"
)

// dqShow is DISKQUOTA SHOW: with no owner, SYSMAN asks "_UIC: " until it
// gets one. The display (to /OUTPUT's file, SYSMAN.LIS by default, when
// it's given) is QUOTA's line, the node's, the heading, a row for each
// entry, and a line of one space. A failure before any entry is NODERR
// alone; one after some (an entry the process may not see) follows the
// rows shown (unconfirmed).
func (u *Utility) dqShow(r *dcl.Result) error {
	owner := strings.TrimSpace(r.String("OWNER"))

	for owner == "" {
		if u.Read == nil {
			return nil
		}

		line, ok := u.Read("_UIC: ")
		if !ok {
			return nil
		}

		owner = strings.TrimSpace(line)
	}

	p, err := u.parseOwner(owner, true)
	if err != nil {
		u.invalidUIC()

		return nil
	}

	device, st := u.device(r.String("DEVICE"))
	if st != 0 {
		u.nodeError(st)

		return nil
	}

	entries, err := u.quotaEntries(device, p)
	if err != nil && len(entries) == 0 {
		u.nodeError(rms.QuotaStatus(err))

		return nil
	}

	lines := []string{
		u.messageLine("%", "SYSMAN", "QUOTA", device+":"),
		"Node " + u.Node,
		sysmanHeading,
	}

	for _, e := range entries {
		lines = append(lines, fmt.Sprintf(sysmanRow, u.ownerText(e.Owner), e.Usage, e.PermQuota, e.Overdraft))
	}

	lines = append(lines, " ")

	if r.Present("OUTPUT") && !r.Negated("OUTPUT") && !r.Defaulted("OUTPUT") {
		u.writeListing(r.String("OUTPUT"), lines)
	} else {
		for _, line := range lines {
			fmt.Fprintln(u.Out, line)
		}
	}

	if err != nil {
		u.nodeError(rms.QuotaStatus(err))
	}

	return nil
}

// writeListing writes SHOW's lines to name, SYSMAN.LIS when it's empty,
// its type .LIS when it has none.
func (u *Utility) writeListing(name string, lines []string) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "SYSMAN.LIS"
	}

	base := name
	if i := strings.LastIndexAny(base, "]>:"); i >= 0 {
		base = base[i+1:]
	}

	if !strings.Contains(base, ".") {
		name += ".LIS"
	}

	// A name with no device or directory is in the profile's directory,
	// once SET PROFILE/DEFAULT has set one (unconfirmed: VMS 7.1's
	// /OUTPUT was tried only with the profile the process's own).
	if base == name || base+".LIS" == name {
		name = u.profileDirectory + name
	}

	if u.WriteListing == nil {
		return
	}

	if err := u.WriteListing(name, lines); err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)
	}
}
