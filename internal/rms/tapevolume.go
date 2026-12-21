package rms

import (
	"errors"

	"github.com/tucats/govax/internal/ansilabel"
)

// ANSI-labeled tape volumes (docs/planning/PHASE-199 - ANSI tape
// volumes.md, Decision 2).
//
// A labeled tape begins with its volume labels: VOL1, which names the
// volume, and, when the volume was given a protection, VMS's VOL2. The
// first file's header labels follow, and the first file's expiration
// date is the volume's (the File Applications guide, 1.3.1.6.1).
// INITIALIZE and MOUNT read these labels to decide what they may do;
// INITIALIZE then writes a new volume over the reel: its volume labels
// and the empty file VMS puts on every volume it initializes, as VMS
// 7.1's INITIALIZE wrote it (testdata/tp197's first.tap):
//
//	VOL1 [VOL2] HDR1 HDR2 TM TM EOF1 EOF2 TM TM
//
// The empty file has no name, file sequence number 0, a fixed record
// format with no block or record length, no HDR3 or HDR4, and expires
// the day it is created; its file-set identifier is the volume's label.
// A protected volume (/PROTECTION) has VOL1's protected forms, the
// implementation identifier DECFILE11A, the accessibility character 1
// unless /LABEL gives one, and label version 4, and HDR1 and EOF1 the
// accessibility character 1, as VMS 7.1 wrote them (testdata/ans199b).
// Both reads and writes go through the drive's unit (TapeUnit), so the
// reel has one position, and leave the tape rewound.

// TapeLabels is what the beginning of a reel says of it.
type TapeLabels struct {
	// Blank says the reel holds nothing readable at its beginning: a
	// reel never written, or one whose first object can't be read.
	Blank bool

	// Volume is the VOL1 label, nil when the first record isn't one (an
	// unlabeled tape, or a blank one).
	Volume *ansilabel.Volume1

	// Protection is the VOL2 label that follows VOL1, nil when none does.
	Protection *ansilabel.Volume2

	// First is the first file's HDR1 label, nil when the volume labels
	// aren't followed by one.
	First *ansilabel.Header1
}

// Labeled reports whether the reel holds an ANSI volume: it begins with
// a VOL1 label.
func (l TapeLabels) Labeled() bool { return l.Volume != nil }

// ErrTapeNotLoaded is a volume operation on an empty tape drive.
var ErrTapeNotLoaded = errors.New("rms: the tape drive is empty")

// ErrTapeWriteLocked is INITIALIZE of a reel without its write ring.
var ErrTapeWriteLocked = errors.New("rms: the tape is write-locked")

// ReadTapeLabels reads the labels at the beginning of the reel in
// device's drive: VOL1, a VOL2 if one follows, and the first file's
// HDR1. The reel is acknowledged first (TapeUnit.PackAck), as MOUNT and
// INITIALIZE acknowledge it, and rewound before and after. It fails
// with ErrTapeNotLoaded for an empty drive, and with the reel's own
// failure if the host file can't be read.
func (t *MountTable) ReadTapeLabels(device string) (TapeLabels, error) {
	u := t.TapeUnit(device)
	if r := u.PackAck(); r.Outcome == TapeNoReel {
		return TapeLabels{}, ErrTapeNotLoaded
	}

	u.Rewind()
	defer u.Rewind()

	var labels TapeLabels

	for i := 0; ; i++ {
		r, err := u.Read(false, MaxTapeRead)
		if err != nil {
			return TapeLabels{}, err
		}

		if i == 0 {
			u.labelRead()
		}

		if r.Outcome != TapeOK {
			labels.Blank = i == 0 && r.Outcome == TapeDataError
			return labels, nil
		}

		l, err := ansilabel.Parse(r.Data)

		switch {
		case i == 0:
			// The first record is VOL1 or the tape isn't labeled.
			v, ok := l.(*ansilabel.Volume1)
			if err != nil || !ok {
				return labels, nil
			}

			labels.Volume = v
		case err != nil:
			// A label govax doesn't read (another standard's VOL3, a
			// user volume label): passed over, as VMS ignores them.
			if errors.Is(err, ansilabel.ErrUnknown) && i < 10 {
				continue
			}

			return labels, nil
		default:
			switch l := l.(type) {
			case *ansilabel.Volume2:
				labels.Protection = l
				continue
			case *ansilabel.Header1:
				if l.Kind == ansilabel.KindHeader {
					labels.First = l
				}
			}

			return labels, nil
		}
	}
}

