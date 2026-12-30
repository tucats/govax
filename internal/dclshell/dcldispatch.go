package dclshell

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmserrors"
)

// DispatchConsole parses and executes one console command line -- DCL
// symbols and the console grammar -- whatever mode the front end is in.
// Dispatch calls it when no debugger session is active; XFC$CONSOLE_CMD
// (Console.ConsoleCommand) calls it always.
func (c *Interpreter) DispatchConsole(line string) error {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "!") {
		return nil
	}

	// Interactive assembler mode, as in Dispatch, for the callers that
	// come straight here.
	if c.machine.InAssemblerMode() {
		return c.machine.AssembleLine(line)
	}

	// The lines of an IF block's branch that doesn't run are passed
	// over, unread (dclif.go).
	// One that ends the passing over (its ENDIF, or the ELSE where the
	// branch that runs starts) is shown with verification on; the rest
	// aren't (dclverify.go).
	skipping, whole := c.flow().skip.active, line

	line, run := c.skipLine(line)
	if !run {
		if skipping && !c.flow().skip.active {
			c.echoLine("", whole, whole)
		} else {
			c.dropEcho()
		}

		return nil
	}

	// A long command's slice starts here (cmdyield.go).
	c.commandStarted()

	// The line is one command, whose status becomes $STATUS
	// (dclstatus.go). An image it ran may have left a command for DCL to
	// run next (dclchain.go), a line of its own.
	err := c.statusOf(func() error {
		// A label marks the line (dcllabel.go), and the command after a
		// block's IF must be THEN (dclif.go).
		whole := line

		line, err := c.takeLabel(line)
		if err != nil || line == "" {
			c.echoLine("", whole, whole)

			return err
		}

		if c.awaitThen(line) {
			if c.passedBeforeThen() {
				c.echoLine("", whole, whole)
			} else {
				c.dropEcho()
			}

			c.keepStatus()

			return nil
		}

		// The THEN of a block whose IF was false isn't shown (VMS 7.3).
		quiet := c.thenOfFalseIf(line)

		// DCL's first phase: symbols between apostrophes are replaced
		// before anything reads the line (dclsubst.go). A procedure's
		// line is shown then, with procedure verification on
		// (dclverify.go).
		// A line whose scan fails isn't shown: its message is (VMS 7.3,
		// testdata/dcl50).
		// A continued command is scanned with its records' joins
		// marked, so it can be shown a record at a time.
		label := ""
		if strings.HasSuffix(whole, line) {
			label = whole[:len(whole)-len(line)]
		}

		before := line
		marked := c.markJoins(whole, line)

		scanned, err := c.substituteApostrophes(marked)
		if err != nil {
			c.dropEcho()

			return err
		}

		if quiet {
			c.dropEcho()
		} else {
			c.echoLine(label, marked, scanned)
		}

		// The marks become the blanks that they stood for. A line with
		// no marks is left as it was scanned: a null in it is its own,
		// from a symbol's value.
		if line = scanned; marked != before {
			line = strings.ReplaceAll(scanned, joinMark, " ")
		}

		return c.dispatchCommand(line)
	})

	// Process 1's Ctrl/Y level, read while the command's image ran, may
	// have left the image's end, or the debugger, for now; then what it
	// chained runs.
	c.FinishInterrupt()

	return c.runChained(err)
}

// debugTakesImage reports whether DEBUG at the Ctrl/Y level being read
// hands the interrupted image to a debugger (CLIDebug): a process's, or
// process 1's at command level 0.
func (c *Interpreter) debugTakesImage() bool {
	prompt := c.controlYLevelActive

	return c.subCLI != nil || (prompt != nil && prompt.attention)
}

// dispatchCommand executes a console command line that has been through
// apostrophe substitution: DCL's second phase (the first word as a
// symbol, then ampersand substitution) and then the console's grammar.
// IF's THEN command comes back here, so its apostrophes aren't
// substituted again.
func (c *Interpreter) dispatchCommand(line string) error {
	return c.dispatchParsed(line, true)
}

