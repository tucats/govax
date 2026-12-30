package corevms

import (
	"encoding/binary"
	"fmt"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/ttline"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmsdef"
)

// $QIO, $QIOW, and $CANCEL (docs/planning/PHASE-26 - more system services.md
// subtask 17): device I/O through a channel.
//
// # How VMS device I/O works
//
// A VMS program doesn't read or write a device directly. It first asks
// $ASSIGN for a *channel* to the device (devices.go), a small number that
// stands for "my connection to TTA0:". Then it hands $QIO ("queue I/O
// request") a request for that channel:
//
//	SYS$QIO [efn] ,chan ,func [,iosb] [,astadr] [,astprm]
//	        [,p1] [,p2] [,p3] [,p4] [,p5] [,p6]
//
//   - func says what to do. Its low 6 bits are the *function code*
//     (IO$_READVBLK "read", IO$_WRITEVBLK "write", ...), and the bits
//     above are *function modifiers* that adjust it (IO$M_NOECHO "don't
//     echo what's typed", ...). Each device class has its own functions.
//   - p1-p6 are the function's parameters, their meaning depending on the
//     function: for a read, p1 is the buffer's address and p2 its size.
//   - iosb is the address of an *I/O status block*, a quadword the
//     request's outcome is written to when it finishes: a 16-bit
//     condition value, a 16-bit transfer count, and 32 bits of
//     device-specific information.
//   - efn is an event flag set when the request finishes, and astadr an
//     optional AST routine (ast.go) called then, with astprm.
//
// $QIO's own return value (R0) only says whether the request was
// *accepted*. How the I/O itself went is in the IOSB. So a read that hits
// end of file returns SS$_NORMAL in R0 and SS$_ENDOFFILE in the IOSB. A
// request rejected outright (a bad channel, an unreadable buffer, a
// function the device doesn't have) returns the error in R0, sets the
// event flag, and writes nothing to the IOSB and queues no AST.
//
// $QIO returns as soon as the request is queued; the program then waits
// for the event flag, or $SYNCH, or lets the AST tell it. $QIOW ("and
// wait") is $QIO followed by that wait.
//
// # How govax does it
//
// Most requests complete *during* the $QIO call: the IOSB is written,
// the event flag set, and the AST queued before $QIO returns — the same
// shortcut $GETJPI takes. VMS allows this (a request may finish before
// $QIO returns), and a correctly written program can't tell the
// difference. Most terminal requests do.
//
// A request can also stay *pending*: a mailbox read with no message to
// read waits for a write (mbxdriver.go, docs/planning/PHASE-26 - more system
// services.md subtask 29), and a terminal read waits for its line (terminal.go,
// docs/planning/PHASE-49 - record updates and locks.md subtask 10). The driver
// keeps the request and completes it later with completeIO, which does what completion
// always does: IOSB, event flag, AST. $QIOW then waits for that, $CANCEL
// completes a channel's pending requests with SS$_CANCEL, and so does $DASSGN.
//
// Which functions a device has is table-driven: ioDrivers maps a device
// class to its driver's function table, which maps a function code to
// the Go function that performs it. Terminals (ttdriver.go), mailboxes
// (mbxdriver.go), disks (diskdriver.go), and tapes (tapedriver.go) have
// drivers.

// Status codes the I/O services return.
var (
	ssIllIoFunc = vmsdef.Symbols["SS$_ILLIOFUNC"]
	ssTimeout   = vmsdef.Symbols["SS$_TIMEOUT"]
	ssEndOfFile = vmsdef.Symbols["SS$_ENDOFFILE"]
	ssCancel    = vmsdef.Symbols["SS$_CANCEL"]
)

// ioFunctionCodeMask selects a func argument's function code (IO$M_FCODE,
// its low 6 bits). Everything above it, in the low word, is modifiers.
var ioFunctionCodeMask = vmsdef.Symbols["IO$M_FCODE"]

// ioCode returns the $IODEF value called name, panicking if there isn't
// one: the function tables are built from names when the package loads,
// so a misspelling is caught by any test.
func ioCode(name string) uint32 {
	v, ok := vmsdef.Symbols[name]
	if !ok {
		panic("rtl: no $IODEF symbol " + name)
	}

	return v
}

