package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// rmsFEX is RMS$_FEX, "file already exists, not superseded"; rmsPRV
// RMS$_PRV, "insufficient privilege or file protection violation".
var (
	rmsFEX = vmsdef.Symbols["RMS$_FEX"]
	rmsPRV = vmsdef.Symbols["RMS$_PRV"]

	// rmsFUL is a full volume's status.
	rmsFUL = vmsdef.Symbols["RMS$_FUL"]
)

// This file implements the console COPY command
// (docs/planning/PHASE-23 - Files-11 console cmds.md, subtasks 9 and 10) — the
// operator-facing half of "copy one or more files, between a mounted ODS-2
// volume and the host filesystem, or between two locations on mounted volumes".
// The actual work (the four-direction logic /HOST selects,
// wildcarded-source-onto-a-directory copying, and every other qualifier's own
// behavior) already lives in the sibling internal/rms package's Session.Copy
// (internal/rms/copy.go); this file is a thin, console-specific layer on top of
// it, mirroring Context.Type/Context.Delete's own "rms computes, console
// prints" pattern — extended here to a loop over one result per file, matching
// Context.Delete's own []DeletedFile handling, since a wildcarded COPY
// can touch several files in one command.
//
// # A note for a reader new to Go
//
// The method below has the receiver "(c *Context)", meaning it's called as
// c.Copy(...) on a *Context value. Like Context.Type/Context.Delete, it
// tells Session.Copy's different failure modes apart via errors.As (rather
// than inspecting error text) so each is reported as the specific VMS
// status a real operator would see for that exact condition.

// Copy copies sourceText to destText, in whichever of the four directions
// sourceHost/destHost select, applying every qualifier opts carries — see
// internal/rms.Session.Copy's own doc comment for exactly what each
// direction/qualifier combination means and how each endpoint is
// resolved.
//
// On success, it prints one line per file (or directory) Session.Copy
// reports touching, in whichever of four shapes that result's own Kind
// calls for:
//
//   - rms.CopyCopied: "%COPY-I-COPYING, copying SOURCE to DEST" first if
//     opts.Verbose, then "%COPY-S-COPIED, SOURCE copied to DEST" under
//     opts.Log or opts.Verbose, unless opts.Quiet (copyLogs; VMS's form,
//     each name in full with the blocks copied, for a volume-to-volume
//     copy under /LOG) — plus, if the result carries a non-empty Warning (a
//     /TIME failure that didn't stop the copy — see CopyResult.Warning's
//     own doc comment), a further "%COPY-W-NOTIME, ..." line, but only
//     when opts.Verbose, matching ods2's own cmdCopy convention for the
//     same warning.
//   - rms.CopyTested: always "%COPY-I-TEST, would copy SOURCE to DEST",
//     regardless of opts.Quiet/opts.Verbose (matching ods2's own cmdCopy,
//     which checks /TEST before either of those).
//   - rms.CopyDirCreated / rms.CopyDirTested: the same two patterns as
//     CopyCopied/CopyTested above, but worded for a directory entry
//     materialized under /DIRS ("...creating directory DEST for
//     SOURCE"/"SOURCE materialized as directory DEST"/"would create
//     directory for SOURCE at DEST").
//
// Session.Copy's failures are told apart here so each is reported as the
// VMS status a real operator would actually see for that specific
// condition, rather than one generic error for all of them:
//
//   - Either sourceText or destText naming a device with nothing
//     currently mounted on it surfaces as an *rms.NotMountedError and is
//     reported as SS_DEVNOTMOUNT, matching Context.Type/Context.Delete's
//     own translation for the same underlying condition.
//   - sourceText matching no file at all on its volume surfaces as an
//     *rms.NotFoundError and is reported as COPY-E-SEARCHFAIL over
//     RMS$_FNF (or RMS$_DNF), as DELETE and TYPE report theirs.
//   - sourceText matching more than one file, against a destination that
//     doesn't accept several, surfaces as an *rms.MultipleMatchesError
//     and is reported as CLI_AMBIGUOUS, the same status Context.Type
//     already uses for its own single-match restriction
//     (*rms.AmbiguousError) — a different Go type, since Session.Copy's
//     own error text is worded for COPY rather than TYPE, but the same
//     VMS status either way.
//   - Both sourceHost and destHost set (no container endpoint at all)
//     surfaces as an *rms.HostToHostError and is reported as
//     CLI_BADQUALIFIERCOMBO.
//   - Anything else (a malformed file specification, a host path that
//     doesn't exist or names a directory instead of a file, or a genuine
//     I/O failure reading or writing a file's content) is reported as
//     CLI_BADFILESPEC, matching Context.Type/Context.Delete/Context.
//     Directory's own catch-all bucket.
func (c *Context) Copy(sourceText string, sourceHost bool, destText string, destHost bool, opts rms.CopyOptions) error {
	return c.CopySelected(sourceText, sourceHost, destText, destHost, opts, SelectionQualifiers{})
}

