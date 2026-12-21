package rms

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/ansilabel"
)

// Tape volume sets (docs/planning/PHASE-200 - RMS and DCL on tape.md,
// "Volume sets: what VMS 7.1 showed" and "Volume sets: the design").
//
// A file written past the end of a reel goes on to the next volume of
// its set, which the operator loads when asked. VMS 7.1 ended the
// volume where a write reported the end of the tape, the block written
// kept as data: a tape mark, EOV1 to EOV4 (the file's headers again,
// EOV1's block count this volume's), and two tape marks; it unloaded
// the reel and asked the TAPES operators
//
//	MOUNT relative volume 2 (RMS202) on _SIMVAX$MUA1:
//
// and, given the reel, wrote the file's header labels again on it, the
// section number one more and the file set identifier the set's (the
// first volume's label), a tape mark, and the rest of the data.
//
// rms ends the volume and checks the next; the operator is its caller's
// (corevms for a program's RMS, dclcmd for a command). A function that
// needs another volume returns a *TapeVolumeNeeded, having done nothing
// its caller sees, and is called again, unchanged, after TapeNextVolume
// has taken the operator's answer (Decision 6 of the design): so a write
// that reports the end of the tape ends the volume and succeeds, and it
// is the file's next write, its close, or $NXTVOL that returns the
// request, before doing anything.

// TapeVolumeRequest is what the operators are asked for.
type TapeVolumeRequest int

// The requests, as VMS 7.1's OPCOM worded them (testdata/rms200b).
const (
	// TapeMountVolume: "MOUNT relative volume n (label) on dev", the
	// next volume, its label one MOUNT was given.
	TapeMountVolume TapeVolumeRequest = iota

	// TapeMountNewVolume: "MOUNT new relative volume n (label) on dev",
	// after a reel refused, or for a volume past the labels MOUNT was
	// given; a REPLY must name the label.
	TapeMountNewVolume

	// TapeRemountVolume: "REMOUNT relative volume n (label) on dev", a
	// volume before the one loaded, the set's first for a search from
	// its start; a REPLY must name the label.
	TapeRemountVolume
)

// Verb is the request's words before "relative volume".
func (r TapeVolumeRequest) Verb() string {
	switch r {
	case TapeMountNewVolume:
		return "MOUNT new"
	case TapeRemountVolume:
		return "REMOUNT"
	}

	return "MOUNT"
}

// TapeVolumeTrouble is why the reel loaded for a request was refused,
// which the operators are told before the request is made again.
type TapeVolumeTrouble int

// The troubles.
const (
	// TapeTroubleNone: no reel was refused.
	TapeTroubleNone TapeVolumeTrouble = iota

	// TapeTroubleWrongVolume: the reel's label isn't the one asked for,
	// "label not on dev" (rms200b's X01).
	TapeTroubleWrongVolume

	// TapeTroubleBlank: the reel holds no labels, "I/O error
	// initializing volume on dev" and "parity error" (rms200b's X03,
	// a blank reel; simh's answer to a read of an empty image).
	TapeTroubleBlank

	// TapeTroubleNotExpired: REPLY/INITIALIZE_TAPE of a reel whose first
	// file hasn't expired (the DCL Dictionary's "normal protection and
	// expiration checks"; the operators' message unconfirmed).
	TapeTroubleNotExpired

	// TapeTroubleWriteLocked: a reel for a file being written, without
	// its write ring (the operators' message unconfirmed).
	TapeTroubleWriteLocked
)

// TapeVolumeNeeded is an rms function's need of another volume of the
// set mounted on Device: the operators are to be asked Request for
// relative volume Relative, labeled Label ("" when the reply is to name
// it), after being told Trouble. The function is called again once
// TapeNextVolume has the volume.
type TapeVolumeNeeded struct {
	Device   string
	Request  TapeVolumeRequest
	Relative int
	Label    string
	Trouble  TapeVolumeTrouble

	// Refused is the label of the reel refused (TapeTroubleWrongVolume),
	// "" for none.
	Refused string
}

func (e *TapeVolumeNeeded) Error() string {
	return fmt.Sprintf("rms: %s: %s relative volume %d (%s) needed", e.Device, e.Request.Verb(), e.Relative, e.Label)
}

// AsTapeVolumeNeeded is err's *TapeVolumeNeeded, nil when it is none.
func AsTapeVolumeNeeded(err error) *TapeVolumeNeeded {
	var need *TapeVolumeNeeded
	if errors.As(err, &need) {
		return need
	}

	return nil
}

