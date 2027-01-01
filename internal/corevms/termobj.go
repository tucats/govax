package corevms

import (
	"bufio"
	"io"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	iodev "github.com/tucats/govax/internal/io"
)

// Terminals as objects (docs/planning/PHASE-141 - multiuser.md, subtask 2).
//
// On VMS a terminal is a device, TTA0: or OPA0:, with a driver that
// keeps its own state: the reads waiting for it, what has been typed
// ahead, the process that owns it. A process that has a terminal reads
// and writes it through its channels and its process-permanent files.
//
// govax's Terminal is that device's state. The console is one, and each
// SSH or web login has another. A process's terminal I/O (the DECC$ and EXE$ input shims,
// a terminal $QIO, RMS's $GET of the terminal, the console writes of
// print.go and file.go) goes through the Terminal its Environment points
// at. A subprocess shares its owner's Terminal, as a job's processes share
// one terminal on VMS. The System keeps a table of Terminals by device
// name, which finds a device's Terminal from its name.
//
// A Terminal talks to a Line (line.go): where typed keys come from and
// what is written to it goes. It keeps the buffer its input is read
// through and the queue of reads waiting for it (terminal.go). The job
// that holds it lives on the Job (attach.go).

// Terminal is one terminal device: its name and the Line it talks to.
type Terminal struct {
	// device is the terminal's device name, without an underscore or a
	// colon ("TTA0"), or "" for a terminal that is in no System's table
	// (one a test, or a caller of NewEnvironment, made for a process).
	device string

	// line is the connection the terminal talks to (line.go).
	line Line

	// in is the line as the terminal's input: keys typed at it, or a
	// script. Nil for a terminal nobody can type at, whose reads find the
	// end of the input at once.
	in io.Reader

	// out is the line as the terminal's output. Nil for a terminal whose
	// output is thrown away.
	out io.Writer

	// buf is the buffer the terminal's input is read through, made at
	// the first read (Terminal.reader).
	buf *bufio.Reader

	// queue is the reads waiting for the terminal, in the order they were
	// made; the head's turn is now (terminal.go).
	queue []*terminalRead

	// owner is the job whose terminal this is: the job of the first
	// process made on it as a job's master (NewEnvironmentOn), until that
	// process is deleted. Nil for a terminal no job owns.
	owner *Job

	// saved is the terminal's device profile as it was before a login
	// made the user its owner, put back when the session ends; held says
	// it holds one (devprofile.go's loginProfile).
	saved iodev.SecurityProfile
	held  bool

	// sys is the System whose table the terminal is in (AddTerminal),
	// told when an interrupt key is typed at it; nil for one in none.
	sys *System

	// noted is the interrupt key (Ctrl/C or Ctrl/Y) typed at the terminal
	// and not yet offered to its processes; pending one that was offered
	// and that nobody took, left for the command interpreter of the
	// process the terminal is attached to (TakeInterrupt). Both are
	// atomic: a key is noted on the goroutine that reads the terminal's
	// line (Interrupt).
	noted   atomic.Uint32
	pending atomic.Uint32

	// route, when set, is how the terminal's interrupt keys reach its
	// processes (SetInterruptRoute); routed, that the key noted went that
	// way, so that the System's look only does the driver's part.
	route  atomic.Pointer[InterruptRoute]
	routed atomic.Bool

	// keyAtRead says a read was armed when the interrupt key being given
	// to the route was typed (KeyAtRead).
	keyAtRead atomic.Bool

	// linesRead counts the line reads of the terminal that have ended
	// with their line (LinesRead).
	linesRead atomic.Uint64

	// drv is the terminal's driver when govax is its terminal driver: its
	// line pushes keys (driven.go). Nil for a host-edited terminal.
	drv *drivenState

	// controlT says Ctrl/T is the status line's key (SetControlT);
	// statusNoted, that it was typed and not yet seen. Both atomic: the
	// line's goroutine reads and sets them.
	controlT    atomic.Bool
	statusNoted atomic.Bool

	// commandCtrlC says a command DCL runs in Go takes Ctrl/C typed at
	// the terminal, as an image does with a Ctrl/C AST (SetCommandCtrlC);
	// cancelled, that one was typed and the command hasn't yet seen it
	// (TakeCancel). Both atomic: the line's goroutine reads the first.
	commandCtrlC atomic.Bool
	cancelled    atomic.Bool

	// ignored says the interrupt key being offered is ignored
	// (IgnoreInterrupt); quiet, that it is taken without the Interrupt
	// echo (InterruptQuietly); hangUpSeen, that the System has acted on
	// its line's hang-up (hangup.go). The machine's.
	ignored, quiet, hangUpSeen bool

	// idleSince is when the System first saw a read waiting at the
	// terminal, zero while none waits; idleWarned, that its user has been
	// warned that the idle timeout will soon close it; idleClosed, that it
	// has (idlelogout.go). The machine's.
	idleSince  time.Time
	idleWarned bool
	idleClosed bool

	// brkOff is the broadcast classes SET BROADCAST has disabled at the
	// terminal, bit n for class n (broadcast.go). A new Terminal, a new
	// session's, has every class enabled.
	brkOff uint64

	// writes is a driven terminal's $QIO writes waiting to be queued, in
	// the order they were made (outq.go). The machine's.
	writes []*terminalWrite
}

