package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/cpu"
)

// The console's input when it isn't a driven terminal (drivenconsole.go):
// a pipe or a file, or a one-shot command at a terminal whose output goes
// elsewhere. Its lines are read as they stand (console.RunLines), and the
// control keys have the meanings VMS gives them:
//
//   - CTRL/C interrupts what is running and returns to the command line
//     that started it. (A program that enabled a CTRL/C AST gets the AST
//     instead; internal/cpu/attention.go.)
//   - CTRL/Y interrupts what is running, as at a VMS terminal: DCL takes
//     it (internal/dclshell/dclcontroly.go). It doesn't end govax: a
//     second CTRL/Y, typed before the first has been taken (govax is
//     stuck in its own code), exits at once. (A program that enabled a
//     CTRL/Y AST gets the AST instead.)
//   - CTRL/Z is end of file. On an empty line, the read that's waiting
//     gets the end of file, and *Exit* is echoed. After some text, it ends
//     the line, as RETURN does, and the end of file is the next read's.
//
// Both CTRL/C and CTRL/Y echo *Interrupt*.
//
// At a terminal the keys come in its ordinary mode, which vmsTerminalMode
// (terminal_unix.go) has set up so that the terminal driver turns CTRL/C
// into SIGINT, CTRL/Y into SIGQUIT (installKeySignals catches both), and
// CTRL/Z into an end of file on the read. From a pipe, a CTRL/C byte is
// the key.
const (
	charCtrlC = 0x03
	charCtrlY = 0x19
	charCtrlZ = 0x1A
)

// What VMS's terminal driver echoes for the keys.
const (
	echoInterrupt = "*Interrupt*"
	echoExit      = "*Exit*"
)

// errReadInterrupted is what a read of the console's input gets when
// CTRL/C or CTRL/Y ends it before a line is typed. The readers in
// internal/rms and internal/corevms take it as the end of the input; the
// program is stopped before its next instruction anyway (unless its AST
// took the key). console.RunLines drops the line it was reading.
var errReadInterrupted = console.ErrReadInterrupted

// attentionStdin is the terminal as govax's readers see it. A single
// goroutine (pump) reads the real terminal for the life of the process
// and hands the bytes on through a channel, handling the control keys on
// the way, so that a key is noticed even while nothing reads: while a
// program computes, Engine.Step's loop never reads the terminal. Every
// reader, the console's reading loop and a program's terminal reads
// (Console.In: RMS's $GET, the terminal driver's $QIO, DCL's INQUIRE),
// reads this, so there is only ever one real reader of the input.
//
// getEngine is a func, not a *cpu.Engine, because Console.Engine is
// replaced wholesale by INIT/ZERO/VMINIT (see internal/console/init.go/
// vminit.go): a snapshot taken at construction would go stale.
type attentionStdin struct {
	bytes     chan byte
	done      chan struct{}
	closeOnce sync.Once

	out       io.Writer
	echoMu    sync.Mutex // one echo at a time (the pump's, a signal's)
	getEngine func() *cpu.Engine

	// vmsMode says the terminal is in vmsTerminalMode, so that an empty
	// read is CTRL/Z, not the end of the input.
	vmsMode bool

	// forceExit is called for a second CTRL/Y while the first is still
	// waiting to be taken: govax is stuck in its own code.
	forceExit func()

	// controlY reports whether CTRL/Y is enabled: SET NOCONTROL=Y turns
	// it off (Console.ControlYEnabled). nil means always.
	controlY func() bool

	// terminating is true once SIGTERM or SIGHUP has asked govax to end
	// (terminate): it ends without asking, whatever DCL does with the
	// Ctrl/Y that stops the command running.
	terminating atomic.Bool

	// lent is true while a host program has the terminal (lendTerminal):
	// the signals its keys make are for that program.
	lent atomic.Bool

	// pumpEnded is set when the pump has stopped: the input has ended.
	pumpEnded atomic.Bool

	// wake is what the pump calls when it has delivered a key, or the
	// input has ended (setWakeUp), nil for nothing.
	wake atomic.Pointer[func()]

	// interrupt is closed to end a program's read that is waiting for
	// input (interruptRead), and replaced by a fresh one.
	mu        sync.Mutex
	interrupt chan struct{}
}

