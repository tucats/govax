package jobqueue

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tucats/govax/internal/vmsdef"
)

// Refusal is an operation the rules refuse: the JBC condition VMS's job
// controller returns for it, by name ("JBC$_STARTED"), and for a
// malformed request a Detail saying what was wrong.
type Refusal struct {
	Name   string
	Detail string
}

// refuse makes a Refusal of the JBC condition name.
func refuse(name string) *Refusal { return &Refusal{Name: name} }

// Kept is a refusal that keeps what the operation changed: Update saves
// the database, then returns it. VMS's job controller answers so twice:
// a printer queue's START that fails still records the node it was asked
// to start on (VMS 7.1's queues showed "on SIMVAX::" after, A.4's Q04,
// Q10, and Q11), and a change with items a queue of its kind has no use
// for is made without them, JBC$_ITMREMOVED (an informational status:
// A.5's ALTER_QUEUE of a printer queue's JOB_LIMIT).
type Kept struct{ *Refusal }

// keep makes a Kept of the condition name.
func keep(name string) *Kept { return &Kept{refuse(name)} }

// Unwrap is the refusal, so errors.As finds its condition.
func (k *Kept) Unwrap() error { return k.Refusal }

// IsKept reports whether err is a Kept: the change it refuses was made,
// and is to be saved.
func IsKept(err error) bool {
	var k *Kept

	return errors.As(err, &k)
}

func (r *Refusal) Error() string {
	if r.Detail != "" {
		return fmt.Sprintf("jobqueue: %s (%s)", r.Name, r.Detail)
	}

	return "jobqueue: " + r.Name
}

// Code is the condition's value.
func (r *Refusal) Code() uint32 { return vmsdef.Symbols[r.Name] }

// QueueOp is an operation on a queue whose outcome depends on the queue's
// state: a row of queueRules.
type QueueOp int

// The queue operations.
const (
	// OpStartQueue is START/QUEUE.
	OpStartQueue QueueOp = iota
	// OpPauseQueue is STOP/QUEUE without /NEXT or /RESET: the queue
	// pauses, its executing jobs suspended.
	OpPauseQueue
	// OpStopQueueNext is STOP/QUEUE/NEXT: the queue starts no more jobs,
	// and stops when its executing jobs end.
	OpStopQueueNext
	// OpResetQueue is STOP/QUEUE/RESET: the queue stops at once, its
	// executing jobs ended with JBC$_QUERESET.
	OpResetQueue
	// OpDeleteQueue is DELETE/QUEUE.
	OpDeleteQueue
	// OpModifyQueue is INITIALIZE/QUEUE (CREATE_QUEUE) of a queue that
	// exists: its attributes changed.
	OpModifyQueue
	numQueueOps
)

// queueCell is one cell of queueRules: what an operation does to a queue
// in one state. refuse, when set, is the JBC condition refusing it;
// otherwise the queue goes to next, or stays as it is when keep is set
// (the operation succeeds, changing nothing).
type queueCell struct {
	refuse string
	next   QueueState
	keep   bool
	set    bool // made by a constructor below: no cell is left empty
}

// Shorthands for queueRules' cells.
func goQueue(s QueueState) queueCell    { return queueCell{next: s, set: true} }
func refuseQueue(n string) queueCell    { return queueCell{refuse: n, set: true} }
func keepQueue() queueCell              { return queueCell{keep: true, set: true} }
func queueRow(c queueCell) [4]queueCell { return [4]queueCell{c, c, c, c} }

// queueRules is what each queue operation does in each state: a row per
// operation, a column per state (stopped, started, paused, stopping).
// The cells VMS 7.1 showed (the phase doc's A.4): START of a started
// queue STARTED; STOP of a stopped queue succeeds silently; STOP/QUEUE
// pauses a started queue; DELETE of a started queue QUENOTSTOP;
// INITIALIZE of a started queue QUENOTMOD, changing nothing. The rest are
// govax's choices, unconfirmed: START of a paused queue continues it, and
// of a stopping one takes back the stop; /NEXT of a paused queue leaves
// it stopping.
var queueRules = [numQueueOps][4]queueCell{
	OpStartQueue: {
		QueueStopped:  goQueue(QueueStarted),
		QueueStarted:  refuseQueue("JBC$_STARTED"),
		QueuePaused:   goQueue(QueueStarted),
		QueueStopping: goQueue(QueueStarted),
	},
	OpPauseQueue: {
		QueueStopped:  keepQueue(),
		QueueStarted:  goQueue(QueuePaused),
		QueuePaused:   keepQueue(),
		QueueStopping: goQueue(QueuePaused),
	},
	OpStopQueueNext: {
		QueueStopped:  keepQueue(),
		QueueStarted:  goQueue(QueueStopping),
		QueuePaused:   goQueue(QueueStopping),
		QueueStopping: keepQueue(),
	},
	OpResetQueue: queueRow(goQueue(QueueStopped)),
	OpDeleteQueue: {
		QueueStopped:  keepQueue(),
		QueueStarted:  refuseQueue("JBC$_QUENOTSTOP"),
		QueuePaused:   refuseQueue("JBC$_QUENOTSTOP"),
		QueueStopping: refuseQueue("JBC$_QUENOTSTOP"),
	},
	OpModifyQueue: {
		QueueStopped:  keepQueue(),
		QueueStarted:  refuseQueue("JBC$_QUENOTMOD"),
		QueuePaused:   refuseQueue("JBC$_QUENOTMOD"),
		QueueStopping: refuseQueue("JBC$_QUENOTMOD"),
	},
}

