package corevms

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// Information items as text (docs/planning/PHASE-55, subtask 3). $GETJPI,
// $GETSYI, and $GETDVI return each item as bytes: a number, a mask, a
// time, a name. Two callers write those bytes as text: DCL's lexical
// functions (F$GETJPI, F$GETSYI, F$GETDVI) and LIBRTL's item routines
// (LIB$GETJPI, LIB$GETSYI, LIB$GETDVI). They mostly agree on how each
// item is written -- a PID as eight hexadecimal digits, a privilege mask
// as a list of names -- and this file is where they share it. Where they
// differ (DCL's numbers are signed, LIB$'s unsigned; F$GETDVI calls a
// device with no ACP ILLEGAL, LIB$GETDVI UNKNOWN), the Style says which.
// VMS 7.1's run of testdata/lib55 settled LIB$'s forms.

// ItemForm is how an information item's value is written as text.
type ItemForm int

const (
	// FormNumber is a number, written in decimal: signed in DCL's
	// style, unsigned in LIB$'s.
	FormNumber ItemForm = iota

	// FormString is a string item: its bytes are the text.
	FormString

	// FormHex is a longword written as eight hexadecimal digits (a PID).
	FormHex

	// FormOwner is a process's owner's PID (JPI$_OWNER): FormHex, but
	// DCL writes no owner (0) as an empty string. DCL writes the address
	// items FREP0VA and FREP1VA the same way (VMS 7.1, testdata/pg67:
	// "7FED5600", and "" for an empty P0), though the DCL Dictionary
	// calls them integers.
	FormOwner

	// FormPrivileges is a privilege mask, written as the names of its
	// privileges, in bit order, separated by commas (PrivilegeList).
	FormPrivileges

	// FormTime is a quadword VMS time, written as $ASCTIM writes an
	// absolute time.
	FormTime

	// ForBuildTime is a string written as a UTC time, in the format
	// "YYYYMMDDHHMMSS" which is converted to a local time in the format
	// "YYYY-MM-DD HH:MM:SS" for display.
	FormBuildTime

	// FormUIC is a UIC, written by identifier where the rights database
	// has one ("[SYSTEM]"), with its group's where the group has one
	// ("[PROT93,TESTER]"), as numbers otherwise ("[1,4]").
	FormUIC

	// FormBoolean is TRUE or FALSE, by the value's low bit.
	FormBoolean

	// FormMode is JPI$_MODE's code written as its JPI$K_ name
	// (INTERACTIVE, BATCH, NETWORK, OTHER).
	FormMode

	// FormState is JPI$_STATE's scheduling state code written as SHOW
	// SYSTEM names it (CUR, LEF, HIB, ...).
	FormState

	// FormACP is DVI$_ACPTYPE's code written as its DVI$C_ACP_ name
	// (F11V2, MTA, ...).
	FormACP

	// FormProtection is a protection mask (DVI$_VPROT), written
	// "SYSTEM=RWPL,OWNER=RWPL,GROUP=RWPL,WORLD=RWPL" in LIB$'s style and
	// "SYSTEM=RWED, OWNER=RWED, GROUP=RWED, WORLD=RWED" in DCL's
	// (ProtectionText).
	FormProtection

	// FormDelta is a CPU time in 10-millisecond units ($GETQUI's
	// CPU_LIMIT and CPU_DEFAULT), written as a delta time,
	// "   0 00:05:00.00".
	FormDelta

	// FormOwnerUIC is a UIC as the security displays write an owner
	// (OwnerText): "[SYSTEM]", "[PROT93,BAT98]" when the group has an
	// identifier, "[0,0]" for none. VMS 7.1's F$GETQUI wrote its UIC and
	// OWNER_UIC items so (testdata/bat98).
	FormOwnerUIC

	// FormCharacteristics is $GETQUI's QUI$_CHARACTERISTICS, a 128-bit
	// mask, written as the numbers of its bits, separated by commas
	// ("23,42", VMS 7.1's LIB$GETQUI; F$GETQUI's the same, unconfirmed).
	FormCharacteristics

	// FormFileID is $GETQUI's QUI$_FILE_IDENTIFICATION, 28 bytes (a
	// counted device name in 16, the file's ID, its directory's ID),
	// written as the file ID: "(21,1,0)", VMS 7.1's F$GETQUI
	// (testdata/prt161's second run, M09A).
	FormFileID

	// FormHexBytes is a string written as the hexadecimal digits of its
	// bytes, the last byte first, as if the string were one long number:
	// VMS 7.1's F$GETDVI wrote DVI$_DEVLOCKNAM so,
	// 3A3041554D245841564D49535F for "_SIMVAX$MUA0:"
	// (testdata/tp197's D01; LIB$GETDVI's the same, unconfirmed).
	FormHexBytes
)

