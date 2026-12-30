package corevms

import (
	"fmt"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
)

// Mailboxes (docs/planning/PHASE-26 - more system services.md subtask 29):
// $CREMBX and $DELMBX.
//
// # What a mailbox is
//
// A mailbox is a software device for passing messages: one side writes
// a message with $QIO IO$_WRITEVBLK, the other reads it with
// IO$_READVBLK, and the mailbox holds messages in between, in order.
// VMS processes use mailboxes to talk to each other (and the system uses
// them to tell a process about events, such as a subprocess ending).
// Because it's a device, a mailbox is used through channels, like a
// terminal: $CREMBX creates one, named MBAn, and assigns a channel to it;
// other channels are assigned with $ASSIGN, by its name or by a logical
// name $CREMBX gave it.
//
// A mailbox is *temporary* (deleted when its last channel is deassigned)
// or *permanent* (kept until $DELMBX marks it for deletion, then deleted
// when its last channel goes).
//
// How reads and writes meet is the mailbox driver's business
// (mbxdriver.go); this file creates and deletes mailboxes.
//
// # In govax
//
// Each mailbox is a device record in the shared device table (class
// DC$_MAILBOX, so $GETDVI, SHOW DEVICE, and $ASSIGN see it), plus a
// Mailbox here holding its messages and waiting requests. Mailboxes are
// system state, like common event flag clusters, shared by every
// process: one process creates a mailbox, and others assign channels to
// it by its name or its logical name. (A process may also use one with
// itself: its AST routines, or two parts of a program, can pass messages
// through it.) A System starts with
// none, removing any mailbox devices a previous one left in the device
// table.
//
// # Protection and lifetime (docs/planning/PHASE-46 - interprocess comm.md, subtask 3)
//
// A mailbox has an owner, the UIC of the process that created it, and a
// protection mask ($CREMBX's promsk), checked by the UIC rules of
// uicprot.go: $ASSIGN (or $CREMBX of an existing name) needs read or
// write access, a read read access, and a write write access, else
// SS$_NOPRIV. Its owner, or a process with BYPASS or SYSPRV, can change
// the mask with IO$_SETMODE!IO$M_SETPROT (mbxdriver.go).
//
// A temporary mailbox is deleted when the last channel to it goes, in
// whichever process that is; so is its logical name, which $CREMBX put
// in the creating process's job table, where its subprocesses (in the
// same job) find it and other jobs don't. A permanent mailbox's name is
// in the system table.

// Status codes the mailbox services and driver return.
var (
	ssDevNotMbx = vmsdef.Symbols["SS$_DEVNOTMBX"]
	ssMbFull    = vmsdef.Symbols["SS$_MBFULL"]
	ssMbTooSml  = vmsdef.Symbols["SS$_MBTOOSML"]
)

// Mailbox defaults and limits. The defaults are the SYSGEN parameters
// DEFMBXMXMSG and DEFMBXBUFQUO at their usual values. The limit on the
// buffer quota is the manual's ("approximately 65355": 65535 less the
// size of a unit control block).
const (
	defaultMailboxMaxMsg = 256
	defaultMailboxBufQuo = 1056
	maxMailboxBufQuo     = 65355
	maxMailboxUnit       = 9999
	maxMailboxNameLength = 255

	// mailboxDevType is DT$_MBX, a mailbox's device type.
	mailboxDevType = 1
)

// mailboxDevChar is a mailbox's DEVCHAR: record oriented, available,
// shareable, a mailbox, capable of input and output.
var mailboxDevChar = vmsdef.Symbols["DEV$M_REC"] | vmsdef.Symbols["DEV$M_AVL"] |
	vmsdef.Symbols["DEV$M_SHR"] | vmsdef.Symbols["DEV$M_MBX"] |
	vmsdef.Symbols["DEV$M_IDV"] | vmsdef.Symbols["DEV$M_ODV"]