// newAttentionStdin starts the pump on r, the real terminal, and returns
// the reader. out is where the keys' echoes go; vmsMode is whether
// vmsTerminalMode set the terminal up.
func newAttentionStdin(r io.Reader, out io.Writer, vmsMode bool, getEngine func() *cpu.Engine, forceExit func()) *attentionStdin {
	s := &attentionStdin{
		// Buffered generously so that keys typed ahead, with nobody
		// reading yet, never hold up the pump: it must stay free to
		// notice a CTRL/C typed after them.
		bytes:     make(chan byte, 4096),
		done:      make(chan struct{}),
		out:       out,
		getEngine: getEngine,
		vmsMode:   vmsMode,
		forceExit: forceExit,
		interrupt: make(chan struct{}),
	}

	go s.pump(r)

	return s
}

// pump reads the terminal until its input ends.
//
// In the terminal's ordinary mode, each read returns a whole line, ending
// in a newline, except when CTRL/Z, the end-of-file character, ended it: then
// the line has no newline, and a CTRL/Z typed on an empty line returns
// nothing at all. pump turns each of those into VMS's CTRL/Z for the
// readers: the line's text and a CTRL/Z that ends it, then a CTRL/Z that
// is the next read's end of file; or just that one, echoing *Exit*.
func (s *attentionStdin) pump(r io.Reader) {
	defer func() {
		close(s.bytes)
		s.pumpEnded.Store(true)
		s.wakeUp()
	}()

	buf := make([]byte, 4096)

	var lastEmpty time.Time

	for {
		n, err := r.Read(buf)

		for _, b := range buf[:n] {
			if !s.key(b) {
				return
			}
		}

		// A read that ends with a key the pump took (CTRL/C) wasn't ended
		// by CTRL/Z.
		if n > 0 && s.vmsMode && buf[n-1] != '\n' && n < len(buf) && buf[n-1] != charCtrlC {
			s.echo("")

			// One CTRL/Z ends the line; the other is the next read's.
			for range 2 {
				if !s.send(charCtrlZ) {
					return
				}
			}
		}

		if err == nil {
			continue
		}

		if !s.vmsMode || !errors.Is(err, io.EOF) {
			return
		}

		// A terminal that has gone away (the window closed) returns
		// nothing at once, again and again; nobody types CTRL/Z that fast.
		if time.Since(lastEmpty) < 10*time.Millisecond {
			return
		}

		lastEmpty = time.Now()

		s.echo(echoExit)

		if !s.send(charCtrlZ) {
			return
		}
	}
}

// key handles one byte typed, and reports whether the pump goes on. A
// CTRL/C byte (from a pipe; a terminal makes it SIGINT) is the key.
func (s *attentionStdin) key(b byte) bool {
	if b == charCtrlC {
		s.ctrlC()

		return true
	}

	return s.send(b)
}

// send hands b to the readers, and reports false if the reader is closed.
func (s *attentionStdin) send(b byte) bool {
	select {
	case s.bytes <- b:
		s.wakeUp()

		return true
	case <-s.done:
		return false
	}
}

// setWakeUp gives the pump the function it calls when it has delivered a
// key or the input has ended (corevms.Line's SetWakeUp, hostLine): the
// System's wake-up, so that a machine waiting idle for a key looks at
// once. Nil for none.
func (s *attentionStdin) setWakeUp(wake func()) {
	if wake == nil {
		s.wake.Store(nil)

		return
	}

	s.wake.Store(&wake)
}

