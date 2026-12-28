//go:build darwin || linux

package hostowner

import (
	"io/fs"
	"os"
	"syscall"
)

// Of is the user id of the account that owns the file info describes.
// ok is false when the host doesn't tell.
func Of(info fs.FileInfo) (uid int, ok bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}

	return int(st.Uid), true
}

// User is the user id of the account govax runs as (its effective one,
// by which the host decides what govax may open). ok is false where
// there are no user ids.
func User() (uid int, ok bool) { return os.Geteuid(), true }