// NewTerminal returns a Terminal for device (its name without an
// underscore or colon, or "" for a terminal in no table) whose input
// comes from in and whose output goes to out, on a line made of the two
// streams. Either stream may be nil.
func NewTerminal(device string, in io.Reader, out io.Writer) *Terminal {
	line := newStreamLine(in, out)
	t := &Terminal{device: terminalName(device), line: line}

	if in != nil {
		t.in = line
	}

	if out != nil {
		t.out = line
	}

	return t
}

// NewTerminalOn returns a Terminal for device (as NewTerminal takes it)
// that talks to line. A line that pushes its keys (KeyLine) makes it a
// driven terminal, govax its terminal driver (driven.go).
func NewTerminalOn(device string, line Line) *Terminal {
	t := &Terminal{device: terminalName(device), line: line}

	if keys, ok := line.(KeyLine); ok {
		t.drive(keys)

		return t
	}

	t.in, t.out = line, line

	return t
}

// terminalName is device as a Terminal is named: without an underscore or
// colon, in upper case ("_tta0:" is TTA0).
func terminalName(device string) string {
	return strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(device, "_"), ":"))
}

// Line is the connection the terminal talks to.
func (t *Terminal) Line() Line { return t.line }

// Size is the terminal's width and length as its line reports them,
// held to VMS's limits (boundSize), or 0, 0 when it doesn't.
func (t *Terminal) Size() (columns, rows int) { return boundSize(t.line.Size()) }

// Type is the far end's name for its terminal type, or "".
func (t *Terminal) Type() string { return t.line.Type() }

// HangUp drops the terminal's line: its reads end.
func (t *Terminal) HangUp() { t.line.HangUp() }

// Device is the terminal's device name, without an underscore or a colon
// ("TTA0"), or "" if it is in no System's table.
func (t *Terminal) Device() string { return t.device }

// Input is the line as the terminal's input, or nil for none.
func (t *Terminal) Input() io.Reader { return t.in }

// Output is the line as the terminal's output, or nil for none.
func (t *Terminal) Output() io.Writer { return t.out }

// reader is the buffer the terminal's input is read through, made at
// its first use. Every process reading the terminal reads through it, so
// nothing one read takes ahead is lost to the next. A terminal with no
// input reads the end of the input at once.
func (t *Terminal) reader(sys *System) *bufio.Reader {
	if t.buf == nil {
		if t.in == nil {
			t.buf = bufio.NewReader(strings.NewReader(""))
		} else {
			// The buffer fills from the host through unchargedReader: a
			// read that blocks there (the scheduler off, or an input that
			// can't say whether it would) charges no process its wait.
			t.buf = bufio.NewReader(unchargedReader{sys: sys, src: t.in})
		}
	}

	return t.buf
}