// Style is which caller's conventions an item's text follows.
type Style int

const (
	// StyleDCL is the lexical functions' (the DCL Dictionary's F$GETJPI,
	// F$GETSYI, and F$GETDVI tables).
	StyleDCL Style = iota

	// StyleLIB is LIBRTL's item routines' (the LIB$ manual's Tables
	// LIB-4 and LIB-5).
	StyleLIB
)

// forms is an item's form in each style.
type forms struct{ dcl, lib ItemForm }

// both is an item written the same way in each style.
func both(f ItemForm) forms { return forms{f, f} }

// jpiForms are the $GETJPI items not written as FormNumber, by $JPIDEF
// name. Table LIB-5 names only JPI$_PID as hexadecimal, but VMS writes
// the owner's PID that way in LIB$GETJPI too (testdata/lib55), and so,
// by its kind, the master process's.
var jpiForms = map[string]forms{
	"JPI$_ACCOUNT":      both(FormString),
	"JPI$_CLINAME":      both(FormString),
	"JPI$_IMAGNAME":     both(FormString),
	"JPI$_PRCNAM":       both(FormString),
	"JPI$_TERMINAL":     both(FormString),
	"JPI$_USERNAME":     both(FormString),
	"JPI$_PID":          both(FormHex),
	"JPI$_MASTER_PID":   both(FormHex),
	"JPI$_OWNER":        both(FormOwner),
	"JPI$_FREP0VA":      {dcl: FormOwner, lib: FormNumber},
	"JPI$_FREP1VA":      {dcl: FormOwner, lib: FormNumber},
	"JPI$_AUTHPRIV":     both(FormPrivileges),
	"JPI$_CURPRIV":      both(FormPrivileges),
	"JPI$_IMAGPRIV":     both(FormPrivileges),
	"JPI$_PROCPRIV":     both(FormPrivileges),
	"JPI$_LOGINTIM":     both(FormTime),
	"JPI$_LAST_LOGIN_I": both(FormTime),
	"JPI$_LAST_LOGIN_N": both(FormTime),
	"JPI$_UIC":          both(FormUIC),
	"JPI$_MODE":         both(FormMode),
	"JPI$_STATE":        both(FormState),
}

// syiForms are the $GETSYI items not written as FormNumber, by $SYIDEF
// name. LIB$GETSYI's entry names no special forms, but VMS writes the
// boot time as a time, CLUSTER_MEMBER as a truth, and the CSID in
// hexadecimal in LIB$GETSYI as F$GETSYI does (testdata/lib55).
var syiForms = map[string]forms{
	"SYI$_BUILD_TIME":     both(FormBuildTime),
	"SYI$_MULTIUSER":      both(FormBoolean),
	"SYI$_VERSION":        both(FormString),
	"SYI$_NODE_SWVERS":    both(FormString),
	"SYI$_NODE_SWTYPE":    both(FormString),
	"SYI$_NODENAME":       both(FormString),
	"SYI$_HW_NAME":        both(FormString),
	"SYI$_BOOTTIME":       both(FormTime),
	"SYI$_CLUSTER_MEMBER": both(FormBoolean),
	"SYI$_NODE_CSID":      both(FormHex),
}

// dviForms are the $GETDVI items not written as FormNumber or
// FormBoolean (dviIsBoolean), by $DVIDEF name: Table LIB-4's, and the
// strings.
var dviForms = map[string]forms{
	"DVI$_DEVNAM":       both(FormString),
	"DVI$_FULLDEVNAM":   both(FormString),
	"DVI$_ALLDEVNAM":    both(FormString),
	"DVI$_ROOTDEVNAM":   both(FormString),
	"DVI$_MEDIA_NAME":   both(FormString),
	"DVI$_MEDIA_TYPE":   both(FormString),
	"DVI$_TT_PHYDEVNAM": both(FormString),
	"DVI$_VOLNAM":       both(FormString),
	"DVI$_LOGVOLNAM":    both(FormString),
	"DVI$_PID":          both(FormHex),
	"DVI$_ACPPID":       both(FormHex),
	"DVI$_OWNUIC":       both(FormUIC),
	"DVI$_ACPTYPE":      both(FormACP),
	"DVI$_VPROT":        both(FormProtection),
	"DVI$_DEVLOCKNAM":   both(FormHexBytes),
}

// dviBooleans are the $GETDVI items that are truths but neither a
// DEVCHAR bit nor a terminal characteristic.
var dviBooleans = map[string]bool{
	"DVI$_REMOTE_DEVICE": true, "DVI$_SERVED_DEVICE": true, "DVI$_VOLSETMEM": true, "DVI$_CONCEALED": true,
}

