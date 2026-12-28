package hostowner

import "io/fs"

// Other reports whether the file info describes belongs to an account
// other than user, and that account's user id. It is false when the
// host doesn't tell who owns a file.
func Other(info fs.FileInfo, user int) (owner int, other bool) {
	owner, ok := Of(info)

	return owner, ok && owner != user
}