// write writes s to the terminal's output, if it has one. An error from
// the host stream is not the writer's: as a terminal's, it is lost.
func (t *Terminal) write(s string) {
	if t.out == nil || s == "" {
		return
	}

	_, _ = io.WriteString(t.out, s)
}

// writeRaw writes s unformatted (IO$M_NOFORMAT): at a driven terminal past
// the driver's formatting, elsewhere as write does, a host terminal
// formatting nothing itself.
func (t *Terminal) writeRaw(s string) {
	if t.drv == nil {
		t.write(s)

		return
	}

	if s != "" {
		t.drv.write([]byte(s), writeOpts{noFormat: true}, true)
	}
}

// consoleDevice is the console terminal's device name unless the System
// is given another (SetConsoleDevice): "TTA0".
var consoleDevice = strings.TrimSuffix(nominalTerminal, ":")

// SetConsoleDevice names the console terminal's device: name is a device
// name, with or without its underscore and colon ("OPA0", "_OPA0:"), or
// "" for the default, TTA0. The multiuser system's console is OPA0:
// (docs/planning/PHASE-141 - multiuser.md, Decision 5). It names the
// Terminal NewConsoleTerminal makes after it, and the device OPCOM writes
// to; the machine sets it before process 1 is made.
func (sys *System) SetConsoleDevice(name string) {
	sys.consoleName = terminalName(name)
}

// ConsoleDevice is the console terminal's device name, without an
// underscore or a colon: "TTA0" unless SetConsoleDevice gave another.
func (sys *System) ConsoleDevice() string {
	if sys.consoleName == "" {
		return consoleDevice
	}

	return sys.consoleName
}

// NewConsoleTerminal makes the console's Terminal, whose input is in and
// whose output is out, and enters it in sys's table under the console's
// device name (ConsoleDevice), in place of any Terminal there: the
// terminal process 1 is made on.
func (sys *System) NewConsoleTerminal(in io.Reader, out io.Writer) *Terminal {
	t := NewTerminal(sys.ConsoleDevice(), in, out)
	sys.AddTerminal(t)

	return t
}

// NewConsoleTerminalOn is NewConsoleTerminal for a console that talks to
// line.
func (sys *System) NewConsoleTerminalOn(line Line) *Terminal {
	t := NewTerminalOn(sys.ConsoleDevice(), line)
	sys.AddTerminal(t)

	return t
}

// AddTerminal enters t in sys's table of terminals under its device name,
// in place of any Terminal of that name. A Terminal with no device name
// is not entered.
func (sys *System) AddTerminal(t *Terminal) {
	if t.device == "" {
		return
	}

	if sys.terminals == nil {
		sys.terminals = map[string]*Terminal{}
	}

	t.sys = sys
	sys.terminals[t.device] = t
	sys.retireIdleUnit(t.device)
	t.line.SetWakeUp(sys.Wake)

	if t.drv != nil {
		t.drv.setWake(sys.Wake)
		t.refreshChars()
	}
}

// Wake tells a System waiting idle for a key (waitForTerminalInput) to
// look again at once: a line's wake-up (Line.SetWakeUp), and an interrupt
// key's. Safe to call from any goroutine; wake-ups that come while one is
// already waiting to be seen are one.
//
// The machine isn't idle from here until it has looked and waits again:
// its idle flag is cleared first, as ScriptTerminal.Feed clears it, so a
// script asking whether a line waits for input (System.Idle) between a
// key's arrival and the machine's look isn't told yes by the wait the key
// ends (a Ctrl/Y at a read that stays armed until the key is acted on).
func (sys *System) Wake() {
	sys.idleNow.Store(false)

	select {
	case sys.wakeup <- struct{}{}:
	default:
	}
}

