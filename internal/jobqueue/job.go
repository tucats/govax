package jobqueue

import (
	"slices"
	"strings"
	"time"

	"github.com/tucats/govax/internal/vmsdef"
)

// JobOp is an operation on a job whose outcome depends on the job's
// state: a row of jobRules.
type JobOp int

// The job operations.
const (
	// OpHoldJob is SET ENTRY/HOLD.
	OpHoldJob JobOp = iota
	// OpReleaseJob is SET ENTRY/RELEASE.
	OpReleaseJob
	// OpAlterJob is SET ENTRY's other changes (/AFTER, /PARAMETERS,
	// /NAME, /PRIORITY, /LOG_FILE, ...).
	OpAlterJob
	// OpDeleteJob is DELETE/ENTRY.
	OpDeleteJob
	// OpAbortJob is STOP/QUEUE/ENTRY.
	OpAbortJob
	// OpRequeueJob is STOP/QUEUE/REQUEUE/ENTRY.
	OpRequeueJob
	// OpStartJob is the manager starting a job's process.
	OpStartJob
	numJobOps
)

// jobAct is what an allowed cell of jobRules does.
type jobAct int

const (
	// actTo moves the job to the cell's next status. (0 is no action, so
	// an empty cell can be told from a filled one.)
	actTo jobAct = iota + 1
	// actByTime moves it to JobTimed if its /AFTER time is still to come,
	// otherwise JobPending.
	actByTime
	// actKeep leaves its status as it is.
	actKeep
	// actRemove takes it out of the database.
	actRemove
	// actEnd marks an executing job to end with JBC$_JOBABORT; its
	// process is the caller's to stop. With remove set it is removed when
	// it ends (DELETE/ENTRY), not retained.
	actEnd
	// actRequeue marks an executing job to be requeued when its run ends.
	actRequeue
)

// jobCell is one cell of jobRules: refuse, when set, is the JBC condition
// refusing the operation; otherwise act says what it does.
type jobCell struct {
	refuse string
	act    jobAct
	next   JobStatus
	remove bool
}

// Shorthands for jobRules' cells.
func toJob(s JobStatus) jobCell  { return jobCell{act: actTo, next: s} }
func refuseJob(n string) jobCell { return jobCell{refuse: n} }

var (
	byTime    = jobCell{act: actByTime}
	keepJob   = jobCell{act: actKeep}
	removeJob = jobCell{act: actRemove}
)

