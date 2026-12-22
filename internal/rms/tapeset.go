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

	// Write says the volume is wanted for a file written on past the
	// end of a reel, so a blank reel may be initialized for it; a read
	// or a search needs a volume already written.
	Write bool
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

// ErrTapeVolumeAborted is the operators' refusal of a volume: REPLY/
// ABORT of a REMOUNT, or a request no one can answer (corevms's
// tapevolume.go). The function that needed the volume fails, SS$_ABORT
// in its STV.
var ErrTapeVolumeAborted = errors.New("rms: the request for a tape volume was aborted")

// TapeVolumeFailure is a wait for a volume that ended without it
// (Context's AwaitTapeVolume): Err is ErrTapeVolumeAborted, or a
// failure reading the reel loaded. The function that needed the volume
// fails.
type TapeVolumeFailure struct {
	Err error
}

func (e *TapeVolumeFailure) Error() string { return "rms: no tape volume: " + e.Err.Error() }

func (e *TapeVolumeFailure) Unwrap() error { return e.Err }

// commandVolume runs op, a step of a utility's work on a tape, and again
// each time it needs another volume of a set and the command's wait
// (AwaitTapeVolume) has it there. It returns op's last error, or the
// wait's.
func (s *Session) commandVolume(op func() error) error {
	for {
		err := op()

		need := AsTapeVolumeNeeded(err)
		if need == nil || s.AwaitTapeVolume == nil {
			return err
		}

		if err := s.AwaitTapeVolume(need); err != nil {
			return err
		}
	}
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
	switchWrite  switchKind = iota // a file written goes on
	switchRead                     // a file read goes on
	switchVolume                   // a volume a walk or an open needs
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

// TapeAbandonSwitch gives up the switch of volumes the set mounted on
// device waits on, as an operator's REPLY/ABORT of a REMOUNT, a Ctrl/Y,
// or the requester's deletion does: the walk under way is forgotten,
// and a file waiting to go on is closed where it is, unfinished (its
// volume ended or left; what VMS leaves of such a file is unconfirmed).
// The function that needed the volume fails; called again, it asks
// anew. Nothing pending is no error.
func (t *MountTable) TapeAbandonSwitch(device string) {
	_, acp, _, err := t.labeledMount(device)
	if err != nil || acp.pending == nil {
		return
	}

	if f := acp.pending.file; f != nil && acp.open == f {
		acp.open = nil
	}

	acp.pending, acp.walk, acp.lost = nil, nil, true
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

	need := m.nextRequest(f.key, m.Relative+1)
	need.Write = true
	acp.pending = &volumeSwitch{kind: switchWrite, file: f, need: need}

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

		acp.lost = false

		return p.file.continueOn(u, acp, m, vol1, p.need.Relative)
	case switchRead:
		h, vol1, trouble, refused, err := t.readableSection(device, m, u, label, p.file)
		if err != nil {
			return err
		}

		if trouble != TapeTroubleNone {
			return again(trouble, refused)
		}

		m.arrive(vol1, p.need.Relative)
		p.file.hdrs, p.file.blocks, p.file.atEnd, p.file.info.Index = h, 0, false, 1
		acp.pending, acp.lost = nil, false
		acp.at(1)

		return nil
	case switchVolume:
		labels, err := t.ReadTapeLabels(device)
		if err != nil {
			return err
		}

		switch {
		case !labels.Labeled():
			return again(TapeTroubleBlank, "")
		case labels.Volume.ID != label:
			return again(TapeTroubleWrongVolume, labels.Volume.ID)
		}

		// The place stays where it was, on the volume it was on: the
		// function called again asks from there.
		was := acp.nextVolume
		if was == 0 {
			was = m.Relative
		}

		m.arrive(*labels.Volume, p.need.Relative)
		acp.pending, acp.nextVolume, acp.lost = nil, 0, false

		if was != m.Relative {
			acp.nextVolume = was
		}

		return nil
	}

	return nil
}

// arrive makes vol1, relative volume n of m's set, the volume loaded,
// its label kept for a request for it later (a volume past the labels
// MOUNT was given takes the label its reply named).
func (m *TapeMount) arrive(vol1 ansilabel.Volume1, n int) {
	m.Volume, m.Relative = vol1, n

	if n == len(m.Labels)+1 {
		m.Labels = append(m.Labels, vol1.ID)
	}
}

