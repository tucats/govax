package corevms

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
)

// The census of mode reads (docs/planning/PHASE-210 - DCL in supervisor
// mode.md, subtask 2).
//
// A service asks which access mode its caller is in (callerMode) to
// decide whose a channel, a logical name, a lock, a timer, or a page is,
// and what the caller may do to one. Called from a program, through the
// service's XFC, the answer is the program's mode. But DCL is Go, and its
// commands call the same Go functions directly, with the CPU in whatever
// mode the process's command interpreter was left in. That mode changes
// when the interpreter moves from user mode to supervisor mode, and with
// it the answer at every read that a command reaches: a channel that DCL
// assigns becomes supervisor mode's and outlasts the next image, as on
// VMS, which is wanted, and anything that relied on image rundown to give
// back what a command took in user mode no longer gets it back, which is
// not.
//
// The census finds those reads. With GOVAX_MODE_CENSUS naming a file,
// each read made by Go code that is not a service called from a program
// is written to the file once per process: where it is, who asked, the
// mode it got, and whether the interpreter was running a callback for an
// image. Run the test suites with it set, and sort the file:
//
//	GOVAX_MODE_CENSUS=/tmp/census.txt go test ./internal/dclshell ./internal/console ./internal/multitest
//	sort -u /tmp/census.txt
//
// It costs one test of a nil function when it is off.

// modeCensus, when set, is told of each read of the caller's mode.
var modeCensus func(env *Environment)

func init() {
	if path := os.Getenv("GOVAX_MODE_CENSUS"); path != "" {
		modeCensus = newModeCensus(path)
	}
}

// censusPackages are the packages whose Go is DCL's: the interpreter,
// its commands, and the utilities it runs in place of their images.
var censusPackages = []string{
	"internal/dclshell.", "internal/dclcmd.", "internal/console.", "internal/machine.",
	"internal/authorize.", "internal/sysman.", "internal/debugger.", "internal/edt.",
}

// newModeCensus returns a census that appends to the file at path. Each
// line is tab-separated: the context ("interpreter" for DCL's own Go,
// "callback" for DCL's Go reached from a program's call), the mode read,
// the corevms function that read it with its line, and the first
// function outside corevms that led there.
func newModeCensus(path string) func(env *Environment) {
	var (
		mu   sync.Mutex
		seen = map[string]bool{}
	)

	return func(env *Environment) {
		pcs := make([]uintptr, 48)
		n := runtime.Callers(3, pcs)
		frames := runtime.CallersFrames(pcs[:n])

		var (
			site, from string
			engine     bool
		)

		for {
			f, more := frames.Next()
			name := f.Function

			switch {
			case site == "":
				site = fmt.Sprintf("%s:%d", shortFunction(name), f.Line)

			case strings.Contains(name, "internal/cpu.(*Engine)"):
				// A service called from a program, unless DCL's Go came
				// between: that is a callback.
				if from == "" {
					return
				}

				engine = true

			case from == "" && censusFrame(name):
				from = shortFunction(name)
			}

			if !more {
				break
			}
		}

		if from == "" {
			return
		}

		context := "interpreter"
		if engine {
			context = "callback"
		}

		line := fmt.Sprintf("%s\t%d\t%s\t%s\n", context, env.cpu.PSL().CurMod(), site, from)

		mu.Lock()
		defer mu.Unlock()

		if seen[line] {
			return
		}

		seen[line] = true

		if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			_, _ = f.WriteString(line)
			_ = f.Close()
		}
	}
}

// censusFrame reports whether the function name is in one of DCL's
// packages.
func censusFrame(name string) bool {
	for _, p := range censusPackages {
		if strings.Contains(name, p) {
			return true
		}
	}

	return false
}

// shortFunction is a function's name without its module's path.
func shortFunction(name string) string {
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}

	return name
}
