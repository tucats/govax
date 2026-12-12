package hfs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Attributes are what a host file has that a program may ask about
// (HFS$GET_ATTRIBUTES).
type Attributes struct {
	Path      string      // the host path asked about
	Size      int64       // bytes
	Revised   time.Time   // the host's modification time
	Directory bool        // a directory, not a file
	Perm      fs.FileMode // the host's permission bits
}

// Blocks is the file's size in 512-byte blocks, a last part block
// counted whole, as DIRECTORY/SIZE counts a volume file's.
func (a Attributes) Blocks() int64 { return (a.Size + BlockSize - 1) / BlockSize }

// Stat is the attributes of the host file or directory at path. One of
// govax's own files, which the context's Fallback finds by a bare name,
// isn't on the host and has none: RMS$_FNF.
func (c *Context) Stat(path string) (Attributes, error) {
	if err := c.allowed("look up", path); err != nil {
		return Attributes{}, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return Attributes{}, hostError("look up", path, err, StatusDEV)
	}

	return attributesOf(path, info), nil
}

// attributesOf is info's attributes, of the file at path.
func attributesOf(path string, info fs.FileInfo) Attributes {
	return Attributes{
		Path: path, Size: info.Size(), Revised: info.ModTime(),
		Directory: info.IsDir(), Perm: info.Mode().Perm(),
	}
}

// Delete deletes the host file at path. A directory is HFS$_ISDIR
// (DeleteDirectory deletes one). A file another opener writes, or keeps
// readers out of, is RMS$_FLK, and stays (Openers.MayDelete).
func (c *Context) Delete(path string) error {
	return c.remove(path, false)
}

// DeleteDirectory deletes the empty host directory at path: one that
// isn't empty is SS$_DIRNOTEMPTY, a file RMS$_DNF.
func (c *Context) DeleteDirectory(path string) error {
	return c.remove(path, true)
}

// remove is Delete (directory false) and DeleteDirectory.
func (c *Context) remove(path string, directory bool) error {
	if err := c.allowed("delete", path); err != nil {
		return err
	}

	info, err := os.Lstat(path)

	switch {
	case err != nil:
		return hostError("delete", path, err, StatusDEV)
	case info.IsDir() && !directory:
		return fail("delete", path, StatusIsDir)
	case !info.IsDir() && directory:
		return fail("delete", path, StatusDNF)
	case !c.openers().MayDelete(path):
		return fail("delete", path, StatusFLK)
	}

	if err := os.Remove(path); err != nil {
		return hostError("delete", path, err, StatusDEV)
	}

	return nil
}

// Rename renames the host file or directory old to new. A file at new
// is RMS$_FEX unless replace; replacing a directory, or one another
// opener writes, isn't done. A file another opener writes (or keeps
// readers out of) is RMS$_FLK, whichever name it has.
func (c *Context) Rename(old, new string, replace bool) error {
	if err := c.allowed("rename", old); err != nil {
		return err
	}

	if err := c.allowed("rename", new); err != nil {
		return err
	}

	if _, err := os.Lstat(old); err != nil {
		return hostError("rename", old, err, StatusDEV)
	}

	if info, err := os.Lstat(new); err == nil {
		switch {
		case !replace:
			return fail("rename", new, StatusFEX)
		case info.IsDir():
			return fail("rename", new, StatusIsDir)
		case !c.openers().MayDelete(new):
			return fail("rename", new, StatusFLK)
		}
	}

	if !c.openers().MayDelete(old) {
		return fail("rename", old, StatusFLK)
	}

	if err := os.Rename(old, new); err != nil {
		return hostError("rename", old, err, StatusDEV)
	}

	return nil
}

// CreateDirectory makes the host directory at path, and any directory
// above it that isn't there. created is false when it was there already
// (SS$_NORMAL rather than SS$_CREATED, as LIB$CREATE_DIR says); a file of
// that name is RMS$_FEX.
func (c *Context) CreateDirectory(path string) (created bool, err error) {
	if err := c.allowed("create", path); err != nil {
		return false, err
	}

	if info, err := os.Stat(path); err == nil {
		if !info.IsDir() {
			return false, fail("create", path, StatusFEX)
		}

		return false, nil
	}

	if err := os.MkdirAll(path, 0o755); err != nil {
		return false, hostError("create", path, err, StatusDEV)
	}

	return true, nil
}

