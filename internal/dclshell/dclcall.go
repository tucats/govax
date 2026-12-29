package dclshell

import (
	"errors"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/vmserrors"
)

// GOSUB and RETURN, CALL, SUBROUTINE, and ENDSUBROUTINE (docs/planning/PHASE-50 -
// DCL command procedures.md, subtask 13), as the OpenVMS User's Manual
// describes them (14.16.6 and 14.17).
//
// GOSUB label is a local subroutine call: the procedure goes on at the
// label, as for GOTO (dcllabel.go), and RETURN comes back to the command
// after the GOSUB. It makes no new command level, so the subroutine sees
// the level's labels and local symbols. GOSUBs nest at most 15 deep at a
// level. RETURN [status] gives $STATUS the status, if there is one, or
// leaves it as the subroutine left it, marked as shown.
//
// CALL label [p1 ... p8] runs a subroutine of the same file at a new
// command level, as @ runs a file (procedure.go): with its own local
// symbols, P1 to P8 among them, its own labels, and /OUTPUT. The
// subroutine is the lines between the label's SUBROUTINE and its
// ENDSUBROUTINE:
//
//	$ SHOW_IT: SUBROUTINE
//	$     WRITE SYS$OUTPUT P1
//	$ ENDSUBROUTINE
//	$ CALL SHOW_IT "Hello"
//
// Its level ends at the ENDSUBROUTINE (its end of file, procedureSource's
// end) or at an EXIT, and CALL's status is the subroutine's, as @'s is
// the procedure's. A subroutine with no ENDSUBROUTINE ends at the
// file's end. When DCL comes to a SUBROUTINE line by running the
// procedure's lines one by one, it passes over the subroutine to its
// ENDSUBROUTINE: a subroutine runs only when it's called (14.17.1.2). A
// CALL's target is found as GOTO's is, so a subroutine inside another,
// or inside an IF block, can be called only from within it.

// maxGosubDepth is how deeply GOSUBs nest at one command level. The
// User's Manual (14.16.6) and GOSUBMAX's text say 16 levels; VMS 7.3 ran
// 15 nested GOSUBs and refused the 16th (testdata/dcl50's round 6),
// counting, it seems, the level's own as one.
const maxGosubDepth = 15

// gosubFrame is where RETURN goes back to: the record after the GOSUB's
// line, and the IF blocks that were open there.
type gosubFrame struct {
	pos    int
	blocks []ifBlock
}

// gosubCommand is GOSUB label (Console.Gosub).
func (c *Interpreter) gosubCommand(r *dcl.Result) error {
	label, err := labelParameter(r.String("LABEL"))
	if err != nil {
		return err
	}

	return c.Gosub(label)
}

// Gosub is GOSUB label: the procedure goes on at the label, as for GOTO,
// and RETURN comes back. A label that isn't there shows CLI$_USGOSUB and
// leaves the procedure at its end of file ("the procedure cannot
// continue executing and is forced to exit", 14.16.6), with GOTO's
// status (missingTarget). At the terminal GOSUB is CLI$_INVGOSUB. GOSUB
// leaves $STATUS alone (VMS 7.3).
func (c *Interpreter) Gosub(label string) error {
	f := c.flow()
	if f.source == nil {
		return vmserrors.New(vmserrors.CLI_INVGOSUB)
	}

	if len(f.gosubs) >= maxGosubDepth {
		return vmserrors.New(vmserrors.CLI_GOSUBMAX)
	}

	target, err := f.findLabel(strings.ToUpper(label), vmserrors.New(vmserrors.CLI_USGOSUB))
	if err != nil {
		return c.missingTarget(f, err)
	}

	c.foundTarget(target)
	f.gosubs = append(f.gosubs, gosubFrame{pos: f.source.Position(), blocks: slices.Clone(f.blocks)})
	f.jump(target)
	c.keepStatus()

	return nil
}

