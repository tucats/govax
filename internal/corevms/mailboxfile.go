package corevms

import (
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
)

// DCL's OPEN of a mailbox. VMS's DCL opens a mailbox as RMS opens any
// record device, so a command procedure can read and write one: READ
// takes the oldest message, WRITE sends one, and CLOSE gives the channel
// back. This file is the device side of that, for internal/dclshell.
//
// A program's RMS reaches a mailbox through recordDevice (recdevice.go),
// whose Get and Put answer ErrWait when the process must wait, and are
// called again when the wait is over. That suits a system service, which
// is one instruction that the machine runs again. DCL's READ and WRITE
// are Go that runs to its end, so they can't be run again: DCL waits for
// itself, the other processes running meanwhile, and asks here whether
// the wait is over. MailboxFile gives it the same reads and writes in
// that form. Each call reports waiting instead of returning ErrWait, and
// Readable and PutReady are the tests that DCL waits on.
//
// The rules are RMS's (recdevice.go's opening comment): a write finishes
// when its message has been read, a read of an empty mailbox waits for a
// message, and an end-of-file message is the file's end.

// MailboxFile is a mailbox that DCL's OPEN opened: one channel to it,
// assigned in executive mode as RMS assigns it.
type MailboxFile struct {
	dev *recordDevice
}

// OpenMailboxFile is DCL OPEN's step for a name that leads to a mailbox
// (mailbox true). It opens the mailbox for the access that fac asks for
// (FAB$V_GET, FAB$V_PUT) and makes it a process-permanent file, as OPEN
// makes one of whatever it opens. status is SS$_NORMAL, SS$_NOPRIV when
// the mailbox's protection refuses the access, or SS$_EXQUOTA when the
// process can hold no more open files.
func (env *Environment) OpenMailboxFile(spec string, fac byte) (e *rms.PermanentEntry, file *MailboxFile, mailbox bool, status uint32) {
	device, st := env.deviceName(spec)
	if st != 0 {
		return nil, nil, false, 0
	}

	d, found := env.Devices.Find(device)
	if !found || d.DevClass != iodev.DeviceClassMailbox {
		return nil, nil, false, 0
	}

	// The null device has a mailbox's class and no mailbox behind it.
	// DCL opens NL: by itself.
	if _, isMailbox := env.Mailboxes.For(d); !isMailbox {
		return nil, nil, false, 0
	}

	dev, _, st := env.OpenRecordDevice(device, fac)
	if st != ssNormal {
		return nil, nil, true, st
	}

	e, err := env.files.AddPermanent(&rms.FileHandle{Device: dev, Access: fac},
		rms.PermanentOptions{Device: env.PermanentDevice(device), RAT: fabRATPRN, SQO: true})
	if err != nil {
		dev.Close()

		return nil, nil, true, ssExQuota
	}

	return e, &MailboxFile{dev: dev.(*recordDevice)}, true, ssNormal
}

// Get reads the oldest message. With the mailbox empty it reports
// waiting, and the caller waits until Readable says a message has come,
// then calls Get again. Otherwise status is SS$_NORMAL with the message,
// or SS$_ENDOFFILE for an end-of-file message.
func (f *MailboxFile) Get() (record []byte, status uint32, waiting bool) {
	record, status, err := f.dev.Get()
	if err != nil {
		// The device recorded a wait for the scheduler, as it does for a
		// service. DCL waits for itself, so the record is dropped.
		f.dev.env.ClearPendingWait()

		return nil, 0, true
	}

	return record, status, false
}

// Readable reports whether a Get would find a message now.
func (f *MailboxFile) Readable() bool {
	m := f.dev.mbx
	m.prune()

	return len(m.messages) > 0
}

// Put writes record as one message, and is finished when the message
// has been read. Until then it reports waiting: the caller waits until
// PutReady says the write can go further, then calls Put again with the
// same record, which carries on from where it was. A full mailbox makes
// the write wait for room first. status is SS$_NORMAL, or the write's
// failure (SS$_MBTOOSML for a record longer than the mailbox takes).
func (f *MailboxFile) Put(record []byte) (status uint32, waiting bool) {
	status, _, err := f.dev.Put(record, false)
	if err != nil {
		f.dev.env.ClearPendingWait()

		return 0, true
	}

	return status, false
}

// PutReady reports whether the write under way can go further: its
// message has been read (or cancelled), or, for a write that waits for
// room in a full mailbox, there is room now or a read is waiting.
func (f *MailboxFile) PutReady() bool {
	r := f.dev

	switch {
	case !r.putting:
		return true
	case r.putWrite != nil:
		return r.putWrite.done || r.putWrite.cancelled
	}

	m := r.mbx
	m.prune()

	return len(m.readers) > 0 || m.queuedBytes()+uint32(len(r.putRecord)) <= m.BufQuo
}

// AbandonPut forgets the write under way, for a WRITE that a Ctrl/Y
// interrupted. A message that is already in the mailbox stays there for
// its reader; only the wait for it to be read is given up.
func (f *MailboxFile) AbandonPut() {
	r := f.dev
	r.putting, r.putRecord, r.putWrite = false, nil, nil
}