// Mailbox is one mailbox: its device record and its state.
type Mailbox struct {
	Device *iodev.Device
	Unit   uint32

	// Permanent is set for a permanent mailbox, and DeletePending once
	// $DELMBX has marked it for deletion.
	Permanent, DeletePending bool

	// MaxMsg is the largest message it takes, and BufQuo how many bytes
	// of messages it can hold. Its protection is its device's profile
	// (Device.Security): $CREMBX's promsk, owned by the creator's UIC.
	MaxMsg, BufQuo uint32

	// creator is the job that created a temporary mailbox, and charge
	// what the mailbox takes from that job's byte limit and count until
	// it is deleted (quotause.go's bytesOffLimit), though a process of
	// another job may hold the last channel. A permanent mailbox has
	// neither: it charges no one.
	creator *Job
	charge  uint32

	// The logical name $CREMBX gave it, if any: deleted with it. The
	// table is the one the name went in (LNM$JOB_xxxxxxxx, not
	// LNM$TEMPORARY_MAILBOX), since the process that deletes the
	// mailbox may be in another job.
	logicalName, logicalTable string
	logicalMode               lnm.Mode

	// messages are the messages written and not yet read, oldest first,
	// and readers the read requests waiting for one (mbxdriver.go).
	messages []*mailboxMessage
	readers  []*ioRequest

	// recordReaders are the processes waiting in an RMS $GET for a
	// message (recdevice.go), told when one comes.
	recordReaders []*Environment

	// readAttention, writeAttention, and roomAttention are the attention
	// ASTs channels have enabled with IO$_SETMODE (mbxdriver.go): each is
	// delivered once, then forgotten.
	readAttention, writeAttention, roomAttention []attentionRequest
}

// attentionRequest is one attention AST a channel has enabled on a
// mailbox: the routine, its parameter, and the access mode it runs in,
// and the process it's queued to (the channel's), which needn't be the
// one whose write or read delivers it.
type attentionRequest struct {
	channel          *channel
	owner            *Environment
	ast, param, mode uint32
}

// mailboxMessage is one message in a mailbox.
type mailboxMessage struct {
	data string
	eof  bool   // an end-of-file message (IO$_WRITEOF)
	pid  uint32 // the writer's process ID, which the reader's IOSB gets

	// writer is the write request, if it waits for the message to be
	// read (a write without IO$M_NOW); nil if it has completed.
	writer *ioRequest
}

// Messages reports how many messages are waiting to be read.
func (m *Mailbox) Messages() int {
	m.prune()

	return len(m.messages)
}

// MailboxTable is the system's mailboxes.
type MailboxTable struct {
	byDevice map[*iodev.Device]*Mailbox
	lastUnit uint32
}

// NewMailboxTable returns an empty table.
func NewMailboxTable() *MailboxTable {
	return &MailboxTable{byDevice: map[*iodev.Device]*Mailbox{}}
}

// For returns the mailbox whose device is d, if d is a mailbox.
func (t *MailboxTable) For(d *iodev.Device) (*Mailbox, bool) {
	m, ok := t.byDevice[d]

	return m, ok
}

// All returns every mailbox, in no particular order.
func (t *MailboxTable) All() []*Mailbox {
	out := make([]*Mailbox, 0, len(t.byDevice))
	for _, m := range t.byDevice {
		out = append(out, m)
	}

	return out
}

// nextUnit returns the unit number for a new mailbox: the next after
// the last one used, from 1 to 9999 and then round again, skipping units
// still in use (VMS's rule). 0 if all are in use.
func (t *MailboxTable) nextUnit(devices *iodev.DeviceTable) uint32 {
	for range maxMailboxUnit {
		t.lastUnit = t.lastUnit%maxMailboxUnit + 1

		if _, used := devices.Find(fmt.Sprintf("MBA%d", t.lastUnit)); !used {
			return t.lastUnit
		}
	}

	return 0
}