// dispatchParsed is dispatchCommand, with verbSymbol saying whether the
// first word may be a symbol: not in an alias's value, which DCL doesn't
// look up again (VMS 7.3 gave IVVERB for an alias of an alias,
// testdata/dcl50).
func (c *Interpreter) dispatchParsed(line string, verbSymbol bool) error {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "!") {
		return nil
	}

	// RECALL typed at the terminal is never stored in the recall
	// buffer, even one the grammar refuses (recall.go). A symbol's
	// command comes back here, as the command it stands for.
	if c.currentLevel() == nil {
		c.recallRan = c.isRecall(line)
	}

	// "@file" runs a command procedure (procedure.go). DCL reads it
	// before any verb: its /OUTPUT qualifier must touch the file name,
	// and anything after a blank is a parameter, which the grammar's
	// qualifiers don't model.
	if text, ok := strings.CutPrefix(line, "@"); ok {
		if err := c.leaveControlY(false); err != nil {
			return err
		}

		return c.atCommand(text)
	}

	// A command starts with a letter (or "$" or "_", which can start a
	// symbol's name). "%" and a digit start one too, as far as DCL is
	// concerned: VMS 7.3 gave IVVERB, \%%\ and \1ABC\, for lines "%%"
	// and "1ABC", where a line starting with an apostrophe, ".", or "("
	// was NOCOMD (testdata/dcl50's rounds 3, 1, and 6).
	if !isDCLSymbolStart(line[0]) && line[0] != '%' && !isDecimalDigit(line[0]) {
		return vmserrors.New(vmserrors.CLI_NOCOMD)
	}

	// A symbol assignment, DELETE/SYMBOL, or a command whose first word
	// is a DCL symbol (a foreign command or an alias): DCL looks for a
	// symbol before a verb (dclsym.go).
	if handled, err := c.dclSymbolLine(line, verbSymbol); handled {
		return err
	}

	line = c.dclSymbols.substituteAmpersands(line, true)

	// A "!" outside quotes starts a comment, which runs to the end of the
	// line ("SHOW SYMBOL X ! why"); the grammar never sees it. (An
	// &SYMBOL's value is a quoted token by now, so a "!" in it stays.)
	line = strings.TrimRight(uncomment(line), " \t")
	if line == "" {
		return nil
	}

	if c.machine.CPU != nil && c.machine.CPU.DebugEnabled(registers.DebugDCL) {
		fmt.Fprintf(c.machine.CPU.DebugWriter(), "DEBUG(DCL): parsing %q\n", line)
	}

	r, g, err := c.parseCommand(line)
	if errors.Is(err, dcl.ErrCanceled) {
		c.keepStatus()

		return nil
	}

	if err != nil {
		return dcl.CommandError(err)
	}

	// DEBUG/SYSTEM is SYSDEBUG by another name: from here on it is
	// SYSDEBUG, its rules (the operator's, CMKRNL) and its session.
	if g == c.Grammar && r.Active == "DEBUG" && r.Present("SYSTEM") {
		if r, err = g.Parse("SYSDEBUG"); err != nil {
			return dcl.CommandError(err)
		}
	}

	// The parse is kept for the image the command runs, which asks about
	// it with CLI$PRESENT and CLI$GET_VALUE; in a batch job, a qualifier
	// with CLD's BATCH clause is present by default (B01).
	if c.RTL != nil && c.RTL.JobModeName() == "BATCH" {
		r.ApplyBatchDefaults()
	}

	c.command = dcl.NewQuery(r)

	// A verb of the process's own (SET COMMAND) is none of DCL's: its
	// name may be one of them, replaced (setcommand.go).
	system := g == c.Grammar
	dclOwn := system && isDCLOwn(r)

	// A subprocess's DCL doesn't work the machine itself (subcli.go).
	if system && processOneCommands[r.Active] {
		if err := c.ProcessOneOnly(strings.ToUpper(r.Verb)); err != nil {
			return err
		}
	}

	// In a multiuser system a few commands are the operator's (operator.go).
	if name, ok := operatorCommands[r.Active]; system && ok {
		if err := c.OperatorOnly(name); err != nil {
			return err
		}
	}

	// At the Ctrl/Y level, a command that runs an image ends the
	// interrupted procedure first (dclcontroly.go). DEBUG there is DCL's
	// own where it hands the interrupted image to a debugger
	// (debugTakesImage).
	if err := c.leaveControlY(dclOwn || (system && r.Active == "DEBUG" && c.debugTakesImage())); err != nil {
		return err
	}

	c.line = line

	// Whether the command ran an image, as VMS would run one for it,
	// decides what a procedure does with the data lines after it
	// (dclinput.go). It is known when the command has run, after any
	// procedure or command it ran in turn.
	if !dclOwn {
		defer func() {
			c.imageRan = true

			if system {
				c.endUtility(r.Active)
			}
		}()
	}

	// What the parse said and went on from: qualifiers a syntax change
	// dropped (%DCL-I-IGNQUAL, VMS 7.1's K04, S04).
	for _, info := range r.Info {
		c.Printf("%%%s\n", info.Error())
	}

	// A command whose table names an image runs it
	// (docs/planning/PHASE-142 - DCL API support.md, Decision 10). When a
	// Go handler is bound to the command too, the image wins if it can be
	// found, and the handler runs, with nothing said, if it can't: so
	// SYS$SYSTEM:TYPE.EXE is TYPE while it is there, and govax's TYPE in
	// Go when it isn't (docs/planning/PHASE-154 - native TYPE.md, D.1).
	// With no handler, an image that isn't there is ACTIMAGE and
	// IMAGEFNF, as before (runSystemImage). A qualifier only the handler
	// can carry out runs the handler (Result.NeedsHandler; PHASE-154's
	// Question 2).
	if r.Image != "" && (!g.HasHandler(r.Active) || c.imageThere(r.Image) && !r.NeedsHandler()) {
		return c.runImageVerb(r, line)
	}

	// A command VMS runs as an image, done here in Go, has that image's
	// name as the process's JPI$_IMAGNAME while it runs (imagname.go).
	if system && !dclOwn && !imagesOfTheirOwn[r.Active] && r.Active != "MCR" {
		if env := c.currentEnvironment(); env != nil {
			env.SetImageName(c.pseudoImageSpec(r.Active))

			defer env.SetImageName("")
		}
	}

	return g.Dispatch(r)
}