// CopySelected is Copy of the input files the file selection qualifiers,
// sel, choose (a host input tested by its modification time and the
// process's UIC: rms.HostSelectFile). An input with none selected is
// SEARCHFAIL, as one with nothing found is, and a host input not
// selected is one not found (unconfirmed: docs/planning/PHASE-139 - file
// selection qualifiers.md's probe). A time or UIC sel can't read ends
// the command before any file is looked for.
func (c *Context) CopySelected(sourceText string, sourceHost bool, destText string, destHost bool, opts rms.CopyOptions, sel SelectionQualifiers) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	selection, err := c.FileSelection(sel)
	if err != nil {
		return err
	}

	opts.Selection = selection

	// With /CONFIRM, each file's line comes as it is copied, before the
	// question about the next (below).

	// /PROTECTION's code, checked before anything is copied: a category
	// that isn't S, O, G, or W is DCL's IVKEYW, other bad letters
	// COPY-F-SYNTAX.
	if _, err := qualifierProtection([]string{opts.Protection}, copySyntax); err != nil {
		return err
	}

	run := &copyRun{c: c, opts: opts}

	// Several inputs to an output that names one file: concatenated, or
	// with /NOCONCATENATE each its own output, as VMS 7.1's COPY did
	// (docs/planning/PHASE-139 - file selection qualifiers.md, C.1).
	if elements := splitConcatenation(sourceText); !sourceHost && !destHost && !destTakesNames(destText) &&
		(len(elements) > 1 || strings.ContainsAny(sourceText, "*%")) {
		specs := c.ContainerSession.ListElements(elements)

		if opts.NoConcatenate {
			return run.separate(specs, destText, selection)
		}

		return run.concatenate(specs, destText, selection)
	}

	// A list of inputs, "SEL$W:*.TXT;*,*.LIS;*", each taking the one
	// before's defaults, copied in turn to an output that takes their
	// names, as VMS 7.1's COPY did (testdata/sel139's C05).
	inputs := []string{sourceText}
	if elements := splitList(sourceText); !sourceHost && len(elements) > 1 && destTakesNames(destText) {
		inputs = c.ContainerSession.ListElements(elements)
	}

	if selection.Confirm != nil {
		selection.Confirm.Acted = func(result any) { run.report(result.(rms.CopyResult)) }
	}

	var shown error

	for i, input := range inputs {
		if selection.Confirm.Quit() {
			break
		}

		results, err := c.copyFiles(input, sourceHost, destText, destHost, opts)

		// Files found that the selection left out every one of: nothing
		// copied, nothing said, as VMS 7.1's COPY (testdata/sel139's C02).
		if rms.IsLeftOut(err) {
			continue
		}

		if err != nil {
			err = c.copyFailure(err, input, destText)
			if i == len(inputs)-1 {
				return err
			}

			if !vmserrors.MessageInhibited(err) {
				c.Printf("%%%s\n", err.Error())
			}

			shown = err

			continue
		}

		if !selection.Confirm.Reports() {
			for _, r := range results {
				run.report(r)
			}
		}
	}

	return run.end(shown)
}

// COPY's condition values as VMS 7.1 left them in $STATUS
// (testdata/sel139's round 2): HIGHVER, a warning, and OPENIN.
const (
	copyHighVer = 0x10671148
	copyOpenIn  = 0x1067109A
)

// copyRun is one COPY's reporting: its options, the files it made, and
// its worst warning or error.
type copyRun struct {
	c       *Context
	opts    rms.CopyOptions
	created int
	worst   uint32
	text    string
}

// note keeps status, with the message text, if it is worse than the
// worst so far.
func (run *copyRun) note(status uint32, text string) {
	rank := map[uint32]int{0: 1, 2: 2, 4: 3} // W, E, F

	if run.worst == 0 || rank[status&7] > rank[run.worst&7] {
		run.worst, run.text = status, text
	}
}

