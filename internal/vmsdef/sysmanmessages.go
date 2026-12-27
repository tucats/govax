package vmsdef

import "strings"

// The disk quota utilities' messages (docs/planning/PHASE-164 - disk
// quotas.md, Decision 11): SYSMAN's own (facility SYSMAN), the SMI
// facility's that SYSMAN puts under its NODERR (INVUIC), and the old
// DISKQUOTA utility's (facility DISKQ). The texts are VMS 7.1's, as the
// probe's runs showed them (testdata/dq164/vax): a message that takes a
// value has "!AS" where the run showed the value.
//
// SYSMAN's facility number is VMS's, 681, and so is NOOPER's message
// number, 200: VMS 7.1's $STATUS after TESTER's RUN SYSMAN was
// %X12A98644 (STS$M_INHIB_MSG set). Nothing a run showed gives the SMI or
// DISKQ facilities' numbers, so theirs are govax's, at the top of the
// range as govax's own facilities' are; and so are the other messages'
// numbers, counted down from 4095 so as not to take one of VMS's. All
// of these are unconfirmed. So are the severities of the messages no
// run showed with one (all here were shown).

// The facilities' numbers.
const (
	// SysmanFacility is SYSMAN's, VMS's own.
	SysmanFacility = 681

	// SMIFacility and DiskqFacility are govax's.
	SMIFacility   = 0xFFB
	DiskqFacility = 0xFFA
)

// utilityMessage is one message of a utility's table: its identifier,
// severity letter, and $FAO text, and VMS's message number where a run
// has shown it (0 for one govax numbers).
type utilityMessage struct {
	ident    string
	severity byte
	text     string
	number   uint32
}

// utilityGovaxTop is the first message number govax gives a utility's
// message, counting down.
const utilityGovaxTop = 4095