// Interrupt notes that key, Ctrl/C or Ctrl/Y (AttentionCtrlC,
// AttentionCtrlY), was typed at t, in place of any key noted and not yet
// offered, and tells t's System, whose next look at its terminals offers
// it (offerInterrupts). Safe to call from any goroutine. The console's
// keys in single-user govax go to the engine instead
// (cpu.Engine.AttentionKey), which offers them through the machine.
func (t *Terminal) Interrupt(key byte) {
	// A Ctrl/C a command in Go takes (SetCommandCtrlC) is the System's
	// alone to offer, the engine never seeing it.
	if r := t.route.Load(); r != nil && !t.takesCancel(key) {
		if !(*r)(key) {
			return
		}

		t.routed.Store(true)
	}

	t.noted.Store(uint32(key))

	if t.sys != nil {
		t.sys.interruptNoted.Store(true)
		t.sys.Wake()
	}
}

// SetCommandCtrlC says whether a command DCL runs in Go (EDT, internal/
// dclcmd/edt.go) takes Ctrl/C typed at t, as an image takes it with a
// Ctrl/C AST: while it does, a Ctrl/C typed at t is echoed Cancel, ends
// the read it was typed at, and is noted for the command (TakeCancel),
// going to no AST and no command interpreter (docs/planning/PHASE-166 -
// EDT plan and core.md, Decision 18). Meanwhile no interrupt key arms the
// command's read again, its prompt written again, as it would an image's:
// the command drops the read. Turning it off forgets a Ctrl/C not yet
// taken. Safe to call from any goroutine.
func (t *Terminal) SetCommandCtrlC(on bool) {
	t.commandCtrlC.Store(on)

	if !on {
		t.cancelled.Store(false)
	}
}

// CancelPending reports whether a Ctrl/C taken for a command
// (SetCommandCtrlC) waits for it, without taking it.
func (t *Terminal) CancelPending() bool { return t.cancelled.Load() }

// TakeCancel reports whether a Ctrl/C was taken for a command
// (SetCommandCtrlC) since it last asked, and forgets it.
func (t *Terminal) TakeCancel() bool { return t.cancelled.Swap(false) }

// takesCancel reports whether key is a Ctrl/C a command takes
// (SetCommandCtrlC).
func (t *Terminal) takesCancel(key byte) bool {
	return key == AttentionCtrlC && t.commandCtrlC.Load()
}

// InterruptRoute is the way a terminal's interrupt keys reach its
// processes when the machine offers them, not the System: single-user
// govax's console, whose Ctrl/C and Ctrl/Y go to the engine the moment
// they are typed (cpu.Engine.AttentionKey), so that a running image and
// DCL's own commands see them at once, and the machine offers them to the
// ASTs and DCL as it always has (docs/planning/PHASE-152 - one
// footing.md, D.8). It is called on the line's goroutine, under the
// driver's lock, with each Ctrl/C or Ctrl/Y typed, and must neither block
// nor call into the System. It reports whether the driver acts on the
// key: echoes Interrupt and ends the reads the key ends, at the System's
// next look. False ignores the key (SET NOCONTROL=Y's Ctrl/Y).
type InterruptRoute func(key byte) bool

// KeyAtRead reports whether a read of t was armed when the interrupt key
// its route is being given was typed: for the route, which runs while
// the key is handled (InterruptRoute).
func (t *Terminal) KeyAtRead() bool { return t.keyAtRead.Load() }

// LinesRead reports how many reads of t, a driven terminal, have ended
// with their line or their end of file. A read that an interrupt key
// ended and that starts again isn't counted. The driver counts under its
// lock, where an InterruptRoute runs too: a route that compares the count
// with one taken before a read began knows whether that read's line had
// ended when its key was typed.
func (t *Terminal) LinesRead() uint64 { return t.linesRead.Load() }

// SetInterruptRoute gives t's interrupt keys route (nil for the System's
// own way, Interrupt's offer to TerminalAttention).
func (t *Terminal) SetInterruptRoute(route InterruptRoute) {
	if route == nil {
		t.route.Store(nil)

		return
	}

	t.route.Store(&route)
}

