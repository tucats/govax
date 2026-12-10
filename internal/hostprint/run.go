package hostprint

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Result is how a print command ended.
type Result struct {
	// Started is false when the shell couldn't be started at all.
	Started bool

	// Status is the command's exit status: 0 when it succeeded. A command
	// ended by a signal has 128 plus the signal's number, as a POSIX
	// shell reports it; one that couldn't start, 127, as a shell reports
	// a command it can't find.
	Status int

	// Canceled is true when the command was ended because its context
	// was (the job was ended while it printed).
	Canceled bool

	// ErrorLine is the first line of what the command wrote to its
	// standard error, or, when it wrote nothing there and failed, the
	// first of its standard output, for the operator's message; "" if
	// it wrote neither. When the shell couldn't start, it says so.
	ErrorLine string

	// Removed is true when the host file was deleted after the command
	// succeeded (Print).
	Removed bool
}

// Succeeded reports whether the command ran and exited with status 0.
func (r Result) Succeeded() bool { return r.Started && !r.Canceled && r.Status == 0 }

// A Runner runs a print command: command, as the shell takes it (CommandFor
// made it), in the directory dir, until it ends or ctx is canceled.
// ShellRunner runs it on the host; a test uses a Recorder.
type Runner interface {
	Run(ctx context.Context, goos, dir, command string) Result
}

// Print runs the printer's command for the host file at path with r, and
// deletes the file if the command succeeds. A file whose command failed
// stays in the queue directory.
func (p Printer) Print(ctx context.Context, r Runner, path string) Result {
	res := r.Run(ctx, p.GOOS, p.Directory, p.CommandFor(path))
	if res.Succeeded() {
		res.Removed = os.Remove(path) == nil
	}

	return res
}

// ShellRunner runs print commands on the host, through its shell.
type ShellRunner struct{}

// outputLimit is how much of a command's output is kept: enough for its
// first lines, so a command that writes without end can't fill govax's
// memory.
const outputLimit = 4096

// waitDelay is how long, after the command's shell has ended (or been
// killed), govax waits for whatever the shell started to let go of its
// output, before giving up on reading it.
const waitDelay = 2 * time.Second

// Run runs command with the shell of goos, in dir, with an empty standard
// input. Canceling ctx kills the command and what it started (on macOS and
// Linux, its whole process group).
func (ShellRunner) Run(ctx context.Context, goos, dir, command string) Result {
	argv := shell(goos, command)

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdin = nil // the null device

	var stdout, stderr limitedBuffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = waitDelay
	ownProcessGroup(cmd)

	if err := cmd.Start(); err != nil {
		return Result{Status: 127, ErrorLine: "the host shell " + argv[0] + " could not be started"}
	}

	err := cmd.Wait()

	res := Result{Started: true, Canceled: ctx.Err() != nil}

	var exit *exec.ExitError

	switch {
	case err == nil:
	case errors.As(err, &exit):
		res.Status = exitStatus(exit.ProcessState)
	default:
		// The command ended, but its output couldn't be read to its end
		// (something it started kept it open past waitDelay): a failure
		// with no status of its own.
		res.Status = exitStatus(cmd.ProcessState)
		if res.Status == 0 {
			res.Status = 1
		}
	}

	if !res.Succeeded() {
		res.ErrorLine = firstLine(stderr.String())
		if res.ErrorLine == "" {
			res.ErrorLine = firstLine(stdout.String())
		}
	}

	return res
}

// firstLine is the first line of text that isn't blank, without its
// line ending and surrounding white space.
func firstLine(text string) string {
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}

	return ""
}

// limitedBuffer keeps the first outputLimit bytes written to it, and
// takes the rest without keeping it, so the command never blocks on its
// output. It is safe for the two goroutines exec uses to copy the
// command's output.
type limitedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if room := outputLimit - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(room, len(p))])
	}

	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// Recorder is a Runner for tests: it records each command it is given and
// runs none, so no test reaches a host printer. Each command ends as
// Results says, in order, and after them with status 0.
type Recorder struct {
	mu sync.Mutex

	// Results are the results of the commands to come, in order.
	Results []Result

	// Runs are the commands run so far.
	Runs []Run
}

// Run is one command a Recorder was given.
type Run struct {
	GOOS, Dir, Command string
}

// Run records the command and ends it as the next of Results says.
func (r *Recorder) Run(_ context.Context, goos, dir, command string) Result {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.Runs = append(r.Runs, Run{GOOS: goos, Dir: dir, Command: command})

	if len(r.Results) == 0 {
		return Result{Started: true}
	}

	res := r.Results[0]
	r.Results = r.Results[1:]

	return res
}

// Commands are the commands recorded so far.
func (r *Recorder) Commands() []Run {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]Run(nil), r.Runs...)
}