// utilityFacilities are the utilities' tables, by facility name. Those
// without VMS's number are numbered in their table's order, down from
// utilityGovaxTop, so the order is permanent: new ones go at the end.
var utilityFacilities = []struct {
	name     string
	number   uint32
	messages []utilityMessage
}{
	{"SYSMAN", SysmanFacility, []utilityMessage{
		{"NOOPER", 'F', "SYSMAN requires OPER privilege", 200},
		{"NODERR", 'I', "error returned from node !AS", 0},
		{"QUOTA", 'I', "disk quota statistics on device !AS --", 0},
		{"INVPERMQUOTA", 'E', "invalid permanent quota specified", 0},
		{"INVOVERQUOTA", 'E', "invalid overdraft quota specified", 0},
		{"ENV", 'I', "current command environment:", 0},
		{"DEFDIR", 'I', "default directory on node !AS -- !AS", 0},
		{"DEFPRIV", 'I', "process privileges on node !AS --", 0},
		{"NOTIMEOUT", 'I', "no timeout period set", 0},
		{"OUTPUT", 'I', "command execution on node !AS", 0},
		{"PROFRESET", 'I', "profile on remote nodes has been reset to UAF defaults", 0},
		// govax's own: SET ENVIRONMENT naming a node other than the
		// local one, which govax, one node, can't send commands to
		// (the phase doc's Decision 6).
		{"NODEUNAVAIL", 'E', "node !AS is not available", 0},
		// SHUTDOWN NODE's answer (testdata/fit184, H01 to H03; its
		// severity is the I the runs showed).
		{"SHUTDOWN", 'I', "SHUTDOWN request sent to node !AS", 0},
		// govax's own: the CONTAINER commands' refusals
		// (docs/planning/PHASE-191 - containers and devices.md, Decision
		// 8; the idents dclcmd's ContainerMessage gives, which MOUNT's
		// facility has too).
		{"NOTLISTED", 'E', "no container called !AS is in the container list", 0},
		{"BADLIST", 'E', "the container list can't be used", 0},
		{"DRIVEFULL", 'E', "!AS holds container !AS - use CONTAINER DETACH first", 0},
		{"INUSE", 'E', "container !AS is attached to !AS", 0},
		{"NOTREGULAR", 'E', "container !AS is not a regular file", 0},
		{"NOTBLOCKS", 'E', "container !AS is not a whole number of blocks", 0},
		{"OPENIN", 'E', "error opening !AS as input", 0},
		{"NODISK", 'E', "!AS is not a disk or tape drive", 0},
		{"RAMDISK", 'E', "!AS is a RAM disk, which holds no container", 0},
		{"NOCONTAINER", 'E', "!AS holds no container", 0},
		{"VOLMOUNTED", 'E', "a volume is mounted on !AS - dismount it first", 0},
		// CONTAINER SHOW with no container in the drives named.
		{"NOCONTAINERS", 'I', "no containers are attached", 0},
		// CONTAINER ATTACH/CREATE of a disk drive (Phase 197: only a
		// tape's reel is made by its attach), appended so that no
		// number before it moves.
		{"CREATEDISK", 'E', "!AS is not a tape drive - omit /CREATE", 0},
		// CONTAINER ATTACH/CAPACITY of a value that isn't a capacity
		// (docs/planning/PHASE-198 - magtape driver.md, Decision 6).
		{"IVCAPACITY", 'E', "!AS is not a capacity in millions of bytes", 0},
		// A container attached to the wrong kind of drive: a reel to a
		// disk drive, a disk's container to a tape drive (rms's
		// WrongKindError, internal/containerkind).
		{"ISTAPE", 'E', "container !AS is a tape reel, not a disk", 0},
		{"ISDISK", 'E', "container !AS is a disk, not a tape reel", 0},
		// CONTAINER ATTACH/STEP of a disk drive, or of a reel whose name
		// has no number to count up (docs/planning/PHASE-203 - tapes
		// milestone.md, Decision 3).
		{"STEPDISK", 'E', "!AS is not a tape drive - omit /STEP", 0},
		{"NOSERIES", 'E', "container !AS has no number to step to the next reel", 0},
		// A container another govax process has attached (docs/planning/
		// PHASE-207 - container locking.md, Decision 4).
		{"BUSY", 'E', "container !AS is in use by another govax session", 0},
	}},
	{"SMI", SMIFacility, []utilityMessage{
		{"INVUIC", 'E', "invalid UIC specified", 0},
	}},
	{"DISKQ", DiskqFacility, []utilityMessage{
		{"EXAMINERR", 'E', "cannot examine quota file entry", 0},
		{"ADDERR", 'E', "failed to add quota file entry", 0},
		{"MODIFYERR", 'E', "failed to modify quota file entry", 0},
		{"REMOVERR", 'E', "failed to remove quota file entry", 0},
		{"ACTERR", 'E', "failed to enable quota file", 0},
		{"DACTERR", 'E', "failed to disable quota file", 0},
		{"CREATERR", 'E', "error creating quota file", 0},
		{"INV_CMD", 'E', "unrecognized command", 0},
		{"SYNTAX", 'E', "command syntax error", 0},
		// govax's own: REBUILD's operation line, which no run showed.
		{"REBUILDERR", 'E', "failed to rebuild quota file", 0},
	}},
}

// utilityCodes are the messages' condition values, by "FACILITY-IDENT".
var utilityCodes = map[string]uint32{}

// utilityMessages are the messages, keyed as Messages is.
var utilityMessages = map[uint32]Message{}

func init() {
	for _, f := range utilityFacilities {
		next := uint32(utilityGovaxTop)

		for _, m := range f.messages {
			number := m.number
			if number == 0 {
				number = next
				next--
			}

			// Bit 15 marks a facility's own message (STS$V_FAC_SP); the
			// message number is above the three bits of severity.
			sev := uint32(strings.IndexByte("WSEIF", m.severity))
			code := f.number<<16 | 0x8000 | number<<3 | sev

			utilityCodes[f.name+"-"+m.ident] = code
			utilityMessages[code&messageKeyMask] = Message{
				Facility: f.name, Ident: m.ident, Text: m.text,
				FAOCount: strings.Count(m.text, "!AS"),
			}
		}
	}
}

// UtilityCode is the condition value, with its severity, of message
// ident of the disk quota utilities' facility ("SYSMAN", "SMI", or
// "DISKQ"), and whether there is such a message.
func UtilityCode(facility, ident string) (uint32, bool) {
	code, ok := utilityCodes[facility+"-"+ident]

	return code, ok
}