// noteStatus notes that Ctrl/T, the status line's key, was typed at t,
// for the System's next look (offerInterrupts). Safe to call from any
// goroutine.
func (t *Terminal) noteStatus() {
	t.statusNoted.Store(true)

	if t.sys != nil {
		t.sys.interruptNoted.Store(true)
		t.sys.Wake()
	}
}

// PendingInterrupt is the interrupt key typed at t that was offered to
// its processes and that none took, or 0.
func (t *Terminal) PendingInterrupt() byte { return byte(t.pending.Load()) }

// TakeInterrupt is PendingInterrupt, which it forgets: the command
// interpreter of the process t is attached to has acted on it.
func (t *Terminal) TakeInterrupt() byte { return byte(t.pending.Swap(0)) }

// offerInterrupts offers each interrupt key noted at a terminal since the
// last look, in the order of the terminals' names, to the processes that
// may take it (System.TerminalAttention, or, with none, the ASTs enabled
// for it: AttentionAt). A key nobody takes is left pending for the
// terminal's command interpreter. It costs one atomic load when no key
// was typed.
//
// At a driven terminal (driven.go) a key nobody takes, with no process
// attached to the terminal to take it later, is ignored, unechoed; one
// taken, or left pending, does what Ctrl/C and Ctrl/Y do to the driver
// (drivenInterrupt). A Ctrl/T noted shows the status line (ctrlt.go), or
// goes to System.TerminalStatus where that is set.
func (sys *System) offerInterrupts() {
	if !sys.interruptNoted.Swap(false) {
		return
	}

	for _, name := range slices.Sorted(maps.Keys(sys.terminals)) {
		t := sys.terminals[name]

		if t.statusNoted.Swap(false) {
			if sys.TerminalStatus != nil {
				sys.TerminalStatus(t)
			} else {
				sys.showStatus(t)
			}
		}

		key := byte(t.noted.Swap(0))
		if key == 0 {
			continue
		}

		// A Ctrl/C a command in Go takes (SetCommandCtrlC) is its own:
		// the driver echoes Cancel and ends the read, and the command
		// sees it (TakeCancel).
		if t.takesCancel(key) {
			t.routed.Store(false)
			t.cancelled.Store(true)

			if t.drv != nil {
				sys.drivenInterrupt(t, key, false)
			}

			continue
		}

		// A key the terminal's route took (SetInterruptRoute) has been
		// offered by the machine: the driver's part is all that is left.
		// While the engine still holds the key, the image it is about to
		// stop has its line read left unarmed (drivenInterruptRouted).
		if t.routed.Swap(false) {
			if t.drv != nil {
				sys.drivenInterruptRouted(t, key)
			}

			continue
		}

		taken := false
		t.ignored, t.quiet = false, false

		if sys.TerminalAttention != nil {
			taken = sys.TerminalAttention(t, key)
		} else {
			taken = sys.AttentionAt(t, nil, key)
		}

		if t.ignored {
			t.ignored = false

			continue
		}

		if !taken {
			if t.drv != nil && t.Attached(sys) == nil {
				continue
			}

			t.pending.Store(uint32(key))
		}

		if t.drv != nil {
			sys.drivenInterrupt(t, key, t.quiet)
		}

		t.quiet = false
	}
}

// InterruptQuietly says the interrupt key being offered at t
// (System.TerminalAttention) is taken by a program's own handler, which
// writes what it wants: the driver echoes a new line, not Interrupt, as
// VMS V7.1's did for a Ctrl/C its debugger took during GO
// (testdata/mu151, case D02). The machine's, during the offer.
func (t *Terminal) InterruptQuietly() { t.quiet = true }

// InterruptedLine is what had been typed of the line that the last
// Ctrl/C or Ctrl/Y at t cut short, "" if no read was armed then, or t
// isn't driven. VMS's driver ends the read with what it holds, and a
// reader that takes the record gets it: DCL's READ set its symbol to the
// "ab" typed before a Ctrl/Y (testdata/tty211's Y01). Safe to call from
// any goroutine.
func (t *Terminal) InterruptedLine() string {
	if t.drv == nil {
		return ""
	}

	t.drv.mu.Lock()
	defer t.drv.mu.Unlock()

	return t.drv.cutLine
}

