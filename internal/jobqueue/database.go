package jobqueue

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tucats/govax/internal/security"
)

// Version is the file's format: Parse refuses a file of another, so a
// later govax that changes the format can say so rather than misread it.
// Version 2 (Phase 161, Decision 12) added printer and generic queues,
// forms, print jobs' and their files' options, and a job's condition
// vector; Parse reads a Version 1 file as Version 2 (version1.go), and
// Save writes Version 2.
const Version = 2

// MaxEntry is the highest entry number the manager gives a job, VMS's
// default (the phase doc's A.1): after it, numbering starts again at 1,
// passing over numbers still in use.
const MaxEntry = 999

// The limits a queue's and a job's fields have (the phase doc's A.4).
const (
	MaxQueueName  = 31  // a longer name is JBC$_INVPARLEN
	MaxJobLimit   = 255 // /JOB_LIMIT is 1 to 255
	MaxPriority   = 31  // /BASE_PRIORITY is 0 to 31
	MaxJobPrio    = 255 // a job's /PRIORITY is 0 to 255
	MaxParameters = 8   // P1 to P8
	MaxParameter  = 255 // the longest parameter
	MaxJobName    = 39  // /NAME's longest
	DefaultJobPri = 100 // a job's /PRIORITY when none is given
	MaxCopies     = 255 // /COPIES and /JOB_COUNT are 1 to 255
	MaxConditions = 3   // a job's condition vector holds three
)

// Database is the whole queue database: the manager's state, every queue,
// and every job, with the counters that number entries and order
// submissions. Its methods are the rules (queue.go, job.go); the caller
// saves it after changing it (Update does both under the file's lock).
type Database struct {
	// Version is the file's format, Version.
	Version int `json:"version"`

	// Manager is the queue manager's state.
	Manager Manager `json:"manager"`

	// NextEntry is the entry number the next job is given, unless in use.
	NextEntry int `json:"next_entry"`

	// NextSequence orders submissions: each job takes the next, so jobs of
	// equal priority run in the order they were submitted even after the
	// entry numbers wrap.
	NextSequence int64 `json:"next_sequence"`

	// Queues are the queues, in order of name.
	Queues []*Queue `json:"queues"`

	// Jobs are the jobs, in order of entry number.
	Jobs []*Job `json:"jobs"`

	// Characteristics are the characteristics DEFINE/CHARACTERISTIC
	// defined, in order of name (characteristics.go).
	Characteristics []Characteristic `json:"characteristics,omitempty"`

	// Forms are the forms, in order of name, DEFAULT always among them
	// (forms.go).
	Forms []Form `json:"forms"`

	// released are the printed jobs removed since TakeReleased last
	// took them, whose /DELETE files are the caller's to delete. They
	// aren't saved: the caller takes them in the update that removed
	// them.
	released []*Job
}

// Manager is the queue manager's state (SHOW QUEUE/MANAGER).
type Manager struct {
	// State is whether the manager was last started or stopped.
	State ManagerState `json:"state"`

	// Directory is START/QUEUE/MANAGER's directory, kept and shown but
	// not used: the database is this file (Decision 3).
	Directory string `json:"directory,omitempty"`

	// Started is when the manager was last started.
	Started time.Time `json:"started,omitzero"`
}

