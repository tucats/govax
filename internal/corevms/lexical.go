package corevms

import (
	"fmt"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
)

// What DCL's lexical functions read (docs/planning/PHASE-50 - DCL command
// procedures.md, subtask 14). The console's command interpreter answers
// F$GETJPI, F$GETSYI, F$GETDVI, F$USER, F$PRIVILEGE, F$SETPRV, F$FAO,
// F$TIME, and F$CVTIME with the same code the system services use, so a
// procedure and a program asking the same question get the same answer.
// These are the doors into that code: an item by its $JPIDEF, $SYIDEF, or
// $DVIDEF name, the privilege names, $SETPRV's rule, $FAO with DCL's
// values in place of addresses, and $ASCTIM's conversion.

// JPIItem returns the value $GETJPI gives for the item called name (its
// $JPIDEF name, "JPI$_PRCNAM") for env's process: the bytes the service
// would write to the caller's buffer (a longword little-endian, a string
// as it is). ok is false for an item $GETJPI doesn't support.
func (env *Environment) JPIItem(name string) (data string, ok bool) {
	item, ok := jpiItemsByName[name]
	if !ok {
		item, ok = jpiNamedItems[name]
	}

	if !ok {
		return "", false
	}

	return item(env).data, true
}

// SYIItem returns the value $GETSYI gives for the item called name (its
// $SYIDEF name, "SYI$_NODENAME"), as JPIItem does for $GETJPI.
func (env *Environment) SYIItem(name string) (data string, ok bool) {
	item, ok := syiItemsByName[name]
	if !ok {
		return "", false
	}

	return item(env).data, true
}

// DVIItem returns the value $GETDVI gives for the item called name (its
// $DVIDEF name, "DVI$_DEVNAM") for the device device names: a device
// name or a logical name for one, translated as $GETDVI translates its
// devnam. status is 0, SS$_NOSUCHDEV for a name that is no device, the
// translation's status for one that can't be translated, or SS$_BADPARAM
// for an item $GETDVI doesn't support.
func (env *Environment) DVIItem(device, name string) (data string, status uint32) {
	item, ok := dviItemsByName[name]
	if !ok {
		return "", ssBadParam
	}

	physical, st := env.deviceName(device)
	if st != 0 {
		return "", st
	}

	// A drive the system has from the start is found empty, as $GETDVI
	// finds it (drives.go; testdata/dev192's A02: DUA3:).
	d, found := env.FindDrive(physical)
	if !found {
		return "", ssNoSuchDev
	}

	return item(env, d).data, 0
}

// IdentifierText is a rights identifier's name, as $FAO's !%I writes it:
// a UIC identifier in brackets ("[SYSTEM]"), a general one as its name,
// and one the rights database doesn't have as a UIC ("[1,4]") or, for a
// general identifier, "%X" and eight hexadecimal digits.
func (env *Environment) IdentifierText(id uint32) string {
	r, found := env.identifierByValue(id)

	switch {
	case found && id&0x80000000 == 0:
		return "[" + r.name + "]"
	case found:
		return r.name
	case id&0x80000000 == 0:
		return formatUIC(id)
	default:
		return fmt.Sprintf("%%X%08X", id)
	}
}

// OwnerText is an owner's UIC, or an ACE's identifier, as the security
// displays write it (SHOW SECURITY, DIRECTORY/OWNER, F$FILE_ATTRIBUTES'
// UIC): the group's identifier and the member's in brackets when the
// group has one, "[PROT93,PROT93A]", else as IdentifierText
// (docs/planning/PHASE-93 - file protection.md, A.4's "Display";
// security.IdentifierText).
func (env *Environment) OwnerText(id uint32) string {
	return security.IdentifierText(id, RightsNames{env})
}

// RightsNames is a process's rights database as security.Names, for
// reading and writing identifiers in ACEs and owners.
type RightsNames struct{ Env *Environment }

// IdentifierValue is the value of the identifier called name.
func (n RightsNames) IdentifierValue(name string) (uint32, bool) {
	v, status := n.Env.IdentifierValue(name)

	return v, status == 0
}

// IdentifierName is the name of the identifier with value id.
func (n RightsNames) IdentifierName(id uint32) (string, bool) { return n.Env.IdentifierName(id) }

// DeviceScan returns the names of the devices whose names match pattern,
// as $DEVICE_SCAN finds them for F$DEVICE: each written with the node's
// name, "_GOVAX$DUA0:", in SHOW DEVICE's order (by class, then name and
// unit number, DUA2 before DUA10). pattern may have
// "*" and "%" wildcards ("" is "*"); a leading "_", a node name before a
// "$", and a trailing ":" are left out of it, so "DUA*" and "_DUA*:"
// alike match DUA0. With class, only devices of that class (DC$_) are
// found, and with devType too, only devices of that type (DT$_).
func (env *Environment) DeviceScan(pattern string, class, devType uint32, byClass, byType bool) []string {
	pattern = strings.ToUpper(strings.TrimSpace(pattern))
	pattern = strings.TrimSuffix(strings.TrimPrefix(pattern, "_"), ":")

	if _, device, ok := strings.Cut(pattern, "$"); ok {
		pattern = device
	}

	if pattern == "" {
		pattern = "*"
	}

	var names []string

	for _, d := range env.Devices.Sorted() {
		switch {
		case !lnm.Match(pattern, d.Name):
		case byClass && uint32(d.DevClass) != class:
		case byType && d.DevType != devType:
		default:
			names = append(names, nodeDeviceName(env, d))
		}
	}

	return names
}

