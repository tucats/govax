package corevms

import (
	"strings"

	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
)

// The queue operations (docs/planning/PHASE-98 - batch queues.md,
// subtask 6, Decisions 5 and 8): creating, starting, stopping, changing,
// and deleting a batch queue, and reading the queues for SHOW QUEUE. DCL's
// queue commands and $SNDJBC's queue functions both call these, so the
// checks are made in one place and in one order, VMS 7.1's as the probe
// showed it (testdata/bat98): the queue manager running here
// (managerHere), the queue's name, the queue's existence, the asker's
// access (OPER to create one, manage access to change one; NOOPER and
// NOPRIV), and last the queue's state (internal/jobqueue's queueRules:
// STARTED, QUENOTMOD, QUENOTSTOP). Each change is made to the database
// under its lock and saved at once (jobqueue.Update): a refusal saves
// nothing.

// QueueSet changes a queue's attributes: the qualifiers of
// INITIALIZE/QUEUE, START/QUEUE, and SET QUEUE, or $SNDJBC's items. nil
// changes nothing. A value out of range is refused (JBC$_INVPARVAL) and
// changes nothing.
type QueueSet func(*jobqueue.Queue)

// QueueStop says how STOP/QUEUE stops a queue.
type QueueStop int

// The ways STOP/QUEUE stops a queue.
const (
	// StopPause is STOP/QUEUE ($SNDJBC's PAUSE_QUEUE): the queue pauses,
	// its executing jobs suspended.
	StopPause QueueStop = iota
	// StopNext is STOP/QUEUE/NEXT (STOP_QUEUE): no more jobs started, the
	// queue stopped when its executing jobs end.
	StopNext
	// StopReset is STOP/QUEUE/RESET (RESET_QUEUE): stopped at once, its
	// executing jobs ended with JBC$_QUERESET.
	StopReset
)

// changeQueuesHere is changeQueues for an operation that needs the queue
// manager running in this session (managerHere).
func (env *Environment) changeQueuesHere(change func(*jobqueue.Database) error) error {
	if st, err := env.managerHere(); err != nil || st != 0 {
		return queueResult(st, err)
	}

	return env.System.updateJobs(change)
}

// managedQueue is the queue called name in d, if the process may manage
// it: JBC$_NOSUCHQUE or JBC$_NOPRIV otherwise.
func (env *Environment) managedQueue(d *jobqueue.Database, name string) (*jobqueue.Queue, error) {
	q := d.Queue(queueName(name))
	if q == nil {
		return nil, queueStatus(jbcNoSuchQue)
	}

	if !env.QueueAccess(q, security.QueueManage) {
		return nil, queueStatus(jbcNoPriv)
	}

	return q, nil
}

// CreateQueue is INITIALIZE/QUEUE (and $SNDJBC's CREATE_QUEUE): a queue
// of kind kind (a batch queue with /BATCH, else a printer queue: VMS
// 7.1's CREATE_QUEUE with no kind made one, A.4) named name made with
// set's attributes, stopped, or with start started at once (/START,
// CREATE_START; startQueue). Making one needs OPER (JBC$_NOOPER). A
// queue of that name that exists is changed by set instead, which needs
// manage access to it, and only while it is stopped (JBC$_QUENOTMOD,
// changing nothing, as VMS 7.1 answered for a started queue); of another
// kind it is JBC$_INCQUETYP (A.4's Q19). What set gives that the queue's
// kind has no use for is removed, the rest made, JBC$_ITMREMOVED.
func (env *Environment) CreateQueue(name string, kind jobqueue.QueueKind, start bool, set QueueSet) error {
	if st, err := env.managerHere(); err != nil || st != 0 {
		return queueResult(st, err)
	}

	name = queueName(name)
	if err := jobqueue.ValidQueueName(name); err != nil {
		return err
	}

	err := env.System.updateJobs(func(d *jobqueue.Database) error {
		if q := d.Queue(name); q != nil {
			if !env.QueueAccess(q, security.QueueManage) {
				return queueStatus(jbcNoPriv)
			}
		} else if st := env.MayCreateQueue(); st != 0 {
			return queueStatus(st)
		}

		q, _, err := d.CreateQueueOf(name, kind, set)
		if err != nil && !jobqueue.IsKept(err) {
			return err
		}

		if start {
			if serr := env.startQueue(d, q.Name); serr != nil {
				return serr
			}
		}

		return err
	})

	env.queueNotStarted(name, err)

	return err
}

