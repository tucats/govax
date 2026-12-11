package vmserrors

// EDT facility status codes: EDIT/EDT, the EDT editor (internal/edt,
// internal/dclcmd/edt.go; docs/planning/PHASE-166 - EDT plan and core.md,
// Decision 17). Their values carry VMS's number for EDT's facility, 133,
// as VMS 7.1's EDT left them in $STATUS (testdata/edt166's A.6:
// %X00858148 for INPFILNEX); govax's own messages, which VMS's EDT hasn't,
// take message numbers from the top of the facility's range, where VMS's
// aren't.
const (
	// EDT_NORECOVER refuses /RECOVER, while govax's EDT writes no
	// journal (Decision 19; the text is govax's).
	EDT_NORECOVER = vmsEDTFacility<<16 | 0x8000 | edtNoRecover<<3 | StatusError
)

// vmsEDTFacility is VMS's number for EDT's facility.
const vmsEDTFacility = 133

// The message numbers of govax's own EDT messages.
const (
	edtNoRecover uint32 = 0xFFF - iota
)

func init() {
	DefineMessage(EDT_NORECOVER, EDTFacility, "NORECOVER", "journal recovery is not supported")
}