// jobRules is what each job operation does in each state: a row per
// operation, a column per status (pending, holding, timed, executing,
// retained). What VMS 7.1 showed (the phase doc's A.4): SET ENTRY of an
// executing job is EXECUTING; STOP/QUEUE/ENTRY of a job not executing
// JOBNOTEXEC; DELETE/ENTRY and STOP/QUEUE/ENTRY of an executing job end
// it with JOBABORT, the deleted one gone afterwards, the stopped one
// retained if its /RETAIN says (BAT98R11 and BAT98R10); a /HOLD/AFTER job
// is holding, and /RELEASE makes a held job pending, its /AFTER time or
// not (BAT98.LOG's case 132: a /HOLD/AFTER job released was pending).
// govax's choices, unconfirmed: /RELEASE of a timed job
// starts it now, of a retained job requeues it (the DCL Dictionary's
// "held or retained"), and /HOLD of a retained job requeues it held;
// /REQUEUE of a job not executing is JOBNOTEXEC.
var jobRules = [numJobOps][5]jobCell{
	OpHoldJob: {
		JobPending:   toJob(JobHolding),
		JobHolding:   keepJob,
		JobTimed:     toJob(JobHolding),
		JobExecuting: refuseJob("JBC$_EXECUTING"),
		JobRetained:  toJob(JobHolding),
	},
	OpReleaseJob: {
		JobPending:   keepJob,
		JobHolding:   toJob(JobPending),
		JobTimed:     toJob(JobPending),
		JobExecuting: refuseJob("JBC$_EXECUTING"),
		JobRetained:  byTime,
	},
	OpAlterJob: {
		JobPending:   keepJob,
		JobHolding:   keepJob,
		JobTimed:     keepJob,
		JobExecuting: refuseJob("JBC$_EXECUTING"),
		JobRetained:  keepJob,
	},
	OpDeleteJob: {
		JobPending:   removeJob,
		JobHolding:   removeJob,
		JobTimed:     removeJob,
		JobExecuting: {act: actEnd, remove: true},
		JobRetained:  removeJob,
	},
	OpAbortJob: {
		JobPending:   refuseJob("JBC$_JOBNOTEXEC"),
		JobHolding:   refuseJob("JBC$_JOBNOTEXEC"),
		JobTimed:     refuseJob("JBC$_JOBNOTEXEC"),
		JobExecuting: {act: actEnd},
		JobRetained:  refuseJob("JBC$_JOBNOTEXEC"),
	},
	OpRequeueJob: {
		JobPending:   refuseJob("JBC$_JOBNOTEXEC"),
		JobHolding:   refuseJob("JBC$_JOBNOTEXEC"),
		JobTimed:     refuseJob("JBC$_JOBNOTEXEC"),
		JobExecuting: {act: actRequeue},
		JobRetained:  refuseJob("JBC$_JOBNOTEXEC"),
	},
	OpStartJob: {
		JobPending:   toJob(JobExecuting),
		JobHolding:   refuseJob("JBC$_INTERNALERROR"),
		JobTimed:     refuseJob("JBC$_INTERNALERROR"),
		JobExecuting: refuseJob("JBC$_INTERNALERROR"),
		JobRetained:  refuseJob("JBC$_INTERNALERROR"),
	},
}

// timeStatus is the status a job that isn't held takes: JobTimed while its
// /AFTER time is to come, JobPending once it has come (or with none).
func (j *Job) timeStatus(now time.Time) JobStatus {
	if !j.After.IsZero() && j.After.After(now) {
		return JobTimed
	}

	return JobPending
}

// job finds the job with entry number entry, in queue (any queue when
// queue is ""), or refuses with JBC$_NOSUCHJOB, as VMS 7.1's SET ENTRY and
// DELETE/ENTRY did (SHOW ENTRY and SYNCHRONIZE say NOSUCHENT: the
// caller's to change).
func (d *Database) job(entry int, queue string) (*Job, error) {
	j := d.Job(entry)
	if j == nil || queue != "" && d.Queue(queue) != d.Queue(j.Queue) {
		return nil, refuse("JBC$_NOSUCHJOB")
	}

	return j, nil
}

// applyJob looks up op's cell for j's status and does what it says. It
// reports whether j was removed.
func (d *Database) applyJob(j *Job, op JobOp, now time.Time) (removed bool, err error) {
	cell := jobRules[op][j.Status]
	if cell.refuse != "" {
		return false, refuse(cell.refuse)
	}

	switch cell.act {
	case actTo:
		j.Status = cell.next
	case actByTime:
		j.Status = j.timeStatus(now)
	case actKeep:
	case actRemove:
		d.removeJob(j)

		return true, nil
	case actEnd:
		j.Ending = vmsdef.Symbols["JBC$_JOBABORT"]
		j.Requeue = nil
		j.Deleting = cell.remove
	case actRequeue:
		// The caller fills in j.Requeue.
	}

	// A job requeued from retention starts afresh.
	if j.Status != JobRetained && j.Status != JobExecuting && !j.Completed.IsZero() {
		j.Completed, j.CompletedQueue, j.Conditions, j.Printed = time.Time{}, "", nil, false
	}

	return false, nil
}

// removeJob takes j out of the database, noting it among the released
// jobs if it has printed.
func (d *Database) removeJob(j *Job) {
	if i := slices.Index(d.Jobs, j); i >= 0 {
		d.Jobs = slices.Delete(d.Jobs, i, i+1)

		if j.Printed {
			d.released = append(d.released, j)
		}
	}
}