// report shows one file's result: HIGHVER before a copy made below a
// higher version, and a file whose output version was there OPENOUT over
// RMS$_FEX and NOTCOPIED, as VMS 7.1's COPY showed them (C.1, Y04, Y06).
func (run *copyRun) report(r rms.CopyResult) {
	c := run.c

	switch r.Kind {
	case rms.CopyExists:
		text := "COPY-E-OPENOUT, error opening " + r.FullDest + " as output\n" + ConditionLine(rmsFEX) +
			"\n%COPY-W-NOTCOPIED, " + r.FullSource + " not copied"
		c.Printf("%%%s\n", text)
		run.note(copyOpenOut|stsInhibitMsg, text)

		return
	case rms.CopyCopied:
		if r.HigherVersion {
			text := "COPY-W-HIGHVER, higher version of " + r.FullDest + " already exists"
			c.Printf("%%%s\n", text)
			run.note(copyHighVer, text)
		}

		run.created++
	}

	c.printCopyResult(r, run.opts)
}

// end finishes a COPY: with /LOG, more than one file made ends with the
// count (C01); the status is the worst message's, or failure's when one
// was shown, or SS$_NORMAL.
func (run *copyRun) end(failure error) error {
	c := run.c

	if run.opts.Log && !run.opts.Quiet && run.created > 1 {
		c.Printf("%%COPY-S-NEWFILES, %d files created\n", run.created)
	}

	if failure != nil {
		return vmserrors.InhibitMessage(failure)
	}

	if run.worst != 0 {
		return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: run.worst, Text: run.text})
	}

	// VMS 7.1's COPY leaves SS$_NORMAL (testdata/err113's FULL).
	if c.SetStatus != nil {
		c.SetStatus(ssNormal)
	}

	return nil
}

// concatenate copies specs' files, in order, into one output, destText:
// the first copied ("%COPY-S-COPIED", its version the output's), each
// other's records appended to it ("%COPY-S-APPENDED, in appended to out
// (n records)"), as VMS 7.1's COPY did with several inputs and an output
// naming one file (C.1). /CONFIRM asks COPY's question of the first and
// APPEND's of the rest (K09). An input not there is OPENIN and ends the
// command (Y18).
func (run *copyRun) concatenate(specs []string, destText string, sel rms.FileSelection) error {
	c := run.c

	var (
		out     *rms.DCLFile
		outName string
	)

	defer func() {
		if out != nil {
			_ = out.Close()
		}
	}()

	question := func(name string) string {
		if out == nil {
			return "COPY " + name + " to " + withVersionOf(c.expandedName(destText), name)
		}

		return "APPEND " + name + " to " + outName
	}

	for _, spec := range specs {
		if sel.Confirm.Quit() {
			break
		}

		err := c.ContainerSession.ReadSelectedFiles(spec, sel, question, func(f rms.SearchedFile) error {
			if out == nil {
				opts := run.opts
				opts.Selection = rms.FileSelection{}

				source, host := f.CopySource()

				results, err := c.ContainerSession.Copy(source, host, destText, false, opts)
				if err != nil {
					return copyOutputError{c.copyFailure(err, f.Name, destText)}
				}

				for _, r := range results {
					c.printCopyResult(r, run.opts)

					// A host input's result names its output in Dest
					// alone.
					outName = r.FullDest
					if outName == "" {
						outName = r.Dest
					}
				}

				// The output is one file made once: the making and the
				// appends are one revision, as on VMS, where COPY keeps
				// its output open (VMS 7.1's count after two inputs
				// was 1, testdata/fil211's A01).
				loc, err := c.ContainerSession.LocateOutput(outName, false)
				if err == nil {
					out, err = c.ContainerSession.OpenDCLFile(loc, rms.DCLAccess{Append: true, Continued: true})
				}

				if err != nil {
					return copyOutputError{FileFailure(err, outName)}
				}

				return nil
			}

			for _, r := range f.Records {
				if sts := out.Put(r); sts&1 == 0 {
					return copyOutputError{vmserrors.ConditionError{Status: sts, Text: "COPY-E-WRITEERR, error writing " + outName + "\n" + ConditionLine(sts)}}
				}
			}

			if run.opts.Log && !run.opts.Quiet {
				n := len(f.Records)
				c.Printf("%%COPY-S-APPENDED, %s appended to %s (%d record%s)\n", f.Name, outName, n, plural(uint32(n)))
			}

			return nil
		})

		if err == nil || rms.IsLeftOut(err) {
			continue
		}

		var outErr copyOutputError
		if errors.As(err, &outErr) {
			return outErr.err
		}

		return c.copyOpenIn(spec, err)
	}

	if c.SetStatus != nil {
		c.SetStatus(ssNormal)
	}

	return nil
}