// TapeVolumeAnswer is the operator's answer to a request, as REPLY gave
// it: Label, its text (the label, which a REMOUNT and a MOUNT NEW need);
// Initialize for REPLY/INITIALIZE_TAPE (the reel loaded initialized with
// the label); Blank for REPLY/BLANK_TAPE (initialized without reading
// it; the caller has checked VOLPRO).
type TapeVolumeAnswer struct {
	Label      string
	Initialize bool
	Blank      bool
}

// switchKind is what a pending switch of volumes is for.
type switchKind int

const (
	switchWrite switchKind = iota // a file written goes on
)

// volumeSwitch is a switch of volumes under way: the ACP has ended or
// left a volume and waits for the next (TapeNextVolume).
type volumeSwitch struct {
	kind switchKind
	file *TapeFile
	need TapeVolumeNeeded
}

// needed is the switch's request, a copy for the caller.
func (p *volumeSwitch) needed() *TapeVolumeNeeded {
	need := p.need

	return &need
}

// nextRequest is the request for relative volume n of m's set, on
// device: MOUNT with the label MOUNT was given for it (or derived), else
// MOUNT NEW with none.
func (m *TapeMount) nextRequest(device string, n int) TapeVolumeNeeded {
	label := m.VolumeLabel(n)
	if label == "" {
		return TapeVolumeNeeded{Device: device, Request: TapeMountNewVolume, Relative: n}
	}

	return TapeVolumeNeeded{Device: device, Request: TapeMountVolume, Relative: n, Label: label}
}

// TapeSwitchPending is the request the set mounted on device waits on,
// nil when none: a caller that was told of one asks it again with this,
// after a wait that ended without an answer.
func (t *MountTable) TapeSwitchPending(device string) *TapeVolumeNeeded {
	_, acp, _, err := t.labeledMount(device)
	if err != nil || acp.pending == nil {
		return nil
	}

	return acp.pending.needed()
}