// IdentifierValue returns the value of the rights identifier called
// name, as $ASCTOID looks it up (F$IDENTIFIER's NAME_TO_NUMBER): status
// is 0, SS$_IVIDENT for a name that can't be an identifier, or
// SS$_NOSUCHID for one the rights database doesn't have.
func (env *Environment) IdentifierValue(name string) (value, status uint32) {
	r, status := env.identifierByName(name)

	return r.value, status
}

// IdentifierName returns the name of the rights identifier with value
// id, as $IDTOASC gives it (F$IDENTIFIER's NUMBER_TO_NAME): a UIC
// identifier's is the username, without brackets. ok is false for a
// value the rights database doesn't have.
func (env *Environment) IdentifierName(id uint32) (name string, ok bool) {
	r, ok := env.identifierByValue(id)

	return r.name, ok
}

// PrivilegeNames are the privileges' names ($PRVDEF's, without PRV$V_),
// indexed by their bit numbers in a privilege mask. Where two names
// share a bit, the older one is used, as VMS 7.3's DCL wrote them (DETACH,
// not IMPERSONATE; ACNT, not NOACNT: testdata/dcl50's round 5).
var PrivilegeNames = func() []string {
	preferred := map[string]bool{"DETACH": true, "ACNT": true}

	var names []string

	for name, bit := range vmsdef.Symbols {
		p, ok := strings.CutPrefix(name, "PRV$V_")
		if !ok {
			continue
		}

		for int(bit) >= len(names) {
			names = append(names, "")
		}

		if old := names[bit]; old == "" || (!preferred[old] && (preferred[p] || p < old)) {
			names[bit] = p
		}
	}

	return names
}()

// PrivilegeMask returns the mask bit of the privilege called name
// (CMKRNL, in any case), and whether there is one.
func PrivilegeMask(name string) (uint64, bool) {
	n, ok := vmsdef.Symbols["PRV$V_"+strings.ToUpper(name)]
	if !ok {
		return 0, false
	}

	return 1 << n, true
}

// AllPrivileges is every bit of a privilege mask.
const AllPrivileges = security.AllPrivileges

// SetProcessPrivileges enables (or, without enable, disables) the
// privileges in mask, both current and permanent, as $SETPRV with prmflg
// set does for a caller in supervisor mode: DCL's SET PROCESS/PRIVILEGES
// and F$SETPRV. It returns the current privileges before the change, and
// SS$_NORMAL, or SS$_NOTALLPRIV if some could not be enabled.
func (env *Environment) SetProcessPrivileges(mask uint64, enable bool) (previous uint64, status uint32) {
	previous = env.Process.CurrentPrivileges

	return previous, env.setPrivileges(mask, enable, true, registers.Supervisor)
}

// FAOValue is one of F$FAO's arguments: an integer or a string. Num is
// the value a numeric directive formats: the integer, or the string's
// value as DCL converts a string to an integer.
type FAOValue struct {
	IsString bool
	Num      uint32
	Str      string
}

// FormatFAOValues formats ctrl with params, as F$FAO does: $FAO's
// directives, with DCL's values as the parameters, so a string directive
// (!AS, !AC, and the string of !AD and !AF) takes a string argument
// itself rather than an address. An integer given to one is written in
// decimal. !%D and !%T take 0, the current time; any other value is
// SS$_BADPARAM, as there is no quadword in memory to point to. It
// returns the output and 0, or the output up to the failure and its
// status: SS$_BADPARAM for an unknown directive, SS$_ACCVIO for too few
// arguments.
func (env *Environment) FormatFAOValues(ctrl string, params []FAOValue) (string, uint32) {
	f := &faoFormatter{env: env, ctrl: ctrl, fieldWidth: -1, values: params}
	f.param = func(i int) (uint32, bool) {
		if i >= len(params) {
			return 0, false
		}

		return params[i].Num, true
	}

	f.format()

	return string(f.out), f.status
}

// FormatTime is $ASCTIM's conversion of the VMS time v: "dd-mmm-yyyy
// hh:mm:ss.cc" for an absolute time, "dddd hh:mm:ss.cc" for a delta
// time (negative), and "hh:mm:ss.cc" alone with timeOnly. ok is false
// for a time too far away to write.
func FormatTime(v uint64, timeOnly bool) (string, bool) { return formatVMSTime(v, timeOnly) }

// DVIItemNames are the names of the items $GETDVI supports ($DVIDEF's,
// "DVI$_DEVNAM"), sorted.
func DVIItemNames() []string {
	names := make([]string, 0, len(dviItemsByName))
	for name := range dviItemsByName {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// SetProcessUIC makes uic the process's UIC, as DCL's SET UIC does: the
// UIC its protection checks use, and its group logical name table's.
// The caller has asked the gate (CommandPrivilege "SET UIC").
func (env *Environment) SetProcessUIC(uic uint32) {
	env.Process.UIC = uic

	if env.Logicals != nil {
		env.Logicals.SetUIC(uic)
	}
}