// Queue is one queue: a batch queue, a printer queue, or a generic
// printer queue (Kind). The fields from WSDefault to CPUMaximum are a
// batch queue's alone, and those from Device on a printer queue's or a
// generic queue's (Queue.check).
type Queue struct {
	// Name is the queue's name, 1 to 31 letters, digits, "$", and "_".
	Name string `json:"name"`

	// Kind is what the queue runs; a Version 1 file's queues are batch
	// queues.
	Kind QueueKind `json:"kind"`

	// State is the queue's state.
	State QueueState `json:"state"`

	// Node is the node the queue was last started on; until it is first
	// started it has none, and SHOW QUEUE names no node.
	Node string `json:"node,omitempty"`

	// Description is /DESCRIPTION's text.
	Description string `json:"description,omitempty"`

	// JobLimit is how many jobs the queue runs at once, 1 to 255; a
	// printer or generic queue's is 1.
	JobLimit int `json:"job_limit"`

	// BasePriority is the base priority (and authorized priority) its
	// jobs' processes get, 0 to 31.
	BasePriority int `json:"base_priority"`

	// Owner is the queue's owner UIC.
	Owner UIC `json:"owner"`

	// Protection is the queue's protection code.
	Protection Protection `json:"protection"`

	// ACL is the queue's access control list.
	ACL []ACE `json:"acl,omitempty"`

	// WSDefault, WSQuota, and WSExtent are the queue's working-set
	// values in pages, 0 when not given.
	WSDefault int `json:"wsdefault,omitempty"`
	WSQuota   int `json:"wsquota,omitempty"`
	WSExtent  int `json:"wsextent,omitempty"`

	// CPUDefault is the CPU limit its jobs get when they give none, and
	// CPUMaximum the most a job may ask for; 0 when not given.
	CPUDefault CPUTime `json:"cpudefault,omitzero"`
	CPUMaximum CPUTime `json:"cpumaximum,omitzero"`

	// Retain is which ended jobs the queue keeps.
	Retain Retain `json:"retain,omitzero"`

	// Characteristics are the queue's characteristics, by number, in
	// increasing order (characteristics.go). A number needn't have a
	// name: /CHARACTERISTICS takes either.
	Characteristics []int `json:"characteristics,omitempty"`

	// Device is a printer queue's printer, /ON's device as the caller
	// keeps it ("LPA0:"), "" when none was given (START/QUEUE is then
	// SS$_IVDEVNAM). Several queues may name one device; only one of
	// them may be started.
	Device string `json:"device,omitempty"`

	// Printer is the physical device a printer queue was last started on,
	// its Device found through its logical names ("LPA0"): the name by
	// which one started queue holds a printer (DeviceQueue).
	Printer string `json:"printer,omitempty"`

	// Form is the form mounted on a printer queue (/FORM_MOUNTED), and
	// DefaultForm the form its jobs get when they ask for none
	// (/DEFAULT=FORM=); both DEFAULT on a new printer queue.
	Form        string `json:"form,omitempty"`
	DefaultForm string `json:"default_form,omitempty"`

	// Defaults is a printer queue's /DEFAULT: the file options a job gets
	// when it gives none.
	Defaults Defaults `json:"defaults,omitzero"`

	// Separate is a printer queue's /SEPARATE: the job pages every job
	// gets, whatever it asks.
	Separate Separate `json:"separate,omitzero"`

	// Generic is a generic queue's printer queues (/GENERIC=(...)); with
	// none, any printer queue not NoEnableGeneric takes its jobs.
	Generic []string `json:"generic,omitempty"`

	// NoEnableGeneric is a printer queue's /NOENABLE_GENERIC: a generic
	// queue naming no queues passes it no jobs.
	NoEnableGeneric bool `json:"no_enable_generic,omitempty"`

	// Processor is /PROCESSOR's symbiont, kept to be shown: Processor,
	// the only one govax has (Decision 1), or "" when not given.
	Processor string `json:"processor,omitempty"`

	// NoRecordBlocking is /NORECORD_BLOCKING, and NoSizeSchedule
	// /SCHEDULE=NOSIZE (a printer queue takes smaller jobs first by
	// default).
	NoRecordBlocking bool `json:"no_record_blocking,omitempty"`
	NoSizeSchedule   bool `json:"no_size_schedule,omitempty"`

	// BlockMinimum and BlockMaximum are /BLOCK_LIMIT's sizes: a job of
	// fewer or more blocks waits. 0 is no limit.
	BlockMinimum int `json:"block_minimum,omitempty"`
	BlockMaximum int `json:"block_maximum,omitempty"`

	// Lowercase says the queue's printer prints lower case, as the
	// manager found it when it last started the queue: a /LOWERCASE job
	// waits on a queue without it (A.4's J23).
	Lowercase bool `json:"lowercase,omitempty"`
}

// Processor is the one symbiont govax has, VMS's print symbiont's name.
const Processor = "PRTSMB"

// Defaults is a printer queue's /DEFAULT: whether its jobs' files are
// paginated (FEED, the default, or NOFEED) and the file pages they get
// (FLAG, BURST, TRAILER, each =ALL or =ONE), when a job doesn't say.
type Defaults struct {
	NoFeed  bool  `json:"no_feed,omitempty"`
	Flag    Pages `json:"flag,omitzero"`
	Burst   Pages `json:"burst,omitzero"`
	Trailer Pages `json:"trailer,omitzero"`
}

// Separate is a printer queue's /SEPARATE: the job flag, burst, and
// trailer pages around every job.
type Separate struct {
	Flag    bool `json:"flag,omitempty"`
	Burst   bool `json:"burst,omitempty"`
	Trailer bool `json:"trailer,omitempty"`
}