// StartQueue is START/QUEUE (START_QUEUE): the queue started on this
// node, with set's attributes first (START/QUEUE takes INITIALIZE's), or
// a paused or stopping one continued (startQueue). A started queue is
// JBC$_STARTED, changing nothing.
func (env *Environment) StartQueue(name string, set QueueSet) error {
	var started string

	err := env.changeQueuesHere(func(d *jobqueue.Database) error {
		q, err := env.managedQueue(d, name)
		if err != nil {
			return err
		}

		started = q.Name

		if err := env.startQueue(d, q.Name); err != nil {
			return err
		}

		return d.SetQueue(q.Name, set)
	})

	env.queueNotStarted(started, err)

	return err
}

// startQueue starts the queue called name on this node: a printer queue
// on the printer its device names, found through the process's logical
// names (a node's name before it, this node's, left off). A device that
// isn't there is SS$_NOSUCHDEV, as VMS 7.1's queue on LPA9: was (A.4's
// Q11); one that isn't a printer SS$_IVDEVNAM (govax's choice,
// unconfirmed: the probe never started its queue on a disk; govax prints
// only on its printers, LPAn:). Those, a queue with no device, and a
// printer another started queue holds leave the queue stopped
// (jobqueue's StartQueueOn), which queueNotStarted tells the operators.
func (env *Environment) startQueue(d *jobqueue.Database, name string) error {
	// A printer queue started from stopped starts its symbiont afresh
	// (printjobs.go's printerFor).
	if q := d.Queue(name); q != nil && q.State == jobqueue.QueueStopped {
		defer func() {
			if q.State != jobqueue.QueueStopped {
				delete(env.System.printers, q.Name)
			}
		}()
	}

	return d.StartQueueOn(name, env.NodeName, func(device string) (jobqueue.PrinterInfo, string) {
		if node, rest, ok := strings.Cut(device, "::"); ok && strings.EqualFold(node, env.NodeName) {
			device = rest
		}

		p, st := env.printerDevice(device)

		switch {
		case st == ssNoSuchDev:
			return jobqueue.PrinterInfo{}, "SS$_NOSUCHDEV"
		case st != 0:
			return jobqueue.PrinterInfo{}, "SS$_IVDEVNAM"
		}

		return jobqueue.PrinterInfo{Name: p.Name, Lowercase: p.DevDepend&lpLower != 0}, ""
	})
}

// lpLower is LP$M_LOWER, the printer's lower-case characteristic.
var lpLower = vmsdef.Symbols["LP$M_LOWER"]

// queueNotStarted tells the operators, when err is a printer queue's
// START that failed (a jobqueue.Kept of an SS$ condition), as VMS 7.1's
// queue manager told them (A.4's Q04): two OPCOM messages from
// QUEUE_MANAGE, to the CENTRAL and PRINTER operators (which classes VMS
// uses is unconfirmed),
//
//	%QMAN-I-QUENOTSTART, queue PRT161_B could not be started on node SIMVAX
//	-SYSTEM-W-DEVALLOC, device already allocated to another user
func (env *Environment) queueNotStarted(name string, err error) {
	st := QueueErrorStatus(err)
	if !jobqueue.IsKept(err) || st>>16 != 0 {
		return
	}

	from := "Message from user QUEUE_MANAGE on " + env.NodeName
	env.opcomSend(opcClassCentral|opcClassPrinter, nil, from,
		"%QMAN-I-QUENOTSTART, queue "+name+" could not be started on node "+env.NodeName)
	env.opcomSend(opcClassCentral|opcClassPrinter, nil, from, "-"+strings.TrimPrefix(vmsdef.FormatMessage(st), "%"))
}

