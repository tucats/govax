//go:build !(darwin || linux || windows)

package main

import (
	"os"
	"sync"

	"golang.org/x/term"
)

// vmsTerminalMode leaves the terminal alone where govax doesn't know how
// to set its control characters: CTRL/C still interrupts a program, but
// CTRL/Y and CTRL/Z keep the host's meanings while one runs.
func vmsTerminalMode(int) (restore func(), hostMode func() (back func()), ok bool) {
	return func() {}, func() (back func()) { return func() {} }, false
}

// terminalInput is never made where the terminal isn't in vmsTerminalMode
// (main.go uses os.Stdin), so a host program started by a command competes
// with the pump for the console: an editor there must have a window of its
// own.
type terminalInput struct{}

func newTerminalInput(int) *terminalInput { return &terminalInput{} }

func (*terminalInput) Read(p []byte) (int, error) { return os.Stdin.Read(p) }

func (*terminalInput) pause() {}

func (*terminalInput) resume() {}

// terminalEcho is nil where govax doesn't know how to change the
// terminal's echo: SET TERMINAL/NOECHO then changes only the
// characteristic programs see.
func terminalEcho(int) func(on bool) (restore func()) { return nil }

// rawTerminal is the command line's raw mode on the terminal at fd, by
// golang.org/x/term: makeRaw switches it, keeping what it was, and
// restore puts that back. (On Windows this changes the console's mode
// under the pump's read: docs/planning/PHASE-118 - Windows terminal.md,
// A.3; Windows has terminal_windows.go instead.)
func rawTerminal(fd int) (makeRaw, restore func() error) {
	var (
		mu    sync.Mutex
		saved *term.State
	)

	makeRaw = func() error {
		mu.Lock()
		defer mu.Unlock()

		st, err := term.MakeRaw(fd)
		if err != nil {
			return err
		}

		saved = st

		return nil
	}

	restore = func() error {
		mu.Lock()
		defer mu.Unlock()

		if saved == nil {
			return nil
		}

		err := term.Restore(fd, saved)
		if err == nil {
			saved = nil
		}

		return err
	}

	return makeRaw, restore
}

// cookedVMSMode is vmsTerminalMode, which here leaves the terminal alone.
func cookedVMSMode(fd int) (restore func(), hostMode func() (back func()), ok bool) {
	return vmsTerminalMode(fd)
}

// noOutputProcessing is nothing to do here: golang.org/x/term's raw mode
// (rawTerminal) has turned output processing off already.
func noOutputProcessing(int) {}

// foregroundTerminal is always true here: govax can't tell, and a host
// without job control has no background to be stopped in.
func foregroundTerminal(int) bool { return true }