// queue finds the queue named name, or refuses with JBC$_NOSUCHQUE.
func (d *Database) queue(name string) (*Queue, error) {
	q := d.Queue(name)
	if q == nil {
		return nil, refuse("JBC$_NOSUCHQUE")
	}

	return q, nil
}

// applyQueue looks up op's cell for q's state and, unless it refuses,
// moves q to its next state.
func applyQueue(q *Queue, op QueueOp) error {
	cell := queueRules[op][q.State]
	if cell.refuse != "" {
		return refuse(cell.refuse)
	}

	if !cell.keep {
		q.State = cell.next
	}

	return nil
}

// settle stops a stopping queue whose last executing job has ended.
func (d *Database) settle(q *Queue) {
	if q.State == QueueStopping && d.Executing(q.Name) == 0 {
		q.State = QueueStopped
	}
}

// changeQueue applies set to a copy of q and keeps the copy only if it
// passes the queue's checks, so a bad value changes nothing: a form that
// isn't defined is JBC$_NOSUCHFORM, a generic queue's queue that isn't
// there JBC$_NODSTQUE or not a printer queue JBC$_INCQUETYP
// (Database.queueRefs), any other bad value JBC$_INVPARVAL.
func (d *Database) changeQueue(q *Queue, set func(*Queue)) error {
	if set == nil {
		return nil
	}

	c := *q
	c.ACL = slices.Clone(q.ACL)
	c.Characteristics = slices.Clone(q.Characteristics)
	c.Generic = slices.Clone(q.Generic)

	set(&c)

	c.Name, c.Kind, c.State, c.Node, c.Printer = q.Name, q.Kind, q.State, q.Node, q.Printer // not set's to change

	removed := c.removeForeign()

	if err := c.check(); err != nil {
		return &Refusal{Name: "JBC$_INVPARVAL", Detail: err.Error()}
	}

	if err := d.queueRefs(&c); err != nil {
		return err
	}

	*q = c

	if removed {
		return keep("JBC$_ITMREMOVED")
	}

	return nil
}

// removeForeign puts back what set gave a queue that its kind has no use
// for, reporting whether there was any: a printer or generic queue's job
// limit (always 1), working-set values, and CPU times; a batch queue's
// printer options; a generic queue's printer and forms. VMS 7.1's
// ALTER_QUEUE of a printer queue's JOB_LIMIT succeeded so, with
// JBC$_ITMREMOVED (A.5); the rest are taken to be the same (unconfirmed).
func (q *Queue) removeForeign() bool {
	before := q.foreignState()

	switch q.Kind {
	case KindBatch:
		q.Device, q.Printer, q.Form, q.DefaultForm, q.Processor = "", "", "", "", ""
		q.Defaults, q.Separate = Defaults{}, Separate{}
		q.NoEnableGeneric, q.NoRecordBlocking, q.NoSizeSchedule, q.Lowercase = false, false, false, false
		q.BlockMinimum, q.BlockMaximum = 0, 0
	case KindPrinter, KindGeneric:
		q.JobLimit = 1
		q.WSDefault, q.WSQuota, q.WSExtent = 0, 0, 0
		q.CPUDefault, q.CPUMaximum = 0, 0

		if q.Kind == KindGeneric {
			q.Device, q.Printer, q.Form, q.DefaultForm = "", "", "", ""
		}
	}

	return q.foreignState() != before
}