// separate is COPY/NOCONCATENATE of specs' files to destText, an output
// naming one file: each its own, at its input's version, HIGHVER below a
// higher one, OPENOUT and NOTCOPIED where that version is there (C.1,
// Y04).
func (run *copyRun) separate(specs []string, destText string, sel rms.FileSelection) error {
	c := run.c

	question := func(name string) string {
		return "COPY " + name + " to " + withVersionOf(c.expandedName(destText), name)
	}

	for _, spec := range specs {
		if sel.Confirm.Quit() {
			break
		}

		err := c.ContainerSession.ReadSelectedFiles(spec, sel, question, func(f rms.SearchedFile) error {
			opts := run.opts
			opts.Selection = rms.FileSelection{}

			source, host := f.CopySource()

			results, err := c.ContainerSession.Copy(source, host, withVersionOf(destText, f.Name), false, opts)
			if err != nil {
				return copyOutputError{c.copyFailure(err, f.Name, destText)}
			}

			for _, r := range results {
				run.report(r)
			}

			return nil
		})

		if err == nil || rms.IsLeftOut(err) {
			continue
		}

		var outErr copyOutputError
		if errors.As(err, &outErr) {
			return outErr.err
		}

		return c.copyOpenIn(spec, err)
	}

	return run.end(nil)
}

// copyOutputError carries a failure that ends a concatenation.
type copyOutputError struct{ err error }

func (e copyOutputError) Error() string { return e.err.Error() }

// copyOpenIn is COPY's OPENIN for an input that finds no file, over RMS's
// reason, as VMS 7.1 said it in a concatenation (C.1, Y18).
func (c *Context) copyOpenIn(spec string, err error) error {
	missing := c.ContainerSession.NotFound(spec)
	if missing == nil {
		return c.copyFailure(err, spec, "")
	}

	text := "COPY-E-OPENIN, error opening " + missing.Name + " as input\n" + StatusLines(missing.Status, missing.STV)
	c.Printf("%%%s\n", text)

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: copyOpenIn, Text: text})
}

// withVersionOf is spec with file's version: "DUA1:[C]ONE.OUT;" and
// "DUA1:[W]V.TXT;4" give "DUA1:[C]ONE.OUT;4".
func withVersionOf(spec, file string) string {
	_, version, ok := strings.Cut(file[strings.LastIndexAny(file, "]>:")+1:], ";")
	if !ok {
		return spec
	}

	if i := strings.LastIndex(spec, ";"); i > strings.LastIndexAny(spec, "]>:") {
		spec = spec[:i]
	}

	return spec + ";" + version
}

// splitConcatenation splits a COPY input at its commas and plus signs,
// those outside quotes: each an input of a concatenation.
func splitConcatenation(text string) []string {
	var out []string

	for _, part := range splitListQuoted(text) {
		var (
			quoted bool
			start  int
		)

		for i, r := range part {
			switch {
			case r == '"':
				quoted = !quoted
			case r == '+' && !quoted:
				out = append(out, part[start:i])
				start = i + 1
			}
		}

		out = append(out, part[start:])
	}

	return unquoteElements(out)
}

