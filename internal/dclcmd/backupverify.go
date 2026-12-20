package dclcmd

import (
	"bytes"
	"strings"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// BACKUP/VERIFY (docs/planning/PHASE-196 - save sets from elsewhere.md,
// Decision 3): once a save or a restore has written everything, a
// second pass compares what it wrote, with /COMPARE's engine, after
//
//	%BACKUP-I-STARTVERIFY, starting verification pass
//
// whether or not /LOG is given, as /RECORD's STARTRECORD is shown. Then,
// as a compare does, VERIFYERR for each block that differs and COMPARED
// under /LOG for each file. What VMS 7.1 compared (testdata/bck196):
//
//   - after a save, every file saved, its directory files included (D04),
//     each against the save set as written;
//   - after a restore, each file it created, not the directories (D05),
//     by the name and version the save set gives it, so with
//     /NEW_VERSION the version that was there before is the one compared,
//     without error when it holds the same data (D06).
//
// A file saved header only (NOBACKUP) has no blocks to compare and is
// left out (unconfirmed). /VERIFY on a listing changes nothing (D07); on
// a compare too (unconfirmed).

// verifyTarget is a file of a save set and the file to compare it with.
type verifyTarget struct {
	file *backup.File
	loc  rms.FileLocation
}

// verify is /VERIFY's pass over targets: STARTVERIFY, then each one
// compared. Nothing written, nothing said.
func (r *backupRestore) verify(targets []verifyTarget) {
	if len(targets) == 0 {
		return
	}

	r.message(vmsdef.BackupStartVerify)

	for i, t := range targets {
		// Between two files the machine may be given up (context.go).
		if i > 0 {
			r.c.yieldPoint()
		}

		r.compareFile(t.file, t.loc)
	}
}

// verifySave is /VERIFY after a save: the save set's bytes, saveSet,
// read back, and each file in it compared with the file it was saved
// from, which the save named (written) in the same order.
func (s *backupSave) verifySave(saveSet []byte) {
	set, err := backup.Read(bytes.NewReader(saveSet), int64(len(saveSet)), backup.Options{})
	if err != nil {
		return
	}

	var targets []verifyTarget

	for i, f := range set.Files {
		if i >= len(s.written) {
			break
		}

		w := s.written[i]

		// The save set names a file without its device ("[A]B.TXT;1"),
		// the save with it ("DUA1:[A]B.TXT;1").
		if w.headerOnly || !strings.HasSuffix(strings.ToUpper(w.name), strings.ToUpper(f.Name)) {
			continue
		}

		targets = append(targets, verifyTarget{file: f, loc: rms.FileLocation{Name: w.name}})
	}

	s.verify(targets)
}