// TakeReleased returns the printed jobs removed since it was last called
// (by DELETE/ENTRY, by ending with no /RETAIN, by a retention's time
// running out) and forgets them: each /DELETE file of theirs is the
// caller's to delete (Decision 13).
func (d *Database) TakeReleased() []*Job {
	r := d.released
	d.released = nil

	return r
}

// nextEntry is the entry number the next job gets: NextEntry, or the next
// after it not in use, wrapping from MaxEntry to 1. With every number in
// use it refuses with JBC$_NOQUESPACE.
func (d *Database) nextEntry() (int, error) {
	used := make(map[int]bool, len(d.Jobs))
	for _, j := range d.Jobs {
		used[j.Entry] = true
	}

	n := d.NextEntry
	for range MaxEntry {
		if !used[n] {
			d.NextEntry = n%MaxEntry + 1

			return n, nil
		}

		n = n%MaxEntry + 1
	}

	return 0, refuse("JBC$_NOQUESPACE")
}

// Submit is SUBMIT and PRINT (ENTER_FILE): j entered in its queue,
// j.Queue, given an entry number and a sequence, submitted now, and held
// (hold), held until its /AFTER time, or pending. A queue that doesn't
// exist is JBC$_NOSUCHQUE; a job whose fields are out of range
// JBC$_INVPARVAL; a form that isn't defined JBC$_NOSUCHFORM. j's fields
// are the caller's; Submit sets Entry, Sequence, Queue (to the queue's
// own spelling), Submitted, and Status, and a job for a printer queue
// that names no form gets the queue's default form (every print job
// VMS 7.1 showed had its /FORM, A.4; a job for a generic queue gets
// DEFAULT, govax's choice, unconfirmed). A job may be entered in a queue
// of any kind: VMS 7.1 took PRINT to a batch queue.
func (d *Database) Submit(j *Job, hold bool, now time.Time) error {
	q, err := d.queue(j.Queue)
	if err != nil {
		return err
	}

	saved := *j

	j.Queue = q.Name
	j.Submitted = now
	j.Sequence = d.NextSequence

	switch {
	case j.Form != "" || !q.Kind.Printing():
	case q.Kind == KindPrinter:
		j.Form = q.DefaultForm
	default:
		j.Form = DefaultFormName
	}

	if err := d.jobRefs(j); err != nil {
		*j = saved

		return err
	}

	if hold {
		j.Status = JobHolding
	} else {
		j.Status = j.timeStatus(now)
	}

	j.Entry = 1 // a placeholder for the check, which needs one in range

	if err := j.check(); err != nil {
		*j = saved

		return &Refusal{Name: "JBC$_INVPARVAL", Detail: err.Error()}
	}

	entry, err := d.nextEntry()
	if err != nil {
		*j = saved

		return err
	}

	j.Entry = entry
	d.NextSequence++
	d.Jobs = append(d.Jobs, j)
	d.sortJobs()

	return nil
}

// HoldJob is SET ENTRY/HOLD.
func (d *Database) HoldJob(entry int, now time.Time) error {
	j, err := d.job(entry, "")
	if err != nil {
		return err
	}

	_, err = d.applyJob(j, OpHoldJob, now)

	return err
}

// ReleaseJob is SET ENTRY/RELEASE.
func (d *Database) ReleaseJob(entry int, now time.Time) error {
	j, err := d.job(entry, "")
	if err != nil {
		return err
	}

	_, err = d.applyJob(j, OpReleaseJob, now)

	return err
}

// AlterJob is SET ENTRY's other changes: set applied to a copy of the job,
// kept if it passes the job's checks (JBC$_INVPARVAL if not). A pending or
// timed job's status follows its /AFTER time afterwards.
func (d *Database) AlterJob(entry int, now time.Time, set func(*Job)) error {
	j, err := d.job(entry, "")
	if err != nil {
		return err
	}

	if _, err := d.applyJob(j, OpAlterJob, now); err != nil {
		return err
	}

	c := *j
	c.Files = slices.Clone(j.Files)
	c.Parameters = slices.Clone(j.Parameters)
	c.Characteristics = slices.Clone(j.Characteristics)
	c.Conditions = slices.Clone(j.Conditions)

	set(&c)

	// Which job it is and where it stands aren't set's to change.
	c.Entry, c.Sequence, c.Queue, c.Status, c.Submitted = j.Entry, j.Sequence, j.Queue, j.Status, j.Submitted

	if err := c.check(); err != nil {
		return &Refusal{Name: "JBC$_INVPARVAL", Detail: err.Error()}
	}

	if err := d.jobRefs(&c); err != nil {
		return err
	}

	if c.Status == JobPending || c.Status == JobTimed {
		c.Status = c.timeStatus(now)
	}

	*j = c

	return nil
}

