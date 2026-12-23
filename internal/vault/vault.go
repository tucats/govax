package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Kind is what a container in the vault is: a reel or a disk.
type Kind int

// The kinds of container a vault holds.
const (
	Reel Kind = iota + 1
	Disk
)

// Suffix is the file type a container of kind k has in the vault:
// ".TAP" for a reel, ".DSK" for a disk.
func (k Kind) Suffix() string {
	if k == Disk {
		return ".DSK"
	}

	return ".TAP"
}

// String is "reel" or "disk", as the vault's messages name a container.
func (k Kind) String() string {
	if k == Disk {
		return "disk"
	}

	return "reel"
}

// The longest names: a VMS username has at most 12 characters, a tape's
// volume label 6, and a disk's 12.
const (
	maxUser      = 12
	maxReelLabel = 6
	maxDiskLabel = 12
)

// validName reports whether s is 1 to most characters, each a letter A
// to Z, a digit, "_", "$", or "-". Lower case isn't valid: the caller
// gives the name in upper case, as VMS holds it.
func validName(s string, most int) bool {
	if s == "" || len(s) > most {
		return false
	}

	for i := 0; i < len(s); i++ {
		c := s[i]

		switch {
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '$', c == '-':
		default:
			return false
		}
	}

	return true
}

// ValidUser reports whether name, in upper case, may name a user's
// subdirectory of the vault.
func ValidUser(name string) bool { return validName(name, maxUser) }

// ValidLabel reports whether label, in upper case, may name a container
// of kind k in the vault.
func ValidLabel(label string, k Kind) bool {
	most := maxReelLabel
	if k == Disk {
		most = maxDiskLabel
	}

	return validName(label, most)
}

// ErrNoRoom is a user's limit reached: Room's refusal.
var ErrNoRoom = errors.New("the user has as many containers in the vault as the limit allows")

// NameError is a username or label the vault doesn't serve.
type NameError struct {
	// What is "username" or "label"; Name is the name refused.
	What, Name string
}

func (e *NameError) Error() string {
	return fmt.Sprintf("the vault does not serve the %s %q", e.What, e.Name)
}

// Vault is a vault's directory on the host.
type Vault struct {
	root string
}

// New is the vault whose directory is root, a host path, absolute or
// relative to the working directory. Nothing is checked or made until
// it is used.
func New(root string) *Vault { return &Vault{root: root} }

// Root is v's directory.
func (v *Vault) Root() string { return v.root }

// UserDir is the subdirectory of v that holds user's containers, or a
// *NameError for a username the vault doesn't serve.
func (v *Vault) UserDir(user string) (string, error) {
	user = strings.ToUpper(user)
	if !ValidUser(user) {
		return "", &NameError{What: "username", Name: user}
	}

	return filepath.Join(v.root, user), nil
}

// Path is the host path of user's container labeled label of kind k,
// whether or not it exists, or a *NameError.
func (v *Vault) Path(user, label string, k Kind) (string, error) {
	dir, err := v.UserDir(user)
	if err != nil {
		return "", err
	}

	label = strings.ToUpper(label)
	if !ValidLabel(label, k) {
		return "", &NameError{What: "label", Name: label}
	}

	return filepath.Join(dir, label+k.Suffix()), nil
}

// Find is the host path of user's container labeled label of kind k,
// and whether it exists as a regular file. A name the vault doesn't
// serve is a *NameError; a host failure other than the file's absence
// is returned too.
func (v *Vault) Find(user, label string, k Kind) (path string, found bool, err error) {
	path, err = v.Path(user, label, k)
	if err != nil {
		return "", false, err
	}

	info, err := os.Stat(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return path, false, nil
	case err != nil:
		return path, false, err
	}

	return path, info.Mode().IsRegular(), nil
}

// Prepare makes user's subdirectory, and the vault's own, if they don't
// exist, readable only by the host's user, and returns it.
func (v *Vault) Prepare(user string) (string, error) {
	dir, err := v.UserDir(user)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	return dir, nil
}

// Entry is a container in the vault.
type Entry struct {
	// User and Label name it; Kind is a reel or a disk.
	User, Label string
	Kind        Kind

	// Path is its host path, Size its size in bytes, and Modified when
	// it was last written.
	Path     string
	Size     int64
	Modified time.Time
}

// List is user's containers in v, by label, reels before disks of the
// same label. A file whose name isn't a container's (another type, a
// name the vault doesn't serve, lower case) isn't listed. A user with
// no subdirectory has none.
func (v *Vault) List(user string) ([]Entry, error) {
	dir, err := v.UserDir(user)
	if err != nil {
		return nil, err
	}

	files, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var entries []Entry

	for _, f := range files {
		label, k, ok := containerName(f.Name())
		if !ok || !f.Type().IsRegular() {
			continue
		}

		info, err := f.Info()
		if err != nil {
			continue // gone since it was read
		}

		entries = append(entries, Entry{
			User: strings.ToUpper(user), Label: label, Kind: k,
			Path: filepath.Join(dir, f.Name()), Size: info.Size(), Modified: info.ModTime(),
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Label != entries[j].Label {
			return entries[i].Label < entries[j].Label
		}

		return entries[i].Kind < entries[j].Kind
	})

	return entries, nil
}

// containerName is the label and kind a file named name holds, when it
// is a container's name.
func containerName(name string) (label string, k Kind, ok bool) {
	for _, kind := range []Kind{Reel, Disk} {
		if stem, found := strings.CutSuffix(name, kind.Suffix()); found && ValidLabel(stem, kind) {
			return stem, kind, true
		}
	}

	return "", 0, false
}

// Users is the users with a subdirectory in v, in order.
func (v *Vault) Users() ([]string, error) {
	files, err := os.ReadDir(v.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var users []string

	for _, f := range files {
		if f.IsDir() && ValidUser(f.Name()) {
			users = append(users, f.Name())
		}
	}

	return users, nil
}

// Room reports whether user may have one more container in v: nil, or
// ErrNoRoom when the user has limit already. A limit of 0 or less is no
// limit.
func (v *Vault) Room(user string, limit int) error {
	if limit <= 0 {
		return nil
	}

	entries, err := v.List(user)
	if err != nil {
		return err
	}

	if len(entries) >= limit {
		return ErrNoRoom
	}

	return nil
}

// Delete deletes user's container labeled label of kind k. It refuses
// anything but a regular file (a link put there on the host is left
// alone).
func (v *Vault) Delete(user, label string, k Kind) error {
	path, err := v.Path(user, label, k)
	if err != nil {
		return err
	}

	info, err := os.Lstat(path)
	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}

	return os.Remove(path)
}