// StopQueue is STOP/QUEUE (PAUSE_QUEUE, STOP_QUEUE, RESET_QUEUE), by how.
// A stopped queue stays stopped, silently, as VMS 7.1's did.
//
// The executing jobs a pause suspends and a reset ends are the batch
// jobs' processes, which subtask 8 starts; here the database records the
// queue's state, and a reset marks the jobs it ends (jobqueue's
// ResetQueue).
func (env *Environment) StopQueue(name string, how QueueStop) error {
	return env.changeQueuesHere(func(d *jobqueue.Database) error {
		q, err := env.managedQueue(d, name)
		if err != nil {
			return err
		}

		switch how {
		case StopNext:
			return d.StopQueueNext(q.Name)
		case StopReset:
			_, err := d.ResetQueue(q.Name)

			return err
		}

		return d.PauseQueue(q.Name)
	})
}

// SetQueue is SET QUEUE (ALTER_QUEUE): the queue's attributes changed by
// set, in any state.
func (env *Environment) SetQueue(name string, set QueueSet) error {
	return env.changeQueuesHere(func(d *jobqueue.Database) error {
		q, err := env.managedQueue(d, name)
		if err != nil {
			return err
		}

		return d.SetQueue(q.Name, set)
	})
}

// DeleteQueue is DELETE/QUEUE (DELETE_QUEUE): a stopped queue removed,
// with its jobs (JBC$_QUENOTSTOP if it isn't stopped).
func (env *Environment) DeleteQueue(name string) error {
	return env.changeQueuesHere(func(d *jobqueue.Database) error {
		q, err := env.managedQueue(d, name)
		if err != nil {
			return err
		}

		return d.DeleteQueue(q.Name)
	})
}

// QueueView is one queue as SHOW QUEUE shows it to the process: a copy of
// the queue, its state as SHOW QUEUE words it, and whether the process may
// see its owner, protection, and ACL (QueueSecurityVisible).
type QueueView struct {
	Queue     jobqueue.Queue
	State     string
	Security  bool
	JobsCount int

	// FormStock and DefaultFormStock are the stocks of a printer queue's
	// mounted form and default form, which SHOW QUEUE shows after a
	// form's name when it is another ("mounted form PRT161_F
	// (stock=PRT161_STOCK)").
	FormStock        string
	DefaultFormStock string

	// Jobs are the queue's jobs as SHOW QUEUE lists them.
	Jobs []JobView
}

// QueueViews is SHOW QUEUE's reading of the database: the queues whose
// names match pattern (VMS's wildcards, "*" and "%"; "" or "*" is every
// queue), in order of name. A pattern matching none is JBC$_NOSUCHQUE
// (unconfirmed for a wildcard: the probe's every wildcard matched). Any
// session may read the queues, the manager running here or not
// (Decision 4), but not while the database says the manager is stopped
// (JBC$_JOBQUEDIS, as VMS answers with its manager stopped).
func (env *Environment) QueueViews(pattern string) ([]QueueView, error) {
	d, err := env.readStartedQueues()
	if err != nil {
		return nil, err
	}

	pattern = strings.ToUpper(queueName(pattern))
	if pattern == "" {
		pattern = "*"
	}

	var views []QueueView

	for _, q := range d.Queues {
		if !lnm.Match(pattern, strings.ToUpper(q.Name)) {
			continue
		}

		v := QueueView{
			Queue:     *q,
			State:     d.StateText(q),
			Security:  env.QueueSecurityVisible(q),
			JobsCount: len(d.QueueJobs(q.Name)),
			Jobs:      env.queueJobViews(d, q),
		}
		v.Queue.ACL = append([]jobqueue.ACE(nil), q.ACL...)

		if f := d.Form(q.Form); f != nil {
			v.FormStock = f.Stock
		}

		if f := d.Form(q.DefaultForm); f != nil {
			v.DefaultFormStock = f.Stock
		}

		views = append(views, v)
	}

	if len(views) == 0 {
		return nil, queueStatus(jbcNoSuchQue)
	}

	return views, nil
}
