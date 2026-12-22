package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
)

// BACKUP's /CONFIRM and /DELETE on a save (docs/planning/PHASE-202 -
// image and incremental backup.md, subtask 4), as VMS 7.1's BACKUP V6.2
// did them (testdata/inc202's D01 and K01).
//
// /CONFIRM asks about each file the save would take, in the order the
// search finds it, before reading it:
//
//	DUA2:[A]A1.TXT;1, copy? (Y or N):
//
// Only Y or YES (any of its abbreviations, in either case) takes the
// file. Every other answer passes it over and goes on to the next: N,
// NO, and RETURN, but Q and ALL too, which VMS 7.1's BACKUP took as no
// (K01: Q didn't end the save, nor ALL take the files after it). A file
// marked NOBACKUP is asked about too. A save that took nothing ends
// with NOFILES. With no terminal to ask (a batch job), or at its end of
// file, no file is taken (unconfirmed).
//
// /DELETE, once the save set is written and /VERIFY's pass is over,
// says
//
//	%BACKUP-I-STARTDELETE, starting file deletion pass
//
// and deletes each file saved, saying nothing of each, even with /LOG
// (D01). It leaves directory files, and a file saved header only
// (NOBACKUP), whose data the save set hasn't (unconfirmed: what VMS
// does with them). A file the process may not delete is DELETEERR with
// the reason, and the pass goes on (govax's message, unconfirmed). DCL
// refuses /DELETE with /RECORD and with /COMPARE (console.dcl's
// DISALLOW). In a restore, VMS 7.1 took /DELETE and said nothing; govax
// ignores it there, and on a listing.

// confirmSuffix ends /CONFIRM's question about a file a save would
// take.
const confirmSuffix = ", copy? (Y or N): "

// confirmed asks /CONFIRM's question about the file name, and reports
// whether the answer takes it.
func (s *backupSave) confirmed(name string) bool {
	if s.c.AskConfirm == nil {
		return false
	}

	text, ok := s.c.AskConfirm(name + confirmSuffix)
	if !ok {
		return false
	}

	answer := strings.ToUpper(strings.TrimSpace(text))

	return answer != "" && strings.HasPrefix("YES", answer)
}

// deleteSaved is /DELETE's pass: each file the save took, deleted.
func (s *backupSave) deleteSaved() {
	if !s.cmd.Delete || len(s.toDelete) == 0 {
		return
	}

	s.message(vmsdef.BackupStartDelete)

	for i, name := range s.toDelete {
		// Between two files the machine may be given up (context.go).
		if i > 0 {
			s.c.yieldPoint()
		}

		if _, err := s.c.ContainerSession.Delete(name); err != nil {
			if causes := fileErrorCauses(err); len(causes) > 0 {
				s.messageWith(vmsdef.BackupDeleteErr, causes, name)
			} else {
				s.message(vmsdef.BackupDeleteErr, name)
				s.c.Printf("-%s\n", strings.TrimPrefix(FileFailure(err, name).Error(), "%"))
			}
		}
	}
}
