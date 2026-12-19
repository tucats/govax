package vmsdef

import "sort"

// ImageServices are the system services VMS puts in shareable images in
// SYS$SHARE rather than in the system service vector (P1VectorTable),
// by image: SECURESHR's (the rights database, ACLs, security classes,
// the authorization and proxy files, intrusions, personas), in the
// order of its transfer vector (internal/securertl); MOUNTSHR's $MOUNT
// and DISMNTSHR's $DISMOU (docs/planning/PHASE-193 - mount services.md,
// A.1). A program calls them by name like any service, and LINK finds
// them in the images. MOUNTSHR's second entry, SYS$VMOUNT, is left out:
// it's VMS's MOUNT command's own door, which no manual documents.
//
// FORTRAN's $SYSSRVNAM and PL/I's service modules declare these with
// the vector's services. Tests in securertl and mountrtl hold each
// image's list to its entries.
var ImageServices = map[string][]string{
	"SECURESHR": {
		"SYS$ADD_HOLDER",
		"SYS$ADD_IDENT",
		"SYS$CREATE_RDB",
		"SYS$FIND_HELD",
		"SYS$FIND_HOLDER",
		"SYS$MOD_HOLDER",
		"SYS$MOD_IDENT",
		"SYS$REM_HOLDER",
		"SYS$REM_IDENT",
		"SYS$FORMAT_ACL",
		"SYS$PARSE_ACL",
		"SYS$CHANGE_ACL",
		"SYS$FORMAT_CLASS",
		"SYS$PARSE_CLASS",
		"SYS$CHANGE_CLASS",
		"SYS$CHECK_ACCESS",
		"SYS$GETUAI",
		"SYS$SETUAI",
		"SYS$FORMAT_AUDIT",
		"SYS$CREATE_USER_PROFILE",
		"SYS$ADD_PROXY",
		"SYS$DELETE_PROXY",
		"SYS$DISPLAY_PROXY",
		"SYS$VERIFY_PROXY",
		"SYS$CREATE_PROXY",
		"SYS$SCAN_INTRUSION",
		"SYS$DELETE_INTRUSION",
		"SYS$SHOW_INTRUSION",
		"SYS$SEND_SECSRV_MESSAGE",
		"SYS$PERSONA_CREATE",
		"SYS$PERSONA_ASSUME",
		"SYS$PERSONA_DELETE",
		"SYS$AUTHENTICATE",
		"SYS$AUTHENTICATEW",
		"SYS$LOGON",
		"SYS$LOGONW",
		"SYS$SET_PASSWORD",
		"SYS$SET_PASSWORDW",
	},
	"MOUNTSHR":  {"SYS$MOUNT"},
	"DISMNTSHR": {"SYS$DISMOU"},
}

// ImageServiceNames returns every service of ImageServices, sorted.
func ImageServiceNames() []string {
	var names []string
	for _, list := range ImageServices {
		names = append(names, list...)
	}

	sort.Strings(names)

	return names
}
