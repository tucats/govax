package console

import (
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// The single-user console's reading loop on its driven terminal
// (docs/planning/PHASE-152 - one footing.md, D.9): process 1's DCL reads
// each line at its prompt through govax's terminal driver, as a multiuser
// session's DCL does, and runs it. The front end (cmd/govax) gives the
// terminal, as Interpreter.HostLine, and the histories; tests give a
// driven virtual line.

// PromptHistory keeps the lines typed at the debugger's DBG> and the
// interactive assembler's ASM> prompts, each mode its own ("debug",
// "asm"), for their recall. DCL's own commands are its recall buffer's
// (SetCommandRecall).
type PromptHistory interface {
	// Lines returns mode's lines, oldest first.
	Lines(mode string) []string

	// Add keeps line as mode's newest.
	Add(mode, line string)
}

// RunDriven reads and runs lines at the console's driven terminal until
// the session ends: LOGOUT or EXIT (confirmEnd agreeing, when it is
// given), or the terminal's hang-up. h keeps the other prompts' lines; nil
// keeps none.
func (c *Console) RunDriven(d *Dispatcher, h PromptHistory, confirmEnd func() bool) {
	for c.Running() {
		prompt, mode := c.Prompt(), ""

		switch {
		case c.InAssemblerMode():
			prompt, mode = "ASM> ", "asm"
		case c.InDebugger():
			prompt, mode = c.DebuggerPrompt(), "debug"
		case d.Continuing():
			prompt = "_" + prompt
		}

		// Each prompt recalls its own lines; DCL's line starts with a
		// command RECALL put back.
		var (
			recall  []string
			initial string
		)

		switch {
		case mode == "":
			recall = c.PromptRecall()
			initial = c.TakeRecalled()
		case h != nil:
			recall = append([]string{}, h.Lines(mode)...)
		default:
			recall = []string{}
		}

		line, ok := c.ReadPrompt(prompt, recall, initial)
		if !ok {
			if c.TerminalHungUp() {
				return
			}

			// Ctrl/Z: the driver has echoed Exit.
			d.CancelContinuation()
			c.EndOfFile(d)

			continue
		}

		if mode != "" && h != nil && strings.TrimSpace(line) != "" {
			h.Add(mode, line)
		}

		// A command that has shown its own messages (RENAME) returns its
		// failure with the message inhibited.
		if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
			c.Printf("%%%s\n", err)
		}

		// EXIT or LOGOUT with batch jobs executing asks first; No goes
		// back to the prompt.
		if !c.Running() && confirmEnd != nil && !confirmEnd() {
			c.Resume()
		}
	}
}

// EndOfFile is Ctrl/Z at a prompt. In the debugger it is EXIT, ending the
// session, and in the interactive assembler .END. At DCL's prompt it does
// nothing more than the driver's echo of Exit: govax ends by EXIT or
// LOGOUT.
func (c *Console) EndOfFile(d *Dispatcher) {
	var command string

	switch {
	case c.InAssemblerMode():
		command = ".END"
	case c.InDebugger():
		command = "EXIT"
	default:
		return
	}

	if err := d.Dispatch(command); err != nil && !vmserrors.MessageInhibited(err) {
		c.Printf("%%%s\n", err)
	}
}

// AskDriven asks question at the console's driven terminal and returns
// the reply; ok is false at Ctrl/Z or a hang-up.
func (c *Console) AskDriven(question string) (reply string, ok bool) {
	return c.ReadPrompt(question, []string{}, "")
}
