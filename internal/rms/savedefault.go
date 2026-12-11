package rms

import (
	"slices"

	"github.com/tucats/govax/internal/lnm"
)

// SaveDefault takes the session's default directory and its SYS$DISK
// (the process table's, supervisor mode), and returns what puts them
// back: SYSMAN's DO runs a command in its profile's directory for the
// command's length, and SET PROFILE/DEFAULT tries a directory with
// SetDefault before taking it. A SYS$DISK there wasn't is left as the
// command made it.
func (s *Session) SaveDefault() (restore func()) {
	saved := s.Default
	saved.Dirs = slices.Clone(s.Default.Dirs)

	var disk []lnm.Equivalence

	if s.Logicals != nil {
		if e, err := s.Logicals.Translate(lnm.ProcessTableName, sysDiskName, lnm.Supervisor, 0); err == nil {
			disk = slices.Clone(e.Equivalences)
		}
	}

	return func() {
		s.Default = saved

		if disk != nil {
			_, _ = s.Logicals.Define(lnm.ProcessTableName, sysDiskName, lnm.Supervisor, 0, disk)
		}
	}
}