// removeStaleMailboxes deletes the mailbox devices a previous System
// left in the shared device table: their messages were in its memory, so
// they don't survive INIT/VMINIT/ZERO. It runs once per System, not per
// process: a process created later must find the mailboxes other
// processes have made (docs/planning/PHASE-43 - processes.md, bug 2).
func (sys *System) removeStaleMailboxes() {
	if sys.Devices == nil {
		return
	}

	for _, d := range sys.Devices.All() {
		if d.DevClass == iodev.DeviceClassMailbox && d.DevType != iodev.DeviceTypeNull {
			sys.Devices.Remove(d)
		}
	}
}

// serviceSysCrembx is SYS$CREMBX:
//
//	SYS$CREMBX [prmflg] ,chan ,[maxmsg] ,[bufquo] ,[promsk] ,[acmode] ,[lognam]
//
// It creates a mailbox, temporary (prmflg 0) or permanent (1), and
// assigns a channel to it from access mode acmode (maximized with the
// caller's), storing the channel's number in the word at chan. maxmsg and
// bufquo are the largest message and the space for messages, in bytes (0:
// the system defaults, 256 and 1056). The new mailbox is MBAn, n the next
// unit number.
//
// With lognam, a logical name for it is defined in LNM$TEMPORARY_MAILBOX
// or LNM$PERMANENT_MAILBOX (the job table and the system table),
// equated to "MBAn:" with the terminal attribute. If that name already
// names a mailbox, no new one is made: the channel is assigned to that
// one, so two parts of a program needn't agree which creates it.
//
// Creating a mailbox needs the TMPMBX privilege (a temporary one) or
// PRMMBX (a permanent one), and a permanent one's logical name, which goes
// in the system table, SYSNAM as well (privilege.go); finding an existing
// one by name needs neither.
//
// Status: SS$_IVSTSFLG for another prmflg; SS$_NOPRIV for a missing
// privilege, or an existing mailbox the process may neither read nor
// write; SS$_BADPARAM for a bufquo over 65355; SS$_IVLOGNAM for a lognam that's empty or over 255 characters;
// SS$_ACCVIO for a chan that can't be written or a lognam that can't be
// read; SS$_NOIOCHAN when all 9999 units are in use; an error of the
// logical-name define (SS$_TOOMANYLNAM, ...).
func serviceSysCrembx(env *Environment, argv []uint32) (uint32, error) {
	prmflg, chanAdr := byte(optArg(argv, 0)), optArg(argv, 1)
	maxmsg, bufquo, promsk := optArg(argv, 2), optArg(argv, 3), optArg(argv, 4)
	mode := max(optArg(argv, 5)&3, uint32(env.callerMode()))
	lognam := optArg(argv, 6)

	if prmflg > 1 {
		return ssIvStsFlg, nil
	}

	if maxmsg == 0 {
		maxmsg = defaultMailboxMaxMsg
	}

	if bufquo == 0 {
		bufquo = defaultMailboxBufQuo
	}

	if bufquo > maxMailboxBufQuo {
		return ssBadParam, nil
	}

	// The channel number goes here: check it can be written first, so a
	// failure leaves no mailbox behind.
	if chanAdr == 0 || env.mem.StoreWord(env.cpu, chanAdr, 0) != nil {
		return ssAccVio, nil
	}

	table := "LNM$TEMPORARY_MAILBOX"
	if prmflg == 1 {
		table = "LNM$PERMANENT_MAILBOX"
	}

	name := ""

	if lognam != 0 {
		s, ok, err := strGet(env, lognam, maxMailboxNameLength)
		if err != nil {
			return ssAccVio, nil
		}

		if !ok || s == "" {
			return ssIvLogNam, nil
		}

		name = s

		// An existing mailbox by that name gets the channel, if the
		// process may use it.
		if d, ok := env.namedMailbox(table, name); ok {
			if !env.mayAssign(d) {
				return ssNoPriv, nil
			}

			env.storeNewChannel(chanAdr, name, d, mode)

			return ssNormal, nil
		}
	}

	if st := env.mailboxCreatePrivileges(prmflg == 1, name != ""); st != 0 {
		return st, nil
	}

	// A temporary mailbox is paid for from the job's byte limit: its
	// charge, and a reserve beyond it that the job keeps.
	charge := uint32(0)

	if prmflg == 0 {
		charge = mailboxCharge(bufquo)

		if st := env.chargeBytes("SYS$CREMBX", charge+mailboxReserve, true); st != 0 {
			return st, nil
		}
	}

	unit := env.Mailboxes.nextUnit(env.Devices)
	if unit == 0 {
		return vmsdef.Symbols["SS$_NOIOCHAN"], nil
	}

	device := fmt.Sprintf("MBA%d", unit)
	d := env.Devices.Define(device, iodev.DeviceOptions{
		DevClass:   iodev.DeviceClassMailbox,
		DevType:    mailboxDevType,
		DevBufSize: maxmsg,
		DevChar:    mailboxDevChar,
		OwnUIC:     env.Process.UIC,
	})

	// Its profile is the creator's, with promsk's protection, whatever
	// the MAILBOX template says: VMS 7.1 gave a mailbox made with promsk
	// 0 every access with the template closed to group and world
	// (testdata/dev192's E01).
	d.Security.Owner, d.Security.Protection = env.Process.UIC, promsk&0xFFFF

	m := &Mailbox{Device: d, Unit: unit, Permanent: prmflg == 1, MaxMsg: maxmsg, BufQuo: bufquo}
	if charge != 0 {
		m.creator, m.charge = env.Process.Job, charge
	}

	if name != "" {
		tables, err := env.Logicals.ResolveTables(table, lnm.User)
		if err == nil {
			table = tables[0].Name
			eqv := []lnm.Equivalence{{Value: device + ":", Attrs: lnm.AttrTerminal}}
			_, err = env.Logicals.Define(table, name, lnm.Mode(mode), 0, eqv)
		}

		if err != nil {
			env.Devices.Remove(d)

			return lnmStatus(err)
		}

		m.logicalName, m.logicalTable, m.logicalMode = name, table, lnm.Mode(mode)
	}

	// The creator's UIC owns it ($GETDVI's DVI$_OWNUIC) for as long as it
	// exists, whoever else assigns channels to it. No process owns it:
	// its DVI$_PID is 0, from either side (VMS 7.3, testdata/mp/probe3).
	env.Mailboxes.byDevice[d] = m
	env.storeNewChannel(chanAdr, device, d, mode)
	env.mailboxEventAlarm(d, false)

	return ssNormal, nil
}

