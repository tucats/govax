package corevms

import (
	"fmt"
	"strings"
)

// MOUNT's operator requests (docs/planning/PHASE-191 - containers and
// devices.md, Decision 5): an operator-assisted mount asks the DISKS and
// DEVICES operators to put a volume in a drive, and waits. The requests
// are OPCOM's numbered requests, as REQUEST/REPLY's are, answered with
// REPLY/TO, /PENDING, and /ABORT (opcomreply.go); MOUNT, in dclcmd, says
// what each answer means. In VMS 7.1's words (testdata/mnt191's F01, H01
// to H07, L01, M01, P01), the operators see
//
//	Request 4, from user SYSTEM on SIMVAX
//	Please mount volume SCR191 in device _SIMVAX$DUA3:
//	h01 comment
//
// and, as the request ends, "Request 16 was satisfied." when the volume
// was mounted without an answer, or "Request 1 was canceled" when the
// requester gave up.

// MountRequestCovered reports whether an operator terminal is enabled
// for MOUNT's requests: without one, MOUNT says NOOPR (or, in a batch
// job, fails with BATCHNOOPR).
func (env *Environment) MountRequestCovered() bool {
	return env.System.operatorCovered(containerClasses)
}

// MountRequestCoveredFor reports whether a MOUNT request with need
// would be answered: an operator terminal is enabled for it, or the
// vault serves it (VaultServes).
func (env *Environment) MountRequestCoveredFor(need *VaultNeed) bool {
	return env.MountRequestCovered() || env.VaultServes(need)
}

// MountRequest is MOUNT's request, lines under its "Request n" line, to
// the DISKS and DEVICES operators, need what it needs (nil for a request
// no vault can serve); nil when no operator terminal is enabled for
// them. Its answers come as REQUEST/REPLY's do
// (OperatorRequest.TakeAnswers), each with its Kind, Reply, and Line. A
// request still outstanding when its process is deleted is canceled
// (withdrawMountRequests).
func (env *Environment) MountRequest(need *VaultNeed, lines ...string) *OperatorRequest {
	if !env.MountRequestCoveredFor(need) {
		return nil
	}

	q := &OperatorRequest{}
	q.r = &operatorRequest{dcl: q, owner: env, need: need}
	env.newOperatorRequest(containerClasses, strings.Join(lines, "\n"), q.r)

	return q
}

// Number is q's request number, OPCOM's; 0 for a request never made.
func (q *OperatorRequest) Number() uint32 {
	if q == nil || q.r == nil {
		return 0
	}

	return q.r.number
}

// EndMountRequest ends q, MOUNT's request, if it is still outstanding,
// and tells its operators: "Request n was satisfied." when the mount was
// made without an answer (P01), "Request n was canceled" when MOUNT gave
// up (F01's Ctrl/Y, a deleted process).
func (env *Environment) EndMountRequest(q *OperatorRequest, satisfied bool) {
	if q == nil || q.r == nil || env.System.findRequest(q.r.number) != q.r {
		return
	}

	env.withdrawRequest(q.r)

	line := fmt.Sprintf("Request %d was canceled", q.r.number)
	if satisfied {
		line = fmt.Sprintf("Request %d was satisfied.", q.r.number)
	}

	env.opcomSend(q.r.classes, nil, line)
}

// MountNotice is a message from MOUNT to the DISKS and DEVICES
// operators, not a request: "Message from user NAME on NODE", then text,
// as VMS 7.1's MOUNT told them that a drive held the wrong volume (L01).
func (env *Environment) MountNotice(text string) {
	env.opcomSend(containerClasses, nil, "Message "+env.requesterLine(), text)
}

// MountReplyError is MOUNT's notice of an answer it can't use, REPLY/TO
// with text that is neither empty nor SUBSTITUTE's (H02), in VMS 7.1's
// words: the reply in upper case after a slash, and the answer's line,
// which VMS 7.1 showed the operators cut short after "operator _". The
// requester is shown the same with the line whole (line). It returns the
// text MOUNT shows the requester, after "%MOUNT-I-OPRQST, ".
func (env *Environment) MountReplyError(reply, line string) string {
	text := "error in operator reply, type = 9, status = 8029, ID = 1,  reply = /" + strings.ToUpper(reply)

	cut := line
	if i := strings.Index(cut, "operator _"); i >= 0 {
		cut = cut[:i+len("operator _")]
	}

	env.opcomSend(containerClasses, nil, "Message "+env.requesterLine(), text, cut)

	return text + "\n" + line
}

// withdrawMountRequests cancels the MOUNT requests env's process still
// has outstanding, as its deletion ends the MOUNT waiting on them: the
// operators are told "Request n was canceled", as VMS 7.1's were when a
// batch job waiting in MOUNT was stopped (H02, H07).
func (env *Environment) withdrawMountRequests() {
	for _, r := range append([]*operatorRequest(nil), env.System.Operator.requests...) {
		if r.owner == env {
			env.EndMountRequest(r.dcl, false)
		}
	}
}

// BACKUP's operator requests (docs/planning/PHASE-201 - BACKUP on
// tape.md): with /ASSIST, the default, BACKUP puts its question about a
// reel to the operators rather than the user. In VMS 7.1's words
// (testdata/bck201's M04), the operators see
//
//	Request 1, from user SYSTEM on SIMVAX
//	%BACKUP-W-MOUNTERR, volume 1 on _SIMVAX$MUA1 was not mounted because
//	 its label does not match the one requested
//	 specify option (QUIT, NEW tape or OVERWRITE tape)
//
// and answer with REPLY/TO=n "OVERWRITE". The request goes to the TAPES
// operators, as a tape set's requests do (tapevolume.go; unconfirmed:
// the probe's operator terminal had every class). It is answered and
// ended as MOUNT's are (EndMountRequest when BACKUP gives it up).

// TapeRequestCovered reports whether an operator terminal is enabled for
// BACKUP's requests.
func (env *Environment) TapeRequestCovered() bool {
	return env.System.operatorCovered(opcClassTapes)
}

// TapeRequestCoveredFor reports whether BACKUP's request with need
// would be answered: an operator terminal is enabled for TAPES, or the
// vault serves it (VaultServes).
func (env *Environment) TapeRequestCoveredFor(need *VaultNeed) bool {
	return env.TapeRequestCovered() || env.VaultServes(need)
}

// TapeRequest is BACKUP's request, lines under its "Request n" line, to
// the TAPES operators, need what it needs (nil for BACKUP's question,
// which no vault answers); nil when no operator terminal is enabled for
// them. A request still outstanding when its process is deleted is
// canceled (withdrawMountRequests).
func (env *Environment) TapeRequest(need *VaultNeed, lines ...string) *OperatorRequest {
	if !env.TapeRequestCoveredFor(need) {
		return nil
	}

	q := &OperatorRequest{}
	q.r = &operatorRequest{dcl: q, owner: env, need: need}
	env.newOperatorRequest(opcClassTapes, strings.Join(lines, "\n"), q.r)

	return q
}