// Search is the host paths a name matches, in sorted order: a wildcard in
// its last component (`*` for any characters, `%` or `?` for one; no
// brackets, since a host name's "[" is a character of the name) matched
// against its directory's entries, without regard to case where the
// host's file system pays it none (docs/planning/PHASE-156 - host file
// system library.md, Question 8). An entry whose name begins with a dot
// (a hidden file, or a temporary file a replacing write is making) matches
// only a pattern that begins with one. A name with no wildcard is itself,
// if it is there. Nothing found is RMS$_FNF; a directory that isn't there,
// RMS$_DNF. A wildcard in a directory is RMS$_FNM, as the host has no way
// to search one.
func (c *Context) Search(name string) ([]string, error) {
	if err := c.allowed("search", name); err != nil {
		return nil, err
	}

	dir, pattern := filepath.Split(name)
	if HasWildcard(dir) {
		return nil, fail("search", name, StatusFNM)
	}

	if !HasWildcard(pattern) {
		if _, err := os.Lstat(name); err != nil {
			return nil, hostError("search", name, err, StatusDEV)
		}

		return []string{name}, nil
	}

	where := dir
	if where == "" {
		where = "."
	}

	entries, err := os.ReadDir(where)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fail("search", name, StatusDNF)
		}

		return nil, hostError("search", name, err, StatusDEV)
	}

	fold := caseBlind(where)

	var found []string

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(pattern, ".") {
			continue
		}

		if MatchWild(pattern, e.Name(), fold) {
			found = append(found, dir+e.Name())
		}
	}

	if len(found) == 0 {
		return nil, fail("search", name, StatusFNF)
	}

	slices.Sort(found)

	return found, nil
}

// HasWildcard reports whether name has one of Search's wildcards.
func HasWildcard(name string) bool {
	return strings.ContainsAny(name, "*%?")
}

// MatchWild reports whether name matches pattern: `*` any run of
// characters, `%` and `?` any one; fold ignores case.
func MatchWild(pattern, name string, fold bool) bool {
	if fold {
		pattern, name = strings.ToLower(pattern), strings.ToLower(name)
	}

	p, n := []rune(pattern), []rune(name)

	// The classic two-pointer match: on a mismatch after a star, the star
	// takes one more character and the rest is tried again.
	star, mark := -1, 0
	i, j := 0, 0

	for j < len(n) {
		switch {
		case i < len(p) && (p[i] == '%' || p[i] == '?' || p[i] == n[j]):
			i++
			j++
		case i < len(p) && p[i] == '*':
			star, mark = i, j
			i++
		case star >= 0:
			i = star + 1
			mark++
			j = mark
		default:
			return false
		}
	}

	for i < len(p) && p[i] == '*' {
		i++
	}

	return i == len(p)
}

// caseBlind reports whether the host's file system pays no attention to
// case in dir: true when dir, its letters' case changed, names the same
// directory. A directory whose path has no letter to change is taken as
// the host's usual (macOS's and Windows's blind, others' not).
func caseBlind(dir string) bool {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
	}

	swapped := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsUpper(r):
			return unicode.ToLower(r)
		case unicode.IsLower(r):
			return unicode.ToUpper(r)
		}

		return r
	}, abs)

	if swapped == abs {
		return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
	}

	a, errA := os.Stat(abs)
	b, errB := os.Stat(swapped)

	return errA == nil && errB == nil && os.SameFile(a, b)
}

// FromRoot is a host path a configuration key gives, as govax uses it
// (docs/planning/PHASE-173 - profile roots.md, Decision 8): a leading
// "~/" (or a path that is just "~") is the user's home directory, a
// relative path is from root, the profile's root directory, and an
// absolute path is itself. With root "" (a test's console, which has
// no root), a relative path is left as it is: from the working
// directory.
func FromRoot(root, path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		return filepath.Join(home, strings.TrimPrefix(path[1:], "/")), nil
	}

	if root == "" || path == "" || filepath.IsAbs(path) {
		return path, nil
	}

	return filepath.Join(root, path), nil
}
