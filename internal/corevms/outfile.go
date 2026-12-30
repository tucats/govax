package corevms

import (
	"github.com/tucats/govax/internal/rms"
)

// SYS$OUTPUT and SYS$ERROR as an image's own files (docs/planning/PHASE-70 -
// traceback.md, subtask 8; docs/planning/PHASE-71 - process-permanent files.md,
// subtask 8).
//
// A process's SYS$OUTPUT and SYS$ERROR are normally process-permanent
// files (ppfstart.go, and DCL's), which LIB$PUT_OUTPUT and $PUTMSG reach
// through their entries. A name the image's DCL defined for it instead
// (DEFINE/USER_MODE SYS$OUTPUT file, then RUN) leads to no entry: on VMS
// LIB$PUT_OUTPUT's $CREATE of SYS$OUTPUT then makes the file, which the
// image holds open until its rundown, and a condition's message, which
// $PUTMSG writes through an open of its own, can't go there (testdata/
// tb70's part S; msgout.go). govax opens the file at the first record
// written to it, at its end, as the LIB$ manual's LIB$PUT_OUTPUT does, or
// makes it when there is none (variable-length records, carriage-return
// carriage control: rms.DCLAccess.Variable), keeps it open, and closes it
// at image rundown (closeImageOutput), so the next image's records go
// after this one's.

// outputFile is SYS$OUTPUT or SYS$ERROR as an image's file: the name it
// was opened for, and the open file.
type outputFile struct {
	spec string
	file *rms.DCLFile

	// held is set when the image wrote to the file itself (PutOutput): on
	// VMS it then has the file open, and $PUTMSG's own open of it fails.
	held bool
}

// processOutput is where one of the process's output names, SYS$OUTPUT
// or SYS$ERROR, sends records when it leads to no process-permanent file.
type processOutput struct {
	// name is the logical name, "SYS$OUTPUT" or "SYS$ERROR".
	name string

	// stream is the stream records go through when the name translates
	// to a mailbox or NL: (recdevice.go).
	stream *recordDevice

	// file is the file the image made, kept until its rundown.
	file *outputFile

	// failure is the status of the last open of the name that failed in a
	// process with no terminal, 0 after one that succeeded: with no
	// terminal for the line to go to instead, LIB$PUT_OUTPUT returns it
	// (putRecord), as VMS 7.1's did for an /OUTPUT name too long for the
	// volume (docs/planning/PHASE-174 - RUN process.md, D06A's RMS$_FNM).
	failure uint32
}

// putRecordFile writes record to out's file when its name translates to
// a file, reporting whether it did. A file that can't be made or written
// is no file: the line goes to the terminal, as it would with no
// SYS$OUTPUT.
func (env *Environment) putRecordFile(out *processOutput, record string) bool {
	f := env.openRecordFile(out)
	if f == nil {
		return false
	}

	return f.file.Put([]byte(record))&1 != 0
}

// openRecordFile returns out's file, opening it at its end or creating it
// the first time, or when out's name has come to name another (the one before
// is closed); nil when the name isn't defined in the process table, names
// a device that holds no files, or the file can't be made (a process
// with no terminal opens the undefined name itself); nil too when
// the name leads to a process-permanent file, open or closed, which is
// never the image's.
func (env *Environment) openRecordFile(out *processOutput) *outputFile {
	spec := env.processName(out.name)

	// A process with no terminal and the name not defined (RUN (Process)
	// given no /OUTPUT) opens the name itself as a file: VMS 7.1's
	// LIB$PUT_OUTPUT made SYS$OUTPUT. in the default directory, and the
	// processes after it wrote there too (docs/planning/PHASE-174 - RUN
	// process.md, A.7, 1).
	if spec == "" && env.noTerminal {
		spec = out.name + "."
	}

	if spec == "" || env.Session == nil || isPermanentString(env.processValue(out.name)) {
		return nil
	}

	if _, ok := env.permanentEntry(out.name); ok {
		return nil
	}

	if f := out.file; f != nil && f.spec == spec {
		return f
	}

	if device, st := env.deviceName(out.name); st == 0 && !env.isFileDevice(device) {
		return nil // a terminal, mailbox, or NL:
	}

	loc, err := env.Session.Locate(spec, false)
	if err != nil {
		env.noteOpenFailure(out, spec, err)

		return nil
	}

	// An existing file is opened at its end; only when there's none is one
	// made (the LIB$ manual's LIB$PUT_OUTPUT; VMS 7.1 put STR113's second
	// run after its first in STR113.TXT;1, testdata/err113).
	file, err := env.Session.OpenDCLFile(loc, rms.DCLAccess{Append: true, ShareRead: true, FileQuota: env.openFileQuota})
	if err != nil {
		file, err = env.Session.OpenDCLFile(loc, rms.DCLAccess{
			Write: true, ShareRead: true, Variable: true, FileQuota: env.openFileQuota,
		})
	}

	if err != nil {
		env.noteOpenFailure(out, spec, err)

		return nil
	}

	closeOutputFile(out)
	out.file = &outputFile{spec: spec, file: file}
	out.failure = 0

	return out.file
}