// NewQueue returns a batch queue named name with VMS's defaults: a job
// limit of 1, base priority 4, owner [SYSTEM], (S:M,O:D,G:R,W:S),
// stopped.
func NewQueue(name string) *Queue { return NewQueueOf(name, KindBatch) }

// NewQueueOf returns a queue of kind kind named name with VMS's defaults
// (the phase doc's A.4): a batch queue's as NewQueue says; a printer
// queue's the same, with form DEFAULT mounted and its default; a generic
// queue's the same, with no forms.
func NewQueueOf(name string, kind QueueKind) *Queue {
	q := &Queue{
		Name:         name,
		Kind:         kind,
		State:        QueueStopped,
		JobLimit:     1,
		BasePriority: 4,
		Owner:        SystemUIC,
		Protection:   DefaultProtection,
	}

	if kind == KindPrinter {
		q.Form, q.DefaultForm = DefaultFormName, DefaultFormName
	}

	return q
}

// Profile is the queue's protection as internal/security's rule takes
// it: its owner, code, and ACL.
func (q *Queue) Profile() security.Profile {
	acl := make([]security.ACE, 0, len(q.ACL))
	for _, a := range q.ACL {
		acl = append(acl, security.DecodeACE(a))
	}

	return security.Profile{
		Owner:      security.UIC(q.Owner),
		Protection: security.Protection(q.Protection),
		ACL:        acl,
		Name:       q.Name,
	}
}

// Started reports whether the queue is started in VMS's sense: running,
// paused, or stopping, anything but stopped.
func (q *Queue) Started() bool { return q.State != QueueStopped }

// File is one of a job's files: a batch job's command procedure, or a
// print job's file to print with its options (PRINT's positional
// qualifiers, given after the file or, before every file, to each).
type File struct {
	// Spec is the file's full name, "_GOVAX$DUA1:[000000]BAT98OK.COM;1".
	Spec string `json:"spec"`

	// ID is the file's file ID, by which the job holds it.
	ID FileID `json:"id"`

	// Directory is its directory's file ID, its header's back link, for
	// $GETQUI's FILE_IDENTIFICATION; zero in a job queued before it was
	// kept.
	Directory FileID `json:"directory,omitzero"`

	// Blocks is the file's size in blocks when it was queued.
	Blocks int `json:"blocks,omitempty"`

	// Copies is /COPIES, 1 to 255; 0 (a batch job's file) is 1.
	Copies int `json:"copies,omitempty"`

	// FirstPage and LastPage are /PAGES's range, 0 when not given.
	FirstPage int `json:"first_page,omitempty"`
	LastPage  int `json:"last_page,omitempty"`

	// Header is /HEADER, Space /SPACE (double spacing), Passall
	// /PASSALL, Delete /DELETE (the file deleted when its job leaves the
	// queue, Decision 13).
	Header  bool `json:"header,omitempty"`
	Space   bool `json:"space,omitempty"`
	Passall bool `json:"passall,omitempty"`
	Delete  bool `json:"delete,omitempty"`

	// Feed is the file's /[NO]FEED, Flag, Burst, and Trailer its own
	// /[NO]FLAG, /[NO]BURST, and /[NO]TRAILER; each SwitchDefault leaves
	// it to the job and its queue.
	Feed    Switch `json:"feed,omitzero"`
	Flag    Switch `json:"flag,omitzero"`
	Burst   Switch `json:"burst,omitzero"`
	Trailer Switch `json:"trailer,omitzero"`
}

// CopyCount is the file's /COPIES, 1 when not given.
func (f *File) CopyCount() int { return max(f.Copies, 1) }

