//go:build !(darwin || linux)

package hostowner

import "io/fs"

// Of is the user id of the account that owns the file info describes.
// This host has no user ids, so ok is always false.
func Of(fs.FileInfo) (uid int, ok bool) { return 0, false }

// User is the user id of the account govax runs as. This host has no
// user ids, so ok is always false.
func User() (uid int, ok bool) { return 0, false }