// IgnoreInterrupt says the interrupt key being offered at t
// (System.TerminalAttention) is ignored: neither echoed nor left
// pending, as DCL ignores Ctrl/Y after SET NOCONTROL=Y when no AST takes
// it. The machine's, during the offer.
func (t *Terminal) IgnoreInterrupt() { t.ignored = true }

// ConsoleTerminal is the console's Terminal, the one in sys's table under
// its console's device name (ConsoleDevice), or nil before process 1's
// is made.
func (sys *System) ConsoleTerminal() *Terminal { return sys.Terminal(sys.ConsoleDevice()) }

// Terminal is the Terminal of device (a name such as "TTA0", "_TTA0:", or
// "tta0:"), or nil if sys has none of that name.
func (sys *System) Terminal(device string) *Terminal {
	return sys.terminals[terminalName(device)]
}

// Attached is the process t is attached to: the one its owner job's
// holder names (Environment.Attached), whose DCL reads what is typed at
// t and which t's control keys go to. Nil if no job owns t, or its
// master is gone.
func (t *Terminal) Attached(sys *System) *Environment {
	if t.owner == nil {
		return nil
	}

	master, ok := sys.FindProcess(t.owner.MasterPID)
	if !ok || master.Process.Job != t.owner {
		return nil
	}

	return master.Attached()
}

// Terminal is the terminal env's process reads and writes, or nil if it
// has none.
func (env *Environment) Terminal() *Terminal { return env.terminal }

// BecomeJobController makes env, process 1, a multiuser system's job
// controller (docs/planning/PHASE-145 - the system loop.md, Decision 3):
// it takes name (JOB_CONTROL), gives up its terminal, which the
// operator's session takes, and its job becomes a detached one, so that
// JPI$_MODE is OTHER and SHOW USERS doesn't list it, as VMS's job
// controller is a detached process with no terminal (the Internals book,
// 23.1). It returns $SETPRN's status for the name, changing nothing when
// that fails.
func (env *Environment) BecomeJobController(name string) uint32 {
	if st := env.SetProcessName(name); st != ssNormal {
		return st
	}

	env.giveUpTerminal()

	if j := env.Process.Job; j != nil {
		j.controller = true
	}

	return ssNormal
}

// IsJobController reports whether env is a multiuser system's job
// controller (BecomeJobController): whether the system is a multiuser
// one.
func (env *Environment) IsJobController() bool {
	return env.Process.Job != nil && env.Process.Job.controller
}

// giveUpTerminal takes env's process off its terminal, for good
// (BecomeJobController). The Terminal leaves the
// System's table, its job no longer owns it, and the process's
// JPI$_TERMINAL is empty; its device record and its process-permanent
// names are left as they were. The console's session then makes a
// Terminal of its own on the device. It returns the Terminal given up,
// or nil if the process had none.
func (env *Environment) giveUpTerminal() *Terminal {
	t := env.terminal
	if t == nil {
		return nil
	}

	if t.owner == env.Process.Job {
		t.owner = nil
	}

	if sys := env.System; t.device != "" && sys.terminals[t.device] == t {
		delete(sys.terminals, t.device)
	}

	env.terminal = nil
	env.Process.Terminal = ""

	return t
}

// channelTerminal is the Terminal a $QIO on c, a channel to a terminal
// device, reaches: that device's, from the System's table. A process on a
// terminal in no table (one NewEnvironment or NewSubprocess made from
// streams of its own) has that terminal stand for the console's device,
// as every terminal was the console before terminals were objects. A
// terminal device with no Terminal has nobody at it, an idle unit: its
// idle Terminal stands for it (idleTerminal).
func (env *Environment) channelTerminal(c *channel) *Terminal {
	if c.Device == nil {
		return env.terminal
	}

	device := terminalName(c.Device.Name)

	if own := env.terminal; own != nil && own.device == "" && device == env.System.ConsoleDevice() {
		return own
	}

	if t := env.System.Terminal(device); t != nil {
		return t
	}

	return env.System.idleTerminal(device)
}