// copyFailure is the error COPY reports for the failure, err, of a copy
// from sourceText to destText ("" when the output isn't known).
func (c *Context) copyFailure(err error, sourceText, destText string) error {
	if lnmErr := logicalNameFailure(err); lnmErr != nil {
		return lnmErr
	}

	// A device with no volume is OPENIN of the input, or OPENOUT of the
	// output, over RMS$_DEV for a device the system hasn't (RMS$_DNR for
	// one with nothing mounted), as VMS 7.1's COPY said it (testdata/
	// msg157's F02 and O01).
	var notMounted *rms.NotMountedError
	if errors.As(err, &notMounted) {
		if destText != "" && !c.onDevice(sourceText, notMounted.Device) {
			return c.fileMessage("COPY-E", "OPENOUT", err, destText, "")
		}

		return c.fileMessage("COPY-E", "OPENIN", err, sourceText, "")
	}

	// An input that isn't there is OPENIN with the name expanded, then
	// RMS$_FNF (RMS$_DNF and SS$_NOSUCHFILE for a directory that isn't
	// there), as VMS 7.1's COPY said it (testdata/msg157's F02); a
	// wildcard that matches nothing is SEARCHFAIL, as DELETE's and
	// TYPE's are.
	var notFound *rms.NotFoundError
	if errors.As(err, &notFound) && !hasWildcard(sourceText) {
		return c.fileMessage("COPY-E", "OPENIN", err, sourceText, "")
	}

	if errors.As(err, &notFound) {
		missing := c.ContainerSession.NotFound(sourceText)

		// A tape's search names its file as the tape does, MUA0:[]*.*;,
		// with RMS$_FNF, as TYPE's does; the name isn't a disk's.
		if notFound.Tape {
			missing = &rms.DCLFileError{Name: notFound.Spec, Status: vmsdef.Symbols["RMS$_FNF"]}
		}

		text := "COPY-E-SEARCHFAIL, error searching for " + missing.Name + "\n" + StatusLines(missing.Status, missing.STV)

		return vmserrors.ConditionError{Status: copySearchFail | stsInhibitMsg, Text: text}
	}

	var multiple *rms.MultipleMatchesError
	if errors.As(err, &multiple) {
		return vmserrors.Wrap(vmserrors.CLI_AMBIGUOUS, err, "file specification", sourceText)
	}

	// A file a tape refused at the create (write locked, or a longest
	// record its blocks can't hold) is OPENOUT over RMS's reason and the
	// ACP's, then NOTCOPIED, as VMS 7.1's COPY said (testdata/rms200's
	// C01 and F01); one that failed as it was written WRITEERR
	// (unconfirmed).
	var tapeWrite *rms.TapeWriteError
	if errors.As(err, &tapeWrite) {
		text := "COPY-E-WRITEERR, error writing " + tapeWrite.Spec + "\n" + ConditionLine(tapeWrite.Status())
		status := copyWriteErr

		if tapeWrite.Open {
			text = "COPY-E-OPENOUT, error opening " + tapeWrite.Spec + " as output\n" + ConditionLine(tapeWrite.Status())
			status = copyOpenOut
		}

		if stv := tapeWrite.STV(); stv != 0 {
			text += "\n" + ConditionLine(stv)
		}

		text += "\n%COPY-W-NOTCOPIED, " + tapeWrite.Source + " not copied"

		return vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: text}
	}

	// VMS's COPY never supersedes a file (unconfirmed against VMS:
	// the status, taken to be RMS$_FEX's, marked as shown).
	var exists *rms.OutputExistsError
	if errors.As(err, &exists) {
		text := "COPY-E-OPENOUT, error opening " + exists.Spec + " as output\n" + ConditionLine(rmsFEX)

		return vmserrors.ConditionError{Status: rmsFEX, Text: text}
	}

	// A refusal by the process's protection (docs/planning/PHASE-93 -
	// file protection.md, A.4): VMS 7.1's COPY said OPENOUT over
	// RMS$_PRV for an output it may not make, then NOTCOPIED for the
	// input. A directory it may not search is SEARCHFAIL, as TYPE's
	// is (unconfirmed: the probe didn't copy from one).
	if denied, ok := rms.IsDenied(err); ok && denied != nil {
		switch {
		case denied.Output:
			text := "COPY-E-OPENOUT, error opening " + denied.MessageName() + " as output\n" + ConditionLine(rmsPRV)
			if denied.Source != "" {
				text += "\n%COPY-W-NOTCOPIED, " + denied.Source + " not copied"
			}

			return vmserrors.ConditionError{Status: rmsPRV, Text: text}
		case denied.Host:
			// A host input the process may not use (vax.sysprv.host),
			// shown as a volume file it may not read is.
			text := "COPY-E-OPENIN, error opening " + denied.MessageName() + " as input\n" + ConditionLine(rmsPRV)

			return vmserrors.ConditionError{Status: rmsPRV, Text: text}
		case denied.Search:
			text := "COPY-E-SEARCHFAIL, error searching for " + c.expandedName(sourceText) + "\n" + ConditionLine(rmsPRV)

			return vmserrors.ConditionError{Status: rmsPRV, Text: text}
		}
	}

	var input *rms.InputOpenError
	if errors.As(err, &input) {
		// An input another opener kept COPY from: VMS 7.1's $STATUS was
		// COPY's OPENIN (testdata/shr155's W1, %X1067109A).
		if input.Status == rmsFLK {
			return lockedOpenIn(input.Spec, "COPY-E")
		}

		text := "COPY-E-OPENIN, error opening " + input.Spec + " as input\n" + ConditionLine(input.Status)

		return vmserrors.ConditionError{Status: input.Status, Text: text}
	}

	var hostToHost *rms.HostToHostError
	if errors.As(err, &hostToHost) {
		return vmserrors.Wrap(vmserrors.CLI_BADQUALIFIERCOMBO, rms.ExplainOwn(err, false), "SOURCE/HOST", "DESTINATION/HOST")
	}

	var records *rms.HostRecordsError
	if errors.As(err, &records) {
		return vmserrors.Wrap(vmserrors.CLI_BADQUALIFIER, rms.ExplainOwn(err, false), "RECORD_FORMAT")
	}

	// A specification RMS can't parse: SEARCHFAIL for the input's, as a
	// missing input's is, OPENOUT for the output's (unconfirmed which
	// VMS gives each).
	var bad *rms.NameError
	if errors.As(err, &bad) {
		text := "COPY-E-OPENOUT, error opening " + strings.ToUpper(bad.Spec) + " as output\n" + ConditionLine(bad.Status)
		if strings.EqualFold(bad.Spec, sourceText) {
			text = "COPY-E-SEARCHFAIL, error searching for " + strings.ToUpper(bad.Spec) + "\n" + ConditionLine(bad.Status)
		}

		return vmserrors.ConditionError{Status: bad.Status, Text: text}
	}

	// A volume with no room for the output. Given its input's blocks
	// as it is made, as VMS 7.1's COPY makes it, the copy fails at its
	// open: OPENOUT, RMS$_FUL, then NOTCOPIED for the input, no file
	// left, and COPY's OPENOUT the status (testdata/err113's FULL).
	// A volume that fills as the output is written (not seen on VMS)
	// is WRITEERR naming it, then RMS$_FUL.
	var full *rms.DeviceFullError
	if errors.As(err, &full) {
		if full.Open {
			text := "COPY-E-OPENOUT, error opening " + full.Spec + " as output\n" + ConditionLine(rmsFUL)
			if full.Source != "" {
				text += "\n%COPY-W-NOTCOPIED, " + full.Source + " not copied"
			}

			return vmserrors.ConditionError{Status: copyOpenOut | stsInhibitMsg, Text: text}
		}

		text := "COPY-E-WRITEERR, error writing " + full.Spec + "\n" + ConditionLine(rmsFUL)

		return vmserrors.ConditionError{Status: rmsFUL, Text: text}
	}

	// A file the volume couldn't make a header for: OPENOUT, RMS$_CRE
	// and its reason, then NOTCOPIED, as VMS 7.1 said it when its index
	// file's header was full (testdata/err113, round 2's HDRFULL).
	var created *rms.CreateError
	if errors.As(err, &created) {
		text := "COPY-E-OPENOUT, error opening " + created.Spec + " as output\n" +
			ConditionLine(created.Status()) + "\n" + ConditionLine(created.STV)
		if created.Source != "" {
			text += "\n%COPY-W-NOTCOPIED, " + created.Source + " not copied"
		}

		return vmserrors.ConditionError{Status: copyOpenOut | stsInhibitMsg, Text: text}
	}

	// A host input that isn't there (or whose directory isn't): OPENIN,
	// as for a volume's (testdata/msg157's F01), the path in quotes
	// (D.3).
	if path := strings.Trim(sourceText, `"`); c.ContainerSession.HostPath(path) {
		if _, serr := c.ContainerSession.HostStat(path); serr != nil {
			return fileConditionMessage("COPY-E", "OPENIN", c.hostFileCondition(serr, path, false))
		}
	}

	// An output in a directory that isn't there is OPENOUT over RMS$_DNF
	// and SS$_NOSUCHFILE (testdata/msg157's O01).
	if destText != "" {
		if cond := c.ContainerSession.Condition(err, destText, "", true); cond.Status == rmsDNF {
			return fileConditionMessage("COPY-E", "OPENOUT", cond)
		}
	}

	// A volume of a tape set that couldn't be loaded: SEARCHFAIL, as
	// TYPE's, over RMS$_FND and SS$_ABORT.
	if cond, ok := c.tapeVolumeAborted(err, sourceText, false); ok {
		return fileConditionMessage("COPY-E", "SEARCHFAIL", cond)
	}

	return vmserrors.Wrap(vmserrors.CLI_BADFILESPEC, err, sourceText)
}