// askVolume unloads the reel in device's drive and makes the switch to
// relative volume n of m's set pending, returning its request: REMOUNT
// for a volume before the one loaded, as VMS 7.1 asked for RMS201 to
// list the set again (testdata/rms200b's D01), else MOUNT, as it asked
// for RMS202 once more after it; MOUNT NEW for a volume whose label
// isn't known.
func (t *MountTable) askVolume(device string, m *TapeMount, u *TapeUnit, acp *tapeACP, n int) error {
	if acp.pending == nil {
		// A reel that isn't the set's (lost) stays for the operator to
		// take out; the set's own is unloaded.
		if !acp.lost {
			if _, err := u.Unload(); err != nil {
				return err
			}
		}

		need := m.nextRequest(normalizeDeviceName(device), n)
		if n < m.Relative && need.Label != "" {
			need.Request = TapeRemountVolume
		}

		acp.pending = &volumeSwitch{kind: switchVolume, need: need}
	}

	return acp.pending.needed()
}

// tapePlace is a file's place in a volume set (design item 7): the
// relative volume it starts on, and its index there, from 1 (a file's
// continuation is index 1 of the volume after).
type tapePlace struct {
	relative, index int
}

// before reports whether p comes before q in the set.
func (p tapePlace) before(q tapePlace) bool {
	return p.relative < q.relative || p.relative == q.relative && p.index < q.index
}

// setStart is the place of a set's first file.
var setStart = tapePlace{relative: 1, index: 1}

// setWalk is a walk of a volume set's files under way, kept in the ACP
// across the switches of volumes it needs (design item 6): called again
// after a switch, it goes on from where it was.
type setWalk struct {
	// key names the walk (its caller's question); from is where it
	// started, and at the file it reads next.
	key      string
	from, at tapePlace

	// wrapped says the walk has reached the set's end and gone on from
	// its start, to from.
	wrapped bool

	// files are the files found so far, in the walk's order, and carry
	// the one of them whose next section is on the next volume (-1 for
	// none, or one whose start the walk didn't see). goesOn says the
	// last file read on the volume ends with EOV labels.
	files  []TapeEntry
	carry  int
	goesOn bool

	done bool
}

// setListing is a finished walk of every file, kept for a search that
// goes on ($SEARCH called again), which VMS's ACP continues where it
// is: listing the set again would ask for its volumes again.
type setListing struct {
	from  tapePlace
	files []TapeEntry
}

// walkSet gives the files of the labeled tape or volume set mounted on
// device in the order a search finds them (VMS 7.1: from the file the
// tape is at to the end, then from the beginning, testdata/rms200's
// C02): from the file at from to the end of the set, then from the
// set's start back to from. Each file starts a TapeEntry when its first
// section is read, at its place; its blocks are its sections' added up
// (VMS 7.1's DIRECTORY/FULL of BIG.DAT, 600 of 487 and 113, testdata/
// rms200b's D01); a section whose file started before the walk began is
// passed over. With stop, the walk ends at the first file stop takes,
// its blocks its first section's (unconfirmed: VMS 7.1 opened BIG.DAT
// without asking for RMS202, R01), the tape left after it. A volume the
// walk needs that isn't loaded is a *TapeVolumeNeeded (askVolume), and
// the walk, called again with the same key once it is there, goes on.
// Without fresh, a walk of every file that has been made from from
// before is given again (setListing).
func (t *MountTable) walkSet(device, key string, from tapePlace, stop func(TapeEntry) bool, fresh bool) ([]TapeEntry, error) {
	m, acp, u, err := t.readyMount(device)
	if err != nil {
		return nil, err
	}

	if acp.open != nil {
		return nil, ErrACPAccessConflict
	}

	if l := acp.listing; !fresh && stop == nil && l != nil && l.from == from {
		return l.files, nil
	}

	w := acp.walk
	if w == nil || w.key != key || w.from != from {
		w = &setWalk{key: key, from: from, at: from, carry: -1}
		acp.walk = w
	}

	for !w.done {
		if w.at.relative != m.Relative {
			return nil, t.askVolume(device, m, u, acp, w.at.relative)
		}

		if err := w.readVolume(u, m.Relative, stop); err != nil {
			acp.walk = nil

			return nil, err
		}
	}

	acp.walk = nil

	if stop == nil {
		acp.listing = &setListing{from: from, files: w.files}
	}

	return w.files, nil
}