// ioRequest is one $QIO request, as a driver function sees it.
type ioRequest struct {
	channel   *channel
	function  uint32    // the function code (IO$_...), without modifiers
	modifiers uint32    // the IO$M_ modifier bits (func's bits 6-15)
	p         [6]uint32 // p1-p6

	// How the request completes: the event flag to set, the IOSB to
	// write (0 for none), the AST to queue (astadr 0 for none) and the
	// access mode it runs in (the caller's).
	efn, iosb, astadr, astprm, mode uint32

	// owner is the process that requested it: its completion goes to
	// that process (completeIO), whichever process is current then. Nil
	// for a request the system makes for itself (postMailboxMessage, the
	// termination message), which nothing waits for.
	owner *Environment

	// boost is the priority increment class of the request's completion
	// (ioBoost): the boost its owner gets if the completion ends a wait.
	boost sched.Class

	// noFlag is set for a request whose completion sets no event flag:
	// one RMS makes for a $PUT (recdevice.go), which the process waits
	// for by the request itself.
	noFlag bool

	// bytes is what the request holds of its job's byte limit while it
	// is pending (chargeIO): a terminal read's transfer size.
	bytes uint32

	// done is set once the request has completed (or been cancelled);
	// cancelled says it was cancelled. A driver holding a pending
	// request drops it once it's done.
	done, cancelled bool
}

// modified reports whether the request has every modifier bit in m.
func (r *ioRequest) modified(m uint32) bool { return r.modifiers&m == m }

// ioStatus is what a completed request writes to its I/O status block:
// the condition value (low word of the first longword), the transfer
// count (high word), and the device-specific second longword.
type ioStatus struct {
	status uint32
	count  uint16
	info   uint32
}

// ioFunc performs one I/O function. It returns the request's completion
// status, or, if reject isn't 0, rejects the request instead: reject is
// then $QIO's R0 (typically SS$_ACCVIO for a buffer the caller can't
// access), and the request doesn't complete. reject ioPending means the
// driver has kept the request, to complete later with completeIO.
type ioFunc func(env *Environment, req *ioRequest) (done ioStatus, reject uint32)

// ioPending is an ioFunc's "not done yet" (no VMS status is all ones).
// ioResourceWait is its "can't start yet": the caller must wait for a
// resource (room in a full mailbox) and then make the request again. The
// request hasn't been queued; $QIO and $QIOW return ErrWait, so their
// XFC runs again, the process in a resource wait meanwhile.
const (
	ioPending      = ^uint32(0)
	ioResourceWait = ^uint32(1)
)

// ioDrivers is the driver registry: for each device class, the function
// codes its driver implements. A device of a class that isn't here, or a
// function its driver doesn't list, is SS$_ILLIOFUNC.
var ioDrivers = map[iodev.DeviceClass]map[uint32]ioFunc{
	iodev.DeviceClassTT:      terminalFunctions,
	iodev.DeviceClassMailbox: mailboxFunctions,
	iodev.DeviceClassDisk:    diskFunctions,
	iodev.DeviceClassTape:    tapeFunctions,
}

// driverFor returns the function table of d's driver: its class's, except
// that the null device, which VMS 7.1 gave the mailbox class, has its own
// (nulldriver.go).
func driverFor(d *iodev.Device) map[uint32]ioFunc {
	if d.DevClass == iodev.DeviceClassMailbox && d.DevType == iodev.DeviceTypeNull {
		return nullFunctions
	}

	return ioDrivers[d.DevClass]
}

// ioBoost is the priority increment class of a request's completion for
// function on device d (VAX/VMS Internals and Data Structures, Table
// 10-3): terminal input completing is PRI$_TICOM, the largest boost, so
// that a process waiting for a person to type gets the CPU soon after;
// any other terminal function is PRI$_TOCOM; and every other device's
// I/O (direct I/O to a disk, buffered I/O to a mailbox or the null
// device) is PRI$_IOCOM. Which class VMS's terminal driver gives its
// set and sense mode functions is unconfirmed; govax gives output's.
func ioBoost(d *iodev.Device, function uint32) sched.Class {
	if d.DevClass != iodev.DeviceClassTT {
		return sched.ClassIOCompletion
	}

	if terminalInputFunctions[function] {
		return sched.ClassTerminalInput
	}

	return sched.ClassTerminalOutput
}

// serviceSysQio is SYS$QIO:
//
//	SYS$QIO [efn] ,chan ,func [,iosb] [,astadr] [,astprm]
//	        [,p1] [,p2] [,p3] [,p4] [,p5] [,p6]
//
// See queueIO; $QIO returns as soon as the request is queued (or
// rejected), whether or not it has completed.
func serviceSysQio(env *Environment, argv []uint32) (uint32, error) {
	status, _ := env.queueIO(argv)
	if status == ioResourceWait {
		return 0, ErrWait
	}

	return status, nil
}

// qiowWait is a $QIOW waiting for its request: fp is the SYS$QIOW stub's
// frame pointer, which is the same each time its XFC runs again.
type qiowWait struct {
	fp  uint32
	req *ioRequest
}