// foreignState is a summary of a queue's fields that removeForeign may
// change, for it to see whether it changed any.
func (q *Queue) foreignState() string {
	return fmt.Sprintf("%d %d %d %d %d %d %s %s %s %s %+v %+v %t %s %t %t %d %d %t",
		q.JobLimit, q.WSDefault, q.WSQuota, q.WSExtent, q.CPUDefault, q.CPUMaximum,
		q.Device, q.Printer, q.Form, q.DefaultForm, q.Defaults, q.Separate, q.NoEnableGeneric,
		q.Processor, q.NoRecordBlocking, q.NoSizeSchedule, q.BlockMinimum, q.BlockMaximum, q.Lowercase)
}

// CreateQueue is INITIALIZE/QUEUE/BATCH: CreateQueueOf a batch queue.
func (d *Database) CreateQueue(name string, set func(*Queue)) (q *Queue, created bool, err error) {
	return d.CreateQueueOf(name, KindBatch, set)
}

// CreateQueueOf is INITIALIZE/QUEUE: a new queue of kind kind named name
// with NewQueueOf's defaults, changed by set (the qualifiers given),
// stopped. A queue of that name that exists is changed instead, by set,
// if it is of that kind (JBC$_INCQUETYP if not, as VMS 7.1 answered
// INITIALIZE/QUEUE/BATCH of a printer queue) and stopped (JBC$_QUENOTMOD,
// changing nothing, if not), as VMS 7.1's CREATE_QUEUE of an existing
// queue succeeded. created says which it was. A name that isn't a
// queue's is JBC$_INVPARLEN or JBC$_INVQUENAM, a value out of range
// JBC$_INVPARVAL, and what changeQueue refuses as it says.
func (d *Database) CreateQueueOf(name string, kind QueueKind, set func(*Queue)) (q *Queue, created bool, err error) {
	if err := ValidQueueName(name); err != nil {
		return nil, false, err
	}

	if q := d.Queue(name); q != nil {
		if q.Kind != kind {
			return q, false, refuse("JBC$_INCQUETYP")
		}

		if err := applyQueue(q, OpModifyQueue); err != nil {
			return q, false, err
		}

		return q, false, d.changeQueue(q, set)
	}

	q = NewQueueOf(name, kind)
	if err := d.changeQueue(q, set); err != nil {
		return nil, false, err
	}

	d.Queues = append(d.Queues, q)
	d.sortQueues()

	return q, true, nil
}

// SetQueue is SET QUEUE: the queue's attributes changed by set, in any
// state.
func (d *Database) SetQueue(name string, set func(*Queue)) error {
	q, err := d.queue(name)
	if err != nil {
		return err
	}

	return d.changeQueue(q, set)
}

// StartQueue is START/QUEUE: the queue started (or continued) on node,
// a printer queue's device taken to be its printer as named
// (StartQueueOn).
func (d *Database) StartQueue(name, node string) error {
	return d.StartQueueOn(name, node, func(device string) (PrinterInfo, string) {
		return PrinterInfo{Name: deviceKey(device)}, ""
	})
}

// PrinterInfo is what the caller of StartQueueOn found of a printer
// queue's device: the printer's physical name ("LPA0"), and whether it
// prints lower case (its LP$M_LOWER characteristic).
type PrinterInfo struct {
	Name      string
	Lowercase bool
}

// StartQueueOn is START/QUEUE: the queue started (or continued) on node.
// A stopped printer queue needs its printer, which printer finds from
// the queue's device name, or names the refusal why there is none
// (SS$_NOSUCHDEV, SS$_IVDEVNAM), and which no other started queue may
// hold: one with no device is SS$_IVDEVNAM, one whose printer another
// queue holds SS$_DEVALLOC, as VMS 7.1 answered (A.4's Q04, Q08, Q10,
// Q11). Each of those is Kept: the queue stays stopped but records the
// node, as VMS 7.1's showed "on SIMVAX::" after. A queue started
// records its printer's name and lower case (Queue.Printer,
// Queue.Lowercase).
func (d *Database) StartQueueOn(name, node string, printer func(device string) (PrinterInfo, string)) error {
	q, err := d.queue(name)
	if err != nil {
		return err
	}

	var info PrinterInfo

	if q.Kind == KindPrinter && q.State == QueueStopped {
		bad := ""

		switch {
		case q.Device == "":
			bad = "SS$_IVDEVNAM"
		default:
			info, bad = printer(q.Device)
			if bad == "" && d.DeviceQueue(info.Name) != nil {
				bad = "SS$_DEVALLOC"
			}
		}

		if bad != "" {
			q.Node = node

			return keep(bad)
		}
	}

	wasStopped := q.State == QueueStopped

	if err := applyQueue(q, OpStartQueue); err != nil {
		return err
	}

	q.Node = node

	if q.Kind == KindPrinter && wasStopped {
		q.Printer, q.Lowercase = info.Name, info.Lowercase
	}

	return nil
}

