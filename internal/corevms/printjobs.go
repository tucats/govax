package corevms

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"

	"github.com/tucats/govax/internal/hostprint"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/symbiont"
	"github.com/tucats/govax/internal/vmsdef"
)

// Print jobs (docs/planning/PHASE-161 - print queues.md, Decisions 6, 8,
// 9, and 10; subtask 11).
//
// A started printer queue runs one job at a time. When settleJobs starts
// a print job, startPrintJob reads the job's files through RMS, by their
// file IDs and as the job's owner, and gives them to the queue's
// symbiont (internal/symbiont), which lays them out as VMS's print
// symbiont would have sent them to the printer. What it makes is divided
// into host files, one for each file of the job (and of each /JOB_COUNT
// copy), the job's own pages with its first and last; each is written to
// the printer's queue directory in turn and printed by the printer's host
// command (internal/hostprint) on a goroutine, so the VAX runs on while
// the host prints.
//
// The job controller learns that a command has ended at its next look at
// the time (pollPrintJobs, from pollQueueTimer, as it learns of an /AFTER
// time): a command that succeeded has its host file deleted and the next
// one printed; when none is left, the job completes. A command that
// failed ends the job with GOVAX-E-PRINTFAIL, its host file kept, and
// tells the operators (Decision 10). A file the symbiont couldn't open
// prints its error in place of its text and ends the job with that error
// (PSM-E-OPENIN), once what it printed has printed.
//
// A job ended while its command runs (STOP/QUEUE/ABORT, /REQUEUE,
// DELETE/ENTRY, STOP/QUEUE/RESET) leaves that command to finish, as VMS's
// symbiont lets a record it has sent print; the job's later host files
// aren't printed, and the job ends as the operation says. A paused queue
// holds its job between host files. govax's symbiont formats a whole job
// at once, so an operation never finds it between two records of a file,
// as VMS's may (govax's timing, unconfirmed).

// PrintHost is how this System's printers reach the host: the
// configuration they're read from (the vax.printer keys, Decision 4), the
// Runner that runs their commands (Decision 15: a test's records them,
// so no test prints), and the host's system, whose text files a host
// file's lines end as ("windows": CR LF). A System with no Settings
// prints with the platform's defaults; with no Runner, it writes no host
// file and runs no command, each file printed as if its command
// succeeded, so that nothing reaches the host unless the caller says how
// (cmd/govax gives the host's shell).
type PrintHost struct {
	Settings hostprint.Settings
	Runner   hostprint.Runner
	GOOS     string

	// Place is the profile's root and name, which place the queue
	// directories (docs/planning/PHASE-173 - profile roots.md).
	Place hostprint.Place
}

// hostFile is one host file of a print job: the VMS file it prints,
// and what it holds.
type hostFile struct {
	file int    // the job's file it prints
	spec string // that file's name, for the host file's
	data []byte
}

// printRun is one executing print job's progress.
type printRun struct {
	entry   int
	printer hostprint.Printer
	runner  hostprint.Runner

	// files are its host files, next the one to print next; failed is the
	// condition vector of the file the symbiont couldn't open, which ends
	// the job once the host files are printed.
	files  []hostFile
	next   int
	failed []uint32

	// The command running now: its host file's path, and how to end it.
	// done is set, with result, when it has ended (by the goroutine
	// running it, under mu).
	mu     sync.Mutex
	path   string
	cancel context.CancelFunc
	done   bool
	result hostprint.Result
}

// printerFor is the symbiont of the printer queue q: one for each queue,
// made when its first job prints after the queue starts, so its counts
// of files and jobs (the flag pages' border letter and digit) start again
// with the queue.
func (sys *System) printerFor(q *jobqueue.Queue, device *iodev.Device, banner string) *symbiont.Printer {
	if sys.printers == nil {
		sys.printers = map[string]*symbiont.Printer{}
	}

	p := sys.printers[q.Name]
	if p == nil {
		p = &symbiont.Printer{}
		sys.printers[q.Name] = p
	}

	// The device's and queue's settings are read again for each job:
	// SET PRINTER and SET QUEUE change them between jobs.
	p.Device = symbiont.Device{Name: "_" + sys.NodeName + "$" + device.Name + ":", Driver: symbiont.Driver{
		Lowercase: device.DevDepend&lpLower != 0, Width: int(device.DevBufSize),
	}}
	p.Banner = banner
	p.Queue = symbiont.Queue{
		Name: q.Name,
		// jobqueue's and symbiont's Pages and Switch number their values
		// alike: default (unset), none (off), all (on), one.
		DefaultFlag: symbiont.Pages(q.Defaults.Flag), DefaultBurst: symbiont.Pages(q.Defaults.Burst),
		DefaultTrailer: symbiont.Pages(q.Defaults.Trailer), DefaultNoFeed: q.Defaults.NoFeed,
		SeparateFlag: q.Separate.Flag, SeparateBurst: q.Separate.Burst, SeparateTrailer: q.Separate.Trailer,
	}

	return p
}