// namedMailbox returns the mailbox device the logical name
// translates to in table, if it is one.
func (env *Environment) namedMailbox(table, name string) (*iodev.Device, bool) {
	e, err := env.Logicals.Translate(table, name, lnm.User, 0)
	if err != nil || len(e.Equivalences) == 0 {
		return nil, false
	}

	d, found := env.Devices.Find(e.Equivalences[0].Value)
	if !found {
		return nil, false
	}

	_, isMailbox := env.Mailboxes.For(d)

	return d, isMailbox
}

// mayOpenMailbox reports whether env's process may open the mailbox on d
// for RMS's records with access fac: read access by its profile to get
// them, and write access to put them, as its $QIO reads and writes ask
// (qioaccess.go).
func (env *Environment) mayOpenMailbox(d *iodev.Device, fac byte) bool {
	p := deviceObject{env: env, name: d.Name}.Profile()

	if fac&fabFACGet != 0 && !env.deviceAccess(d.Name, p, eventQIO, security.Read) {
		return false
	}

	return fac&fabFACPut == 0 || env.deviceAccess(d.Name, p, eventQIO, security.Write)
}

// mayAssign reports whether env's process may assign a channel to d: a
// shareable device (a mailbox, a disk, NL:) asks nothing, its reads and
// writes checked at each $QIO, as VMS 7.1 let TESTER assign a mailbox
// closed to the world and refused its reads and writes (testdata/dev192's
// B01, C02); one that isn't shareable needs read, write, or control
// access by its profile (devaccess.go).
func (env *Environment) mayAssign(d *iodev.Device) bool {
	if d.DevChar&devShareable != 0 {
		return true
	}

	return env.mayUseDevice(d, eventAssign)
}

