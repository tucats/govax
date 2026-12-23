package corevms

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sched"
)

// The operator's part in a tape volume set (docs/planning/PHASE-200 -
// RMS and DCL on tape.md, "Volume sets: the design", items 2 to 4).
//
// When an rms function needs another volume of a set (a file written
// past the end of a reel, read past its EOV labels, a listing of the
// set), it returns a *rms.TapeVolumeNeeded, having unloaded the reel it
// finished. The process then asks the TAPES operators for the volume
// and waits; the user is told nothing. In VMS 7.1's words
// (testdata/rms200b), the operators see
//
//	Request 1, from user SYSTEM on SIMVAX
//	MOUNT relative volume 2 (RMS202) on _SIMVAX$MUA1:
//
// ("REMOUNT relative volume 1 (RMS201)" to go back; "MOUNT new relative
// volume 2 (RMS302)" after a reel refused). The answers:
//
//   - REPLY/TO=n loads the volume asked for: its label is checked
//     (rms.MountTable.TapeNextVolume). A REMOUNT or a MOUNT NEW needs
//     the label as the reply's text, and is asked again at once without
//     it (the DCL Dictionary's REPLY; rms200b's third run).
//   - REPLY/INITIALIZE_TAPE=n "label" initializes the reel loaded with
//     the label, after INITIALIZE's expiration checks, and
//     REPLY/BLANK_TAPE=n "label" (VOLPRO) without reading it.
//   - REPLY/PENDING=n changes nothing.
//   - REPLY/ABORT=n of a REMOUNT fails the function with SS$_ABORT (the
//     third run's DIRECTORY); of a MOUNT, going forward, it leaves the
//     process waiting with no request, until a reel is loaded in the
//     drive, which is then taken as REPLY/TO's (rms200b's R02 waited;
//     what it waited for is govax's choice, unconfirmed).
//
// A plain MOUNT answered, the operators get "RMS202 mounted on
// _SIMVAX$MUA1:" from the requester; nothing follows a MOUNT NEW's or a
// REMOUNT's answer. A reel refused is unloaded, and the operators told
// why ("RMS302 not on _SIMVAX$MUA1:"; for a blank reel "I/O error
// initializing volume on _SIMVAX$MUA1:" and "parity error") before the
// request is made again, MOUNT NEW.
//
// A program's RMS service waits through rms.Context's AwaitTapeVolume
// (awaitTapeVolume, the service called again when the wait ends), a
// command through dclcmd's Context.Wait; both drive a TapeVolumeWait.

// opcClassTapes is the TAPES operator class (OPC$M_NM_TAPES).
const opcClassTapes uint32 = 1 << 2

// TapeVolumeWait is a process's wait for a volume of the tape set
// mounted on a drive: the request outstanding, or, after REPLY/ABORT of
// a MOUNT, the wait for a reel with none.
type TapeVolumeWait struct {
	env    *Environment
	device string

	// need is what was last asked, and request the request outstanding
	// for it (nil once answered, or with no request).
	need    rms.TapeVolumeNeeded
	request *OperatorRequest

	// abandoned says a MOUNT was aborted: the process waits for a reel
	// loaded in the drive, asking nothing.
	abandoned bool

	// stacked says the drive's stacker loaded a reel when the last was
	// unloaded, which is taken as REPLY/TO's answer, nobody asked
	// (docs/planning/PHASE-203 - tapes milestone.md, Decision 3).
	stacked bool

	// stackerRefused counts the reels the stacker loaded that the wait
	// refused: past maxStackerRefused, the operators are asked, so that
	// a series of wrong reels, or blank ones made for a write-locked
	// drive, can't go on without end.
	stackerRefused int
}

// maxStackerRefused is how many reels the stacker loads for one wait
// that are refused before the operators are asked instead.
const maxStackerRefused = 8

// TapeVolume is env's process's wait for the volume need asks for: the
// one under way on need's drive, or a new one, which asks the TAPES
// operators.
func (env *Environment) TapeVolume(need *rms.TapeVolumeNeeded) *TapeVolumeWait {
	if env.tapeWaits == nil {
		env.tapeWaits = map[string]*TapeVolumeWait{}
	}

	w := env.tapeWaits[need.Device]
	if w == nil {
		w = &TapeVolumeWait{env: env, device: need.Device}
		env.tapeWaits[need.Device] = w

		if w.stackerServes(*need) {
			w.need, w.stacked = *need, true
		} else {
			w.ask(*need)
		}
	}

	return w
}