// readVolume reads w's files on the volume loaded, relative volume
// relative, from w.at on, to the volume's end, where it decides what
// comes next: the next volume when the last file goes on, else the
// set's start when the walk hasn't wrapped, else the end of the walk.
func (w *setWalk) readVolume(u *TapeUnit, relative int, stop func(TapeEntry) bool) error {
	if err := seekFile(u, w.at.index); err != nil {
		return err
	}

	for {
		h, end, err := readHeaders(u)
		if err != nil {
			return err
		}

		// Back at from after wrapping: done (a continuation section,
		// counted, goes first).
		if w.wrapped && !w.at.before(w.from) && (end || h.h1.Section <= 1) {
			w.done = true

			return nil
		}

		if end {
			switch {
			case w.goesOn:
				w.at, w.goesOn = tapePlace{relative: relative + 1, index: 1}, false
			case !w.wrapped && w.from != setStart:
				w.wrapped, w.at = true, setStart
			default:
				w.done = true
			}

			return nil
		}

		blocks, goesOn, err := readTrailers(u)
		if err != nil {
			return err
		}

		w.goesOn = goesOn

		switch {
		case h.h1.Section > 1:
			if w.carry >= 0 && w.files[w.carry].ID.Num == uint16(h.h1.Sequence) {
				w.files[w.carry].Blocks += blocks
			}
		case h.empty():
		default:
			w.files = append(w.files, TapeEntry{
				TapeFileInfo: infoOf(tapeEntry{index: w.at.index, hdrs: h}, relative),
				Attributes:   tapeAttributes(h),
				Blocks:       blocks,
			})
			w.carry = len(w.files) - 1

			if stop != nil && stop(w.files[w.carry]) {
				w.done = true

				return nil
			}
		}

		if !goesOn {
			w.carry = -1
		}

		w.at.index++
	}
}

// readTrailers moves the tape from a file's data, just past its header
// labels' tape mark, past its trailer labels to the next file's
// headers, reading the first: its block count, and whether it is EOV1,
// the file going on on the next volume.
func readTrailers(u *TapeUnit) (blocks int, goesOn bool, err error) {
	if err := skipMarks(u, 1); err != nil {
		return 0, false, err
	}

	r, err := u.Read(false, MaxTapeRead)
	if err != nil {
		return 0, false, err
	}

	if r.Outcome != TapeOK {
		return 0, false, nil
	}

	if l, perr := ansilabel.Parse(r.Data); perr == nil {
		if h1, ok := l.(*ansilabel.Header1); ok {
			blocks, goesOn = h1.BlockCount, h1.Kind == ansilabel.KindEOV
		}
	}

	return blocks, goesOn, skipMarks(u, 1)
}

// readableSection checks the reel in device's drive as the set's next
// volume, labeled label, for f read across it: its label, and its first
// file's header labels, f's next section, of the same file and set (the
// set's identifier unchecked under MOUNT/OVERRIDE=SETID). It returns
// the section's headers and the volume's VOL1, the tape in the
// section's data, or the trouble that refuses the reel (a section that
// isn't f's is refused as a wrong volume, unconfirmed).
func (t *MountTable) readableSection(device string, m *TapeMount, u *TapeUnit, label string, f *TapeFile) (tapeHeaders, ansilabel.Volume1, TapeVolumeTrouble, string, error) {
	labels, err := t.ReadTapeLabels(device)
	if err != nil {
		return tapeHeaders{}, ansilabel.Volume1{}, TapeTroubleNone, "", err
	}

	switch {
	case !labels.Labeled():
		return tapeHeaders{}, ansilabel.Volume1{}, TapeTroubleBlank, "", nil
	case labels.Volume.ID != label:
		return tapeHeaders{}, ansilabel.Volume1{}, TapeTroubleWrongVolume, labels.Volume.ID, nil
	}

	if err := seekFile(u, 1); err != nil {
		return tapeHeaders{}, ansilabel.Volume1{}, TapeTroubleNone, "", err
	}

	h, end, err := readHeaders(u)
	if err != nil {
		return tapeHeaders{}, ansilabel.Volume1{}, TapeTroubleNone, "", err
	}

	was := f.hdrs.h1
	if end || h.h1.FileID != was.FileID || h.h1.Sequence != was.Sequence || h.h1.Section != was.Section+1 ||
		!m.OverrideSetID && h.h1.FileSet != m.SetID {
		return tapeHeaders{}, ansilabel.Volume1{}, TapeTroubleWrongVolume, labels.Volume.ID, nil
	}

	return h, *labels.Volume, TapeTroubleNone, "", nil
}