// Job is one job: a batch job, or a print job (a job in a printer or
// generic queue, or PRINTed to a batch queue). The fields from Form on
// are a print job's.
type Job struct {
	// Entry is the job's entry number, unique among the manager's jobs.
	Entry int `json:"entry"`

	// Sequence orders it among jobs submitted (Database.NextSequence).
	Sequence int64 `json:"sequence"`

	// Name is the job's name: /NAME, or its first file's name.
	Name string `json:"name"`

	// Queue is the name of the queue it is in.
	Queue string `json:"queue"`

	// User is the username it runs as, and Owner that user's UIC: the
	// owner its queue's protection is checked against for it.
	User  string `json:"user"`
	Owner UIC    `json:"owner"`

	// Account is that user's account name, the authorization file's
	// (JIB$T_ACCOUNT; $GETQUI's QUI$_ACCOUNT_NAME).
	Account string `json:"account,omitempty"`

	// Status is the job's state.
	Status JobStatus `json:"status"`

	// Files are its command procedures, run in order.
	Files []File `json:"files"`

	// Parameters are P1 to P8, given to every file.
	Parameters []string `json:"parameters,omitempty"`

	// LogFile is /LOG_FILE's name, "" for the default
	// (SYS$LOGIN:jobname.LOG); NoLog is /NOLOG_FILE.
	LogFile string `json:"log_file,omitempty"`
	NoLog   bool   `json:"no_log,omitempty"`

	// Keep is /KEEP, NoKeep /NOKEEP, NoPrinter /NOPRINTER, and LogQueue
	// /PRINTER's queue ("" for SYS$PRINT): a batch job's log is printed
	// there when the job ends, /DELETE unless /KEEP, or, /NOPRINTER, kept
	// unless /NOKEEP (Decision 13).
	Keep      bool   `json:"keep,omitempty"`
	NoKeep    bool   `json:"no_keep,omitempty"`
	NoPrinter bool   `json:"no_printer,omitempty"`
	LogQueue  string `json:"log_queue,omitempty"`

	// After is /AFTER's time, zero when none.
	After time.Time `json:"after,omitzero"`

	// Priority is the job's place in its queue, 0 to 255 (not its
	// process's priority).
	Priority int `json:"priority"`

	// CPUTime is /CPUTIME, 0 when not given.
	CPUTime CPUTime `json:"cputime,omitzero"`

	// WSDefault, WSQuota, and WSExtent are the job's working-set values,
	// 0 when not given.
	WSDefault int `json:"wsdefault,omitempty"`
	WSQuota   int `json:"wsquota,omitempty"`
	WSExtent  int `json:"wsextent,omitempty"`

	// Restart is /RESTART: requeued, not ended, when the session running
	// it ends.
	Restart bool `json:"restart,omitempty"`

	// Local is set when the job was submitted by a local process, the
	// console's or the system's, not one a remote login started: a batch
	// job's process is remote unless it is (docs/planning/PHASE-186 -
	// host lockdown.md, D.2). An entry with none, from an older queue
	// file, is remote.
	Local bool `json:"local,omitempty"`

	// Retain is the job's /RETAIN, RetainDefault for its queue's, and
	// RetainUntil /RETAIN=UNTIL's time.
	Retain      Retain    `json:"retain,omitzero"`
	RetainUntil time.Time `json:"retain_until,omitzero"`

	// Notify is /NOTIFY, Note /NOTE's text, Delete a batch job's /DELETE
	// (its files deleted after the job; a print job's are each file's).
	Notify bool   `json:"notify,omitempty"`
	Note   string `json:"note,omitempty"`
	Delete bool   `json:"delete,omitempty"`

	// Submitted, Started, and Completed are when the job was submitted,
	// last started, and ended.
	Submitted time.Time `json:"submitted"`
	Started   time.Time `json:"started,omitzero"`
	Completed time.Time `json:"completed,omitzero"`

	// CompletedQueue is the queue it ended on.
	CompletedQueue string `json:"completed_queue,omitempty"`

	// Conditions is how it ended, a condition vector of up to three
	// values (Decision 12, after A.6): its last file's status, or the
	// reason it was ended (JBC$_JOBABORT, JBC$_QUERESET); a print job's
	// failure is the symbiont's condition and then its reasons, as SHOW
	// ENTRY shows them. A Version 1 file's one condition is the first.
	Conditions []uint32 `json:"conditions,omitempty"`

	// Ending is the condition an executing job is being ended with, by
	// DELETE/ENTRY, STOP/QUEUE/ENTRY, or STOP/QUEUE/RESET: Finish gives
	// it as the job's status whatever the process's own was.
	Ending uint32 `json:"ending,omitempty"`

	// Deleting says DELETE/ENTRY is ending the executing job: it is
	// removed when it ends, whatever /RETAIN says.
	Deleting bool `json:"deleting,omitempty"`

	// Requeue, while the job executes, asks that it be requeued when its
	// run ends (STOP/QUEUE/REQUEUE).
	Requeue *Requeue `json:"requeue,omitempty"`

	// RestartValue is the last SET RESTART_VALUE, BATCH$RESTART in a
	// restarted run.
	RestartValue string `json:"restart_value,omitempty"`

	// Restarted says the job's next run is a restart ($RESTART "TRUE"),
	// and Checkpointed that it has a restart value to go on from.
	Restarted    bool `json:"restarted,omitempty"`
	Checkpointed bool `json:"checkpointed,omitempty"`

	// File is the index in Files of the file the job runs, or, after a
	// run that was requeued, the file its restart begins with: a restart
	// goes on from the file it stopped in (govax's choice, unconfirmed:
	// the probe's restarted jobs had one file each).
	File int `json:"file,omitempty"`

	// PID is the executing job's process, known only to the session
	// running it; it isn't saved.
	PID uint32 `json:"-"`

	// Form is a print job's form: /FORM, or when it gives none its
	// queue's default form, as Submit gives it. A job in a batch queue
	// has none.
	Form string `json:"form,omitempty"`

	// Characteristics are the characteristics the job needs its queue to
	// have (/CHARACTERISTICS), by number in increasing order: until it
	// has them all the job waits.
	Characteristics []int `json:"characteristics,omitempty"`

	// JobCount is /JOB_COUNT, how many times the whole job prints, 1 to
	// 255; 0 (a batch job's) is 1.
	JobCount int `json:"job_count,omitempty"`

	// Operator is /OPERATOR's message, sent to the operator when the job
	// starts.
	Operator string `json:"operator,omitempty"`

	// Lowercase is /LOWERCASE: the job waits for a printer that prints
	// lower case.
	Lowercase bool `json:"lowercase,omitempty"`

	// Feed is /[NO]FEED given before the files, and Flag, Burst, and
	// Trailer /FLAG, /BURST, and /TRAILER so given (=ALL or =ONE): the
	// job's own choice for its files, the queue's /DEFAULT deciding what
	// it leaves.
	Feed    Switch `json:"feed,omitzero"`
	Flag    Pages  `json:"flag,omitzero"`
	Burst   Pages  `json:"burst,omitzero"`
	Trailer Pages  `json:"trailer,omitzero"`

	// Print says PRINT (or $SNDJBC's job functions for a printer queue)
	// made the job: a print job, whichever queue it is in. Its Restart
	// is on unless /NORESTART, and SHOW ENTRY shows its options as a
	// print job's (/NORESTART, not /RESTART=queue).
	Print bool `json:"print,omitempty"`

	// Printed says the print job has printed: it ended on a printer
	// queue with a success. Its /DELETE files are deleted when it leaves
	// the queue (Database.TakeReleased), at once or, retained, when it
	// is deleted; a job deleted before it printed leaves them (A.4's
	// L05A, A.6's C04).
	Printed bool `json:"printed,omitempty"`
}