// stackerServes reports whether the reel that the drive's stacker
// loaded answers need. A stacker loads reels in order, as a DEC loader
// in sequential mode does, so it can't answer a REMOUNT, a volume
// before the one that was loaded (a search wrapping around to the
// start of the set); and a blank reel answers only a volume wanted for
// writing, never a read, which needs a volume already written. Either
// is asked of the operators, as with no stacker (unconfirmed: govax's
// choice for its stacker).
func (w *TapeVolumeWait) stackerServes(need rms.TapeVolumeNeeded) bool {
	stacked, blank := w.env.Mounts.ReelStacked(need.Device)

	return stacked && need.Request != rms.TapeRemountVolume && (need.Write || !blank)
}

// stackerAnswer is the answer a reel the stacker loaded gives: the
// reel taken as REPLY/TO takes it, or, for a blank one, initialized
// with the label asked for (newLabel) without being read, as
// REPLY/BLANK_TAPE initializes one: a blank reel has nothing to read,
// which REPLY/INITIALIZE_TAPE's read would report as an error.
func (w *TapeVolumeWait) stackerAnswer() rms.TapeVolumeAnswer {
	if _, blank := w.env.Mounts.ReelStacked(w.device); blank {
		return rms.TapeVolumeAnswer{Label: w.newLabel(), Blank: true}
	}

	// The reply's text is the label asked for, or, for a request with
	// none (a set mounted with one label, read past its first volume),
	// the reel's own, as an operator would read it from the reel and
	// reply with it; the set's identifier is still checked.
	label := w.need.Label
	if label == "" {
		if labels, err := w.env.Mounts.ReadTapeLabels(w.device); err == nil && labels.Labeled() {
			label = labels.Volume.ID
		}
	}

	return rms.TapeVolumeAnswer{Label: label}
}

// newLabel is the label a blank reel the stacker loaded is initialized
// with: the label asked for, or, for a request with none (a new volume
// written past the end of a set mounted with one label), the label
// BACKUP would give the volume (rms.NextVolumeLabel), from the label of
// the volume before it. Where VMS's operator replies with a label of
// their choosing, this choice is govax's (unconfirmed).
func (w *TapeVolumeWait) newLabel() string {
	if w.need.Label != "" {
		return w.need.Label
	}

	last := ""
	if m, ok := w.env.Mounts.TapeMounted(w.device); ok {
		last = m.Volume.ID
	}

	return rms.NextVolumeLabel(last, w.need.Relative)
}

// Ready reports whether w's wait is over: an operator has answered, or,
// after a MOUNT aborted, a reel is in the drive.
func (w *TapeVolumeWait) Ready() bool {
	if w.stacked {
		return true
	}

	if w.abandoned {
		_, loaded := w.env.Mounts.Tape(w.device)

		return loaded
	}

	return w.request != nil && w.request.Answered()
}

// Step takes w up after its wait: the answers acted on, the volume
// taken when one gives it. done is true when the wait is over: err nil
// when the volume is there (the rms function is to be called again),
// else why not (rms.ErrTapeVolumeAborted, or a failure reading the
// reel).
// Otherwise the process waits on (Ready), the operators perhaps asked
// again.
func (w *TapeVolumeWait) Step() (done bool, err error) {
	if w.stacked {
		w.stacked = false

		return w.take(w.stackerAnswer())
	}

	if w.abandoned {
		if !w.Ready() {
			return false, nil
		}

		return w.take(rms.TapeVolumeAnswer{})
	}

	if w.request == nil {
		return false, nil
	}

	for _, a := range w.request.TakeAnswers() {
		switch a.Kind {
		case OperatorPending:
			continue
		case OperatorAbort:
			w.request = nil

			if w.need.Request == rms.TapeRemountVolume {
				w.end()
				w.env.Mounts.TapeAbandonSwitch(w.device)

				return true, rms.ErrTapeVolumeAborted
			}

			w.abandoned = true

			return w.Step()
		}

		w.request = nil
		text := strings.ToUpper(strings.TrimSpace(a.Reply))

		// A REMOUNT or a MOUNT NEW needs the label as the reply's text.
		if w.need.Request != rms.TapeMountVolume && (text == "" || w.need.Label != "" && text != w.need.Label) {
			w.ask(w.need)

			return false, nil
		}

		return w.take(rms.TapeVolumeAnswer{Label: text, Initialize: a.Kind == OperatorInitialize, Blank: a.Kind == OperatorBlank})
	}

	return false, nil
}