// DeleteJob is DELETE/ENTRY of entry, in queue when queue isn't "" (a job
// in another queue is JBC$_NOSUCHJOB). A job not executing is removed at
// once, and DeleteJob returns nil. An executing job is marked to end with
// JBC$_JOBABORT and be removed when it ends: DeleteJob returns it, and its
// process is the caller's to stop, then Finish's.
func (d *Database) DeleteJob(entry int, queue string, now time.Time) (*Job, error) {
	j, err := d.job(entry, queue)
	if err != nil {
		return nil, err
	}

	removed, err := d.applyJob(j, OpDeleteJob, now)
	if err != nil || removed {
		return nil, err
	}

	return j, nil
}

// AbortJob is STOP/QUEUE/ENTRY of entry in queue: an executing job marked
// to end with JBC$_JOBABORT; any other JBC$_JOBNOTEXEC. Its process is the
// caller's to stop, then Finish's.
func (d *Database) AbortJob(entry int, queue string, now time.Time) (*Job, error) {
	j, err := d.job(entry, queue)
	if err != nil {
		return nil, err
	}

	if _, err := d.applyJob(j, OpAbortJob, now); err != nil {
		return nil, err
	}

	return j, nil
}

// RequeueJob is STOP/QUEUE/REQUEUE/ENTRY of entry in queue: an executing
// job marked to be requeued, to r's queue (its own when r.Queue is "") and
// held if r.Hold, when its run ends. A queue r names that doesn't exist is
// JBC$_NOSUCHQUE. Its process is the caller's to stop, then Finish's.
func (d *Database) RequeueJob(entry int, queue string, r Requeue, now time.Time) (*Job, error) {
	j, err := d.job(entry, queue)
	if err != nil {
		return nil, err
	}

	if r.Queue != "" {
		q, err := d.queue(r.Queue)
		if err != nil {
			return nil, err
		}

		if err := d.sameFamily(j, q); err != nil {
			return nil, err
		}

		r.Queue = q.Name
	}

	if _, err := d.applyJob(j, OpRequeueJob, now); err != nil {
		return nil, err
	}

	j.Requeue = &r

	return j, nil
}

// SetRestartValue is SET RESTART_VALUE in an executing job: the value its
// next run, if it is restarted, finds in BATCH$RESTART.
func (d *Database) SetRestartValue(entry int, value string) error {
	j, err := d.job(entry, "")
	if err != nil {
		return err
	}

	if j.Status != JobExecuting {
		return refuse("JBC$_JOBNOTEXEC")
	}

	j.RestartValue = value

	return nil
}

// NextJob returns the job queue should start next, or nil: none unless
// the queue is started (not paused or stopping), isn't a generic queue,
// and runs fewer jobs than its limit; then, of the pending jobs it suits
// (print.go's mismatch), the one it takes first (runsFirst: the highest
// priority, then on a printer queue the smallest, then the first
// submitted; the phase doc's A.4, and Phase 161's A.4).
func (d *Database) NextJob(queue string) *Job {
	q := d.Queue(queue)
	if q == nil || q.State != QueueStarted || q.Kind == KindGeneric || d.Executing(q.Name) >= q.JobLimit {
		return nil
	}

	var best *Job

	for _, j := range d.QueueJobs(q.Name) {
		if j.Status != JobPending || d.mismatch(j, q) != 0 {
			continue
		}

		if best == nil || runsFirst(q, j, best) < 0 {
			best = j
		}
	}

	return best
}

