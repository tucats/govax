package corevms

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// Host tasks: work another goroutine asks the machine to do. The
// machine's state is the machine goroutine's alone, so a goroutine of
// the host (a terminal script's engine) posts a task (PostHostTask), and
// the machine runs it the next time it looks at its events (pollEvents),
// between two processes' turns, as it sends the operator's reports
// (report.go). A reel loaded by a script while MOUNT waits for it is one
// (ScriptTerminal.AttachReel).

// hostTaskQueue is the tasks posted and not yet run. Any goroutine posts
// to it, under mu.
type hostTaskQueue struct {
	mu    sync.Mutex
	tasks []func()

	// posted is set while tasks has any, so that the machine's look at
	// an empty queue takes no lock.
	posted atomic.Bool
}

// PostHostTask asks the machine to run task at its next look at its
// events, and wakes it. Any goroutine may call it; task runs on the
// machine's.
func (sys *System) PostHostTask(task func()) {
	q := &sys.hostTasks

	q.mu.Lock()
	q.tasks = append(q.tasks, task)
	q.posted.Store(true)
	q.mu.Unlock()

	sys.Wake()
}

// runHostTasks runs the tasks posted since the last look. The machine's.
func (sys *System) runHostTasks() {
	q := &sys.hostTasks
	if !q.posted.Load() {
		return
	}

	q.mu.Lock()
	tasks := q.tasks
	q.tasks = nil
	q.posted.Store(false)
	q.mu.Unlock()

	for _, task := range tasks {
		task()
	}
}

// HostReels loads and unloads tape and disk drives for the host, out of
// band, as
// the command line's --attach does: nothing checked but the drive and
// the file, no operator told. The console sets it (System.Reels).
type HostReels interface {
	// AttachReel puts the reel file in device's drive, write-locked if
	// writeLocked, with capacity in millions of bytes ("" for the
	// default).
	AttachReel(device, file string, writeLocked bool, capacity string) error

	// DetachReel takes the reel out of device's drive.
	DetachReel(device string) error

	// AttachDisk puts the container file in the disk drive device,
	// write-locked if writeLocked (a script's ATTACH DISK).
	AttachDisk(device, file string, writeLocked bool) error

	// DetachDisk takes the container out of device's drive.
	DetachDisk(device string) error
}

// errNoReels is a reel to load in a system with no HostReels.
var errNoReels = errors.New("this system can't load its tape drives from the host")

// errHostTaskLate is a host task the machine didn't run in time: the
// system has stopped, or is shutting down.
var errHostTaskLate = errors.New("the system didn't carry it out")

// hostTaskWait is how long a script waits for the machine to run its
// task.
const hostTaskWait = time.Minute

// runOnMachine runs fn on the machine (PostHostTask) and waits for its
// result, at most hostTaskWait.
func (sys *System) runOnMachine(fn func() error) error {
	done := make(chan error, 1)

	sys.PostHostTask(func() { done <- fn() })

	select {
	case err := <-done:
		return err
	case <-time.After(hostTaskWait):
		return errHostTaskLate
	}
}

// AttachReel is termscript's ReelLoader: the reel put in the drive by
// the System's HostReels, on the machine.
func (s *ScriptTerminal) AttachReel(device, file string, writeLocked bool, capacity string) error {
	sys := s.sys.Load()
	if sys == nil || sys.Reels == nil {
		return errNoReels
	}

	defer s.signal()

	return sys.runOnMachine(func() error { return sys.Reels.AttachReel(device, file, writeLocked, capacity) })
}

// DetachReel is termscript's ReelLoader: the reel taken out of the drive.
func (s *ScriptTerminal) DetachReel(device string) error {
	sys := s.sys.Load()
	if sys == nil || sys.Reels == nil {
		return errNoReels
	}

	defer s.signal()

	return sys.runOnMachine(func() error { return sys.Reels.DetachReel(device) })
}

// AttachDisk is termscript's DiskLoader: the container put in the disk
// drive by the System's HostReels, on the machine.
func (s *ScriptTerminal) AttachDisk(device, file string, writeLocked bool) error {
	sys := s.sys.Load()
	if sys == nil || sys.Reels == nil {
		return errNoReels
	}

	defer s.signal()

	return sys.runOnMachine(func() error { return sys.Reels.AttachDisk(device, file, writeLocked) })
}

// DetachDisk is termscript's DiskLoader: the container taken out of the
// disk drive.
func (s *ScriptTerminal) DetachDisk(device string) error {
	sys := s.sys.Load()
	if sys == nil || sys.Reels == nil {
		return errNoReels
	}

	defer s.signal()

	return sys.runOnMachine(func() error { return sys.Reels.DetachDisk(device) })
}