// Condition is the first value of the job's condition vector, 0 for
// none.
func (j *Job) Condition() uint32 {
	if len(j.Conditions) == 0 {
		return 0
	}

	return j.Conditions[0]
}

// Count is the job's /JOB_COUNT, 1 when not given.
func (j *Job) Count() int { return max(j.JobCount, 1) }

// Size is the job's size in blocks, as SHOW QUEUE shows it and a queue
// that schedules by size orders its jobs: its files' blocks times their
// copies, times the job count (A.4).
func (j *Job) Size() int {
	n := 0
	for i := range j.Files {
		n += j.Files[i].Blocks * j.Files[i].CopyCount()
	}

	return n * j.Count()
}

// Requeue is a STOP/QUEUE/REQUEUE waiting for a job's run to end.
type Requeue struct {
	// Queue is the queue it goes to, "" for its own.
	Queue string `json:"queue,omitempty"`

	// Hold says it is to be held there.
	Hold bool `json:"hold,omitempty"`
}

// New returns an empty database: no queues, no jobs, form DEFAULT, the
// manager stopped, numbering from 1.
func New() *Database {
	return &Database{
		Version:      Version,
		NextEntry:    1,
		NextSequence: 1,
		Queues:       []*Queue{},
		Jobs:         []*Job{},
		Forms:        []Form{defaultForm()},
	}
}

// Queue returns the queue named name (any case), or nil.
func (d *Database) Queue(name string) *Queue {
	for _, q := range d.Queues {
		if strings.EqualFold(q.Name, name) {
			return q
		}
	}

	return nil
}

// Job returns the job with entry number entry, or nil.
func (d *Database) Job(entry int) *Job {
	for _, j := range d.Jobs {
		if j.Entry == entry {
			return j
		}
	}

	return nil
}

// QueueJobs returns the jobs in the queue named name, in order of entry
// number.
func (d *Database) QueueJobs(name string) []*Job {
	var jobs []*Job

	for _, j := range d.Jobs {
		if strings.EqualFold(j.Queue, name) {
			jobs = append(jobs, j)
		}
	}

	return jobs
}