// idleInput is an idle unit's input: nothing is ever typed at it. It is
// never ready (a TerminalSource), so a read of it waits in the unit's
// queue until its time runs out or it is cancelled.
type idleInput struct{}

func (idleInput) Read([]byte) (int, error) { return 0, io.EOF }
func (idleInput) Ready() bool              { return false }

// idleTerminal is the Terminal of device, a terminal device with no line,
// nobody at it (an idle unit, such as a TTA unit no login has taken). As
// on VMS (testdata/mu151, case T01), a write to it completes, what was
// written going nowhere, and a read waits for keys that never come: a
// timed read ends with SS$_TIMEOUT. The Terminal is in no table, so no
// login, broadcast, or interrupt finds it; it is kept, with its queue of
// reads, until a Terminal is added for the device (retireIdleUnit).
func (sys *System) idleTerminal(device string) *Terminal {
	if t, ok := sys.idleUnits[device]; ok {
		return t
	}

	if sys.idleUnits == nil {
		sys.idleUnits = map[string]*Terminal{}
	}

	t := NewTerminal(device, idleInput{}, nil)
	sys.idleUnits[device] = t

	return t
}

// retireIdleUnit forgets device's idle Terminal, now that a Terminal with
// a line has been added for it: the reads still waiting at the idle unit
// end with SS$_ABORT (govax's choice, unconfirmed: on VMS a read made
// before anyone was at the line would read what is then typed).
func (sys *System) retireIdleUnit(device string) {
	t, ok := sys.idleUnits[device]
	if !ok {
		return
	}

	delete(sys.idleUnits, device)

	for len(t.queue) > 0 {
		r := t.queue[0]
		sys.removeRead(t, 0)

		if r.req != nil && !r.req.done {
			r.env.completeIO(r.req, ioStatus{status: ssAbort})
		}
	}
}

// ownTerminalDevice is the device name of env's own terminal, without an
// underscore or colon: its Terminal's. A process on a terminal in no
// table stands for the console's device, as channelTerminal has it, and
// so, until interactive logins give each process a terminal of its own
// or none, does a process with no Terminal (whose terminal writes still
// go nowhere).
func (env *Environment) ownTerminalDevice() string {
	if t := env.terminal; t != nil && t.device != "" {
		return t.device
	}

	if env.noTerminal {
		return ""
	}

	return env.System.ConsoleDevice()
}

// TerminalDevice is rms.TerminalFinder's one method: whether device (a
// physical name, without its underscore and colon) is a terminal, a
// device of class DC$_TERM, and whether it is env's own, the terminal RMS
// opens as the process's console stream. Its own terminal is a terminal
// though the device table doesn't list it yet: STARTUP.COM defines the
// console's device after process 1 is made.
func (env *Environment) TerminalDevice(device string) (terminal, own bool) {
	device = terminalName(device)
	if device == "" {
		return false, false
	}

	if device == env.ownTerminalDevice() {
		return true, true
	}

	if env.Devices == nil {
		return false, false
	}

	d, found := env.Devices.Find(device)

	return found && d.DevClass == iodev.DeviceClassTT, false
}

// streamTerminal is the Terminal NewEnvironment and NewSubprocess give a
// process made with the streams in and out: one of its own, in no
// System's table, or none if both streams are nil.
func streamTerminal(in io.Reader, out io.Writer) *Terminal {
	if in == nil && out == nil {
		return nil
	}

	return NewTerminal("", in, out)
}

// consoleIn is the input stream of env's terminal, or nil if it has none.
func (env *Environment) consoleIn() io.Reader {
	if env.terminal == nil {
		return nil
	}

	return env.terminal.in
}

// consoleOut is the output stream of env's terminal, or nil if it has
// none.
func (env *Environment) consoleOut() io.Writer {
	if env.terminal == nil {
		return nil
	}

	return env.terminal.out
}