// noteOpenFailure keeps, in a process with no terminal, the status of
// err, the failed open or creation of out's file spec, as RMS reads it
// (rms.Session.Condition: RMS$_FNM for a bad name, RMS$_PRV, ...).
func (env *Environment) noteOpenFailure(out *processOutput, spec string, err error) {
	if env.noTerminal {
		out.failure = env.Session.Condition(err, spec, "", true).Status
	}
}

// closeOutputFile closes out's file, if it has one.
func closeOutputFile(out *processOutput) {
	if out.file != nil {
		_ = out.file.file.Close()
		out.file = nil
	}
}

// closeImageOutput is image rundown's step for the files the image has open
// (this file's opening comment), its SYS$INPUT file among them.
func (env *Environment) closeImageOutput() {
	closeOutputFile(&env.output)
	closeOutputFile(&env.errorOutput)

	if env.input != nil {
		_ = env.input.file.Close()
		env.input = nil
	}
}

// SYS$INPUT as an image's own file: a name the image's DCL defined for it (DEFINE/USER_MODE
// SYS$INPUT file, then RUN) leads to no process-permanent file, so LIB$GET_INPUT reads the
// file it names, opened at the first read and held until the image's rundown, as
// LIB$PUT_OUTPUT holds SYS$OUTPUT's (docs/planning/PHASE-86 - FORTRAN milestone.md).

// inputFile is the file SYS$INPUT named at the image's first read.
type inputFile struct {
	spec string
	file *rms.DCLFile
}

// inputFileRecord reads the next record of the file name leads to, truncated to maxLen
// bytes, when name is SYS$INPUT and leads to one. handled is false when it doesn't: the
// name isn't defined in the process table, leads to a process-permanent file, or names a
// device that holds no files (a terminal, say), and the caller reads the terminal. ok is
// false at the file's end, or if it can't be opened, which is the end of the input here:
// the caller has no other way to say it. Unconfirmed against VMS.
func (env *Environment) inputFileRecord(name string, maxLen int) (line string, ok, handled bool) {
	if name != "SYS$INPUT" || env.Session == nil {
		return "", false, false
	}

	spec := env.processName(name)
	if spec == "" || isPermanentString(env.processValue(name)) {
		return "", false, false
	}

	if _, permanent := env.permanentEntry(name); permanent {
		return "", false, false
	}

	if device, st := env.deviceName(name); st == 0 && !env.isFileDevice(device) {
		return "", false, false
	}

	if env.input == nil || env.input.spec != spec {
		if env.input != nil {
			_ = env.input.file.Close()
			env.input = nil
		}

		loc, err := env.Session.Locate(spec, false)
		if err != nil {
			return "", false, true
		}

		file, err := env.Session.OpenDCLFile(loc, rms.DCLAccess{Read: true, ShareRead: true})
		if err != nil {
			return "", false, true
		}

		env.input = &inputFile{spec: spec, file: file}
	}

	record, status := env.input.file.Get()
	if status&1 == 0 {
		return "", false, true
	}

	if len(record) > maxLen {
		record = record[:maxLen]
	}

	return string(record), true, true
}