// StartJob is the manager starting the pending job entry: it is executing,
// started now. The process is the caller's to create, its PID kept in
// j.PID. $RESTART in the run is j.Restarted.
func (d *Database) StartJob(entry int, now time.Time) (*Job, error) {
	j, err := d.job(entry, "")
	if err != nil {
		return nil, err
	}

	if _, err := d.applyJob(j, OpStartJob, now); err != nil {
		return nil, err
	}

	j.Started = now
	if !j.Restarted {
		j.File = 0
	}

	d.mountJobForm(j)

	return j, nil
}

// mountJobForm makes a starting print job's form its queue's mounted
// form. A queue runs a job whose form is of the mounted form's stock
// (print.go's mismatch), and VMS 7.1's queue then shows the job's form
// as mounted: after a job on P211L132, a form of DEFAULT's stock, SHOW
// QUEUE/FULL said "mounted form P211L132 (stock=DEFAULT)", and
// DELETE/FORM of each form that a job had just printed on was refused,
// JBC$_REFERENCED, until a job on another form had started
// (testdata/prt211).
func (d *Database) mountJobForm(j *Job) {
	q := d.Queue(j.Queue)
	if q == nil || q.Kind != KindPrinter || j.Form == "" || strings.EqualFold(j.Form, q.Form) {
		return
	}

	if f := d.Form(j.Form); f != nil && d.sameStock(j.Form, q.Form) {
		q.Form = f.Name
	}
}

// SetJobFile records that the executing job entry runs its file with
// index file, where a restart of it would begin (Job.File).
func (d *Database) SetJobFile(entry, file int) error {
	j, err := d.job(entry, "")
	if err != nil {
		return err
	}

	if j.Status != JobExecuting {
		return refuse("JBC$_JOBNOTEXEC")
	}

	if file >= 0 && file < len(j.Files) {
		j.File = file
	}

	return nil
}

// ReleaseDue makes every job held until a time that has come (now or
// before) pending, and returns them.
func (d *Database) ReleaseDue(now time.Time) []*Job {
	var due []*Job

	for _, j := range d.Jobs {
		if j.Status == JobTimed && !j.After.After(now) {
			j.Status = JobPending
			due = append(due, j)
		}
	}

	return due
}

// NextTime is the earliest time a job is held until, or a job retained
// /RETAIN=UNTIL is to go (ExpireRetained), the manager's next timer; ok
// is false when no job waits for a time.
func (d *Database) NextTime() (t time.Time, ok bool) {
	for _, j := range d.Jobs {
		var at time.Time

		switch {
		case j.Status == JobTimed:
			at = j.After
		case j.Status == JobRetained && j.Retain == RetainUntil:
			at = j.RetainUntil
		default:
			continue
		}

		if !ok || at.Before(t) {
			t, ok = at, true
		}
	}

	return t, ok
}

// RetainedOnError reports whether a retained job is "Retained on error"
// rather than "on completion": its condition's severity error or severe.
// A warning (BAT98R12's 0, its process stopped) is "on completion",
// though /RETAIN=ERROR kept it.
func (j *Job) RetainedOnError() bool {
	sev := j.Condition() & 7

	return sev == 2 || sev == 4
}

// keeps reports whether a job ending with condition cond is retained, by
// the job's /RETAIN, else its queue's: ALWAYS keeps every job, ERROR one
// whose condition isn't a success (its low bit clear: BAT98R12's warning
// was kept under the queue's /RETAIN=ERROR).
func keeps(j *Job, q *Queue, cond uint32) bool {
	mode := j.Retain
	if mode == RetainDefault && q != nil {
		mode = q.Retain
	}

	switch mode {
	case RetainAlways:
		return true
	case RetainUntil:
		// Kept until its time, when ExpireRetained lets it go.
		return true
	case RetainError:
		return cond&1 == 0
	}

	return false
}

// Finish is an executing job's process ending with status status:
// FinishVector with a vector of that one value.
func (d *Database) Finish(entry int, status uint32, now time.Time) *Job {
	return d.FinishVector(entry, []uint32{status}, now)
}

