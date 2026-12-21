package vmserrors

// INIT facility statuses: INITIALIZE device label's refusals (docs/
// planning/PHASE-191 - containers and devices.md, Decision 16). Each is a
// system message at severity F under INIT's facility number, 117, as VMS
// 7.1's INITIALIZE gave them, in VMS's layout (the facility in bits 16 to
// 27), so that $STATUS and F$MESSAGE agree with VMS's; INITIALIZE shows
// the message itself and leaves $STATUS with STS$M_INHIB_MSG set.
const (
	// INIT_MEDOFL is INITIALIZE of an empty drive, SS$_MEDOFL's message
	// (%X107501A4: testdata/mnt191's Q02).
	INIT_MEDOFL = vmsInitFacility<<16 | 0x01A4

	// INIT_NOVOLPRO is INITIALIZE of a volume neither the caller's nor
	// writable with VOLPRO, SS$_NOVOLPRO's message (%X107528AC: O01 and
	// O02).
	INIT_NOVOLPRO = vmsInitFacility<<16 | 0x28AC

	// INIT_WRITLCK is INITIALIZE of a write-locked drive, SS$_WRITLCK's
	// message (unconfirmed: the probe didn't write-lock a drive).
	INIT_WRITLCK = vmsInitFacility<<16 | 0x025C

	// INIT_NOPRIV is INITIALIZE of a drive whose protection refuses the
	// caller, SS$_NOPRIV's message (unconfirmed: only a privileged user
	// reached it on VMS).
	INIT_NOPRIV = vmsInitFacility<<16 | 0x0024

	// INIT_FILACCERR is INITIALIZE of a tape whose VOL1 has an
	// accessibility character, without /OVERRIDE=ACCESSIBILITY,
	// SS$_FILACCERR's message, as VMS 7.1 said (testdata/ans199's C01;
	// the value, SS$_FILACCERR's under INIT's facility, unconfirmed).
	INIT_FILACCERR = vmsInitFacility<<16 | 0x009C

	// INIT_NOBYPASS is INITIALIZE of a protected tape volume the caller
	// may not write, SS$_NOBYPASS's message, as VMS 7.1 said to a
	// stranger (ans199's P02; the value unconfirmed).
	INIT_NOBYPASS = vmsInitFacility<<16 | 0x28EC

	// INIT_FILNOTEXP is INITIALIZE of a tape whose first file hasn't
	// expired, without /OVERRIDE=EXPIRATION, SS$_FILNOTEXP's message
	// (unconfirmed until ans199).
	INIT_FILNOTEXP = vmsInitFacility<<16 | 0x00B4

	// INIT_MTLBLLONG is INITIALIZE of a tape with a label longer than six
	// characters, SS$_MTLBLLONG's message (unconfirmed until ans199).
	INIT_MTLBLLONG = vmsInitFacility<<16 | 0x0304
)

// vmsInitFacility is VMS's number for INIT's facility.
const vmsInitFacility = 117

func init() {
	DefineMessage(INIT_MEDOFL, INITFacility, "MEDOFL", "medium is offline")
	DefineMessage(INIT_NOVOLPRO, INITFacility, "NOVOLPRO", "operation requires VOLPRO privilege")
	DefineMessage(INIT_WRITLCK, INITFacility, "WRITLCK", "write lock error")
	DefineMessage(INIT_NOPRIV, INITFacility, "NOPRIV", "insufficient privilege or object protection violation")
	DefineMessage(INIT_FILACCERR, INITFacility, "FILACCERR", "magnetic tape file access is nonblank")
	DefineMessage(INIT_NOBYPASS, INITFacility, "NOBYPASS", "operation requires BYPASS privilege")
	DefineMessage(INIT_FILNOTEXP, INITFacility, "FILNOTEXP", "file is not expired")
	DefineMessage(INIT_MTLBLLONG, INITFacility, "MTLBLLONG", "magnetic tape volume label can be no more than six characters")
}