// Executing returns how many of the queue's jobs are executing.
func (d *Database) Executing(name string) int {
	n := 0

	for _, j := range d.QueueJobs(name) {
		if j.Status == JobExecuting {
			n++
		}
	}

	return n
}

// StateText is the queue's state as SHOW QUEUE words it (the phase doc's
// A.4): "stopped", "idle" (started, nothing running), "available" (jobs
// running, room for more), "busy" (at its job limit), "paused", or
// "available, stop pending" while STOP/QUEUE/NEXT waits for its jobs.
func (d *Database) StateText(q *Queue) string {
	switch q.State {
	case QueueStopped:
		return "stopped"
	case QueuePaused:
		return "paused"
	case QueueStopping:
		// Unconfirmed: the probe saw a queue of job limit 3 with one job
		// running, "available, stop pending"; a queue at its limit is
		// taken to be "busy, stop pending".
		if d.Executing(q.Name) >= q.JobLimit {
			return "busy, stop pending"
		}

		return "available, stop pending"
	}

	switch n := d.Executing(q.Name); {
	case n == 0:
		return "idle"
	case n >= q.JobLimit:
		return "busy"
	default:
		return "available"
	}
}

// sortQueues keeps the queues in order of name, as SHOW QUEUE lists
// them.
func (d *Database) sortQueues() {
	slices.SortFunc(d.Queues, func(a, b *Queue) int { return strings.Compare(a.Name, b.Name) })
}

// sortJobs keeps the jobs in order of entry number.
func (d *Database) sortJobs() {
	slices.SortFunc(d.Jobs, func(a, b *Job) int { return a.Entry - b.Entry })
}

// ValidQueueName checks a queue's name: JBC$_INVPARLEN when empty or
// longer than 31 characters, JBC$_INVQUENAM when it has a character other
// than a letter, digit, "$", or "_" (VMS 7.1's answers, the phase doc's
// A.4). Lowercase letters are allowed: a name is compared ignoring case.
func ValidQueueName(name string) error {
	if name == "" || len(name) > MaxQueueName {
		return refuse("JBC$_INVPARLEN")
	}

	for _, ch := range name {
		ok := ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' ||
			ch == '$' || ch == '_'
		if !ok {
			return refuse("JBC$_INVQUENAM")
		}
	}

	return nil
}

// Check verifies the database: its version; each queue's name and fields
// in range, no two named alike; each job's entry in range and unique, its
// queue existing, its fields in range; the counters in range. Parse and
// Save call it, so a file govax writes is always one it can read.
func (d *Database) Check() error {
	if d.Version != Version {
		return fmt.Errorf("the file's format is version %d; this govax reads version %d", d.Version, Version)
	}

	if d.NextEntry < 1 || d.NextEntry > MaxEntry {
		return fmt.Errorf("next_entry %d is not from 1 to %d", d.NextEntry, MaxEntry)
	}

	if d.NextSequence < 1 {
		return fmt.Errorf("next_sequence %d is less than 1", d.NextSequence)
	}

	seen := map[string]bool{}

	for _, q := range d.Queues {
		if err := q.check(); err != nil {
			return fmt.Errorf("queue %q: %w", q.Name, err)
		}

		key := strings.ToUpper(q.Name)
		if seen[key] {
			return fmt.Errorf("queue %q is in the file twice", q.Name)
		}

		seen[key] = true
	}

	entries := map[int]bool{}

	for _, j := range d.Jobs {
		if err := j.check(); err != nil {
			return fmt.Errorf("job %d: %w", j.Entry, err)
		}

		if entries[j.Entry] {
			return fmt.Errorf("job %d is in the file twice", j.Entry)
		}

		entries[j.Entry] = true

		if d.Queue(j.Queue) == nil {
			return fmt.Errorf("job %d is in queue %q, which isn't in the file", j.Entry, j.Queue)
		}

		if j.Form != "" && d.Form(j.Form) == nil {
			return fmt.Errorf("job %d's form %q isn't in the file", j.Entry, j.Form)
		}

		if j.Sequence >= d.NextSequence {
			return fmt.Errorf("job %d's sequence %d isn't below next_sequence %d", j.Entry, j.Sequence, d.NextSequence)
		}
	}

	if err := d.checkQueueRefs(); err != nil {
		return err
	}

	if err := d.checkForms(); err != nil {
		return err
	}

	return d.checkCharacteristics()
}

