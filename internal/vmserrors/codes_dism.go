package vmserrors

// The DISMOUNT facility's (115) conditions, which DISMOUNT and the
// $DISMOU service write and return (docs/planning/PHASE-193 - mount
// services.md, Decision 8), as VMS 7.1 gave them (testdata/mnt193's I
// cases). They are VMS's layout, the facility in bits 16 to 27, so that
// $STATUS and F$MESSAGE agree with VMS's.
//
//	%DISM-W-CANNOTDMT, DUA2: cannot be dismounted
//	%DISM-W-USERFILES, 1 user file open on volume
//	%DISM-W-INSTIMAGE, 1 image installed on volume
//
// and with DMT$M_OVR_CHECKS
//
//	%DISM-I-USERFILES, 1 user file open on volume
//	%DISM-I-MARKEDDMT, DUA2: has been marked for dismount
//
// USERFILES (%X10739030 inhibited), INSTIMAGE (%X10739028), and
// MARKEDDMT (%X1073A003) are the probe's statuses; CANNOTDMT's,
// INSWPGFIL's, and the informational USERFILES's numbers are govax's
// until testdata/mnt193b's M01 (unconfirmed).
const (
	DISM_USERFILES  = vmsDismFacility<<16 | 0x9030
	DISM_USERFILESI = vmsDismFacility<<16 | 0x9033
	DISM_INSTIMAGE  = vmsDismFacility<<16 | 0x9028
	DISM_INSWPGFIL  = vmsDismFacility<<16 | 0x9020
	DISM_CANNOTDMT  = vmsDismFacility<<16 | 0x9018
	DISM_MARKEDDMT  = vmsDismFacility<<16 | 0xA003
)

// vmsDismFacility is VMS's number for the DISMOUNT facility.
const vmsDismFacility = 115

func init() {
	DefineMessage(DISM_USERFILES, DISMFacility, "USERFILES", "!UL user file!%S open on volume")
	DefineMessage(DISM_USERFILESI, DISMFacility, "USERFILES", "!UL user file!%S open on volume")
	DefineMessage(DISM_INSTIMAGE, DISMFacility, "INSTIMAGE", "!UL image!%S installed on volume")
	DefineMessage(DISM_INSWPGFIL, DISMFacility, "INSWPGFIL", "!UL swap or page files installed on volume")
	DefineMessage(DISM_CANNOTDMT, DISMFacility, "CANNOTDMT", "!S cannot be dismounted")
	DefineMessage(DISM_MARKEDDMT, DISMFacility, "MARKEDDMT", "!S has been marked for dismount")
}
