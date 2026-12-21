// Package containerlist reads containers.json, the administrator's list
// of the container files an operator may attach to a disk drive by name
// (docs/planning/PHASE-191 - containers and devices.md, Decision 6).
//
// The file lives in the profile's root. Without it, SYSMAN's CONTAINER
// ATTACH and MOUNT/CONTAINER take a host path, and need host access to
// do so; with it, they take only a name the list gives, and the list
// says which host file that is. It is a JSON object from names to
// entries:
//
//	{
//	    "mydata.dsk": "disks/mydata.dsk",
//	    "reference":  {"path": "/srv/vms/ref.dsk", "write": false},
//	    "weekly":     {"path": "tapes/weekly.tap", "class": "tape"}
//	}
//
// An entry is a path, relative to the root unless absolute (or starting
// with ~/), or an object with that path, "write", false for a container
// always attached write-locked, and "class", "disk" or "tape" in any
// case, for a container that may go only in that kind of drive
// (internal/containerkind). Names are compared without regard to case,
// as DCL upper-cases a parameter not quoted.
//
// The list fails closed: one that can't be read, isn't such an object,
// names a container twice (in any case), has an entry it doesn't know
// or a class that is neither,
// or that another host account may write, is an error, and the caller
// refuses every name rather than taking paths. It is read at each use,
// so that an administrator's change counts at once.
//
// A leaf: it imports only hfs's path rule and containerkind's classes.
package containerlist

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/tucats/govax/internal/containerkind"
	"github.com/tucats/govax/internal/hfs"
)

// FileName is the list's name in the root.
const FileName = "containers.json"

// maxSize is the most of the file read: a list longer than a megabyte is
// refused, not read.
const maxSize = 1 << 20

// maxName is the longest name.
const maxName = 255

// Entry is one container the list names.
type Entry struct {
	// Name is the name as the list gives it.
	Name string

	// Path is the host file's path, made from the root when the list's
	// is relative.
	Path string

	// WriteLocked is set for an entry whose "write" is false.
	WriteLocked bool

	// Class is the entry's "class": the kind of drive the container
	// may go in, containerkind.Disk or Tape, or Unknown for an entry
	// that gives none.
	Class containerkind.Kind
}

// List is the administrator's list of containers.
type List struct {
	// File is the list's own path.
	File string

	// entries is the entries by name, upper case.
	entries map[string]Entry

	// order is the names in the file's order, upper case.
	order []string
}

// Error is a list that can't be used: File is its path, Reason why.
type Error struct {
	File, Reason string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.File, e.Reason)
}

// Path is the list's path in root.
func Path(root string) string {
	return filepath.Join(root, FileName)
}

// Load reads root's list. With no list it returns nil and no error: the
// operator names host paths. A list that can't be used is an *Error.
func Load(root string) (*List, error) {
	if root == "" {
		return nil, nil
	}

	file := Path(root)

	info, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, &Error{File: file, Reason: err.Error()}
	}

	if !info.Mode().IsRegular() {
		return nil, &Error{File: file, Reason: "not a regular file"}
	}

	if reason := openToOthers(info); reason != "" {
		return nil, &Error{File: file, Reason: reason}
	}

	f, err := os.Open(file)
	if err != nil {
		return nil, &Error{File: file, Reason: err.Error()}
	}

	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, &Error{File: file, Reason: err.Error()}
	}

	if len(data) > maxSize {
		return nil, &Error{File: file, Reason: "longer than a megabyte"}
	}

	list, err := parse(root, data)
	if err != nil {
		return nil, &Error{File: file, Reason: err.Error()}
	}

	list.File = file

	return list, nil
}

// openToOthers is why a list that another host account may write can't
// be used ("" when none may). Windows' permissions aren't modes, and
// aren't checked.
func openToOthers(info fs.FileInfo) string {
	if runtime.GOOS == "windows" {
		return ""
	}

	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Sprintf("other host accounts may write it (mode %04o)", info.Mode().Perm())
	}

	return ""
}

// rawEntry is an entry written as an object.
type rawEntry struct {
	Path  *string `json:"path"`
	Write *bool   `json:"write"`
	Class *string `json:"class"`
}