// runImageVerb runs the image of the command r, which line was: as MCR
// runs one, the image's name taking SYS$SYSTEM:.EXE's defaults
// (runSystemImage), so a CLD's verb with no IMAGE runs
// SYS$SYSTEM:verb.EXE, as VMS 7.1's QN looked for it (the probe's I06).
// LIB$GET_FOREIGN gives the image the line after the verb, uppercased and
// its blanks compressed (I05: "ABC/GQ SECOND"); CLI$PRESENT and
// CLI$GET_VALUE answer from the parse, which DCL keeps (c.command).
func (c *Interpreter) runImageVerb(r *dcl.Result, line string) error {
	_, rest := readCommandVerb(strings.TrimLeft(line, " \t"))

	return c.runSystemImage(r.Image, rest)
}

// parseCommand parses a command line. One typed at the terminal asks
// there for a required parameter it doesn't give ("$ SHOW" asks
// "_What: "), and the reply completes the line; Ctrl/Z at the prompt
// drops the command (dcl.ErrCanceled) and leaves $STATUS as it was
// (VMS 7.3: %X00010001 stayed, testdata/msg157's D08; the %X10000001
// Phase 51 saw on VMS's console is taken to have been there before). A
// command read from a command
// procedure isn't prompted for, nor is one with no terminal input to
// read (a test's console): its missing parameter is DCL's warning
// CLI$_INSFPRM, with no segment, so a procedure goes on past it under
// DCL's default ON action (VMS's console, on simh).
//
// A command's $DATETIME values are read as DCL reads a time (ParseTime),
// and its DCL expressions evaluated with the process's symbols.
func (c *Interpreter) parseCommand(line string) (*dcl.Result, *dcl.Grammar, error) {
	opts := dcl.ParseOptions{
		ParseTime: c.ParseTime,
		Evaluate: func(text string) (string, error) {
			value, _, err := c.EvaluateExpression(text)

			return value, err
		},
	}

	if c.readingTerminal() && c.hasTerminalInput() {
		opts.Ask = c.readTerminal
	}

	// With verbs of the process's own (SET COMMAND), the verb is matched
	// among them and the system's, and the command parsed by its table.
	g, err := c.commandGrammar(line, &opts)
	if err != nil {
		return nil, nil, err
	}

	r, err := g.ParseWith(line, opts)

	if errors.Is(err, vmserrors.New(vmserrors.CLI_MISSINGPARAMETER)) {
		return nil, nil, vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	return r, g, err
}

// ParameterPrompter returns what asks at the terminal for a parameter a
// command's handler finds missing (dclcmd.Context.AskParameter), by the
// rule parseCommand prompts by: nil for a command not read from the
// terminal, or with no terminal input to read.
func (c *Interpreter) ParameterPrompter() func(prompt string) (string, bool) {
	if !c.readingTerminal() || !c.hasTerminalInput() {
		return nil
	}

	return c.readTerminal
}

// ConfirmPrompter returns what asks /CONFIRM's question about a file
// (dclcmd.Context.AskConfirm): the terminal, SYS$COMMAND, as INQUIRE
// reads it, in a command procedure too (VMS 7.3: DELETE/CONFIRM in a
// procedure asked at the terminal, the author's session). A process with
// no terminal, a batch job's or a DCL with no input, gets nil: nothing is
// asked and no file taken, without an error (VMS 7.3: DELETE/CONFIRM in a
// batch job deleted nothing and said nothing, the author's session).
func (c *Interpreter) ConfirmPrompter() func(prompt string) (string, bool) {
	if !c.hasTerminalInput() {
		return nil
	}

	if c.RTL != nil && c.RTL.JobModeName() != "INTERACTIVE" {
		return nil
	}

	return c.readTerminal
}

// hasTerminalInput says whether this DCL has a terminal to ask at: a
// session's DCL its terminal, process 1's the console's input, or its
// driven terminal (drivenread.go), whose keys come to the driver and not
// through In.
func (c *Interpreter) hasTerminalInput() bool {
	return c.subCLI != nil || c.In != nil || c.consoleDriven()
}

// readingTerminal says whether the command being run was read from the
// terminal: at command level 0, or typed at the Ctrl/Y level (which
// leaves the interrupted procedure's levels in place), not in a
// procedure run from it.
func (c *Interpreter) readingTerminal() bool {
	if prompt := c.controlYLevelActive; prompt != nil {
		return len(c.levels) == prompt.depth
	}

	return c.currentLevel() == nil
}

// readCommandVerb reads the leading command word (up to whitespace, '/',
// ',', or '='), matching read_verb — including its "a leading '@' is a
// token by itself" special case (a command procedure). DCL symbol
// lookup (dclsym.go) uses it, and IF and SET PTE use it for their THEN
// and TO words.
func readCommandVerb(s string) (verb, rest string) {
	if strings.HasPrefix(s, "@") {
		return "@", s[1:]
	}

	i := 0
	for i < len(s) {
		switch s[i] {
		case ' ', '\t', '/', ',', '=':
			return s[:i], s[i:]
		}

		i++
	}

	return s, ""
}

// BindDCL binds DCL's own verbs in g, the console's grammar: the flow of
// a procedure (EXIT, ON, GOTO, IF/THEN/ELSE/ENDIF, GOSUB/RETURN,
// CALL/SUBROUTINE), DECK/EOD, DCL's file I/O, WAIT, CONTINUE,
// LOGOUT, STOP, SPAWN, MCR, SHOW SYMBOL, and DCL's SET commands (VERIFY,
// PREFIX, CONTROL, ON, PROMPT). The console binds the rest.
func (c *Interpreter) BindDCL(g *dcl.Grammar) {
	// EXIT ends the command procedure it's in, or govax at the terminal
	// (procedure.go); LOGOUT in process 1 ends govax wherever it is.
	g.Bind("EXIT", c.exitCommand)
	g.Bind("ON", c.onCommand)
	// Labels, IF blocks, GOSUB, and CALL (dcllabel.go, dclif.go,
	// dclcall.go).
	g.Bind("GOTO", c.gotoCommand)
	g.Bind("THEN", c.thenCommand)
	g.Bind("ELSE", c.elseCommand)
	g.Bind("ENDIF", c.endifCommand)
	g.Bind("GOSUB", c.gosubCommand)
	g.Bind("RETURN", c.returnCommand)
	g.Bind("CALL", c.callCommand)
	g.Bind("SUBROUTINE", c.subroutineCommand)
	g.Bind("ENDSUBROUTINE", c.endsubroutineCommand)
	// DECK and EOD: data lines for an image, "$" or not (dclinput.go).
	g.Bind("DECK", c.deckCommand)
	g.Bind("EOD", c.eodCommand)
	// DCL's file I/O (dclfile.go).
	g.Bind("OPEN", c.openCommand)
	g.Bind("CLOSE", c.closeCommand)
	g.Bind("READ", c.readCommand)
	g.Bind("WRITE", c.writeCommand)
	g.Bind("INQUIRE", c.inquireCommand)
	g.Bind("WAIT", c.waitCommand)
	g.Bind("SYNCHRONIZE", c.synchronizeCommand)
	g.Bind("REQUEST", c.requestCommand)
	g.Bind("CONTINUE", func(r *dcl.Result) error { return c.continueCommand() })
	g.Bind("LOGOUT", func(r *dcl.Result) error {
		form := logoutDefault

		switch {
		case r.Present("BRIEF"):
			form = logoutBrief
		case r.Present("FULL"):
			form = logoutFull
		}

		return c.logoutCommand(form, r.Present("SHUTDOWN"))
	})
	g.Bind("MCR", func(r *dcl.Result) error {
		return c.runSystemImage(r.String("IMAGE"), r.String("TEXT"))
	})
	g.Bind("SHOW_SYM", func(r *dcl.Result) error {
		cmd := symbolCommand{all: r.Present("ALL"), name: strings.ToUpper(strings.TrimSpace(r.String("SYMBOL")))}

		// Of /LOCAL and /GLOBAL together, the last one typed counts
		// (VMS 7.1's SHOW SYMBOL/LOCAL/GLOBAL showed the global symbol,
		// testdata/dcl211's C09; the other order is unconfirmed).
		switch r.Last("LOCAL", "GLOBAL") {
		case "LOCAL":
			cmd.scope = scopeLocal
		case "GLOBAL":
			cmd.scope = scopeGlobal
		}

		return c.showDCLSymbols(cmd)
	})
	g.Bind("SHOW_TIME", func(r *dcl.Result) error { return c.showTime() })
	g.Bind("STOP", c.stopCommand)
	g.Bind("CANCEL", c.cancelCommand)
	g.Bind("IF", c.ifCommand)
	g.Bind("SPAWN", func(r *dcl.Result) error {
		return c.Spawn(SpawnOptions{
			Command:        r.String("COMMAND"),
			Input:          r.String("INPUT"),
			Output:         r.String("OUTPUT"),
			Process:        r.String("PROCESS"),
			Prompt:         r.String("PROMPT"),
			NoWait:         r.Negated("WAIT"),
			NoSymbols:      r.Negated("SYMBOLS"),
			NoLogicalNames: r.Negated("LOGICAL_NAMES"),
			NoLog:          r.Negated("LOG"),
			Notify:         r.Present("NOTIFY") && !r.Negated("NOTIFY"),
			Host:           r.Present("HOST"),
			HostSymbols:    r.Present("SYMBOLS") && !r.Negated("SYMBOLS"),
			HostLogicals:   r.Present("LOGICAL_NAMES") && !r.Negated("LOGICAL_NAMES"),
		})
	})
	g.Bind("ATTACH", func(r *dcl.Result) error {
		return c.Attach(r.String("PROCESS"), r.String("IDENTIFICATION"))
	})
	g.Bind("SET_VERIFY", func(r *dcl.Result) error { return setVerifyCommand(c, r, c.line) })
	g.Bind("SET_MESSAGE", func(r *dcl.Result) error { return setMessageCommand(c, r) })
	g.Bind("SET_PREFIX", func(r *dcl.Result) error {
		if r.Negated("WHAT") {
			return c.SetPrefix("")
		}

		return c.SetPrefix(r.String("TEXT"))
	})
	g.Bind("SET_CONTROL", func(r *dcl.Result) error { return c.setControlCommand(r) })
	g.Bind("SET_ON", func(r *dcl.Result) error { return c.SetOn(!r.Negated("WHAT")) })
	// SET RESTART_VALUE=string: BATCH$RESTART for a batch job's restart
	// (docs/planning/PHASE-98 - batch queues.md, subtask 10).
	g.Bind("SET_RESTART_VALUE", func(r *dcl.Result) error { return c.setRestartValue(r.String("TEXT")) })
	// SET PROMPT="text" changes the process's prompt; /PERMANENT, the
	// configuration's too.
	g.Bind("SET_PROMPT", func(r *dcl.Result) error {
		return c.SetPromptCommand(r.String("TEXT"), r.Present("PERMANENT") && !r.Negated("PERMANENT"))
	})
}

// isDecimalDigit reports whether ch is a decimal digit.
func isDecimalDigit(ch byte) bool { return ch >= '0' && ch <= '9' }
