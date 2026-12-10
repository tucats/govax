package jobqueue

import (
	"slices"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
)

// Print jobs' rules (docs/planning/PHASE-161 - print queues.md,
// Decisions 9 and 12): which pending job a printer queue takes next, and
// why a pending job waits.
//
// A printer queue's job waits, besides for its queue to be started and
// free, until the queue suits it: its form's stock is the mounted form's
// stock ("form/stock mismatch"), the queue has every characteristic the
// job asks for ("characterstic mismatch", VMS's spelling), the queue's
// printer prints lower case if the job is /LOWERCASE ("lowercase
// attribute not present on queue"), and the job's size is within the
// queue's /BLOCK_LIMIT. VMS 7.1 named such a reason for a job on a
// stopped queue rather than the queue's state (A.4's J14, J16, J23), so a
// mismatch comes first. Among the pending jobs a queue can run, the
// highest priority goes first; then, on a printer queue that schedules by
// size (the default), the smallest; then the first submitted.

// mismatch is why the queue q can't run the job j whatever its state:
// the QUI$M_PEND_ bits of each way it doesn't suit the job, 0 when it
// does. Every queue checks characteristics; only a printer queue forms,
// lower case, and size.
func (d *Database) mismatch(j *Job, q *Queue) uint32 {
	var bits uint32

	for _, n := range j.Characteristics {
		if !slices.Contains(q.Characteristics, n) {
			bits |= quiMask("PEND_CHAR_MISMATCH")

			break
		}
	}

	if q.Kind != KindPrinter {
		return bits
	}

	if j.Form != "" && !d.sameStock(j.Form, q.Form) {
		bits |= quiMask("PEND_STOCK_MISMATCH")
	}

	if j.Lowercase && !q.Lowercase {
		bits |= quiMask("PEND_LOWERCASE_MISMATCH")
	}

	switch size := j.Size(); {
	case q.BlockMaximum > 0 && size > q.BlockMaximum:
		bits |= quiMask("PEND_JOB_SIZE_MAX")
	case size < q.BlockMinimum:
		bits |= quiMask("PEND_JOB_SIZE_MIN")
	}

	return bits
}

// sameStock reports whether the forms named a and b are of one stock (a
// form not defined matches nothing).
func (d *Database) sameStock(a, b string) bool {
	fa, fb := d.Form(a), d.Form(b)

	return fa != nil && fb != nil && strings.EqualFold(fa.Stock, fb.Stock)
}

// quiMask is a QUI$M_ mask's value by its name's end.
func quiMask(name string) uint32 { return vmsdef.Symbols["QUI$M_"+name] }

// PendingReasons is why a pending job hasn't started, as $GETQUI's
// PENDING_JOB_REASON gives it: the QUI$M_PEND_ bits of each way its queue
// doesn't suit it; when it suits, PEND_QUEUE_STATE while the queue isn't
// started, or PEND_QUEUE_BUSY while it runs all it may. 0 for a job not
// pending, or one its queue would start now. (Whether VMS sets the
// state's bit beside a mismatch's is unconfirmed: govax doesn't.)
func (d *Database) PendingReasons(j *Job) uint32 {
	q := d.Queue(j.Queue)
	if j.Status != JobPending || q == nil {
		return 0
	}

	if bits := d.mismatch(j, q); bits != 0 {
		return bits
	}

	switch {
	case q.State != QueueStarted:
		return quiMask("PEND_QUEUE_STATE")
	case q.Kind != KindGeneric && d.Executing(q.Name) >= q.JobLimit:
		return quiMask("PEND_QUEUE_BUSY")
	}

	return 0
}

// runsFirst compares two pending jobs of the queue q in the order it
// takes them: by priority, highest first; on a printer queue scheduling
// by size, then by size, smallest first; then in the order submitted.
func runsFirst(q *Queue, a, b *Job) int {
	if a.Priority != b.Priority {
		return b.Priority - a.Priority
	}

	if q != nil && q.Kind == KindPrinter && !q.NoSizeSchedule {
		if sa, sb := a.Size(), b.Size(); sa != sb {
			return sa - sb
		}
	}

	return int(a.Sequence - b.Sequence)
}

// jobRefs checks what a job names: its form defined (JBC$_NOSUCHFORM).
func (d *Database) jobRefs(j *Job) error {
	if j.Form != "" && d.Form(j.Form) == nil {
		return &Refusal{Name: "JBC$_NOSUCHFORM", Detail: "form " + j.Form}
	}

	return nil
}

// sameFamily checks that the job j may move to the queue to: a job in a
// batch queue only to a batch queue, a job in a printer or generic queue
// only to one of those (JBC$_INCQUETYP, VMS 7.1's answer to SET
// ENTRY/REQUEUE of a print job to a batch queue, A.4).
func (d *Database) sameFamily(j *Job, to *Queue) error {
	from := d.Queue(j.Queue)
	if from != nil && from.Kind.Printing() != to.Kind.Printing() {
		return refuse("JBC$_INCQUETYP")
	}

	return nil
}

// RouteGeneric moves the jobs of the started generic queues to the
// printer queues that will run them (A.4's GENERIC): a generic queue's
// pending job, in the order it would take them (runsFirst), goes to the
// first of its queues that is started, runs nothing it could start
// instead (no job executing below its limit, none of its own pending
// that it suits), and suits the job; the job keeps its entry number. A
// generic queue with no list (/GENERIC alone) sends its jobs to any
// printer queue not /NOENABLE_GENERIC. A job no queue takes waits in
// its generic queue (G04), as do all of a stopped generic queue's (G05).
// It returns the jobs moved.
func (d *Database) RouteGeneric() []*Job {
	var moved []*Job

	for _, g := range d.Queues {
		if g.Kind != KindGeneric || g.State != QueueStarted {
			continue
		}

		pending := slices.DeleteFunc(d.QueueJobs(g.Name), func(j *Job) bool { return j.Status != JobPending })
		slices.SortStableFunc(pending, func(a, b *Job) int { return runsFirst(g, a, b) })

		for _, j := range pending {
			if t := d.genericTarget(g, j); t != nil {
				j.Queue = t.Name
				moved = append(moved, j)
			}
		}
	}

	return moved
}

// genericTarget is the printer queue the generic queue g sends its job j
// to now, or nil (RouteGeneric).
func (d *Database) genericTarget(g *Queue, j *Job) *Queue {
	for _, t := range d.genericQueues(g) {
		if t.State == QueueStarted && d.Executing(t.Name) < t.JobLimit && d.NextJob(t.Name) == nil &&
			d.mismatch(j, t) == 0 {
			return t
		}
	}

	return nil
}

// genericQueues is the printer queues the generic queue g may send jobs
// to: its list, in order, or every printer queue not /NOENABLE_GENERIC.
func (d *Database) genericQueues(g *Queue) []*Queue {
	var queues []*Queue

	if len(g.Generic) > 0 {
		for _, name := range g.Generic {
			if t := d.Queue(name); t != nil && t.Kind == KindPrinter {
				queues = append(queues, t)
			}
		}

		return queues
	}

	for _, t := range d.Queues {
		if t.Kind == KindPrinter && !t.NoEnableGeneric {
			queues = append(queues, t)
		}
	}

	return queues
}
