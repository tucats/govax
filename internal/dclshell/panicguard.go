package dclshell

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// A command that fails in Go, in a multiuser system (docs/SECURITY.md,
// finding S1-7).
//
// govax's DCL commands and utilities are Go. A bug in one, met by input
// that a user can write (an object file LINK reads, a save set BACKUP
// reads, an image ANALYZE reads), can be a Go panic, and a panic that
// nothing recovers ends the govax process: in a multiuser system, every
// user's session at once. The system services and the run-time library
// already recover their own (corevms's callHandler); the compilers
// recover theirs. A command at DCL's level 0, with all it runs (a
// procedure's commands, the work an offloaded command does elsewhere,
// which comes back here), and each command of a login procedure or a
// batch job, is recovered here: the command is ended with
// %GOVAX-F-CMDPANIC, which names its verb; the operator is told which
// process, the failure, and where in govax it was; and the session goes
// on at its prompt. A process being deleted unwinds through here with
// errCLIAborted, which goes on.
//
// What the failing command had changed is left as it was, as an
// interrupted command leaves it. Single-user govax recovers nothing,
// so that a developer sees the panic's whole stack.

// maxPanicText is the longest panic value the operator is told.
const maxPanicText = 200

// panicFrames is how many of govax's own frames the operator is told.
const panicFrames = 4

// dispatchGuarded is DispatchConsole for a command line at level 0, a
// login procedure's, or a batch job's, recovering a panic in a
// multiuser system (see above).
func (cli *subprocessCLI) dispatchGuarded(line string) (err error) {
	if cli.env == nil || !cli.env.Multiuser() {
		return cli.c.DispatchConsole(line)
	}

	defer func() {
		r := recover()
		if r == nil {
			return
		}

		if e, ok := r.(error); ok && errors.Is(e, errCLIAborted) {
			panic(r)
		}

		err = cli.commandPanicked(line, r, panicStack())
	}()

	return cli.c.DispatchConsole(line)
}

// commandPanicked is the error that ends a command whose code panicked
// with r, at where (govax's frames, innermost first), after telling the
// operator. The command line itself isn't told, since it may hold a
// password; its verb is.
func (cli *subprocessCLI) commandPanicked(line string, r any, where []string) error {
	verb := commandVerb(line)
	failure := vmserrors.New(vmserrors.GOVAX_CMDPANIC, verb)

	lines := []string{
		"%" + failure.Error(),
		fmt.Sprintf("-GOVAX-I-REASON, process %08X, user %s: %s",
			cli.env.Process.PID, strings.TrimSpace(cli.env.Process.Username), safeText(fmt.Sprint(r), maxPanicText)),
	}

	for _, frame := range where {
		lines = append(lines, "-GOVAX-I-REASON, at "+frame)
	}

	cli.env.System.PostOperatorReport(lines, func(lines []string) {
		fmt.Fprintln(os.Stderr, strings.Join(lines, "\n"))
	})

	// The panic unwound past statusOf, which sets $STATUS from what a
	// command did: the command's status is the failure's, and what the
	// command had said of its own is dropped.
	cli.c.commandStatus = commandStatus{}
	cli.c.setStatus(ConditionValue(failure), failure)

	return failure
}

// commandVerb is the first word of line, in capitals, made safe to
// show: what a refusal names.
func commandVerb(line string) string {
	fields := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' || r == '/' })
	if len(fields) == 0 {
		return "?"
	}

	return safeText(strings.ToUpper(fields[0]), 32)
}

// safeText is text with each character that isn't printable ASCII as
// "?", cut to n bytes with "..." added: a panic's value can hold what a
// user typed or a file held, and it goes to the operator's terminal.
func safeText(text string, n int) string {
	text = strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return '?'
		}

		return r
	}, text)

	if len(text) > n {
		text = text[:n] + "..."
	}

	return text
}

// panicStack is the innermost of govax's own frames on the stack of a
// panic being recovered (the deferred function's caller is the panic's
// own goroutine, its frames still there), as "function (file:line)",
// the runtime's frames and this file's left out.
func panicStack() []string {
	pcs := make([]uintptr, 64)
	n := runtime.Callers(3, pcs)
	frames := runtime.CallersFrames(pcs[:n])

	var where []string

	for {
		frame, more := frames.Next()

		if strings.Contains(frame.Function, "tucats/govax/") && !strings.HasSuffix(frame.File, "panicguard.go") {
			name := frame.Function[strings.LastIndex(frame.Function, "/")+1:]
			where = append(where, fmt.Sprintf("%s (%s:%d)", name, shortFile(frame.File), frame.Line))

			if len(where) == panicFrames {
				break
			}
		}

		if !more {
			break
		}
	}

	return where
}

// shortFile is a source file's path from its package's directory on.
func shortFile(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) > 2 {
		return strings.Join(parts[len(parts)-2:], "/")
	}

	return path
}