// defaultBanner is the flag pages' banner line when the printer's
// configuration gives none (Decision 8): govax's name and the VMS version
// it reports, in the mixed case VMS 7.1's own line was.
func defaultBanner() string { return "govax - OpenVMS VAX Version " + VersionString }

// startPrintJob starts the print job j, from the printer queue q, which
// the database d has just made executing (see this file's opening
// comment). It returns 0, or the condition the job ends with at once: a
// printer that's gone, or one whose configuration can't be used.
func (sys *System) startPrintJob(d *jobqueue.Database, q *jobqueue.Queue, j *jobqueue.Job) uint32 {
	device, found := sys.Devices.Find(q.Printer)
	if !found {
		return ssNoSuchDev
	}

	hp, err := hostprint.Resolve(q.Printer, sys.PrintHost.Settings, sys.PrintHost.Place)
	if err != nil {
		sys.printFailed(j, "", hostprint.Result{Status: 127, ErrorLine: err.Error()})

		return vmsdef.GovaxPrintFail
	}

	// /OPERATOR's message goes to the operators as the job starts; the
	// job prints without waiting (VMS 7.1's P86).
	if j.Operator != "" {
		if c := sys.jobController(); c != nil {
			c.opcomSend(opcClassCentral|opcClassPrinter, nil, "Message from user QUEUE_MANAGE on "+sys.NodeName,
				"%"+vmsdef.FormatMessage(vmsdef.Symbols["JBC$_REQUEST"], j.Queue, j.Name, j.User), j.Operator)
		}
	}

	banner := hp.Banner
	if banner == "" {
		banner = defaultBanner()
	}

	printer := sys.printerFor(q, device, banner)
	sj := sys.symbiontJob(d, j)

	pieces, failed := printer.Print(&sj)

	run := &printRun{entry: j.Entry, printer: hp, runner: sys.PrintHost.Runner}

	if failed != nil {
		run.failed = openFailure(failed)
	}

	crlf := sys.PrintHost.GOOS == "windows" || sys.PrintHost.GOOS == "" && runtime.GOOS == "windows"

	// Each run of pieces for one file of one copy is a host file.
	for start := 0; start < len(pieces); {
		end := start + 1
		for end < len(pieces) && pieces[end].File == pieces[start].File && pieces[end].Copy == pieces[start].Copy {
			end++
		}

		file := pieces[start].File
		run.files = append(run.files, hostFile{
			file: file, spec: j.Files[min(file, len(j.Files)-1)].Spec,
			data: printer.Host(pieces[start:end], crlf),
		})
		start = end
	}

	if sys.printing == nil {
		sys.printing = map[int]*printRun{}
	}

	sys.printing[j.Entry] = run
	run.printNext(d)

	return 0
}

// symbiontJob is the job j as the symbiont takes it: its pages' facts,
// its form, and its files, each read as j's owner when it prints.
func (sys *System) symbiontJob(d *jobqueue.Database, j *jobqueue.Job) symbiont.Job {
	sj := symbiont.Job{
		Name: j.Name, Entry: j.Entry, User: j.User, UIC: security.UIC(j.Owner).String(), Account: j.Account,
		Priority: j.Priority, Queue: j.Queue, Queued: j.Submitted, Started: j.Started, End: j.Started,
		Note: j.Note, Flag: symbiont.Pages(j.Flag), Burst: symbiont.Pages(j.Burst),
		Trailer: symbiont.Pages(j.Trailer), Feed: symbiont.Switch(j.Feed), JobCount: j.Count(),
	}

	if f := d.Form(j.Form); f != nil {
		sj.Form = symbiont.Form{
			Name: f.Name, Length: f.Length, Width: f.Width, Top: f.MarginTop, Bottom: f.MarginBottom,
			Left: f.MarginLeft, Right: f.MarginRight, Wrap: f.Wrap, Truncate: f.Truncate,
		}
	} else {
		sj.Form = symbiont.Form{Name: jobqueue.DefaultFormName, Length: 66, Width: 132, Bottom: 6, Truncate: true}
	}

	creds := security.SystemCredentials()
	if u, ok := sys.User(j.User); ok {
		maxSysGroup := uint32(0)
		if c := sys.jobController(); c != nil {
			maxSysGroup = c.Process.MaxSysGroup
		}

		creds = u.AccountCredentials(maxSysGroup)
	}

	for i := range j.Files {
		sj.Files = append(sj.Files, sys.symbiontFile(&j.Files[i], creds))
	}

	return sj
}