// serviceSysQiow is SYS$QIOW, $QIO and wait: the same arguments, but it
// returns only when the request has completed. A request that completes
// during the call returns at once. One left pending waits, re-executing the service's XFC (ErrWait) until the
// driver completes it; ASTs and interrupts are delivered meanwhile. The
// waits are a stack (Environment.qiowWaits), since an AST routine may
// issue a $QIOW of its own while one is waiting.
//
// Like $QIO, it returns SS$_NORMAL once the request is queued, whatever
// the I/O's own status (which is in the IOSB).
func serviceSysQiow(env *Environment, argv []uint32) (uint32, error) {
	fp := env.cpu.GPR(registers.FP)

	if n := len(env.qiowWaits); n > 0 && env.qiowWaits[n-1].fp == fp {
		if req := env.qiowWaits[n-1].req; !req.done {
			return 0, env.waitOnIO(req)
		}

		env.qiowWaits = env.qiowWaits[:n-1]

		return ssNormal, nil
	}

	status, pending := env.queueIO(argv)

	switch {
	case status == ioResourceWait:
		return 0, ErrWait
	case pending == nil:
		return status, nil
	}

	env.qiowWaits = append(env.qiowWaits, qiowWait{fp: fp, req: pending})

	return 0, env.waitOnIO(pending)
}

// waitOnIO is a $QIOW's wait for its request: in the LEF state (VMS's
// $QIOW waits on the request's event flag), until the driver completes
// it (waits.go).
func (env *Environment) waitOnIO(req *ioRequest) error {
	return env.waitOn(sched.StateLEF, sched.ResourceNone, eventFlagBoost, func() bool { return req.done })
}

// queueIO is the body of $QIO and $QIOW. It returns $QIO's status, and
// the request if it's pending (nil otherwise). The steps are the ones
// VMS's $QIO takes:
//
//  1. Clear event flag efn (default 0): SS$_ILLEFC or SS$_UNASEFC if it
//     isn't one the process can use.
//  2. Check the channel (only chan's low word counts): SS$_IVCHAN for 0,
//     SS$_NOPRIV if it isn't assigned or was assigned from a more
//     privileged access mode than the caller's.
//  3. Clear the IOSB, if given: SS$_ACCVIO if it can't be written.
//  4. Find the function (func's low 6 bits) in the device's driver:
//     SS$_ILLIOFUNC if it has none; then ask the device's profile, and
//     the privileges, for it (qioaccess.go): SS$_NOPRIV.
//  5. Perform it. The driver may still reject the request (SS$_ACCVIO
//     for a buffer the caller can't access), or keep it pending.
//
// A failure at steps 2-5 sets the event flag, as the manual says ("the
// specified event flag is set if the service terminates without queuing
// an I/O request"). Otherwise the status is SS$_NORMAL, whatever the
// I/O's own, and the request completes (completeIO) now or, if pending,
// when the driver says.
//
// Before step 5, a request with an AST needs one left of ASTLM
// (SS$_EXQUOTA), and every request one of BIOLM or DIOLM, for which the
// process waits unless resource wait mode is off (quotacharge.go).
//
// Not implemented: the BYTLM quota; SS$_INSFMEM; network links;
// SS$_DEVOFFLINE.
func (env *Environment) queueIO(argv []uint32) (uint32, *ioRequest) {
	efn, number, function := optArg(argv, 0), optArg(argv, 1)&0xFFFF, optArg(argv, 2)&0xFFFF
	iosb, astadr, astprm := optArg(argv, 3), optArg(argv, 4), optArg(argv, 5)

	// Step 1: the event flag.
	flags, bit, st := env.eventFlagWord(efn)
	if st != 0 {
		return st, nil
	}

	*flags &^= 1 << bit

	// reject ends a request that won't complete: the flag is set, and st
	// is the service's status.
	reject := func(st uint32) (uint32, *ioRequest) {
		env.postFlag(efn, sched.ClassIOCompletion)

		return st, nil
	}

	// Step 2: the channel.
	if number == 0 {
		return reject(ssIvChan)
	}

	c, found := env.findChannel(number)
	if !found || c.Mode < uint32(env.callerMode()) {
		return reject(ssNoPriv)
	}

	// Step 3: the IOSB.
	if iosb != 0 && !env.storeQuad(iosb, 0) {
		return reject(ssAccVio)
	}

	// Step 4: the function.
	req := &ioRequest{
		channel:   c,
		function:  function & ioFunctionCodeMask,
		modifiers: function &^ ioFunctionCodeMask,
		efn:       efn,
		iosb:      iosb,
		astadr:    astadr,
		astprm:    astprm,
		mode:      uint32(env.callerMode()),
		owner:     env,
		boost:     ioBoost(c.Device, function&ioFunctionCodeMask),
	}

	for i := range req.p {
		req.p[i] = optArg(argv, 6+i)
	}

	if env.cpu.DebugEnabled(registers.DebugDevices) {
		fmt.Fprintf(env.cpu.DebugWriter(), "DEBUG: SYS$QIO channel %d (%s) function %02X modifiers %04X\n",
			number, c.Device.Name, req.function, req.modifiers)
	}

	perform, ok := driverFor(c.Device)[req.function]
	if !ok {
		return reject(ssIllIoFunc)
	}

	if st := env.qioAccess(c.Device, req.function); st != 0 {
		return reject(st)
	}

	// A request with an AST needs one left of the AST limit. The request
	// holds it until it completes, and its AST until it is delivered.
	if astadr != 0 {
		if st := env.chargeAST("SYS$QIO"); st != 0 {
			return reject(st)
		}
	}

	// And one left of its I/O limit, BIOLM or DIOLM, and a terminal
	// transfer's bytes of the job's byte limit. Without them the process
	// waits and makes this request again, unless resource wait mode is
	// off.
	switch st := env.chargeIO(req); st {
	case 0:
	case ioResourceWait:
		return ioResourceWait, nil
	default:
		return reject(st)
	}

	// Step 5: perform it.
	done, rejected := perform(env, req)

	switch rejected {
	case 0:
		env.completeIO(req, done)

		return ssNormal, nil

	case ioPending:
		env.pendingIO = append(env.pendingIO, req)

		return ssNormal, req

	case ioResourceWait:
		return ioResourceWait, nil
	}

	return reject(rejected)
}