// PauseQueue is STOP/QUEUE: the queue paused. Its executing jobs are the
// caller's to suspend.
func (d *Database) PauseQueue(name string) error {
	q, err := d.queue(name)
	if err != nil {
		return err
	}

	return applyQueue(q, OpPauseQueue)
}

// StopQueueNext is STOP/QUEUE/NEXT: the queue stops now if nothing is
// executing, or when its last executing job ends (Finish).
func (d *Database) StopQueueNext(name string) error {
	q, err := d.queue(name)
	if err != nil {
		return err
	}

	if err := applyQueue(q, OpStopQueueNext); err != nil {
		return err
	}

	d.settle(q)

	return nil
}

// ResetQueue is STOP/QUEUE/RESET: the queue stopped at once, and each
// executing job marked to end with JBC$_QUERESET, or on a printer queue
// to be requeued, to print again from its start when the queue starts
// (VMS 7.1's M26, A.5). It returns those jobs, whose processes (or
// printing) the caller stops; each then goes to Finish.
func (d *Database) ResetQueue(name string) ([]*Job, error) {
	q, err := d.queue(name)
	if err != nil {
		return nil, err
	}

	if err := applyQueue(q, OpResetQueue); err != nil {
		return nil, err
	}

	var ending []*Job

	for _, j := range d.QueueJobs(name) {
		if j.Status != JobExecuting {
			continue
		}

		if q.Kind == KindPrinter {
			j.Ending, j.Requeue = 0, &Requeue{}
		} else {
			j.Ending, j.Requeue = vmsdef.Symbols["JBC$_QUERESET"], nil
		}

		ending = append(ending, j)
	}

	return ending, nil
}

// DeleteQueue is DELETE/QUEUE: a stopped queue removed with its jobs. A
// queue a generic queue names is JBC$_REFERENCED (A.4).
func (d *Database) DeleteQueue(name string) error {
	q, err := d.queue(name)
	if err != nil {
		return err
	}

	if err := applyQueue(q, OpDeleteQueue); err != nil {
		return err
	}

	for _, g := range d.Queues {
		for _, t := range g.Generic {
			if strings.EqualFold(t, q.Name) {
				return refuse("JBC$_REFERENCED")
			}
		}
	}

	kept := d.Jobs[:0]

	for _, j := range d.Jobs {
		if j.Queue != q.Name {
			kept = append(kept, j)
		}
	}

	d.Jobs = kept

	for i, other := range d.Queues {
		if other == q {
			d.Queues = append(d.Queues[:i], d.Queues[i+1:]...)

			break
		}
	}

	return nil
}

// DeviceQueue returns the started (or paused, or stopping) printer queue
// holding the printer device names (its physical name, in any case, with
// or without its underscore and colon), or nil: one queue at a time holds
// a printer.
func (d *Database) DeviceQueue(device string) *Queue {
	key := deviceKey(device)

	for _, q := range d.Queues {
		if q.Kind == KindPrinter && q.Started() && q.heldDevice() == key {
			return q
		}
	}

	return nil
}

// deviceKey is a device's name as DeviceQueue compares names: upper case,
// without a leading underscore or a trailing colon.
func deviceKey(device string) string {
	return strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(device), "_"), ":"))
}

// heldDevice is the printer a started queue holds: the physical device it
// was started on, or, in a file that doesn't say, its device's name.
func (q *Queue) heldDevice() string {
	if q.Printer != "" {
		return deviceKey(q.Printer)
	}

	return deviceKey(q.Device)
}

// ExecutingJob returns the job the queue called name is running, the
// first by entry if it runs more than one, or nil: STOP/QUEUE/ABORT and
// /REQUEUE without /ENTRY end a printer queue's job (A.4's P80, P81).
func (d *Database) ExecutingJob(name string) *Job {
	for _, j := range d.QueueJobs(name) {
		if j.Status == JobExecuting {
			return j
		}
	}

	return nil
}

// StartManager is START/QUEUE/MANAGER: the manager's state started, with
// the directory given (kept, not used).
func (d *Database) StartManager(directory string, now time.Time) {
	d.Manager.State = ManagerStarted
	d.Manager.Started = now

	if directory != "" {
		d.Manager.Directory = directory
	}
}

// StopManager is STOP/QUEUE/MANAGER: the manager's state stopped, so the
// next session doesn't start it.
func (d *Database) StopManager() { d.Manager.State = ManagerStopped }