// symbiontFile is the job's file f as the symbiont prints it, read with
// creds.
func (sys *System) symbiontFile(f *jobqueue.File, creds security.Credentials) symbiont.File {
	device, name := jobFileDevice(f.Spec)

	sf := symbiont.File{
		NameType: name, Copies: f.CopyCount(), FirstPage: f.FirstPage, LastPage: f.LastPage,
		Header: f.Header, Space: f.Space, Passall: f.Passall, Feed: symbiont.Switch(f.Feed),
		Flag: symbiont.Switch(f.Flag), Burst: symbiont.Switch(f.Burst), Trailer: symbiont.Switch(f.Trailer),
		Info: symbiont.FileInfo{Name: f.Spec, FID: f.ID.String()},
	}

	// The file is read once, when the job starts printing; each copy
	// reads its records again from the start.
	var (
		read    *rms.PrintFile
		readErr error
		once    bool
	)

	load := func() (*rms.PrintFile, error) {
		if !once {
			once = true

			if sys.Mounts == nil {
				readErr = rms.ErrACPNotMounted
			} else {
				id := rms.FileID{Num: uint16(f.ID.Number), Nmx: uint8(f.ID.Number >> 16), Seq: f.ID.Sequence,
					Rvn: uint8(f.ID.RVN)}
				read, readErr = sys.Mounts.ReadPrintFile(creds, device, id)
			}

			if read != nil {
				sf.Info.Revised, sf.Info.Blocks, sf.Info.Owner = read.Revised, read.Blocks, read.Owner.String()
				sf.Info.Organization, sf.Info.Records, sf.Info.Longest = read.Organization, read.Format, read.Longest
			}
		}

		return read, readErr
	}

	// The pages need the file's facts before its text is read: read it
	// now.
	if p, err := load(); err == nil {
		sf.Control = symbiontControl(p.Control)
	}

	sf.Open = func() (symbiont.Reader, error) {
		p, err := load()
		if err != nil {
			return nil, &openError{spec: f.Spec, status: openStatus(err)}
		}

		return &printReader{records: p.Records}, nil
	}

	sf.Error = func(err error) []string {
		var oe *openError
		if !errors.As(err, &oe) {
			return []string{err.Error()}
		}

		return []string{"%" + vmsdef.FormatMessage(vmsdef.PSMOpenIn, oe.spec), "-" + vmsdef.FormatMessage(oe.status)}
	}

	return sf
}

// jobFileDevice is the device of a job's file ("DUA1") and its name and
// type and version ("REPORT.LIS;1"), from its spec,
// "_GOVAX$DUA1:[SMITH]REPORT.LIS;1".
func jobFileDevice(spec string) (device, name string) {
	device, rest, _ := strings.Cut(spec, ":")
	if i := strings.LastIndexByte(device, '$'); i >= 0 {
		device = device[i+1:]
	}

	device = strings.TrimPrefix(device, "_")

	if i := strings.LastIndexAny(rest, "]>"); i >= 0 {
		rest = rest[i+1:]
	}

	return device, rest
}

// symbiontControl is RMS's carriage control as the symbiont's.
func symbiontControl(c rms.PrintControl) symbiont.Control {
	switch c {
	case rms.PrintFortran:
		return symbiont.ControlFortran
	case rms.PrintPRN:
		return symbiont.ControlPrint
	case rms.PrintNone:
		return symbiont.ControlNone
	}

	return symbiont.ControlCR
}

// printReader gives a file's records to the symbiont.
type printReader struct {
	records []rms.PrintRecord
}