// FinishVector is an executing job ending with the condition vector
// vector (its first value its status; a print job's symbiont's condition
// and its reasons, up to three, Decision 12). The
// job is requeued if STOP/QUEUE/REQUEUE asked (pending or held, a restart,
// checkpointed if it has a restart value); otherwise its condition is the
// reason it was ended (Ending) or status, and it is retained if /RETAIN
// says, or removed (always, if DELETE/ENTRY ended it). Finish returns the
// job if it is still in the database, nil if removed; a job no longer
// there (its queue deleted) is nothing to do. A stopping queue whose last
// job this was stops.
func (d *Database) FinishVector(entry int, vector []uint32, now time.Time) *Job {
	j := d.Job(entry)
	if j == nil || j.Status != JobExecuting {
		return nil
	}

	q := d.Queue(j.Queue)

	defer func() {
		if q != nil {
			d.settle(q)
		}
	}()

	j.PID = 0

	if r := j.Requeue; r != nil {
		j.Requeue, j.Ending = nil, 0

		if r.Queue != "" && d.Queue(r.Queue) != nil {
			j.Queue = d.Queue(r.Queue).Name
		}

		if r.Hold {
			j.Status = JobHolding
		} else {
			j.Status = j.timeStatus(now)
		}

		j.Restarted, j.Checkpointed = true, j.RestartValue != ""

		return j
	}

	vector = slices.Clone(vector[:min(len(vector), MaxConditions)])
	if j.Ending != 0 {
		vector = []uint32{j.Ending}
	}

	for len(vector) > 0 && vector[len(vector)-1] == 0 {
		vector = vector[:len(vector)-1] // a status of 0 is none, as Version 1 kept it
	}

	var cond uint32
	if len(vector) > 0 {
		cond = vector[0]
	}

	deleting := j.Deleting
	j.Ending, j.Deleting = 0, false

	// A print job ending well on its printer has printed (Decision 13).
	if q != nil && q.Kind == KindPrinter && cond&1 != 0 {
		j.Printed = true
	}

	if deleting || !keeps(j, q, cond) {
		d.removeJob(j)

		return nil
	}

	j.Status = JobRetained
	j.Conditions = vector
	j.Completed = now
	j.CompletedQueue = j.Queue

	return j
}

// Recover is what a session starting the manager does with what the last
// session left (Decision 11, held to the probe's reboot, A.4): EndRuns
// for the jobs left executing, and the queues' states. With autostart
// (vax.queue.autostart, govax's default) each queue comes back as the
// last session left it, started or paused, so a queue started once stays
// started across sessions; one stopped stays stopped, and one whose
// STOP/QUEUE/NEXT was waiting for its jobs is stopped, its jobs having
// ended with the session. Without autostart every queue comes back
// stopped, as VMS's non-autostart queues do after a reboot. alive, if not
// nil, says which executing jobs still have a process in the session
// starting the manager (one that stopped and started it again): those
// are left running.
func (d *Database) Recover(now time.Time, alive func(entry int) bool, autostart bool) (requeued, ended []*Job) {
	for _, q := range d.Queues {
		if !autostart || q.State == QueueStopping {
			q.State = QueueStopped
		}
	}

	return d.EndRuns(now, alive)
}

// EndRuns ends every executing job whose run has gone with the session
// that ran it (a session's end, or an INITIALIZE/MEMORY, whose processes
// went with the System; alive, if not nil, names those that still run):
// requeued, pending, a restart (checkpointed if it has a restart value),
// if it was submitted /RESTART or STOP/QUEUE/REQUEUE had asked; any other
// ended with JBC$_QUERESET (or the JBC$_JOBABORT it was already being
// ended with), retained as /RETAIN says, or removed if DELETE/ENTRY had
// asked. It returns the jobs requeued and the jobs ended, in that order
// of interest to a report.
func (d *Database) EndRuns(now time.Time, alive func(entry int) bool) (requeued, ended []*Job) {
	reset := vmsdef.Symbols["JBC$_QUERESET"]

	for _, j := range slices.Clone(d.Jobs) {
		if j.Status != JobExecuting || alive != nil && alive(j.Entry) {
			continue
		}

		if j.Restart && j.Requeue == nil && j.Ending == 0 {
			j.Requeue = &Requeue{}
		}

		if j.Requeue != nil {
			requeued = append(requeued, d.Finish(j.Entry, 0, now))

			continue
		}

		if j.Ending == 0 {
			j.Ending = reset
		}

		ended = append(ended, j)
		d.Finish(j.Entry, reset, now)
	}

	return requeued, ended
}