// take gives rms the answer a, the reel now in the drive: taken, the
// wait is over (a plain MOUNT's requester telling the operators the
// volume is mounted); refused, the operators are told and asked again.
func (w *TapeVolumeWait) take(a rms.TapeVolumeAnswer) (bool, error) {
	env := w.env
	asked := w.need

	err := env.Mounts.TapeNextVolume(w.device, a)
	env.UpdateTapeDevice(w.device)

	if need := rms.AsTapeVolumeNeeded(err); need != nil {
		w.abandoned = false

		// The reel refused was unloaded, and the stacker may have loaded
		// the next, which is taken in its turn; the operators are told
		// why the last was refused, as they are before a request.
		w.stackerRefused++

		if w.stackerServes(*need) && need.Trouble != rms.TapeTroubleWriteLocked && w.stackerRefused <= maxStackerRefused {
			w.tellTrouble(*need)
			w.need, w.stacked = *need, true

			return w.Step()
		}

		w.ask(*need)

		return false, nil
	}

	w.end()

	if err != nil {
		return true, err
	}

	if asked.Request == rms.TapeMountVolume {
		label := asked.Label
		if m, ok := env.Mounts.TapeMounted(w.device); ok {
			label = m.Volume.ID
		}

		env.tapeNotice(fmt.Sprintf("%s mounted on %s", label, env.tapeDriveName(w.device)))
	}

	return true, nil
}

// ask tells the TAPES operators why the last reel was refused, if one
// was, and makes need's request.
func (w *TapeVolumeWait) ask(need rms.TapeVolumeNeeded) {
	env := w.env
	name := env.tapeDriveName(need.Device)

	w.tellTrouble(need)

	if w.request != nil {
		env.EndMountRequest(w.request, false)
	}

	w.need = need
	w.request = &OperatorRequest{}
	w.request.r = &operatorRequest{dcl: w.request, owner: env, need: w.vaultNeed()}

	text := fmt.Sprintf("%s relative volume %d (%s) on %s", need.Request.Verb(), need.Relative, need.Label, name)
	env.newOperatorRequest(opcClassTapes, text, w.request.r)
}

// vaultNeed is what w's request needs (vaultneed.go): the volume asked
// for, its label, or, for a set mounted with one label, the label the
// stacker would give the volume (newLabel), the label the vault gave it
// when it was written, so that a set the vault made can be read back. A
// volume wanted for writing may be a new one, unless it is a REMOUNT, a
// volume of the set already written.
//
// A request made again because a reel was refused has no need: the
// vault, which would load the same reel again, leaves it to a person
// (Decision 7), so that a wrong guess can't go round without end.
func (w *TapeVolumeWait) vaultNeed() *VaultNeed {
	need := w.need
	if need.Trouble != rms.TapeTroubleNone {
		return nil
	}

	label := need.Label
	if label == "" {
		label = w.newLabel()
	}

	return &VaultNeed{
		Kind: VaultVolumeSet, Device: need.Device, Label: label, Volume: need.Relative,
		Write: need.Write, Create: need.Write && need.Request != rms.TapeRemountVolume,
		Remount: need.Request == rms.TapeRemountVolume,
	}
}