// wakeUp calls the wake-up setWakeUp gave, if any.
func (s *attentionStdin) wakeUp() {
	if wake := s.wake.Load(); wake != nil {
		(*wake)()
	}
}

// echo writes text, and a new line, to the terminal.
func (s *attentionStdin) echo(text string) {
	if s.out != nil {
		s.echoMu.Lock()
		fmt.Fprint(s.out, text+"\r\n")
		s.echoMu.Unlock()
	}
}

// ctrlC is CTRL/C: the program running, if any, is asked to stop, and a
// read waiting for a line ends. The engine holds the key
// (Engine.HoldAttentionKey): a key that comes after its command has
// begun and before the command's program has is the command's, and
// stops the program as it begins. A key left from the last command has
// been forgotten before this one (forgetKeys), so the key can't reach
// past its command.
func (s *attentionStdin) ctrlC() {
	s.echo(echoInterrupt)

	if e := s.getEngine(); e != nil {
		e.HoldAttentionKey(cpu.AttentionCtrlC)
	}

	// A machine waiting idle on the host's clock looks at once.
	s.wakeUp()
	s.interruptRead()
}

// ctrlY is CTRL/Y: the engine is told (Engine.AttentionKey), and the DCL running takes it at the next
// instruction boundary (internal/dclshell/dclcontroly.go), and a read
// waiting for a line ends. A second CTRL/Y while the first is still
// waiting to be taken means govax is stuck in its own code: it exits at
// once. After SET NOCONTROL=Y the key is echoed and does nothing else, as
// the DCL Dictionary describes (SET CONTROL).
func (s *attentionStdin) ctrlY(echo bool) {
	if !s.controlYEnabled() {
		if echo {
			s.echo(echoInterrupt)
		}

		return
	}

	e := s.getEngine()

	if e != nil && e.PendingAttention() == cpu.AttentionCtrlY {
		s.forceExit()

		return
	}

	if echo {
		s.echo(echoInterrupt)
	}

	if e != nil {
		e.AttentionKey(cpu.AttentionCtrlY)
	}

	s.wakeUp()
	s.interruptRead()
}

// terminate is SIGTERM or SIGHUP in single-user govax
// (catchShutdownSignals): govax is to end as EXIT ends it, without
// asking. The program running, if any, is stopped as by a CTRL/Y (SET
// NOCONTROL=Y doesn't stop this one), a read waiting for a line ends, and
// the input ends for every reader; the reading loop then ends
// (abortRequested), and the batch jobs are ended as when there is no
// terminal to ask at.
func (s *attentionStdin) terminate() {
	s.terminating.Store(true)

	if e := s.getEngine(); e != nil {
		e.AttentionKey(cpu.AttentionCtrlY)
	}

	s.wakeUp()
	s.interruptRead()
	_ = s.Close()
}

// controlYEnabled reports whether CTRL/Y is enabled (SET CONTROL=Y).
func (s *attentionStdin) controlYEnabled() bool {
	return s.controlY == nil || s.controlY()
}

// interruptRead ends the program's read that is waiting for a line, if
// there is one.
func (s *attentionStdin) interruptRead() {
	s.mu.Lock()
	close(s.interrupt)
	s.interrupt = make(chan struct{})
	s.mu.Unlock()
}

// abortRequested reports whether a signal (terminate) has asked govax to
// end. The command loop asks after each command, on the goroutine that
// runs the engine. (CTRL/Y doesn't end govax: DCL takes it.)
func (s *attentionStdin) abortRequested() bool {
	return s.terminating.Load()
}

// forgetKeys forgets a CTRL/C or CTRL/Y that interrupted the last
// command, before the next starts: a command that ran no machine (WAIT
// with nothing else to run) left it pending, and the next run would have
// stopped at once, or the next WAIT ended at once.
func (s *attentionStdin) forgetKeys() {
	if e := s.getEngine(); e != nil {
		e.ForgetAttention()
	}
}