// endVolume ends the volume f is being written on, where the tape is
// (after the block that reported the end of the tape): a tape mark,
// f's trailers as EOV labels (EOV1 counting the blocks on this volume),
// two tape marks; then the reel is unloaded and the switch to the next
// volume pending.
func (f *TapeFile) endVolume(u *TapeUnit, acp *tapeACP, m *TapeMount) error {
	trailers := f.hdrs.trailers(ansilabel.KindEOV, f.blocks)

	steps := []func() error{
		func() error { return writeTapeMark(u) },
		func() error { return writeTapeLabels(u, trailers) },
		func() error { return writeTapeMark(u) },
		func() error { return writeTapeMark(u) },
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	if _, err := u.Unload(); err != nil {
		return err
	}

	acp.pending = &volumeSwitch{kind: switchWrite, file: f, need: m.nextRequest(f.key, m.Relative+1)}

	return nil
}

// trailers are h's labels as trailers of kind (EOF or EOV), the first
// counting blocks.
func (h tapeHeaders) trailers(kind ansilabel.Kind, blocks int) []ansilabel.Label {
	first := h.h1
	first.Kind, first.BlockCount = kind, blocks
	trailers := []ansilabel.Label{&first}

	if h.h2 != nil {
		l := *h.h2
		l.Kind = kind
		trailers = append(trailers, &l)
	}

	if h.h3 != nil {
		l := *h.h3
		l.Kind = kind
		trailers = append(trailers, &l)
	}

	if h.h4 != nil {
		l := *h.h4
		l.Kind = kind
		trailers = append(trailers, &l)
	}

	return trailers
}

// fileSet is the file set identifier of a file created on m's volume:
// the set's, the first volume's label, on any of its volumes (VMS 7.1's
// SMALL.DAT on RMS202 carried RMS201, testdata/rms200b's set2.tap).
func (m *TapeMount) fileSet() string {
	if m.SetID != "" {
		return m.SetID
	}

	return m.Volume.ID
}

// headerLabels are h's labels as headers, in order.
func (h tapeHeaders) headerLabels() []ansilabel.Label {
	labels := []ansilabel.Label{&h.h1}

	if h.h2 != nil {
		labels = append(labels, h.h2)
	}

	if h.h3 != nil {
		labels = append(labels, h.h3)
	}

	if h.h4 != nil {
		labels = append(labels, h.h4)
	}

	return labels
}

// TapeNextVolume takes the operator's answer a to the request the set
// mounted on device waits on (a *TapeVolumeNeeded a function returned):
// the reel now in the drive is checked, or initialized as the answer
// says, and the switch made, so that the function can be called again.
// A reel refused is another *TapeVolumeNeeded, MOUNT NEW, naming the
// trouble. Nothing pending is no error.
func (t *MountTable) TapeNextVolume(device string, a TapeVolumeAnswer) error {
	m, acp, u, err := t.labeledMount(device)
	if err != nil {
		return err
	}

	p := acp.pending
	if p == nil {
		return nil
	}

	// A reel refused is unloaded, as VMS 7.1 unloaded RMS399 and the
	// blank reel (testdata/rms200b's X01 to X03), and MOUNT NEW asked.
	again := func(trouble TapeVolumeTrouble, refused string) error {
		if _, err := u.Unload(); err != nil {
			return err
		}

		p.need.Request, p.need.Trouble, p.need.Refused = TapeMountNewVolume, trouble, refused

		return p.needed()
	}

	// A label to look for: the request's, else the reply's.
	label := p.need.Label
	if label == "" {
		label = strings.ToUpper(strings.TrimSpace(a.Label))
	}

	if _, loaded := t.Tape(device); !loaded || label == "" {
		p.need.Trouble, p.need.Refused = TapeTroubleNone, ""

		return p.needed()
	}

	switch p.kind {
	case switchWrite:
		vol1, trouble, refused, err := t.writableVolume(device, m, u, label, a)
		if err != nil {
			return err
		}

		if trouble != TapeTroubleNone {
			return again(trouble, refused)
		}

		return p.file.continueOn(u, acp, m, vol1, p.need.Relative)
	}

	return nil
}

// writableVolume readies the reel in device's drive as the set's next
// volume, labeled label, for a file written: initialized when the answer
// says so, else checked. It returns the volume's VOL1, or the trouble
// that refuses the reel (and the refused reel's label); the tape is left
// after the volume labels.
func (t *MountTable) writableVolume(device string, m *TapeMount, u *TapeUnit, label string, a TapeVolumeAnswer) (ansilabel.Volume1, TapeVolumeTrouble, string, error) {
	tape, _ := t.Tape(device)
	if tape.WriteLocked() {
		return ansilabel.Volume1{}, TapeTroubleWriteLocked, "", nil
	}

	if !a.Blank {
		labels, err := t.ReadTapeLabels(device)
		if err != nil {
			return ansilabel.Volume1{}, TapeTroubleNone, "", err
		}

		switch {
		case !labels.Labeled():
			// A reel without labels: REPLY/INITIALIZE_TAPE can't read it
			// either (the DCL Dictionary's REPLY: "Use the /BLANK_TAPE
			// qualifier").
			return ansilabel.Volume1{}, TapeTroubleBlank, "", nil
		case a.Initialize:
			if f := labels.First; f != nil && !m.OverrideExpiration && t.tapeToday().Before(f.Expires) {
				return ansilabel.Volume1{}, TapeTroubleNotExpired, labels.Volume.ID, nil
			}
		case labels.Volume.ID != label:
			return ansilabel.Volume1{}, TapeTroubleWrongVolume, labels.Volume.ID, nil
		default:
			if err := seekFile(u, 1); err != nil {
				return ansilabel.Volume1{}, TapeTroubleNone, "", err
			}

			return *labels.Volume, TapeTroubleNone, "", nil
		}
	}

	// Initialized as the set's: VOL1 as INITIALIZE writes it (and VOL2
	// for a protected set, unconfirmed), no empty file (rms200b's X02
	// and X03).
	u.PackAck()
	u.Rewind()

	vol := ansilabel.Volume1{ID: label, Version: ansilabel.StandardVersion}
	volumeLabels := []ansilabel.Label{&vol}

	if m.Protected {
		vol.Implementation, vol.Version = ansilabel.Implementation, ansilabel.ProtectedVersion
		vol.Accessibility = ansilabel.ProtectedAccessibility
		volumeLabels = append(volumeLabels, &ansilabel.Volume2{Owner: m.VolumeOwner, Protection: m.Protection})
	}

	if err := writeTapeLabels(u, volumeLabels); err != nil {
		return ansilabel.Volume1{}, TapeTroubleNone, "", err
	}

	return vol, TapeTroubleNone, "", nil
}

// continueOn goes on writing f on the volume vol1, relative volume n of
// m's set, the tape after its volume labels: f's header labels again,
// the next section, the set's identifier the file set's, and a tape
// mark; the mount's volume is now vol1.
func (f *TapeFile) continueOn(u *TapeUnit, acp *tapeACP, m *TapeMount, vol1 ansilabel.Volume1, n int) error {
	h := f.hdrs
	h.h1.Section++
	h.h1.FileSet, h.h1.BlockCount = m.SetID, 0

	if err := writeTapeLabels(u, h.headerLabels()); err != nil {
		return err
	}

	if err := writeTapeMark(u); err != nil {
		return err
	}

	m.Volume, m.Relative = vol1, n
	f.hdrs, f.blocks, f.trailed, f.atEnd = h, 0, false, false
	acp.pending, acp.next = nil, 1

	return nil
}