// tellTrouble tells the TAPES operators why the last reel was refused,
// if one was.
func (w *TapeVolumeWait) tellTrouble(need rms.TapeVolumeNeeded) {
	env := w.env
	name := env.tapeDriveName(need.Device)

	switch need.Trouble {
	case rms.TapeTroubleWrongVolume:
		// A request that named no label (a set mounted with one, read or
		// written past its first volume) names the reel refused instead,
		// so that the notice isn't " not on" with nothing before it
		// (unconfirmed: VMS's words for such a request).
		label := need.Label
		if label == "" {
			label = need.Refused
		}

		env.tapeNotice(fmt.Sprintf("%s not on %s", label, name))
	case rms.TapeTroubleBlank:
		env.tapeNotice("I/O error initializing volume on " + name)
		env.tapeNotice("parity error")
	case rms.TapeTroubleNotExpired:
		// Unconfirmed: VMS's words.
		env.tapeNotice(fmt.Sprintf("volume %s on %s has not expired", need.Refused, name))
	case rms.TapeTroubleWriteLocked:
		// Unconfirmed: VMS's words.
		env.tapeNotice(fmt.Sprintf("%s is write locked", name))
	}
}

// Unanswerable reports whether no one can answer w: in a single-user
// system the console's own process waits with nothing else running, so
// that no REPLY can be typed, as for MOUNT's operator-assisted mount
// (Phase 191's Question 4). Such a wait is given up at once, its
// request made (the console, an operator terminal, sees it) and then
// canceled.
func (w *TapeVolumeWait) Unanswerable() bool {
	if w.stacked {
		return false
	}

	// The vault answers what it serves, whoever else is there.
	if w.request != nil && w.env.VaultServes(w.request.r.need) {
		return false
	}

	return !w.env.Multiuser() && w.env.JobModeName() == "INTERACTIVE"
}

// Cancel gives w up, as a Ctrl/Y or a forced exit does: its request
// withdrawn, the operators told it was canceled, and the switch
// abandoned (the function that needed the volume fails).
func (w *TapeVolumeWait) Cancel() {
	if w.request != nil {
		w.env.EndMountRequest(w.request, false)
	}

	w.end()
	w.env.Mounts.TapeAbandonSwitch(w.device)
}

// end forgets w: its drive has no wait.
func (w *TapeVolumeWait) end() {
	w.request = nil

	if w.env.tapeWaits[w.device] == w {
		delete(w.env.tapeWaits, w.device)
	}
}

// abandonTapeWaits gives up env's process's waits for tape volumes, as
// its deletion ends them (the requests themselves are withdrawn with
// MOUNT's, withdrawMountRequests).
func (env *Environment) abandonTapeWaits() {
	for _, w := range env.tapeWaits {
		w.end()
		env.Mounts.TapeAbandonSwitch(w.device)
	}
}

// awaitTapeVolume is rms.Context's AwaitTapeVolume: the wait for the
// volume need asks for taken as far as it goes. nil means the volume is
// there (the function is called again at once); ErrWait the process
// waiting (the service called again when the wait ends); else the
// failure the service reports.
func (env *Environment) awaitTapeVolume(need *rms.TapeVolumeNeeded) error {
	w := env.TapeVolume(need)

	if w.Unanswerable() {
		w.Cancel()

		return &rms.TapeVolumeFailure{Err: rms.ErrTapeVolumeAborted}
	}

	if done, err := w.Step(); done {
		if err != nil {
			return &rms.TapeVolumeFailure{Err: err}
		}

		return nil
	}

	// A reel the stacker loaded, refused, leaves a request that no one
	// may be able to answer either.
	if w.Unanswerable() {
		w.Cancel()

		return &rms.TapeVolumeFailure{Err: rms.ErrTapeVolumeAborted}
	}

	return env.waitOn(sched.StateLEF, sched.ResourceNone, eventFlagBoost, w.Ready)
}

// tapeNotice is a message from env's process to the TAPES operators:
// "Message from user NAME on NODE", then text.
func (env *Environment) tapeNotice(text string) {
	env.opcomSend(opcClassTapes, nil, "Message "+env.requesterLine(), text)
}

// tapeDriveName is device's full name, "_NODE$MUA1:", as the tape ACP
// names it to the operators.
func (env *Environment) tapeDriveName(device string) string {
	name := strings.TrimSuffix(strings.TrimPrefix(device, "_"), ":")
	if i := strings.IndexByte(name, '$'); i >= 0 {
		name = name[i+1:]
	}

	if env.NodeName != "" {
		return "_" + strings.ToUpper(env.NodeName) + "$" + name + ":"
	}

	return "_" + name + ":"
}