// onDevice reports whether spec, a file specification, is on device, a
// device name as an *rms.NotMountedError gives it ("NOSUCHDEV:").
func (c *Context) onDevice(spec, device string) bool {
	name := c.expandedName(spec)

	i := strings.IndexByte(name, ':')
	if i < 0 {
		return false
	}

	trim := func(d string) string { return strings.ToUpper(strings.Trim(d, "_:")) }

	return trim(name[:i]) == trim(device)
}

// splitList splits text at its commas, those outside quotes, each
// element unquoted.
func splitList(text string) []string {
	return unquoteElements(splitListQuoted(text))
}

// unquoteElements removes the quotes around each of elements that a
// whole element is in, "a" as a, two inside standing for one, as DCL
// unquotes a value of its own: COPY "a","b" [] is a and b, as
// COPY "a" [] is a.
func unquoteElements(elements []string) []string {
	for i, e := range elements {
		t := strings.TrimSpace(e)
		if len(t) >= 2 && t[0] == '"' && t[len(t)-1] == '"' {
			elements[i] = strings.ReplaceAll(t[1:len(t)-1], `""`, `"`)
		}
	}

	return elements
}

// splitListQuoted splits text at its commas, those outside quotes,
// leaving each element as it is.
func splitListQuoted(text string) []string {
	var (
		out    []string
		quoted bool
		start  int
	)

	for i, r := range text {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ',' && !quoted:
			out = append(out, text[start:i])
			start = i + 1
		}
	}

	return append(out, text[start:])
}

