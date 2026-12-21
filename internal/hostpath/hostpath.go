// Package hostpath is the one place govax reads a host path the way a
// person writes one: a leading "~" for a home directory, as a shell
// expands it, and a relative path from a directory the caller names.
//
// Every place a host file is named goes through it: a DCL file name RMS
// places on the host (rms.Session.Side, which HFSRTL and every command
// share), a container or reel put in a drive (rms.MountTable.Attach,
// for CONTAINER ATTACH, MOUNT/CONTAINER, --attach, and a script's ATTACH
// REEL), a configuration key's path (hfs.FromRoot), the files a terminal
// script or probe names (termscript), and govax's own command line
// (ExpandArgs, from cmd/govax's main).
//
// The rules, by host:
//
//   - "~" alone, or followed by a separator, is the user's home
//     directory (os.UserHomeDir: $HOME on macOS and Linux, %USERPROFILE%
//     on Windows). The separator is "/" everywhere, and "\" too on
//     Windows, where both separate a path.
//   - On macOS and Linux, "~name" (alone or before a "/") is the home
//     directory of the user called name, as the shells have it. Windows'
//     shells have no such form, so there it is an ordinary name.
//   - Anything else is left as it is: a "~" later in a path (Windows'
//     short names, PROGRA~1) means nothing special.
//
// It is a leaf: it imports nothing of govax's (TestLeaf).
package hostpath

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

// Error is a "~" path whose home directory can't be found: the user's
// own unknown (no $HOME), or no user by the name given.
type Error struct {
	// Path is the path as it was written; User the name after "~", ""
	// for the user's own.
	Path, User string
	Err        error
}

func (e *Error) Error() string {
	if e.User == "" {
		return fmt.Sprintf("the home directory in %s isn't known: %v", e.Path, e.Err)
	}

	return fmt.Sprintf("the home directory of user %s in %s isn't known: %v", e.User, e.Path, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// host is what Expand asks of the system, so that the tests can give
// another host's rules and homes.
type host struct {
	goos   string
	home   func() (string, error)
	lookup func(name string) (string, error)
}

// thisHost is the host govax runs on.
var thisHost = host{goos: runtime.GOOS, home: os.UserHomeDir, lookup: lookupHome}

// lookupHome is the home directory of the user called name. The user
// govax runs as is answered from os.UserHomeDir, so that a ~name of
// one's own works wherever ~ does, whatever os/user can look up.
func lookupHome(name string) (string, error) {
	if me, err := user.Current(); err == nil && me.Username == name {
		return os.UserHomeDir()
	}

	u, err := user.Lookup(name)
	if err != nil {
		return "", err
	}

	return u.HomeDir, nil
}

// Expand is path with a leading "~" or "~name" replaced by that home
// directory, as the package's comment says; any other path is returned
// as it is. The error is an *Error.
func Expand(path string) (string, error) {
	return thisHost.expand(path)
}

// IsHome reports whether path starts with a "~" that Expand would
// replace.
func IsHome(path string) bool {
	_, _, ok := thisHost.split(path)

	return ok
}

// From is path as a host path relative to dir: a "~" path its home
// directory (Expand), a relative path joined to dir, and an absolute path
// itself. With dir "", a relative path is left as it is, from the
// working directory.
func From(dir, path string) (string, error) {
	if IsHome(path) {
		return Expand(path)
	}

	if dir == "" || path == "" || filepath.IsAbs(path) {
		return path, nil
	}

	return filepath.Join(dir, path), nil
}

// split finds a leading "~": the user's name after it ("" for one's
// own), the rest of the path after the separator ("" for none), and
// whether there was one to expand.
func (h host) split(path string) (name, rest string, ok bool) {
	if !strings.HasPrefix(path, "~") {
		return "", "", false
	}

	seps := "/"
	if h.goos == "windows" {
		seps = `/\`
	}

	head, rest := path[1:], ""
	if i := strings.IndexAny(head, seps); i >= 0 {
		head, rest = head[:i], strings.TrimLeft(head[i+1:], seps)
	}

	if head != "" && (h.goos == "windows" || !validUserName(head)) {
		return "", "", false
	}

	return head, rest, true
}

// validUserName reports whether name may be a user's login name, as the
// shells take one after "~": letters, digits, ".", "_", and "-", not
// starting with "-".
func validUserName(name string) bool {
	if name == "" || name[0] == '-' {
		return false
	}

	for i := 0; i < len(name); i++ {
		c := name[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}

	return true
}

// expand is Expand on host h.
func (h host) expand(path string) (string, error) {
	name, rest, ok := h.split(path)
	if !ok {
		return path, nil
	}

	var (
		home string
		err  error
	)

	if name == "" {
		home, err = h.home()
	} else {
		home, err = h.lookup(name)
	}

	if err == nil && home == "" {
		err = fmt.Errorf("it is empty")
	}

	if err != nil {
		return "", &Error{Path: path, User: name, Err: err}
	}

	if rest == "" {
		return home, nil
	}

	return h.join(home, rest), nil
}

// join is home and rest as one path on host h, rest's separators the
// host's own.
func (h host) join(home, rest string) string {
	if h.goos == "windows" {
		rest = strings.ReplaceAll(rest, "/", `\`)

		return strings.TrimRight(home, `\/`) + `\` + rest
	}

	return strings.TrimRight(home, "/") + "/" + rest
}

// ExpandArgs is a command line's arguments with each "~" path expanded:
// an argument that is one, and an option's value after "=" that is one
// ("--attach=MUA0:~/reel.tap" is not, "--output=~/run.capture" is). A
// shell on macOS or Linux expands an argument that starts with "~"
// before govax sees it, but not a value after "=", and Windows' shells
// expand neither. An argument whose home can't be found is left as it
// is, for the option that reads it to report.
func ExpandArgs(args []string) []string {
	out := make([]string, len(args))

	for i, arg := range args {
		out[i] = arg

		if IsHome(arg) {
			if p, err := Expand(arg); err == nil {
				out[i] = p
			}

			continue
		}

		if strings.HasPrefix(arg, "-") {
			if name, value, found := strings.Cut(arg, "="); found && IsHome(value) {
				if p, err := Expand(value); err == nil {
					out[i] = name + "=" + p
				}
			}
		}
	}

	return out
}