// returnCommand is RETURN [status]: the procedure goes back to the
// command after the latest GOSUB, with the IF blocks that were open
// there. With a status (a DCL expression), $STATUS is that status, its
// message shown unless it's odd or marked as shown, as EXIT's is, and
// the level's ON action looks at it as at any command's; without one,
// $STATUS is the status of the command before the RETURN, marked as
// shown. That command's status is its own, not $STATUS: after a command
// that failed it is the failure (%X00038090 became %X10038090 on VMS
// 7.1, testdata/dcl211's L09), and after one that succeeded and left
// $STATUS alone, as SHOW SYMBOL does, it is SS$_NORMAL though $STATUS
// still held a failure (%X10000001 on VMS 7.3, testdata/dcl50's round
// 5). A RETURN with no GOSUB to return from shows
// nothing, and acts on $STATUS as EXIT does in a procedure: without a
// status, $STATUS is marked as shown (%X00038090 became %X10038090);
// with one, $STATUS is that status (VMS 7.3 at the terminal,
// testdata/dcl50's round 6; an even status's message is taken to be
// shown, as RETURN's is in a procedure). In a procedure it is the same,
// and the procedure goes on (VMS 7.3 showed nothing for RETURN and EXIT,
// testdata/msg157's D32; going on rather than ending is unconfirmed).
func (c *Interpreter) returnCommand(r *dcl.Result) error {
	f := c.flow()

	var status *uint32

	if text := strings.TrimSpace(r.String("STATUS")); text != "" {
		v, err := evaluateDCLExpression(text, &c.dclSymbols, c)
		if err != nil {
			return err
		}

		s := uint32(v.Int())
		status = &s
	}

	if len(f.gosubs) == 0 {
		if status == nil {
			c.SetCommandStatus(c.status|stsInhibitMsg, c.statusErr)

			return nil
		}

		c.SetCommandStatus(*status, nil)

		if *status&1 != 0 {
			return nil
		}

		return c.statusFailure(*status)
	}

	frame := f.gosubs[len(f.gosubs)-1]
	f.gosubs = f.gosubs[:len(f.gosubs)-1]

	f.source.Seek(frame.pos)
	f.blocks, f.skip = frame.blocks, blockSkip{}

	if status == nil {
		var cause error
		if c.ownStatus == c.status {
			cause = c.statusErr
		}

		c.SetCommandStatus(c.ownStatus|stsInhibitMsg, cause)

		return nil
	}

	c.SetCommandStatus(*status, nil)

	if *status&1 != 0 {
		return nil
	}

	return c.statusFailure(*status)
}