// destTakesNames reports whether destText, COPY's output, takes each
// input's name: a wildcard in it, or no name at all (a device or a
// directory).
func destTakesNames(destText string) bool {
	return strings.ContainsAny(destText, "*%") || strings.HasSuffix(destText, "]") ||
		strings.HasSuffix(destText, ">") || strings.HasSuffix(destText, ":")
}

// copyFiles decides which side of the copy each name is on by the rules
// every command shares (rms.Session.Locate: /HOST, a VMS specification, a
// host path with "/" or "\", then the default directory's side), and
// copies. Without it a name like "./notes.txt" was taken for a file in
// the default directory of a volume (docs/planning/PHASE-69 - backup save
// sets.md, side finding 1).
func (c *Context) copyFiles(sourceText string, sourceHost bool, destText string, destHost bool, opts rms.CopyOptions) ([]rms.CopyResult, error) {
	// COPY NL: file is VMS's way to make an empty file: the null device
	// holds no files, so it isn't looked up as a volume is.
	if !sourceHost && nullDevice(sourceText) {
		dest, err := c.ContainerSession.LocateOutput(destText, destHost)
		if err != nil {
			return nil, err
		}

		return c.ContainerSession.CopyFromNull(dest, opts)
	}

	// COPY SYS$INPUT file makes a file of the process's input: in a
	// command procedure, the data lines after the command, and at the
	// terminal what is typed up to Ctrl/Z. SYS$INPUT is no file to look
	// up, so it is read as CREATE and TYPE read it (InputStream). The
	// output is found first: a COPY that can't make its file reads
	// nothing.
	if !sourceHost && c.InputStream != nil && c.InputStream(sourceText) {
		dest, err := c.ContainerSession.LocateOutput(destText, destHost)
		if err != nil {
			return nil, err
		}

		return c.ContainerSession.CopyFromInput(dest, c.readInputRecords(), opts)
	}

	// COPY TT: file, typed at the terminal, reads the same lines, and
	// names the terminal in full in its message.
	if !sourceHost && c.RTL != nil {
		if terminal, ok := c.RTL.TerminalFor(sourceText); ok {
			dest, err := c.ContainerSession.LocateOutput(destText, destHost)
			if err != nil {
				return nil, err
			}

			return c.ContainerSession.CopyFromStream(terminal, dest, c.readInputRecords(), opts)
		}
	}

	// COPY input NL: reads the input and throws it away.
	if !destHost && nullDevice(destText) {
		return c.ContainerSession.CopyToNull(sourceText, sourceHost, destText, opts)
	}

	// COPY input LPA0: prints the input (corevms's printdirect.go).
	if !destHost && !sourceHost && c.RTL != nil {
		if device, ok := c.RTL.PrinterFor(destText); ok {
			return c.copyToPrinter(sourceText, device, opts)
		}
	}

	source, err := c.ContainerSession.Locate(sourceText, sourceHost)
	if err != nil {
		return nil, err
	}

	dest, err := c.ContainerSession.LocateOutput(destText, destHost)
	if err != nil {
		// A host output the process may not make (vax.sysprv.host) is
		// shown as a volume one it may not make is, with the input not
		// copied.
		if denied, ok := rms.IsDenied(err); ok && denied != nil && denied.Host {
			denied.Source = sourceText
			if !source.Host {
				denied.Source = c.expandedName(sourceText)
			}
		}

		return nil, err
	}

	// A file on a labeled tape is copied record by record through the
	// tape ACP (rms's tapecopy.go).
	if source.Tape || dest.Tape {
		return c.ContainerSession.CopyTape(sourceText, source, destText, dest, opts)
	}

	return c.ContainerSession.Copy(sourceText, source.Host, destText, dest.Host, opts)
}

// copyFacility is COPY's facility number, which its own condition values
// carry (VMS 7.1's OPENOUT was %X106710A2, testdata/err113).
const copyFacility = 103