func (r *printReader) Next() (symbiont.Record, error) {
	if len(r.records) == 0 {
		return symbiont.Record{}, io.EOF
	}

	rec := r.records[0]
	r.records = r.records[1:]

	return symbiont.Record{Data: rec.Data, Prefix: rec.Prefix, Post: rec.Post, HasControlVFC: rec.HasControl}, nil
}

// openError is a job's file the symbiont couldn't open: PSM-E-OPENIN, and
// the reason (status).
type openError struct {
	spec   string
	status uint32
}

func (e *openError) Error() string { return "error opening " + e.spec + " as input" }

// openStatus is the condition RMS's error opening a job's file is: the
// file not there (deleted since it was queued) SS$_NOSUCHFILE, the owner
// unable to read it SS$_NOPRIV, as VMS 7.1's symbiont said for a file
// TESTER couldn't read (testdata/prt161's P40), its volume gone
// SS$_DEVNOTMOUNT.
func openStatus(err error) uint32 {
	switch {
	case errors.Is(err, rms.ErrNoPrivilege):
		return vmsdef.Symbols["SS$_NOPRIV"]
	case errors.Is(err, rms.ErrACPNoSuchFile):
		return vmsdef.Symbols["SS$_NOSUCHFILE"]
	case errors.Is(err, rms.ErrACPNotMounted):
		return vmsdef.Symbols["SS$_DEVNOTMOUNT"]
	}

	return vmsdef.Symbols["RMS$_FNF"]
}

// openFailure is the condition vector a job that couldn't open a file
// ends with: PSM-E-OPENIN and its reason, as SHOW ENTRY shows a job
// VMS 7.1 retained on error.
func openFailure(err error) []uint32 {
	var oe *openError
	if errors.As(err, &oe) {
		return []uint32{vmsdef.PSMOpenIn, oe.status}
	}

	return []uint32{vmsdef.PSMOpenIn}
}

// printNext writes the run's next host file and starts its command; d is
// the database, the job's file it prints recorded in it.
func (r *printRun) printNext(d *jobqueue.Database) {
	hf := r.files[r.next]
	r.next++

	_ = d.SetJobFile(r.entry, hf.file)

	r.mu.Lock()
	r.done, r.result, r.path = false, hostprint.Result{}, ""
	r.mu.Unlock()

	if r.runner == nil {
		r.finish("", hostprint.Result{Started: true})

		return
	}

	name, typ := hostFileParts(hf.spec)

	f, p, err := r.printer.Create(queuePrefix(d, r.entry), name, typ)
	if err == nil {
		_, err = f.Write(hf.data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}

	if err != nil {
		r.finish(p, hostprint.Result{Status: 127, ErrorLine: err.Error()})

		return
	}

	ctx, cancel := context.WithCancel(context.Background())

	r.mu.Lock()
	r.path, r.cancel = p, cancel
	r.mu.Unlock()

	printer, runner := r.printer, r.runner

	go func() {
		res := printer.Print(ctx, runner, p)
		r.finish(p, res)
	}()
}

// finish records that the command for the host file at path has ended.
func (r *printRun) finish(path string, res hostprint.Result) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.path, r.done, r.result = path, true, res
}

// ended is the command's end, if it has ended.
func (r *printRun) ended() (path string, res hostprint.Result, done bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.path, r.result, r.done
}

// queuePrefix is the queue's name for its job entry's host files.
func queuePrefix(d *jobqueue.Database, entry int) string {
	if j := d.Job(entry); j != nil {
		return j.Queue
	}

	return ""
}

// hostFileParts are a VMS file's name and type, without version, for its
// host file's name: "REPORT", "LIS".
func hostFileParts(spec string) (name, typ string) {
	_, file := jobFileDevice(spec)
	file, _, _ = strings.Cut(file, ";")
	name, typ, _ = strings.Cut(file, ".")

	return name, typ
}

// pollPrintJobs is the job controller's look at the print jobs (see this
// file's opening comment): each whose command has ended goes on, or ends.
func (sys *System) pollPrintJobs() {
	sys.pollDirectPrints()

	var ended []int

	for entry, run := range sys.printing {
		if _, _, done := run.ended(); done {
			ended = append(ended, entry)
		}
	}

	if len(ended) == 0 || sys.queues.Path() == "" {
		return
	}

	for _, entry := range ended {
		sys.printEnded(entry)
	}
}