// TapeInitOptions are INITIALIZE's choices for a new tape volume.
type TapeInitOptions struct {
	// Label is the volume's label, up to 6 characters.
	Label string

	// Accessibility is VOL1's accessibility character (/LABEL=
	// VOLUME_ACCESSIBILITY), 0 for none; Owner VOL1's owner identifier
	// (/LABEL=OWNER_IDENTIFIER), up to 14 characters.
	Accessibility byte
	Owner         string

	// Protected says the volume gets a VMS protection (/PROTECTION): a
	// VOL2 label holding OwnerUIC and Protection (a VMS protection mask,
	// set bits denying), unless Interchange (/INTERCHANGE) leaves VOL2
	// out.
	Protected   bool
	OwnerUIC    uint32
	Protection  uint16
	Interchange bool

	// Erase is /ERASE: the reel erased first, from the beginning.
	Erase bool

	// Today is the date the empty file is created and expires.
	Today ansilabel.Date
}

// InitializeTape writes a new, empty ANSI volume over the reel in
// device's drive, as this file's comment describes, and rewinds it. It
// fails with ErrTapeNotLoaded for an empty drive, ErrMounted for one
// with a tape mounted, and ErrTapeWriteLocked for a reel without its
// write ring. The caller has decided that the volume there may be
// overwritten (ReadTapeLabels).
func (t *MountTable) InitializeTape(device string, o TapeInitOptions) error {
	if _, mounted := t.TapeMounted(device); mounted {
		return ErrMounted
	}

	tape, ok := t.Tape(device)
	if !ok {
		return ErrTapeNotLoaded
	}

	if tape.WriteLocked() {
		return ErrTapeWriteLocked
	}

	u := t.TapeUnit(device)
	u.PackAck()
	u.Rewind()

	if o.Erase {
		if _, err := u.Erase(); err != nil {
			return err
		}
	}

	vol := &ansilabel.Volume1{ID: o.Label, Accessibility: o.Accessibility, Owner: o.Owner, Version: ansilabel.StandardVersion}

	labels := []ansilabel.Label{vol}

	hdr1 := &ansilabel.Header1{
		Kind: ansilabel.KindHeader, FileSet: o.Label, Section: 1, Sequence: 0, Generation: 1,
		Created: o.Today, Expires: o.Today, System: ansilabel.Implementation,
	}

	if o.Protected && !o.Interchange {
		vol.Implementation, vol.Version = ansilabel.Implementation, ansilabel.ProtectedVersion
		if vol.Accessibility == 0 {
			vol.Accessibility = ansilabel.ProtectedAccessibility
		}

		hdr1.Accessibility = ansilabel.ProtectedAccessibility
		labels = append(labels, &ansilabel.Volume2{Owner: o.OwnerUIC, Protection: o.Protection})
	}
	hdr2 := &ansilabel.Header2{Kind: ansilabel.KindHeader, RecordFormat: ansilabel.FormatFixed}

	eof1, eof2 := *hdr1, *hdr2
	eof1.Kind, eof2.Kind = ansilabel.KindEOF, ansilabel.KindEOF

	steps := []func() error{
		writeLabels(u, append(labels, hdr1, hdr2)...),
		writeMarks(u, 2),
		writeLabels(u, &eof1, &eof2),
		writeMarks(u, 2),
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	u.Rewind()

	return nil
}

// writeLabels is a step writing labels on u's reel, one record each.
func writeLabels(u *TapeUnit, labels ...ansilabel.Label) func() error {
	return func() error {
		for _, l := range labels {
			if _, err := u.Write(l.Format()); err != nil {
				return err
			}
		}

		return nil
	}
}

// writeMarks is a step writing n tape marks on u's reel.
func writeMarks(u *TapeUnit, n int) func() error {
	return func() error {
		for range n {
			if _, err := u.WriteTapeMark(); err != nil {
				return err
			}
		}

		return nil
	}
}