// sectionEnded reads the trailer label after the tape mark that ended a
// section's data, the tape just past that mark, and reports whether it
// is EOV1: the file goes on on the next volume. Otherwise the tape is
// put back where it was.
func sectionEnded(u *TapeUnit) (bool, error) {
	r, err := u.Read(false, MaxTapeRead)
	if err != nil {
		return false, err
	}

	if r.Outcome != TapeOK {
		return false, nil
	}

	l, perr := ansilabel.Parse(r.Data)
	if h1, ok := l.(*ansilabel.Header1); perr == nil && ok && h1.Kind == ansilabel.KindEOV {
		return true, nil
	}

	if r, err := u.SkipRecords(-1); err != nil || r.Outcome != TapeOK {
		return false, tapeFailure(r, err)
	}

	return false, nil
}

// leaveSection ends the volume f is read from at its EOV labels: the
// reel unloaded, and the switch to the next volume pending, which it
// returns.
func (f *TapeFile) leaveSection(u *TapeUnit, acp *tapeACP) error {
	m, _, _, err := f.table.labeledMount(f.key)
	if err != nil {
		return err
	}

	if _, err := u.Unload(); err != nil {
		return err
	}

	acp.pending = &volumeSwitch{kind: switchRead, file: f, need: m.nextRequest(f.key, m.Relative+1)}

	return acp.pending.needed()
}

// NextVolume is $NXTVOL on f: the rest of the volume passed over and the
// next volume of the set asked for (a *TapeVolumeNeeded), the call made
// again once it is there, which then succeeds. A file being written
// ends its volume where it is, as a write at the end of the tape does
// (unconfirmed for a file written: rms200b read with $NXTVOL), and one
// opened to write and not written is at its end; one read
// skips the rest of its section's data, and at the end of a file whose
// last section this is, it is ErrACPEndOfFile (RMS$_EOF, as VMS 7.1's
// $NXTVOL of a file on one volume, testdata/rms200's R04).
func (f *TapeFile) NextVolume() error {
	u, acp, err := f.unit()
	if err != nil {
		return err
	}

	m, _, _, err := f.table.labeledMount(f.key)
	if err != nil {
		return err
	}

	switch {
	case acp.pending != nil:
		// A write that ended the volume (a flush first) has asked
		// already: the volume it asked for is the one to wait for.
		if f.nextTo == 0 {
			f.nextTo = acp.pending.need.Relative
		}

		return acp.pending.needed()
	case f.nextTo != 0 && m.Relative >= f.nextTo:
		f.nextTo = 0

		return nil
	case f.write && f.trailed:
		// Opened to write and not written: at its end (VMS 7.1's
		// RMS$_EOF, testdata/rms200's R04, A.DAT opened for $PUT).
		return ErrACPEndOfFile
	}

	if f.write {
		if err := f.endVolume(u, acp, m); err != nil {
			return err
		}

		f.nextTo = m.Relative + 1

		return acp.pending.needed()
	}

	if !f.atEnd {
		if err := skipMarks(u, 1); err != nil {
			return err
		}
	}

	ended, err := sectionEnded(u)
	if err != nil {
		return err
	}

	if !ended {
		f.atEnd = true

		return ErrACPEndOfFile
	}

	f.nextTo = m.Relative + 1

	return f.leaveSection(u, acp)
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

	m.arrive(vol1, n)
	f.hdrs, f.blocks, f.trailed, f.atEnd = h, 0, false, false
	acp.pending = nil
	acp.at(1)

	return nil
}