// printEnded goes on with the print job entry, whose command has ended.
func (sys *System) printEnded(entry int) {
	run := sys.printing[entry]
	path, res, _ := run.ended()
	now := goTime(sys.now())

	var (
		final  jobqueue.Job
		status uint32
		over   bool
	)

	_ = sys.updateJobs(func(d *jobqueue.Database) error {
		j := d.Job(entry)
		if j == nil || j.Status != jobqueue.JobExecuting {
			delete(sys.printing, entry)

			return nil
		}

		q := d.Queue(j.Queue)
		snapshot := *j

		switch {
		case !res.Succeeded():
			// The host file stays; the job ends with the failure.
			sys.printFailed(j, path, res)
			status, over = vmsdef.GovaxPrintFail, true
			d.FinishVector(entry, []uint32{vmsdef.GovaxPrintFail}, now)
		case j.Ending != 0 || j.Requeue != nil || j.Deleting:
			// Ended while it printed: what printed has printed.
			status, over = j.Ending, j.Requeue == nil
			d.Finish(entry, j.Ending, now)
		case run.next < len(run.files):
			if q != nil && q.State == jobqueue.QueuePaused {
				return nil // held between files until the queue goes on
			}

			run.printNext(d)

			return nil
		case run.failed != nil:
			status, over = run.failed[0], true
			d.FinishVector(entry, run.failed, now)
		default:
			status, over = ssNormal, true
			d.Finish(entry, ssNormal, now)
		}

		final = snapshot
		delete(sys.printing, entry)

		return nil
	})

	if !over {
		return
	}

	if c := final.Ending; c != 0 {
		status = c
	}

	sys.recordJobEnd(&final, status)
	sys.afterPrintJob(&final, status)
}

// afterPrintJob is what a print job's end does beyond the database:
// /NOTIFY tells the user. (Its /DELETE files go when it leaves its
// queue, deletePrinted; the job controller deletes them, govax's choice,
// unconfirmed: on VMS PRINT/DELETE needs the user's delete access at
// PRINT.)
func (sys *System) afterPrintJob(j *jobqueue.Job, status uint32) {
	sys.notifyJob(j, status)
}

// printFailed tells the operators that the job j's host command failed
// (Decision 10), from the job controller (j nil for a direct write's):
//
//	%GOVAX-E-PRINTFAIL, host print command failed
//	-GOVAX-I-EXITSTATUS, the command's exit status was 1
//	-GOVAX-I-PRINTJOB, job MYJOB (queue SYS$PRINT, entry 412) not printed
//	-GOVAX-I-HOSTFILE, host file "/tmp/govax-lpa0-queue/SYS_PRINT-MYJOB.LOG" kept
//	-GOVAX-I-REASON, lp: Error - The printer or class does not exist.
func (sys *System) printFailed(j *jobqueue.Job, hostPath string, res hostprint.Result) {
	c := sys.jobController()
	if c == nil {
		return
	}

	lines := []string{"%" + vmsdef.FormatMessage(vmsdef.GovaxPrintFail)}

	// A command that couldn't start has no exit status of its own.
	if res.Started {
		lines = append(lines, "-"+vmsdef.FormatMessage(vmsdef.GovaxExitStatus, uint64(res.Status)))
	}

	// A direct write to the printer (printdirect.go) has no job.
	if j != nil {
		lines = append(lines, "-"+vmsdef.FormatMessage(vmsdef.GovaxPrintJob, j.Name, j.Queue, uint64(j.Entry)))
	}

	if hostPath != "" {
		lines = append(lines, "-"+vmsdef.FormatMessage(vmsdef.GovaxHostFile, fmt.Sprintf("%q", hostPath)))
	}

	if res.ErrorLine != "" {
		lines = append(lines, "-GOVAX-I-REASON, "+res.ErrorLine)
	}

	c.opcomSend(opcClassCentral|opcClassPrinter, nil, append([]string{"Message from user JOB_CONTROL on " + sys.NodeName}, lines...)...)
}

// stopPrinting ends the commands of the print jobs this System prints
// (a session's end: EndSessionJobs requeues the jobs).
func (sys *System) stopPrinting() {
	for entry, run := range sys.printing {
		run.mu.Lock()
		if run.cancel != nil {
			run.cancel()
		}
		run.mu.Unlock()

		delete(sys.printing, entry)
	}
}