// copySearchFail is COPY's SEARCHFAIL condition value, an error (the
// shared message SHR$_SEARCHFAIL in COPY's facility), and copyOpenOut its
// OPENOUT, an error (VMS 7.1's %X106710A2, testdata/err113).
var (
	copySearchFail = uint32(copyFacility<<16) | vmsdef.LibrarySymbols["SHR$_SEARCHFAIL"]&^7 | 2
	copyOpenOut    = uint32(copyFacility<<16) | vmsdef.LibrarySymbols["SHR$_OPENOUT"]&^7 | 2
	copyWriteErr   = uint32(copyFacility<<16) | vmsdef.LibrarySymbols["SHR$_WRITEERR"]&^7 | 2
)

// copySyntax is COPY's refusal of a /PROTECTION code's letters,
// "%COPY-F-SYNTAX, error parsing 'Z'", as CREATE's is (unconfirmed: the
// probe gave COPY none).
func copySyntax(part string) error {
	status := uint32(copyFacility<<16) | vmsdef.LibrarySymbols["SHR$_SYNTAX"]&^7 | 4

	return vmserrors.ConditionError{Status: status, Text: "COPY-F-SYNTAX, error parsing '" + part + "'"}
}

// copyLogs says whether COPY reports each file it copied: only under /LOG,
// as VMS's COPY does, or govax's own /VERBOSE, and never under /QUIET
// (docs/planning/PHASE-113 - Fortran errata.md, subtask 11; until then
// govax said COPIED unless /NOLOG).
func copyLogs(opts rms.CopyOptions) bool {
	return (opts.Log || opts.Verbose) && !opts.Quiet
}

// printCopyResult prints whichever of the four "%COPY-..." line shapes
// r.Kind calls for — see Context.Copy's own doc comment for each one's
// exact wording and quiet/verbose gating. A host file is named in double
// quotes (docs/planning/PHASE-157 - normalized messages.md, D.3).
func (c *Context) printCopyResult(r rms.CopyResult, opts rms.CopyOptions) {
	source, dest := r.ShownSource(), r.ShownDest()

	switch r.Kind {
	case rms.CopyTested:
		c.Printf("%%COPY-I-TEST, would copy %s to %s\n", source, dest)

	case rms.CopyDirTested:
		c.Printf("%%COPY-I-TEST, would create directory for %s at %s\n", source, dest)

	case rms.CopyDirCreated:
		if opts.Verbose {
			c.Printf("%%COPY-I-COPYING, creating directory %s for %s\n", dest, source)
		}

		if copyLogs(opts) {
			c.Printf("%%COPY-S-COPIED, %s materialized as directory %s\n", source, dest)
		}

	default: // rms.CopyCopied
		if opts.Log && !opts.Quiet && r.RecordCopy {
			c.Printf("%%COPY-S-COPIED, %s copied to %s (%d record%s)\n", r.FullSource, r.FullDest, r.Records, plural(uint32(r.Records)))

			return
		}

		if opts.Log && !opts.Quiet && r.FullSource != "" {
			c.Printf("%%COPY-S-COPIED, %s copied to %s (%d block%s)\n", r.FullSource, r.FullDest, r.Blocks, plural(r.Blocks))

			return
		}

		if opts.Verbose {
			c.Printf("%%COPY-I-COPYING, copying %s to %s\n", source, dest)
		}

		if copyLogs(opts) {
			c.Printf("%%COPY-S-COPIED, %s copied to %s\n", source, dest)
		}

		if r.Warning != "" && opts.Verbose {
			c.Printf("%%COPY-W-NOTIME, %s\n", r.Warning)
		}
	}
}

// copyToPrinter is COPY of sourceText's files to the printer device: each
// written to it directly, as VMS 7.1's COPY to LPA0: printed (Phase 161,
// Decision 11). A file that can't be read is OPENIN over its reason.
func (c *Context) copyToPrinter(sourceText, device string, opts rms.CopyOptions) ([]rms.CopyResult, error) {
	files, err := c.ContainerSession.JobFilesFor(sourceText, "", "COPY", opts.Selection)
	if err != nil {
		return nil, err
	}

	var results []rms.CopyResult

	for _, f := range files {
		if opts.Test {
			results = append(results, rms.CopyResult{Kind: rms.CopyTested, Source: f.Name, Dest: device + ":"})

			continue
		}

		if st := c.RTL.CopyToPrinter(device, f); st&1 == 0 {
			return results, &rms.InputOpenError{Spec: f.Name, Status: st}
		}

		results = append(results, rms.CopyResult{
			Kind: rms.CopyCopied, Source: f.Name, Dest: device + ":", FullSource: f.Name, FullDest: device + ":",
			Blocks: uint32(f.Blocks), RecordCopy: true,
		})
	}

	return results, nil
}