// Read is the reading loop's and the programs' read of the input
// (Console.In), delivering one byte per call regardless of len(p). A read
// waiting for input ends with errReadInterrupted when CTRL/C or CTRL/Y is
// typed.
func (s *attentionStdin) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	s.mu.Lock()
	interrupt := s.interrupt
	s.mu.Unlock()

	select {
	case b, ok := <-s.bytes:
		if !ok {
			return 0, io.EOF
		}

		p[0] = b

		return 1, nil

	case <-interrupt:
		return 0, errReadInterrupted

	case <-s.done:
		return 0, io.EOF
	}
}

// Ready reports whether a program's Read would return at once: a key is
// waiting, or the input has ended. It makes the terminal a
// corevms.TerminalSource, so a process reading it waits in the
// scheduler, not in Read, until its line has been typed.
func (s *attentionStdin) Ready() bool {
	if s.pumpEnded.Load() {
		return true
	}

	if len(s.bytes) > 0 {
		return true
	}

	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// Close ends the readers' reads: a read waiting, or any later one, returns
// io.EOF, and the pump stops when it next has a byte to deliver. run calls
// it as govax ends. The real input is left open: the pump's own read of
// it returns only with input, or at exit.
func (s *attentionStdin) Close() error {
	s.closeOnce.Do(func() { close(s.done) })

	return nil
}

// installKeySignals catches the signals the terminal driver makes of
// CTRL/C (SIGINT) and CTRL/Y (SIGQUIT) in its ordinary mode (see
// vmsTerminalMode), while a program runs or reads. Uncaught, either would
// end govax at once (SIGQUIT with a dump of every goroutine). The
// returned func stops catching them.
func installKeySignals(s *attentionStdin) func() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGQUIT)

	go func() {
		for sig := range ch {
			if s.lent.Load() {
				continue
			}

			if sig == syscall.SIGQUIT {
				s.ctrlY(true)
			} else {
				s.ctrlC()
			}
		}
	}()

	return func() { signal.Stop(ch) }
}

// lendTerminal is Console.LendTerminal: it runs a host program at the
// terminal and takes the terminal back. For as long as the program runs,
// the pump reads nothing (keys), the terminal is as the host's programs
// expect it (hostMode), and the signals the program's keys make aren't
// taken for CTRL/C or CTRL/Y (lent). A standard file the caller has set
// already (SPAWN/HOST's /INPUT and /OUTPUT) stays as it is.
//
// With no terminal (keys is nil: the input is a pipe), the program has no
// input, leaving the input to the commands it was meant for.
func lendTerminal(s *attentionStdin, keys *terminalInput, hostMode func() (back func())) func(*exec.Cmd) error {
	return func(cmd *exec.Cmd) error {
		if cmd.Stdout == nil {
			cmd.Stdout = os.Stdout
		}

		if cmd.Stderr == nil {
			cmd.Stderr = os.Stderr
		}

		if keys == nil {
			return cmd.Run()
		}

		if cmd.Stdin == nil {
			cmd.Stdin = os.Stdin
		}

		keys.pause()
		defer keys.resume()

		back := hostMode()
		defer back()

		s.lent.Store(true)
		defer s.lent.Store(false)

		return cmd.Run()
	}
}

// byteReader is the input a caller of run gives it in place of the
// terminal (a test's script), shared by the reading loop and the
// programs' reads (Console.In) as attentionStdin is: each Read delivers
// one byte, so that a reader with a buffer of its own can't take more of
// the script than the line it reads, leaving the lines after it for a
// procedure's INQUIRE or READ SYS$COMMAND.
type byteReader struct {
	mu sync.Mutex
	r  io.Reader
}

func (b *byteReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	return b.r.Read(p[:1])
}

// Close closes the underlying reader, if it can be closed.
func (b *byteReader) Close() error {
	if c, ok := b.r.(io.Closer); ok {
		return c.Close()
	}

	return nil
}