// ExpireRetained removes each job retained /RETAIN=UNTIL whose time has
// come (now or before), as the DCL Dictionary says (SUBMIT/RETAIN: "the
// job will automatically be deleted from the queue"), and returns them.
// A job retained by its queue's /RETAIN is kept indefinitely; one whose
// own /RETAIN=UNTIL kept it is let go. (Unconfirmed: the probe's
// /RETAIN=UNTIL job never ran.)
func (d *Database) ExpireRetained(now time.Time) []*Job {
	var gone []*Job

	for _, j := range slices.Clone(d.Jobs) {
		if j.Status == JobRetained && j.Retain == RetainUntil && !j.RetainUntil.After(now) {
			d.removeJob(j)
			gone = append(gone, j)
		}
	}

	return gone
}

// MoveJob is SET ENTRY/REQUEUE=queue of a job not executing: entry moved
// to the queue named to, where it keeps its status and its place among
// jobs of its priority (its Sequence). An executing job is JBC$_EXECUTING
// (it is STOP/QUEUE/REQUEUE's), a queue that isn't there JBC$_NOSUCHQUE,
// a print job to a batch queue (or a batch job to a printer queue)
// JBC$_INCQUETYP (A.4). VMS 7.1 moved a pending job to a stopped queue
// that had never been started (BAT98.LOG's case 141).
func (d *Database) MoveJob(entry int, to string, now time.Time) error {
	j, err := d.job(entry, "")
	if err != nil {
		return err
	}

	q, err := d.queue(to)
	if err != nil {
		return err
	}

	if err := d.sameFamily(j, q); err != nil {
		return err
	}

	if _, err := d.applyJob(j, OpAlterJob, now); err != nil {
		return err
	}

	j.Queue = q.Name

	return nil
}

// statusRank is the order SHOW QUEUE lists a queue's jobs in, by status:
// executing, pending, held until a time, holding, retained (VMS 7.1's
// listings, BAT98.LOG's cases 107 and 220, and the protection matrix's,
// where a holding job came before a retained one).
var statusRank = [...]int{JobExecuting: 0, JobPending: 1, JobTimed: 2, JobHolding: 3, JobRetained: 4}

// Order returns the jobs in the queue named name in the order SHOW QUEUE
// lists them: by status (statusRank); pending jobs in the order NextJob
// takes them (runsFirst), a printer queue's waiting for their stock after
// the rest (Phase 161's J46, where one came after jobs of lower priority:
// unconfirmed as a rule); the rest in the order submitted (unconfirmed for
// every status but pending: in the probe's listings the order submitted
// was also the order of the jobs' /AFTER times, starts, and completions).
func (d *Database) Order(name string) []*Job {
	jobs := d.QueueJobs(name)
	q := d.Queue(name)
	stock := quiMask("PEND_STOCK_MISMATCH")

	waitsForStock := func(j *Job) bool { return q != nil && d.mismatch(j, q)&stock != 0 }

	slices.SortStableFunc(jobs, func(a, b *Job) int {
		if r := statusRank[a.Status] - statusRank[b.Status]; r != 0 {
			return r
		}

		if a.Status == JobPending {
			if wa, wb := waitsForStock(a), waitsForStock(b); wa != wb {
				if wa {
					return 1
				}

				return -1
			}

			return runsFirst(q, a, b)
		}

		return int(a.Sequence - b.Sequence)
	})

	return jobs
}