// storeNewChannel assigns a channel to d from mode and stores its number
// at chanAdr, which the caller has checked can be written.
func (env *Environment) storeNewChannel(chanAdr uint32, name string, d *iodev.Device, mode uint32) {
	c := env.newChannel(name, d, mode)
	_ = env.mem.StoreWord(env.cpu, chanAdr, c.Number)
}

// serviceSysDelmbx is SYS$DELMBX:
//
//	SYS$DELMBX chan
//
// It marks the mailbox that channel chan (low word) is assigned to for
// deletion. The mailbox goes when its last channel is deassigned; the
// caller's own channel isn't deassigned. (A temporary mailbox is deleted
// that way anyway.) SS$_IVCHAN for 0, SS$_NOPRIV if the channel isn't
// assigned or was assigned from a more privileged mode than the caller's
// or the caller lacks the PRMMBX privilege (even for its own mailbox;
// a kernel-mode caller needs none, testdata/priv94's cases 88 to 91),
// SS$_DEVNOTMBX if its device isn't a mailbox.
func serviceSysDelmbx(env *Environment, argv []uint32) (uint32, error) {
	number := optArg(argv, 0) & 0xFFFF
	if number == 0 {
		return ssIvChan, nil
	}

	c, found := env.findChannel(number)
	if !found || c.Mode < uint32(env.callerMode()) {
		return ssNoPriv, nil
	}

	m, ok := env.Mailboxes.For(c.Device)
	if !ok {
		return ssDevNotMbx, nil
	}

	if st := env.requirePrivilege(ruleDelmbx); st != 0 {
		return st, nil
	}

	m.DeletePending = true

	return ssNormal, nil
}

// releaseMailbox deletes the mailbox on d, if d is one whose last channel
// has just gone and that should go: a temporary mailbox, or a permanent
// one marked for deletion. Its device record and logical name go with
// it, and any messages in it are lost. DELETE's alarm is raised here,
// when it goes, for a temporary mailbox as for a permanent one
// (devalarm.go's mailboxEventAlarm; whether VMS raises a permanent one's
// at $DELMBX or here is unconfirmed).
func (env *Environment) releaseMailbox(d *iodev.Device) {
	m, ok := env.Mailboxes.For(d)
	if !ok || d.RefCnt > 0 || (m.Permanent && !m.DeletePending) {
		return
	}

	env.mailboxEventAlarm(d, true)

	delete(env.Mailboxes.byDevice, d)
	env.Devices.Remove(d)

	if m.logicalName != "" {
		_, _ = env.Logicals.Delete(m.logicalTable, m.logicalName, m.logicalMode)
	}
}

func registerMailboxServices(t *ServiceTable) {
	t.Register("SYS$CREMBX", serviceSysCrembx)
	t.Register("SYS$DELMBX", serviceSysDelmbx)
}

// mailboxCreatePrivileges is $CREMBX's privilege check: TMPMBX for a
// temporary mailbox, PRMMBX for a permanent one, and for a permanent one
// with a logical name, write access to the table LNM$PERMANENT_MAILBOX
// leads to, the system table: its protection (the system category, or
// SYSPRV) or SYSNAM (lnmTableAccess). No mode is exempt
// (testdata/priv94's cases 80 to 87; round 2's 3 to 8).
func (env *Environment) mailboxCreatePrivileges(permanent, named bool) uint32 {
	if !permanent {
		return env.requirePrivilege(ruleCrembxTemporary)
	}

	if st := env.requirePrivilege(ruleCrembxPermanent); st != 0 {
		return st
	}

	if named {
		return env.lnmWritable("LNM$PERMANENT_MAILBOX")
	}

	return 0
}
