package multitest

import (
	"strings"
	"time"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/corevms"
)

// The console of single-user govax on a driven line (Options.DrivenConsole;
// docs/planning/PHASE-152 - one footing.md): process 1's DCL reads its
// lines through the terminal driver, its reading loop the console's
// RunDriven, as cmd/govax runs it at the host terminal. RunConsole types a
// script there, as a person would: each step's keys once the text it
// waits for has been written since the last step's.

// ConsoleStep is one step of the console's script: Keys typed once After
// has appeared in what the console's line was sent since the step
// before's keys, carriage returns taken out ("" types at once).
type ConsoleStep struct {
	After string
	Keys  string
}

// ConsoleLine is the console's driven virtual line, nil unless
// Options.DrivenConsole.
func (s *System) ConsoleLine() *corevms.DrivenVirtualLine { return s.consoleLine }

// ConsoleTranscript is what the console's line has been sent, carriage
// returns and NULs taken out.
func (s *System) ConsoleTranscript() string {
	return strings.NewReplacer("\r", "", "\x00", "").Replace(s.consoleLine.Output())
}

// RunConsole types steps at the console's line, on a goroutine of their
// own (the line's), while the console's reading loop runs on this one,
// until the session ends. h is the loop's PromptHistory (nil for none),
// confirmEnd its question at the end (nil for none). A script that
// stalls, its text never coming, hangs the line up when the budget has
// passed, which ends the loop; RunConsole then reports false.
func (s *System) RunConsole(steps []ConsoleStep, h console.PromptHistory, confirmEnd func() bool) bool {
	s.t.Helper()

	line := s.consoleLine
	if line == nil {
		s.t.Fatal("multitest: RunConsole needs Options.DrivenConsole")
	}

	done := make(chan struct{})
	stalled := make(chan bool, 1)

	// What the line had before the loop begins: the first step's text
	// comes after it.
	mark := len(line.Output())

	go func() {
		deadline := time.Now().Add(s.budget)

		for _, step := range steps {
			for !strings.Contains(strings.ReplaceAll(line.Output()[mark:], "\r", ""), step.After) {
				select {
				case <-done:
					stalled <- false

					return
				case <-time.After(time.Millisecond):
				}

				if time.Now().After(deadline) {
					stalled <- true

					line.HangUp()

					return
				}
			}

			mark = len(line.Output())
			line.Feed(step.Keys)
		}

		// The script is typed: the session should end of itself.
		select {
		case <-done:
			stalled <- false
		case <-time.After(time.Until(deadline)):
			stalled <- true

			line.HangUp()
		}
	}()

	s.C.RunDriven(s.D, h, confirmEnd)
	close(done)

	return !<-stalled
}
