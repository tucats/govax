// Command ttdriven puts the host's terminal on a driven Terminal, govax its
// terminal driver, so that its line editing and output queue can be tried
// by hand at a real terminal emulator (docs/planning/PHASE-143 - terminal
// line editing.md, "Hands-on checks by the author"). It is a test hook,
// not part of govax: until the multiuser console (Phase 145) makes a
// driven terminal of every user's line, nothing else in govax is driven.
//
//	go run ./tools/ttdriven
//
// The host's terminal is put in raw mode: every key goes to govax's
// driver (corevms's driven.go), which echoes and edits as VMS's does, and
// everything written goes through its output queue (outq.go), which turns
// newlines into CR LF and wraps at the width. A "$ " prompt reads a line,
// with the last 20 lines read to recall (Up, Ctrl/B), and shows the line
// it got between angle brackets. The commands:
//
//	TYPE [n]         n lines (default 2,000), paced by the output queue:
//	                 Ctrl/S holds them, Ctrl/Q goes on, Ctrl/O throws
//	                 them away
//	WIDE             a line of 200 characters, to see it wrap
//	TAB              a line with tabs
//	SET [NO]name     a characteristic, by SET TERMINAL's qualifier name
//	                 (INSERT, LINE_EDITING, ECHO, WRAP, TAB, LOWERCASE,
//	                 TTSYNC, TYPE_AHEAD, PASTHRU, ...); SET WIDTH=n,
//	                 SET PAGE=n
//	SHOW             the characteristics
//	WAIT n           sleep n seconds, to type ahead
//	EXIT             leave (as does Ctrl/Z on an empty line)
//
// Ctrl/C and Ctrl/Y are noted by the driver, but nothing here takes them.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmsdef"
)

// device is the driven terminal's device name.
const device = "TTA0"

// recallSize is how many lines the prompt recalls, as DCL's buffer on a
// VAX.
const recallSize = 20

func main() {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		fmt.Fprintln(os.Stderr, "ttdriven: standard input is not a terminal")
		os.Exit(2)
	}

	saved, err := term.MakeRaw(fd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ttdriven:", err)
		os.Exit(2)
	}

	code := run(fd)

	_ = term.Restore(fd, saved)

	os.Exit(code)
}

// run makes the System, its driven terminal, and a process on it, and
// reads commands until EXIT or Ctrl/Z.
func run(fd int) int {
	devices := iodev.NewDeviceTable()

	logicals := lnm.NewDatabase(corevms.NominalUIC)
	if err := logicals.DefineProcessNames("_" + device + ":"); err != nil {
		fmt.Fprintf(os.Stderr, "ttdriven: %v\r\n", err)

		return 1
	}

	sys := corevms.NewSystem(registers.New(), vm.NewMemory(1<<20), devices, rms.NewMountTable())
	line := &hostLine{fd: fd}
	t := corevms.NewTerminalOn(device, line)
	sys.AddTerminal(t)

	env, err := corevms.NewEnvironmentOn(sys, logicals, t)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ttdriven: %v\r\n", err)

		return 1
	}

	say := func(format string, args ...any) { env.WriteOutput(fmt.Sprintf(format, args...)) }

	say("govax's terminal driver at your terminal. HELP for the commands.\n")

	var recall []string

	for {
		text, ok, err := env.ReadCommandLineWith("$ ", 255, corevms.TerminalReadOptions{Recall: recall})
		if err != nil || !ok {
			return 0
		}

		say("<%s>\n", text)

		if strings.TrimSpace(text) != "" {
			recall = append(recall, text)
			if len(recall) > recallSize {
				recall = recall[1:]
			}
		}

		if !command(env, t, say, strings.Fields(strings.ToUpper(text))) {
			return 0
		}
	}
}

// command does one command; false is EXIT.
func command(env *corevms.Environment, t *corevms.Terminal, say func(string, ...any), words []string) bool {
	if len(words) == 0 {
		return true
	}

	arg := func(def int) int {
		if len(words) > 1 {
			if n, err := strconv.Atoi(words[1]); err == nil {
				return n
			}
		}

		return def
	}

	switch words[0] {
	case "EXIT":
		return false
	case "HELP":
		say("TYPE [n], WIDE, TAB, SET [NO]name, SET WIDTH=n, SET PAGE=n, SHOW, WAIT n, EXIT\n")
	case "TYPE":
		n := arg(2000)
		for i := 1; i <= n; i++ {
			// Pace the lines as the driver holds the output: a writer
			// in the machine waits in the scheduler instead.
			for t.OutputHeld() {
				time.Sleep(time.Millisecond)
			}

			say("Line %5d of %d: the quick brown fox jumps over the lazy dog.\n", i, n)
		}
	case "WIDE":
		say("%s\n", strings.Repeat("0123456789", 20))
	case "TAB":
		say("a\tbb\tccc\tdddd\tend\n")
	case "WAIT":
		time.Sleep(time.Duration(arg(5)) * time.Second)
	case "SHOW":
		show(env, say)
	case "SET":
		if len(words) < 2 {
			say("SET what?\n")
		} else {
			set(env, say, words[1])
		}
	default:
		say("Not a command: %s (HELP lists them)\n", words[0])
	}

	return true
}