// checkQueueRefs verifies what the queues name: each printer queue's
// forms defined; each generic queue's queues printer queues in the file;
// no two queues on one device started.
func (d *Database) checkQueueRefs() error {
	started := map[string]string{}

	for _, q := range d.Queues {
		if err := d.queueRefs(q); err != nil {
			return fmt.Errorf("queue %q: %v", q.Name, err)
		}

		if q.Kind != KindPrinter || !q.Started() {
			continue
		}

		key := q.heldDevice()
		if other, ok := started[key]; ok {
			return fmt.Errorf("queues %q and %q are both started on %s", other, q.Name, q.Device)
		}

		started[key] = q.Name
	}

	return nil
}

// queueRefs checks the forms and queues q names, the JBC condition its
// Refusal gives naming what is wrong: JBC$_NOSUCHFORM for a form not
// defined, JBC$_NODSTQUE for a generic queue's queue that isn't there,
// JBC$_INCQUETYP for one that isn't a printer queue (A.4's GENERIC).
func (d *Database) queueRefs(q *Queue) error {
	for _, name := range []string{q.Form, q.DefaultForm} {
		if name != "" && d.Form(name) == nil {
			return &Refusal{Name: "JBC$_NOSUCHFORM", Detail: "form " + name}
		}
	}

	for _, name := range q.Generic {
		switch t := d.Queue(name); {
		case t == nil:
			return &Refusal{Name: "JBC$_NODSTQUE", Detail: "queue " + name}
		case t.Kind != KindPrinter:
			return &Refusal{Name: "JBC$_INCQUETYP", Detail: "queue " + name}
		}
	}

	return nil
}

// check verifies one queue's fields.
func (q *Queue) check() error {
	if err := ValidQueueName(q.Name); err != nil {
		return fmt.Errorf("not a queue name (%v)", err)
	}

	switch {
	case q.JobLimit < 1 || q.JobLimit > MaxJobLimit:
		return fmt.Errorf("job_limit %d is not from 1 to %d", q.JobLimit, MaxJobLimit)
	case q.BasePriority < 0 || q.BasePriority > MaxPriority:
		return fmt.Errorf("base_priority %d is not from 0 to %d", q.BasePriority, MaxPriority)
	case q.WSDefault < 0 || q.WSQuota < 0 || q.WSExtent < 0:
		return fmt.Errorf("a working-set value is negative")
	case q.CPUDefault < CPUInfinite || q.CPUMaximum < CPUInfinite:
		return fmt.Errorf("a CPU time is negative")
	}

	for _, a := range q.ACL {
		if err := checkACE(a); err != nil {
			return err
		}
	}

	if err := checkCharacteristicList(q.Characteristics); err != nil {
		return err
	}

	return q.checkKind()
}

// checkKind verifies that a queue has only its kind's fields: a batch
// queue none of a printer queue's; a printer or generic queue a job limit
// of 1 and none of a batch queue's working-set and CPU values (DCL's
// INITIALIZE/QUEUE refused them, A.4); a printer queue its two forms and
// no generic list; a generic queue no device or printer options.
func (q *Queue) checkKind() error {
	printerOnly := q.Device != "" || q.Printer != "" || q.Form != "" || q.DefaultForm != "" || !q.Defaults.isZero() ||
		q.Separate != (Separate{}) || q.NoEnableGeneric || q.Processor != "" || q.NoRecordBlocking ||
		q.NoSizeSchedule || q.BlockMinimum != 0 || q.BlockMaximum != 0 || q.Lowercase

	switch q.Kind {
	case KindBatch:
		if printerOnly || len(q.Generic) > 0 {
			return fmt.Errorf("a batch queue with a printer queue's options")
		}

		return nil
	case KindPrinter, KindGeneric:
	default:
		return fmt.Errorf("kind %d unknown", q.Kind)
	}

	switch {
	case q.JobLimit != 1:
		return fmt.Errorf("a %s queue's job_limit is 1, not %d", strings.ToLower(q.Kind.String()), q.JobLimit)
	case q.WSDefault != 0 || q.WSQuota != 0 || q.WSExtent != 0 || q.CPUDefault != 0 || q.CPUMaximum != 0:
		return fmt.Errorf("a %s queue with a batch queue's options", strings.ToLower(q.Kind.String()))
	case q.BlockMinimum < 0 || q.BlockMaximum < 0:
		return fmt.Errorf("a negative block limit")
	case q.BlockMaximum != 0 && q.BlockMinimum > q.BlockMaximum:
		return fmt.Errorf("block limit (%d,%d): the least above the most", q.BlockMinimum, q.BlockMaximum)
	}

	if q.Kind == KindPrinter {
		if q.Form == "" || q.DefaultForm == "" || len(q.Generic) > 0 {
			return fmt.Errorf("a printer queue needs its forms, and has no generic list")
		}

		return nil
	}

	if printerOnly {
		return fmt.Errorf("a generic queue with a printer queue's options")
	}

	for _, name := range q.Generic {
		if ValidQueueName(name) != nil {
			return fmt.Errorf("generic list: %q is not a queue name", name)
		}
	}

	return nil
}

