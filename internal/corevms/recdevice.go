package corevms

import (
	"slices"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// RMS's record devices (docs/planning/PHASE-46 - interprocess comm.md, subtask
// 6): the mailboxes and the null device internal/rms opens as record streams
// when a file specification names one (internal/rms/recdevice.go). This is the
// device side: the Environment is RMS's rms.DeviceOpener.
//
// Opening assigns a channel to the device, in executive mode (RMS's), so
// a temporary mailbox lasts while the file is open; closing deassigns
// it. The access the FAB asks for is checked against the mailbox's
// protection when it's opened (read for FAB$V_GET, write for FAB$V_PUT).
//
// A $PUT is a plain mailbox write (no IO$M_NOW), which finishes when its
// message has been read, as VMS 7.3's RMS does (testdata/mp/probe3: an
// asynchronous $PUT with no one reading was RMS$_PENDING): a waiting read
// gets it at once, or it's queued and the writer waits (LEF) until it's
// read. An asynchronous one (RAB$V_ASY) returns pending instead, and
// $WAIT waits (WaitPut). If the mailbox is full, the writer waits for
// room first, as a $QIO write does in resource wait mode (RWMBX), or,
// with resource wait mode off, gets SS$_MBFULL. The write completes
// without setting an event flag. A $GET takes the oldest message, or,
// with none, waits (LEF) for one.
//
// A $CLOSE of a mailbox that was opened to write sends an end-of-file
// message, which the mailbox's reader gets as RMS$_EOF. VMS 7.1 showed
// it for DCL's CLOSE, three opens and closes giving the reader three
// ends of file (testdata/dcl211's M01), and DCL's CLOSE is RMS's. The
// close doesn't wait for the message to be read, and a mailbox with no
// room for it gets none (both unconfirmed: the probe's reader was
// always waiting).
//
// A terminal unit nobody is at (an idle unit: a terminal device with no
// Terminal in the System's table) is a record device too, as VMS's
// OPEN/WRITE of one worked (testdata/mu151, case T02): a $PUT completes,
// the record going nowhere, as a $QIO write to the unit does
// (ttdriver.go), and a $GET waits for a line nobody will type. A
// terminal someone is at, not the process's own, is refused with
// SS$_DEVALLOC, as its owner's (govax's choice, unconfirmed). The
// process's own terminal isn't one of these: RMS binds it as the
// console.

// fabFACGet and fabFACPut are FAB$B_FAC's read and write bits.
var (
	fabFACGet = byte(vmsdef.Symbols["FAB$M_GET"])
	fabFACPut = byte(vmsdef.Symbols["FAB$M_PUT"])
)

// recordDevice is one RMS stream on a mailbox or NL:.
type recordDevice struct {
	env *Environment
	ch  *channel
	mbx *Mailbox // nil for NL: and an idle terminal unit

	// idleUnit is set for a terminal unit nobody is at.
	idleUnit bool

	// put is set for a stream that was opened to write (FAB$V_PUT):
	// closing it sends the mailbox an end-of-file message.
	put bool

	// A $PUT not yet finished: putting is set from its start; putRecord
	// is its record, and putWrite its write, once sent, until a reader
	// has taken the message.
	putting   bool
	putRecord []byte
	putWrite  *ioRequest

	// sender is the PID of the process that wrote the message that the
	// last Get returned (rms.SenderRecordDevice).
	sender uint32
}

// MaxRecord is the mailbox's largest message, the longest read that its
// driver takes (rms.SizedRecordDevice); 0, no limit, for NL: and an idle
// terminal unit.
func (r *recordDevice) MaxRecord() int {
	if r.mbx == nil {
		return 0
	}

	return int(r.mbx.MaxMsg)
}

// Sender is the PID of the process that wrote the message that the last
// Get returned (rms.SenderRecordDevice).
func (r *recordDevice) Sender() uint32 { return r.sender }

// OpenRecordDevice is rms.DeviceOpener's one method: device (a physical
// name, or NL) is opened if it's a mailbox, the null device, a terminal
// unit nobody is at, or a printer.
func (env *Environment) OpenRecordDevice(device string, fac byte) (rms.RecordDevice, bool, uint32) {
	if device == "NL" {
		device = nullDeviceName
	}

	d, ok := env.Devices.Find(device)
	if ok && d.DevClass == iodev.DeviceClassTT {
		return env.openTerminalUnit(device, d)
	}

	// A printer takes a direct write (printdirect.go).
	if ok && d.DevClass == iodev.DeviceClassLP {
		return env.recordPrinter(d)
	}

	if !ok || d.DevClass != iodev.DeviceClassMailbox {
		return nil, false, 0
	}

	mbx, isMailbox := env.Mailboxes.For(d)

	if isMailbox {
		if !env.mayOpenMailbox(d, fac) {
			return nil, true, ssNoPriv
		}
	}

	c := env.newChannel(device, d, uint32(registers.Executive))

	return &recordDevice{env: env, ch: c, mbx: mbx, put: fac&fabFACPut != 0}, true, ssNormal
}

// openTerminalUnit is OpenRecordDevice for d, a terminal device (see
// this file's opening comment): not a record device if it is the
// process's own terminal; SS$_DEVALLOC if it is allocated to another
// process or someone is at it; otherwise a stream to the idle unit.
func (env *Environment) openTerminalUnit(device string, d *iodev.Device) (rms.RecordDevice, bool, uint32) {
	if _, own := env.TerminalDevice(device); own {
		return nil, false, 0
	}

	if d.Allocated() && d.PID != env.Process.PID || env.System.Terminal(device) != nil {
		return nil, true, ssDevAlloc
	}

	// An idle unit is the TERMINAL template's, closed to a user outside
	// the system group (Phase 192, Decision 5).
	if !env.mayAssign(d) {
		return nil, true, ssNoPriv
	}

	c := env.newChannel(device, d, uint32(registers.Executive))

	return &recordDevice{env: env, ch: c, idleUnit: true}, true, ssNormal
}

// DeviceExists reports whether the system has device (a physical name,
// without its underscore and colon), for RMS (rms.DeviceFinder).
func (env *Environment) DeviceExists(device string) bool {
	if name, st := env.deviceName("_" + device + ":"); st == 0 {
		device = name
	}

	_, found := env.Devices.Find(device)

	return found
}

// NotFileDevice reports whether the system has device (a physical name,
// or NL, without its underscore and colon) and it holds no files, and if
// so its DEVCHAR, for RMS (rms.FileDeviceFinder).
func (env *Environment) NotFileDevice(device string) (uint32, bool) {
	if name, st := env.deviceName("_" + device + ":"); st == 0 {
		device = name
	}

	d, found := env.Devices.Find(device)
	if !found || d.FileStructured() {
		return 0, false
	}

	return env.devChar(d), true
}

// DeviceCharacteristics is the DEVCHAR of device (a physical name,
// without its underscore and colon), as $GETDVI gives it, for RMS
// (rms.DeviceCharacterizer: a tape file's FAB$L_DEV).
func (env *Environment) DeviceCharacteristics(device string) (uint32, bool) {
	if name, st := env.deviceName("_" + device + ":"); st == 0 {
		device = name
	}

	d, found := env.Devices.Find(device)
	if !found {
		return 0, false
	}

	return env.devChar(d), true
}

// Characteristics is the device's DEVCHAR.
func (r *recordDevice) Characteristics() uint32 { return r.env.devChar(r.ch.Device) }

// Put writes record as one message (see this file's opening comment).
// A synchronous Put returns ErrWait until the message has been read (or,
// first, while the mailbox is full); called again, it carries on with
// the record it started with. An asynchronous one reports pending
// instead.
func (r *recordDevice) Put(record []byte, async bool) (uint32, bool, error) {
	if r.idleUnit {
		r.env.countIO(false) // a terminal write, buffered I/O (iocount.go)

		return ssNormal, false, nil
	}

	if r.mbx == nil {
		r.env.countIO(true) // NL:, direct I/O (iocount.go)

		return ssNormal, false, nil
	}

	if !r.putting {
		r.putting, r.putRecord, r.putWrite = true, record, nil
	}

	if status, done := r.advancePut(); done {
		return status, false, nil
	}

	if async {
		return 0, true, nil
	}

	return 0, false, r.waitPut()
}

// WaitPut waits for a pending Put (rms.RecordDevice's).
func (r *recordDevice) WaitPut() (uint32, error) {
	if !r.putting {
		return ssNormal, nil
	}

	if status, done := r.advancePut(); done {
		return status, nil
	}

	return 0, r.waitPut()
}

// advancePut takes the $PUT under way as far as it can go: sends its
// message, if it hasn't been, and reports whether it's finished, with
// its status: SS$_NORMAL once a reader has taken the message, at once
// if one was waiting.
func (r *recordDevice) advancePut() (uint32, bool) {
	m, env := r.mbx, r.env

	finish := func(status uint32) (uint32, bool) {
		r.putting, r.putRecord, r.putWrite = false, nil, nil

		// A record written, as one buffered I/O (iocount.go); one too
		// long for the mailbox is refused before any I/O.
		if status != ssMbTooSml {
			env.countIO(false)
		}

		return status, true
	}

	if r.putWrite == nil {
		if uint32(len(r.putRecord)) > m.MaxMsg {
			return finish(ssMbTooSml)
		}

		req := &ioRequest{channel: r.ch, function: ioCode("IO$_WRITEVBLK"), owner: env, noFlag: true, boost: sched.ClassIOCompletion}

		st, reject := env.send(m, req, &mailboxMessage{data: string(r.putRecord), pid: env.Process.PID})

		switch reject {
		case ioResourceWait:
			return 0, false // the mailbox is full: send waits for room
		case ioPending:
			r.putWrite = req // queued, until a reader takes it
		default:
			return finish(st.status) // a reader took it, or it failed
		}
	}

	switch {
	case r.putWrite.cancelled:
		return finish(ssAbort)
	case r.putWrite.done:
		return finish(ssNormal)
	}

	return 0, false
}

// waitPut returns the wait of a $PUT that can't finish yet: for room in
// the mailbox (send has said so), or for its message to be read.
func (r *recordDevice) waitPut() error {
	req := r.putWrite
	if req == nil {
		return ErrWait
	}

	return r.env.waitOn(sched.StateLEF, sched.ResourceNone, eventFlagBoost, func() bool { return req.done })
}

// Get reads the oldest message (see this file's opening comment). It
// returns ErrWait while the mailbox is empty.
func (r *recordDevice) Get() ([]byte, uint32, error) {
	m, env := r.mbx, r.env

	if r.idleUnit {
		// Nobody will type a line: the wait lasts until the process is
		// interrupted or deleted.
		return nil, 0, env.waitOn(sched.StateLEF, sched.ResourceNone, eventFlagBoost, func() bool { return false })
	}

	if m == nil {
		env.countIO(true) // NL:, direct I/O (iocount.go)

		return nil, ssEndOfFile, nil
	}

	m.prune()

	if len(m.messages) == 0 {
		// A read is waiting for a message: a write attention AST is due,
		// and a writer waiting for room may hand its message over.
		env.deliverAttention(&m.writeAttention)

		if !slices.Contains(m.recordReaders, env) {
			m.recordReaders = append(m.recordReaders, env)
		}

		return nil, 0, env.waitOn(sched.StateLEF, sched.ResourceNone, eventFlagBoost, func() bool {
			m.prune()

			return len(m.messages) > 0
		})
	}

	m.recordReaders = slices.DeleteFunc(m.recordReaders, func(e *Environment) bool { return e == env })

	msg := m.messages[0]
	m.messages = m.messages[1:]

	if msg.writer != nil {
		env.completeIO(msg.writer, ioStatus{status: ssNormal, count: uint16(len(msg.data)), info: env.Process.PID})
	}

	env.deliverAttention(&m.roomAttention)
	env.mailboxResourceAvailable()
	env.countIO(false) // a record read, as one buffered I/O (iocount.go)

	if msg.eof {
		return nil, ssEndOfFile, nil
	}

	r.sender = msg.pid

	return []byte(msg.data), ssNormal, nil
}

// reportToRecordReaders tells the processes waiting in an RMS $GET on
// m that a message has come (reportEvent, with an I/O completion's
// boost): each whose wait is over runs as soon as the scheduler allows,
// rather than at its next look at the waiters. Every write that queues a
// message calls it (send), a $QIO write's as well as an RMS $PUT's.
func (m *Mailbox) reportToRecordReaders() {
	for _, e := range m.recordReaders {
		if e.waiting != nil {
			e.reportEvent(sched.ClassIOCompletion)
		}
	}
}

// Close gives back the stream's channel: a temporary mailbox with no
// other channel goes with it. A stream that was opened to write sends
// the mailbox an end-of-file message first (this file's opening
// comment), as a write that doesn't wait: IO$M_NOW, and IO$M_NORSWAIT
// so that a full mailbox refuses it instead of holding the close.
func (r *recordDevice) Close() {
	if r.mbx != nil && r.put && slices.Contains(r.env.channels, r.ch) {
		req := &ioRequest{
			channel: r.ch, function: ioCode("IO$_WRITEOF"), modifiers: ioModNow | ioModNoRSWait,
			owner: r.env, noFlag: true,
		}

		r.env.send(r.mbx, req, &mailboxMessage{eof: true, pid: r.env.Process.PID})
	}

	if r.mbx != nil {
		r.mbx.recordReaders = slices.DeleteFunc(r.mbx.recordReaders, func(e *Environment) bool { return e == r.env })
	}

	if slices.Contains(r.env.channels, r.ch) {
		r.env.releaseChannel(r.ch)
	}
}

// PutOutput writes record to SYS$OUTPUT as one record, which is what
// LIB$PUT_OUTPUT does. If SYS$OUTPUT leads to a process-permanent file
// (the terminal LOGINOUT opened, a subprocess's log, mailbox, or NL:, a
// command procedure's /OUTPUT file; ppfstart.go), the record goes through
// its entry, and a mailbox's write waits (ErrWait) until it is read. A
// SYS$OUTPUT the image's DCL defined for it alone leads to no entry: a
// mailbox or NL: gets the record through a stream the process keeps open
// in executive mode, which a change of SYS$OUTPUT's translation replaces;
// a file (no device, or a disk) gets it as a record of a file the image
// holds open (outfile.go), or, if the file can't be made, the terminal
// does, and the status is SS$_NORMAL.
func (env *Environment) PutOutput(record string) (uint32, error) {
	if _, ok := env.permanentEntry(env.output.name); !ok {
		if f := env.openRecordFile(&env.output); f != nil {
			f.held = true
		}
	}

	return env.putRecord(&env.output, record, false)
}

// PutError writes record to SYS$ERROR as PutOutput writes to SYS$OUTPUT,
// for DCL's second copy of a message while a procedure's /OUTPUT file is
// SYS$OUTPUT: SYS$ERROR is still the terminal (or a batch job's log), as
// $PUTMSG's rule has it (msgout.go). A SYS$ERROR that leads nowhere the
// process can write falls back as PutOutput's file does.
func (env *Environment) PutError(record string) (uint32, error) {
	return env.putRecord(&env.errorOutput, record, false)
}

// putRecord writes record to out's name as PutOutput describes. async
// true doesn't wait for a mailbox to take the record: it is left pending
// on the stream (recordDevice.Put), and the status is SS$_NORMAL.
func (env *Environment) putRecord(out *processOutput, record string, async bool) (uint32, error) {
	if e, ok := env.permanentEntry(out.name); ok {
		if async {
			return env.putPermanentNoWait(e, record)
		}

		return env.putPermanent(e, record)
	}

	device, st := env.deviceName(out.name)
	if st != 0 || env.isFileDevice(device) {
		if !env.putRecordFile(out, record) {
			if env.noTerminal && out.failure != 0 {
				return out.failure, nil
			}

			env.writeConsole(string(env.terminalText([]byte(record), ' ')))
			env.countIO(false)
		}

		return ssNormal, nil
	}

	stream := out.stream
	if stream == nil || stream.ch.Name != device || !slices.Contains(env.channels, stream.ch) {
		if stream != nil {
			stream.Close()
		}

		out.stream = nil

		dev, found, st := env.OpenRecordDevice(device, fabFACPut)
		if !found {
			env.writeConsole(string(env.terminalText([]byte(record), ' ')))
			env.countIO(false)

			return ssNormal, nil
		}

		if st != ssNormal {
			return st, nil
		}

		stream = dev.(*recordDevice)
		out.stream = stream
	}

	status, pending, err := stream.Put([]byte(record), async)
	if pending {
		return ssNormal, nil
	}

	return status, err
}

// isFileDevice reports whether device, SYS$OUTPUT's, holds files: a disk,
// or a name that isn't a device at all (a host file's).
func (env *Environment) isFileDevice(device string) bool {
	d, found := env.Devices.Find(device)

	return !found || d.DevClass == iodev.DeviceClassDisk
}