// parse reads the list's text, its relative paths from root.
func parse(root string, data []byte) (*List, error) {
	dec := json.NewDecoder(bytes.NewReader(data))

	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}

	list := &List{entries: map[string]Entry{}}

	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("not valid JSON: %w", err)
		}

		name, _ := tok.(string)
		if err := checkName(name); err != nil {
			return nil, err
		}

		key := strings.ToUpper(name)
		if have, ok := list.entries[key]; ok {
			return nil, fmt.Errorf("%q and %q name the same container", have.Name, name)
		}

		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, fmt.Errorf("%q: not valid JSON: %w", name, err)
		}

		entry, err := readEntry(root, name, value)
		if err != nil {
			return nil, err
		}

		list.entries[key] = entry
		list.order = append(list.order, key)
	}

	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return nil, errors.New("not valid JSON: the object isn't closed")
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("not valid JSON: more after the object")
	}

	return list, nil
}

// checkName refuses a name that is empty, too long, or has a control
// character or blanks around it.
func checkName(name string) error {
	if name == "" {
		return errors.New("a name is empty")
	}

	if len(name) > maxName {
		return fmt.Errorf("%.20q...: a name is longer than %d characters", name, maxName)
	}

	if strings.TrimSpace(name) != name {
		return fmt.Errorf("%q: a name begins or ends with a blank", name)
	}

	for _, r := range name {
		if unicode.IsControl(r) {
			return fmt.Errorf("%q: a name has a control character", name)
		}
	}

	return nil
}

// readEntry reads name's entry: a path, or an object.
func readEntry(root, name string, value json.RawMessage) (Entry, error) {
	entry := Entry{Name: name}

	var path string

	switch {
	case len(value) > 0 && value[0] == '"':
		if err := json.Unmarshal(value, &path); err != nil {
			return Entry{}, fmt.Errorf("%q: %w", name, err)
		}
	case len(value) > 0 && value[0] == '{':
		dec := json.NewDecoder(bytes.NewReader(value))
		dec.DisallowUnknownFields()

		var raw rawEntry
		if err := dec.Decode(&raw); err != nil {
			return Entry{}, fmt.Errorf("%q: %w", name, err)
		}

		if raw.Path == nil {
			return Entry{}, fmt.Errorf("%q: no path", name)
		}

		path = *raw.Path
		entry.WriteLocked = raw.Write != nil && !*raw.Write

		if raw.Class != nil {
			class, err := containerkind.ParseClass(*raw.Class)
			if err != nil {
				return Entry{}, fmt.Errorf("%q: %w", name, err)
			}

			entry.Class = class
		}
	default:
		return Entry{}, fmt.Errorf("%q: an entry is a path or an object", name)
	}

	if strings.TrimSpace(path) == "" {
		return Entry{}, fmt.Errorf("%q: the path is empty", name)
	}

	full, err := hfs.FromRoot(root, path)
	if err != nil {
		return Entry{}, fmt.Errorf("%q: %w", name, err)
	}

	entry.Path = full

	return entry, nil
}

// Lookup is the entry called name, any case, and whether there is one.
func (l *List) Lookup(name string) (Entry, bool) {
	if l == nil {
		return Entry{}, false
	}

	e, ok := l.entries[strings.ToUpper(name)]

	return e, ok
}

// Entries are the entries, in the file's order.
func (l *List) Entries() []Entry {
	if l == nil {
		return nil
	}

	list := make([]Entry, len(l.order))
	for i, key := range l.order {
		list[i] = l.entries[key]
	}

	return list
}

// NameOf is the list's name for the container at path, by the file's
// identity, and whether the list has it: how a container attached by
// path (the command line's) is named in a listing.
func (l *List) NameOf(path string) (string, bool) {
	e, ok := l.EntryOf(path)

	return e.Name, ok
}

// EntryOf is the list's entry for the container at path, by the file's
// identity, and whether the list has it: how a container attached by
// path keeps the class its entry gives.
func (l *List) EntryOf(path string) (Entry, bool) {
	if l == nil {
		return Entry{}, false
	}

	info, err := os.Stat(path)
	if err != nil {
		return Entry{}, false
	}

	for _, key := range l.order {
		e := l.entries[key]

		if other, err := os.Stat(e.Path); err == nil && os.SameFile(info, other) {
			return e, true
		}
	}

	return Entry{}, false
}