// isZero reports whether a queue's /DEFAULT is the default's: FEED and
// no pages.
func (o Defaults) isZero() bool { return o == Defaults{} }

// checkCharacteristicList verifies a queue's or job's characteristics:
// each number in range, in increasing order.
func checkCharacteristicList(list []int) error {
	for i, n := range list {
		if n < 0 || n > MaxCharacteristic {
			return fmt.Errorf("characteristic %d is not from 0 to %d", n, MaxCharacteristic)
		}

		if i > 0 && n <= list[i-1] {
			return fmt.Errorf("characteristics not in increasing order")
		}
	}

	return nil
}

// check verifies one job's fields.
func (j *Job) check() error {
	switch {
	case j.Entry < 1 || j.Entry > MaxEntry:
		return fmt.Errorf("entry %d is not from 1 to %d", j.Entry, MaxEntry)
	case j.Sequence < 1:
		return fmt.Errorf("sequence %d is less than 1", j.Sequence)
	case j.Name == "" || len(j.Name) > MaxJobName:
		return fmt.Errorf("name %q is not 1 to %d characters", j.Name, MaxJobName)
	case j.User == "":
		return fmt.Errorf("no user")
	case len(j.Files) == 0:
		return fmt.Errorf("no files")
	case j.File < 0 || j.File >= len(j.Files):
		return fmt.Errorf("file %d is not one of its %d files", j.File, len(j.Files))
	case len(j.Parameters) > MaxParameters:
		return fmt.Errorf("%d parameters, more than %d", len(j.Parameters), MaxParameters)
	case j.Priority < 0 || j.Priority > MaxJobPrio:
		return fmt.Errorf("priority %d is not from 0 to %d", j.Priority, MaxJobPrio)
	case j.CPUTime < CPUInfinite:
		return fmt.Errorf("a negative CPU time")
	case j.WSDefault < 0 || j.WSQuota < 0 || j.WSExtent < 0:
		return fmt.Errorf("a working-set value is negative")
	case j.Status < JobPending || j.Status > JobRetained:
		return fmt.Errorf("status %d unknown", j.Status)
	case j.Requeue != nil && j.Status != JobExecuting:
		return fmt.Errorf("a requeue for a job not executing")
	case (j.Ending != 0 || j.Deleting) && j.Status != JobExecuting:
		return fmt.Errorf("an ending for a job not executing")
	case len(j.Conditions) > MaxConditions:
		return fmt.Errorf("%d conditions, more than %d", len(j.Conditions), MaxConditions)
	case j.JobCount < 0 || j.JobCount > MaxCopies:
		return fmt.Errorf("job_count %d is not from 1 to %d", j.JobCount, MaxCopies)
	case j.Flag > PagesOne || j.Burst > PagesOne || j.Trailer > PagesOne || j.Flag < 0 || j.Burst < 0 || j.Trailer < 0:
		return fmt.Errorf("a page choice unknown")
	case j.Feed < 0 || j.Feed > SwitchOn:
		return fmt.Errorf("a feed setting unknown")
	}

	for _, p := range j.Parameters {
		if len(p) > MaxParameter {
			return fmt.Errorf("a parameter longer than %d characters", MaxParameter)
		}
	}

	for i := range j.Files {
		if err := j.Files[i].check(); err != nil {
			return fmt.Errorf("file %d: %w", i+1, err)
		}
	}

	return checkCharacteristicList(j.Characteristics)
}

// check verifies one file's print options.
func (f *File) check() error {
	switch {
	case f.Blocks < 0:
		return fmt.Errorf("blocks %d is negative", f.Blocks)
	case f.Copies < 0 || f.Copies > MaxCopies:
		return fmt.Errorf("copies %d is not from 1 to %d", f.Copies, MaxCopies)
	case f.FirstPage < 0 || f.LastPage < 0:
		return fmt.Errorf("a negative page number")
	}

	for _, s := range []Switch{f.Feed, f.Flag, f.Burst, f.Trailer} {
		if s < SwitchDefault || s > SwitchOn {
			return fmt.Errorf("a switch setting unknown")
		}
	}

	return nil
}