// completeIO completes req with status done: its IOSB is written, its
// event flag set, and its AST queued, in the mode it was requested from.
// A request already completed is left alone. The IOSB was writable when
// the request was queued, so a failure here can only be a program that
// unmapped it meanwhile, and VMS would lose the status too. An event
// flag in a common cluster the process has since disassociated isn't
// set.
//
// All of that is the requesting process's (req.owner), not necessarily
// env's: a write to a mailbox completes the read another process has
// waiting, and a process being deleted sends its termination message to
// its creator's (docs/planning/PHASE-43 - processes.md, "Touching another
// process's memory"). The IOSB is written through the owner's address space,
// and the event flag and the AST are Go state of the owner's. The completion is
// then reported to the scheduler (reportEvent): if the owner was waiting for
// it, the owner becomes computable now, with the request's boost.
func (env *Environment) completeIO(req *ioRequest, done ioStatus) {
	if req.done {
		return
	}

	req.done = true

	// The device's count of operations completed (VMS's UCB$L_OPCNT,
	// $GETDVI's DVI$_OPCNT, SHOW DEVICE/FULL's "Operations completed").
	if req.channel != nil && req.channel.Device != nil {
		req.channel.Device.OpCnt++
	}

	// The requester's I/O count (iocount.go): not for a request the
	// system made for itself, nor for one RMS made for a record, which
	// RMS's record counts.
	if req.owner != nil && !req.noFlag && req.channel != nil {
		req.owner.countIO(isDirectIO(req.channel.Device))
	}

	owner := req.owner
	if owner == nil {
		owner = env
	}

	for i, r := range owner.pendingIO {
		if r == req {
			owner.pendingIO = append(owner.pendingIO[:i], owner.pendingIO[i+1:]...)

			break
		}
	}

	if req.iosb != 0 {
		var b [8]byte

		binary.LittleEndian.PutUint32(b[0:], done.status&0xFFFF|uint32(done.count)<<16)
		binary.LittleEndian.PutUint32(b[4:], done.info)
		_ = owner.storeOwn(req.iosb, b[:])
	}

	if !req.noFlag {
		owner.postFlag(req.efn, req.boost)
	}

	if req.astadr != 0 {
		owner.queueAST(req.astadr, req.astprm, req.mode)
	}

	owner.reportEvent(req.boost)
}

// storeOwn stores data at addr in env's own address space, whichever
// process the CPU is running: through the CPU's registers (and so with
// the current mode's access checks) when it's env, or else through env's
// page tables, as the system on env's behalf. Before VMINIT, when no
// process has an address space of its own, addresses are physical either
// way.
func (env *Environment) storeOwn(addr uint32, data []byte) error {
	if env.Space == nil || env == env.Current() {
		return env.mem.Store(env.cpu, addr, data)
	}

	return env.mem.StoreIn(env.cpu, env.Space.AddressSpace, addr, data)
}