// callCommand is CALL[/OUTPUT=file] label [p1 ... p8]
// (Console.callSubroutine). The label and the parameters are read as @
// reads a file name and its parameters, so /OUTPUT may also follow the
// label directly.
func (c *Interpreter) callCommand(r *dcl.Result) error {
	text := strings.TrimSpace(r.String("TEXT"))
	if text == "" {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	cmd, err := parseProcedureCommand(text)
	if err != nil {
		return err
	}

	if r.Present("OUTPUT") {
		cmd.output, cmd.hasOutput = r.String("OUTPUT"), true
	}

	return c.callSubroutine(cmd, c.route)
}

// callSubroutine runs the subroutine cmd names (cmd.file is its label)
// at a new command level, sending its lines to dispatch, and returns
// CALL's status as @'s (finishProcedure). The label is found as GOTO's
// is. One that isn't there shows CLI$_USCALL, and the procedure ends, as
// for a missing GOTO target (missingTarget; VMS 7.3, testdata/dcl50's
// round 5). A plain label, not on a SUBROUTINE line, is callPlainLabel's.
// A subroutine with no ENDSUBROUTINE runs to the end of the file and
// returns as any other (VMS 7.1, testdata/dcl211's L10). At the terminal
// CALL is CLI$_INVCALL, an error (VMS 7.3).
func (c *Interpreter) callSubroutine(cmd procedureCommand, dispatch func(string) error) error {
	label := strings.ToUpper(cmd.file)
	notFound := vmserrors.New(vmserrors.CLI_USCALL, label)

	f := c.flow()
	if f.source == nil {
		return vmserrors.New(vmserrors.CLI_INVCALL)
	}

	if len(c.levels) >= MaxCommandLevels {
		return vmserrors.New(vmserrors.CLI_STKOVF)
	}

	// tf is the level whose lines hold the label: f's, or a calling
	// level's (callTarget).
	tf, target, err := c.callTarget(f, label, notFound)
	if err != nil {
		return c.missingTarget(f, err)
	}

	c.foundTarget(target)

	if verb, _ := flowVerb(target.rest); verb != "SUBROUTINE" {
		return c.callPlainLabel(tf, target, cmd, dispatch)
	}

	_, _, start, body, _ := tf.source.lineAt(target.pos)

	end, _ := tf.source.subroutineEnd(body)

	source := &procedureSource{name: tf.source.name, device: tf.source.device, file: tf.source.file, records: tf.source.records, next: body, end: end, called: true}

	// With verification on, the subroutine's SUBROUTINE line is shown as
	// it starts (VMS 7.3).
	if c.Verify {
		c.showVerified(tf.source.records[start:body])
	}

	return c.finishProcedure(c.runLevel(source, cmd, dispatch))
}

// callTarget finds a CALL's label, for the level whose flow is f: in f's
// lines first, as a GOTO's search goes. A CALL level's lines are part of
// its caller's, so when f's level is a CALL's and the label isn't there,
// the search goes on in the level that called it, and so on out to the
// first level that isn't a CALL's. VMS 7.1 let a subroutine CALL a
// subroutine outside it (testdata/lib158's round 3, its D1). The outer
// level's search starts where that level is, at the line after its CALL,
// as its own GOTO's would; that a label behind it is found only if that
// level has passed it is unconfirmed. callTarget returns the flow whose
// lines hold the label, and f's error if no level has it.
func (c *Interpreter) callTarget(f *flowState, label string, notFound error) (*flowState, labelTarget, error) {
	target, err := f.findLabel(label, notFound)
	if !isCLIStatus(err, vmserrors.CLI_USCALL) {
		return f, target, err
	}

	for i := len(c.levels) - 1; i > 0 && &c.levels[i].flow == f && c.levels[i].source.called; i-- {
		outer := &c.levels[i-1].flow
		if outer.source == nil {
			break
		}

		t, e := outer.findLabel(label, notFound)
		if !isCLIStatus(e, vmserrors.CLI_USCALL) {
			return outer, t, e
		}

		f = outer
	}

	return f, target, err
}

// isCLIStatus says whether err is a VMS condition with status.
func isCLIStatus(err error, status uint32) bool {
	var ve vmserrors.VMSError

	return errors.As(err, &ve) && ve.Status == status
}

// callPlainLabel is CALL of a label that isn't on a SUBROUTINE line. VMS
// 7.3 ran the procedure's lines from the label at a new command level,
// as though it were a subroutine with no end, and when that level ended
// (an EXIT, here) CALL failed with CLI$_INVCALL, an error
// (testdata/dcl50's round 6). The level ends at the procedure's end of
// file when nothing ends it before (unconfirmed). A STOP during it ends
// the procedures as STOP does, without the INVCALL.
func (c *Interpreter) callPlainLabel(f *flowState, target labelTarget, cmd procedureCommand, dispatch func(string) error) error {
	_, _, start, _, _ := f.source.lineAt(target.pos)

	source := &procedureSource{name: f.source.name, device: f.source.device, file: f.source.file, records: f.source.records, next: start, end: f.source.end, called: true}

	err := c.finishProcedure(c.runLevel(source, cmd, dispatch))
	if c.stopping {
		return err
	}

	c.commandStatus = commandStatus{}

	return vmserrors.New(vmserrors.CLI_INVCALL)
}

// subroutineEnd finds the ENDSUBROUTINE that ends the subroutine whose
// lines start at record pos, counting the subroutines inside it: the
// index of its line's first record, and whether there is one.
func (p *procedureSource) subroutineEnd(pos int) (int, bool) {
	depth := 0

	for {
		line, data, start, next, ok := p.lineAt(pos)
		if !ok {
			return p.end, false
		}

		pos = next

		if data {
			continue
		}

		_, afterLabel, _ := splitLabel(line)

		switch verb, _ := flowVerb(afterLabel); verb {
		case "SUBROUTINE":
			depth++
		case "ENDSUBROUTINE":
			if depth == 0 {
				return start, true
			}

			depth--
		}
	}
}

// subroutineCommand is SUBROUTINE, reached by running a procedure's
// lines one by one: DCL passes over the subroutine to the line after its
// ENDSUBROUTINE. With no ENDSUBROUTINE, the search for one fails as a
// GOTO's does: VMS 7.1 showed CLI$_USGOTO, with no segment, and ended
// the procedure with CLI$_INVCALL's status, marked as shown
// (testdata/dcl211's L12; the status was CLI$_INVCALL before the
// procedure too, so that the search sets it is unconfirmed). At the
// terminal it's CLI$_INVCALL (VMS 7.3). SUBROUTINE leaves $STATUS alone
// (unconfirmed).
func (c *Interpreter) subroutineCommand(r *dcl.Result) error {
	f := c.flow()
	if f.source == nil {
		return vmserrors.New(vmserrors.CLI_INVCALL)
	}

	end, ok := f.source.subroutineEnd(f.source.Position())
	if !ok {
		err := vmserrors.New(vmserrors.CLI_USGOTO)

		f.source.Seek(f.source.end)

		if level := c.currentLevel(); level != nil {
			c.procedureMessage(level, err)
		}

		c.SetCommandStatus(ConditionValue(vmserrors.New(vmserrors.CLI_INVCALL))|stsInhibitMsg, nil)

		return vmserrors.InhibitMessage(err)
	}

	_, _, _, next, _ := f.source.lineAt(end)
	f.source.Seek(next)
	c.keepStatus()

	return nil
}

// endsubroutineCommand is ENDSUBROUTINE reached where no subroutine
// started: a CALL's level ends before its ENDSUBROUTINE, and passing
// over a subroutine passes over its ENDSUBROUTINE, so one reached as a
// command is out of place, CLI$_INVCALL (unconfirmed).
func (c *Interpreter) endsubroutineCommand(r *dcl.Result) error {
	return vmserrors.New(vmserrors.CLI_INVCALL)
}