// dviIsBoolean reports whether the $GETDVI item called name is a truth:
// one of dviBooleans, a device characteristic bit ($DEVDEF's DEV$M_
// names: DVI$_MNT, DVI$_DIR, ...), or a terminal characteristic
// (DVI$_TT_ items but the page length and the physical device's name).
func dviIsBoolean(name string) bool {
	if dviBooleans[name] {
		return true
	}

	bit := strings.TrimPrefix(name, "DVI$_")
	if strings.HasPrefix(bit, "TT_") {
		return name != "DVI$_TT_PAGE" && name != "DVI$_TT_PHYDEVNAM"
	}

	_, ok := vmsdef.Symbols["DEV$M_"+bit]

	return ok
}

// pick is f's form in style s.
func (f forms) pick(s Style) ItemForm {
	if s == StyleLIB {
		return f.lib
	}

	return f.dcl
}

// JPIItemForm is how the $GETJPI item called name (its $JPIDEF name,
// "JPI$_PID") is written as text in style s.
func JPIItemForm(name string, s Style) ItemForm { return jpiForms[name].pick(s) }

// SYIItemForm is how the $GETSYI item called name is written in style s.
func SYIItemForm(name string, s Style) ItemForm { return syiForms[name].pick(s) }

// DVIItemForm is how the $GETDVI item called name is written in style s.
func DVIItemForm(name string, s Style) ItemForm {
	if f, ok := dviForms[name]; ok {
		return f.pick(s)
	}

	if dviIsBoolean(name) {
		return FormBoolean
	}

	return FormNumber
}

// ItemText writes an item's value, data (the bytes the service returns),
// in form, by style s's conventions.
func (env *Environment) ItemText(form ItemForm, data string, s Style) string {
	switch form {
	case FormString:
		return data
	case FormHex:
		return fmt.Sprintf("%08X", ItemLongword(data))
	case FormHexBytes:
		var b strings.Builder
		for i := len(data) - 1; i >= 0; i-- {
			fmt.Fprintf(&b, "%02X", data[i])
		}

		return b.String()
	case FormOwner:
		if s == StyleDCL && ItemLongword(data) == 0 {
			return ""
		}

		return fmt.Sprintf("%08X", ItemLongword(data))
	case FormPrivileges:
		if s == StyleLIB {
			return libPrivilegeList(ItemQuadword(data))
		}

		return PrivilegeList(ItemQuadword(data))
	case FormBuildTime:
		// The time is a UTC time in the format "YYYYMMDDHHMMSS" (14 bytes). Convert it to a local time in the format "YYYY-MM-DD HH:MM:SS".
		if len(data) < 14 {
			return data
		}

		t, err := time.Parse("20060102150405", data[:14])
		if err != nil {
			return data
		}

		// Make the format a VMS-tyle type, such as "27-NOV-2026 16:01:14".
		return strings.ToUpper(t.Local().Format("02-Jan-2006 15:04:05"))

	case FormTime:
		text, _ := formatVMSTime(ItemQuadword(data), false)

		return text
	case FormUIC:
		// With the group's identifier when the group has one,
		// "[PROT93,TESTER]", as VMS 7.1's F$GETJPI gave it
		// (testdata/dev192's #JOB lines).
		return env.OwnerText(ItemLongword(data))
	case FormBoolean:
		if ItemLongword(data)&1 != 0 {
			return "TRUE"
		}

		return "FALSE"
	case FormMode:
		return codeName("JPI$K_", ItemLongword(data), "INTERACTIVE", "BATCH", "NETWORK", "OTHER")
	case FormState:
		return sched.State(ItemLongword(data)).String()
	case FormACP:
		return acpName(ItemLongword(data), s)
	case FormProtection:
		return ProtectionText(ItemLongword(data), s)
	case FormDelta:
		return deltaTicks(ItemLongword(data))
	case FormOwnerUIC:
		return env.OwnerText(ItemLongword(data))
	case FormCharacteristics:
		return characteristicList([]byte(data))
	case FormFileID:
		return fileIDText(data)
	}

	if s == StyleLIB {
		return strconv.FormatUint(ItemQuadword(data), 10)
	}

	return strconv.FormatInt(int64(int32(ItemLongword(data))), 10)
}

// codeName is the name, among names, whose prefix+name symbol has the
// value code, or code in decimal if none does.
func codeName(prefix string, code uint32, names ...string) string {
	for _, name := range names {
		if v, ok := vmsdef.Symbols[prefix+name]; ok && v == code {
			return name
		}
	}

	return strconv.FormatUint(uint64(code), 10)
}