// cancelIO completes every request pending on channel c, marking them
// cancelled so their driver drops them: what $CANCEL and $DASSGN do.
//
// The System Services manual gives a request that was still queued
// SS$_CANCEL and one that was in progress SS$_ABORT. A read or a write
// that waits at a mailbox is in progress: VMS 7.1 ended each with
// SS$_ABORT, by $CANCEL and by $DASSGN (testdata/svc211's M1 to M5). So
// is a terminal's read whose prompt stands: VMS 7.1 ended it with
// SS$_ABORT, and with what had been typed of its line in the buffer
// and counted in the IOSB, no terminator (testdata/tty211's X01 and
// X02; cancelledRead). Other requests keep SS$_CANCEL, which no probe
// has asked about.
func (env *Environment) cancelIO(c *channel) {
	env.cancelAttention(c)

	status := ssCancel
	if _, mailbox := env.Mailboxes.For(c.Device); mailbox {
		status = ssAbort
	}

	for _, r := range append([]*ioRequest(nil), env.pendingIO...) {
		if r.channel == c {
			done, reading := env.cancelledRead(r)
			if !reading {
				done = ioStatus{status: status}
			}

			r.cancelled = true
			env.completeIO(r, done)
		}
	}

	env.System.pruneTerminalQueues()
}

// cancelledRead is how r ends when it is cancelled, if it is a $QIO read
// at a driven terminal: SS$_ABORT, with the line as far as it was typed
// stored and counted, as the read's own end would store it. A read that
// waits behind another, its turn not come, has nothing typed. reading
// is false for any other request.
func (env *Environment) cancelledRead(r *ioRequest) (done ioStatus, reading bool) {
	for _, t := range env.System.reading {
		if t.drv == nil {
			continue
		}

		for _, read := range t.queue {
			if read.req != r || read.finish == nil {
				continue
			}

			typed := t.drv.abort(read)

			return read.finish(drivenResult{res: ttline.Result{Line: typed}, status: ssAbort}), true
		}
	}

	return ioStatus{}, false
}

// PendingIO reports how many $QIO requests are waiting to complete.
func (env *Environment) PendingIO() int { return len(env.pendingIO) }

// serviceSysCancel is SYS$CANCEL:
//
//	SYS$CANCEL chan
//
// It cancels the I/O requests outstanding on a channel: each completes
// with SS$_CANCEL in its IOSB, its event flag set and its AST queued
// (cancelIO). It checks the channel with $QIO's rules (SS$_IVCHAN for 0,
// SS$_NOPRIV if it isn't assigned or was assigned from a more privileged
// mode), and also cancels the channel's CTRL/C ASTs (ctrlast.go). Its
// CTRL/Y ASTs stay until the channel is deassigned.
func serviceSysCancel(env *Environment, argv []uint32) (uint32, error) {
	number := optArg(argv, 0) & 0xFFFF
	if number == 0 {
		return ssIvChan, nil
	}

	c, found := env.findChannel(number)
	if !found || c.Mode < uint32(env.callerMode()) {
		return ssNoPriv, nil
	}

	env.cancelIO(c)
	env.disarmAttentionASTs(func(a attentionAST) bool { return a.channel == c.Number && a.key == AttentionCtrlC })

	return ssNormal, nil
}

// accessible reports whether the caller could access (read or write, as
// access says) all n bytes at addr: every page they touch must translate
// in the caller's mode and lie in memory. It's how a driver checks a
// buffer before starting the I/O, so a bad buffer rejects the request
// (SS$_ACCVIO) before any input is consumed or output written. n of 0 is
// always accessible.
func (env *Environment) accessible(addr, n uint32, access vm.AccessType) bool {
	if n == 0 {
		return true
	}

	const pageSize = 512

	last := addr + n - 1
	if last < addr { // wraps past the top of the address space
		return false
	}

	// One address in each page is enough: protection is per page. Start
	// with addr itself, then each following page's first byte.
	for p := addr; ; p = (p &^ (pageSize - 1)) + pageSize {
		phys, err := env.mem.ProbeTranslate(env.cpu, p, access)
		if err != nil || phys >= env.mem.Size() {
			return false
		}

		if p&^(pageSize-1) == last&^(pageSize-1) {
			return true
		}
	}
}

func registerQIOServices(t *ServiceTable) {
	t.Register("SYS$QIO", serviceSysQio)
	t.Register("SYS$QIOW", serviceSysQiow)
	t.Register("SYS$CANCEL", serviceSysCancel)
}