// show writes the terminal's characteristics.
func show(env *corevms.Environment, say func(string, ...any)) {
	s, st := env.TerminalSettings(device)
	if st != 0 {
		say("no characteristics: %#x\n", st)

		return
	}

	var on []string

	for _, sw := range dclcmd.TerminalSwitches {
		bits := s.Characteristics
		if strings.HasPrefix(sw.Bit, "TT2$") {
			bits = s.Extended
		}

		if (bits&vmsdef.Symbols[sw.Bit] != 0) != sw.Inverted {
			on = append(on, sw.Qualifier)
		}
	}

	say("Width %d, page %d\n%s\n", s.Width, s.Page, strings.Join(on, " "))
}

// set changes one characteristic, as SET TERMINAL's qualifier name (with
// NO to clear it), or WIDTH=n or PAGE=n.
func set(env *corevms.Environment, say func(string, ...any), name string) {
	s, st := env.TerminalSettings(device)
	if st != 0 {
		say("no characteristics: %#x\n", st)

		return
	}

	if key, value, found := strings.Cut(name, "="); found {
		n, err := strconv.Atoi(value)

		switch {
		case err != nil:
			say("not a number: %s\n", value)

			return
		case key == "WIDTH":
			s.Width = uint16(n)
		case key == "PAGE":
			s.Page = uint8(n)
		default:
			say("SET %s=n: WIDTH or PAGE\n", key)

			return
		}
	} else {
		on := true

		qualifier := name
		if rest, ok := strings.CutPrefix(name, "NO"); ok && !known(name) {
			on, qualifier = false, rest
		}

		sw, ok := lookup(qualifier)
		if !ok {
			say("not a characteristic: %s\n", qualifier)

			return
		}

		bits := &s.Characteristics
		if strings.HasPrefix(sw.Bit, "TT2$") {
			bits = &s.Extended
		}

		if on != sw.Inverted {
			*bits |= vmsdef.Symbols[sw.Bit]
		} else {
			*bits &^= vmsdef.Symbols[sw.Bit]
		}
	}

	if st := env.SetTerminalSettings(s, false); st != 0 {
		say("not set: %#x\n", st)
	}
}

// known reports whether name is a qualifier as it stands.
func known(name string) bool {
	_, ok := lookup(name)

	return ok
}

// lookup is the switch for SET TERMINAL's qualifier name.
func lookup(name string) (dclcmd.TerminalSwitch, bool) {
	for _, sw := range dclcmd.TerminalSwitches {
		if sw.Qualifier == name {
			return sw, true
		}
	}

	return dclcmd.TerminalSwitch{}, false
}

// hostLine is the host's terminal, in raw mode, as a line that pushes its
// keys (corevms.KeyLine): a goroutine reads standard input and hands each
// run of keys to the Terminal.
type hostLine struct {
	fd int

	mu   sync.Mutex
	hung bool
}

func (l *hostLine) Read([]byte) (int, error) { select {} }

func (l *hostLine) Write(p []byte) (int, error) { return os.Stdout.Write(p) }

func (l *hostLine) Size() (columns, rows int) {
	columns, rows, err := term.GetSize(l.fd)
	if err != nil {
		return 0, 0
	}

	return columns, rows
}

func (l *hostLine) Type() string { return os.Getenv("TERM") }

func (l *hostLine) HangUp() {
	l.mu.Lock()
	l.hung = true
	l.mu.Unlock()
}

func (l *hostLine) SetWakeUp(func()) {}

// SetKeys starts the goroutine that reads the keys.
func (l *hostLine) SetKeys(keys func([]byte), hangUp func()) {
	go func() {
		buf := make([]byte, 256)

		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				keys(buf[:n])
			}

			if err != nil {
				hangUp()

				return
			}
		}
	}()
}