// acpNames are the ACP types Table LIB-4 of the 5.0 LIB$ manual names,
// by their DVI$C_ACP_ codes.
var acpNames = []string{"F11V1", "F11V2", "MTA", "NET", "REM", "JNL"}

// acpName is DVI$_ACPTYPE's text: the ACP type's name, and, for a
// device with no ACP (code 0), UNKNOWN in LIB$'s style (VMS 7.1, for
// NLA0:; Table LIB-4 says NONE) and ILLEGAL in DCL's (the DCL Dictionary:
// "if the device is not mounted"; VMS 7.1 too). A code no name has is
// written in decimal.
func acpName(code uint32, s Style) string {
	if code == 0 {
		if s == StyleLIB {
			return "UNKNOWN"
		}

		return "ILLEGAL"
	}

	return codeName("DVI$C_ACP_", code, acpNames...)
}

// ProtectionText writes a device's protection mask (DVI$_VPROT): for
// System, Owner, Group, and World in turn (four bits each, from bit 0),
// the category's name, then "=" and the letters of the accesses it has
// (a clear bit grants one) if it has any. The two styles differ, as VMS
// 7.1 wrote a mask granting everything (testdata/lib55): LIB$'s letters
// are Read, Write, Physical, and Logical I/O, its categories separated by
// a comma alone ("SYSTEM=RWPL,OWNER=RWPL,GROUP=RWPL,WORLD=RWPL"), and
// DCL's are a file's Read, Write, Execute, and Delete, separated by a
// comma and a blank ("SYSTEM=RWED, OWNER=RWED, GROUP=RWED, WORLD=RWED").
// That the letters are in bit order is unconfirmed: the run granted
// every access.
func ProtectionText(mask uint32, s Style) string {
	categories := []string{"SYSTEM", "OWNER", "GROUP", "WORLD"}
	parts := make([]string, len(categories))
	letters, separator := "RWPL", ","

	if s == StyleDCL {
		letters, separator = "RWED", ", "
	}

	for i, name := range categories {
		var granted strings.Builder

		for bit, letter := range letters {
			if mask>>(4*i+bit)&1 == 0 {
				granted.WriteRune(letter)
			}
		}

		parts[i] = name
		if granted.Len() > 0 {
			parts[i] += "=" + granted.String()
		}
	}

	return strings.Join(parts, separator)
}

// PrivilegeList writes a privilege mask as F$GETJPI and LIB$GETJPI do:
// the names of its privileges, in bit order, separated by commas.
func PrivilegeList(mask uint64) string {
	var names []string

	for bit, name := range PrivilegeNames {
		if name != "" && mask&(1<<bit) != 0 {
			names = append(names, name)
		}
	}

	return strings.Join(names, ",")
}

// libPrivilegeNames are LIB$GETJPI's names for the privilege bits that
// have two: VMS 7.1 wrote bit 5 as both of its names, IMPERSONATE then
// DETACH, and bits 9 and 13 by their newer names (testdata/lib55, whose
// line ended at 132 characters, after bit 15: the names of later bits
// are F$GETJPI's, unconfirmed).
var libPrivilegeNames = map[int]string{5: "IMPERSONATE,DETACH", 9: "NOACNT", 13: "SETPRI"}

// libPrivilegeList is PrivilegeList with LIB$GETJPI's names.
func libPrivilegeList(mask uint64) string {
	var names []string

	for bit, name := range PrivilegeNames {
		if lib, ok := libPrivilegeNames[bit]; ok {
			name = lib
		}

		if name != "" && mask&(1<<bit) != 0 {
			names = append(names, name)
		}
	}

	return strings.Join(names, ",")
}

// ItemLongword and ItemQuadword read an item's value: the low four or
// eight bytes of data, little-endian, short data padded with zeros.
func ItemLongword(data string) uint32 { return uint32(ItemQuadword(data)) }

func ItemQuadword(data string) uint64 {
	var v uint64

	for i := min(len(data), 8) - 1; i >= 0; i-- {
		v = v<<8 | uint64(data[i])
	}

	return v
}

// fileIDText is a FILE_IDENTIFICATION's file ID, "(num,seq,rvn)": the
// three words after the 16 bytes of its device's name, the number's
// extension (the third word's high byte) above its low word.
func fileIDText(data string) string {
	if len(data) < 22 {
		return ""
	}

	word := func(i int) uint32 { return uint32(data[i]) | uint32(data[i+1])<<8 }
	rvn := word(20)

	return fmt.Sprintf("(%d,%d,%d)", word(16)|(rvn>>8)<<16, word(18), rvn&0xFF)
}
