package hostprint

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Units is how many line printers govax can have: LPA0: to LPA7:.
const Units = 8

// The settings each printer has, the last part of its keys' names.
const (
	FieldQueue   = "queue"
	FieldCommand = "command"
	FieldBanner  = "banner"
)

// fields are every printer's settings, in the order Keys lists them.
var fields = []string{FieldQueue, FieldCommand, FieldBanner}

// keyPrefix begins every printer key's name.
const keyPrefix = "vax.printer."

// defaultName is the part of a default key's name where a printer's
// would have its device: vax.printer.default.command.
const defaultName = "default"

// Settings looks up a configuration key's value, "" when it isn't set.
// govax passes gopackages' settings.Get; a test passes a map's lookup.
type Settings func(key string) string

// Key is printer unit's key for field: Key(0, FieldCommand) is
// "vax.printer.lpa0.command".
func Key(unit int, field string) string {
	return fmt.Sprintf("%slpa%d.%s", keyPrefix, unit, field)
}

// DefaultKey is the key field falls back to on every printer:
// "vax.printer.default.command".
func DefaultKey(field string) string {
	return keyPrefix + defaultName + "." + field
}

// Keys are every printer key govax reads: the default keys, then each
// unit's, for the configuration's list of keys (cmd/govax's configKeys).
func Keys() []string {
	keys := make([]string, 0, (Units+1)*len(fields))

	for _, field := range fields {
		keys = append(keys, DefaultKey(field))
	}

	for unit := range Units {
		for _, field := range fields {
			keys = append(keys, Key(unit, field))
		}
	}

	return keys
}

// lookup is a key's value with surrounding white space removed, so a key
// set to blanks counts as not set.
func (get Settings) lookup(key string) string {
	if get == nil {
		return ""
	}

	return strings.TrimSpace(get(key))
}

// value is unit's setting for field: its own key's value, or, when that
// isn't set, the default key's ("" when neither is).
func (get Settings) value(unit int, field string) string {
	if v := get.lookup(Key(unit, field)); v != "" {
		return v
	}

	return get.lookup(DefaultKey(field))
}

// Configured reports whether one of printer unit's own keys is set: LPA1:
// to LPA7: exist only then. The default keys don't count, or setting one
// would make every printer appear.
func Configured(unit int, get Settings) bool {
	for _, field := range fields {
		if get.lookup(Key(unit, field)) != "" {
			return true
		}
	}

	return false
}

// Unit is the unit number of a printer's device name, "LPA0" to "LPA7",
// in any case, with or without a leading "_" or a trailing ":".
func Unit(device string) (int, bool) {
	name := strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(device, "_"), ":"))
	if len(name) != 4 || !strings.HasPrefix(name, "LPA") || name[3] < '0' || name[3] >= '0'+Units {
		return 0, false
	}

	return int(name[3] - '0'), true
}

// Printer is one printer's host settings, as Resolve found them when a
// file was to be printed.
type Printer struct {
	// Device is the printer's name, "LPA0".
	Device string

	// Directory is the queue directory's absolute host path.
	Directory string

	// Command is the host command, %FILE% not yet replaced.
	Command string

	// Banner is the configured banner line, or "" for the one the
	// symbiont makes itself.
	Banner string

	// GOOS is the host's operating system ("darwin", "linux",
	// "windows"), whose shell runs the command: runtime.GOOS, or another
	// in a test.
	GOOS string
}

// Place is where a govax system keeps its host files
// (docs/planning/PHASE-173 - profile roots.md): the profile's root, from
// which a relative queue directory is taken, and the profile's name, safe
// as a part of a file's name, which a default queue directory carries so
// that two profiles' printers never share one. The zero Place (a test's
// console) takes a relative directory from the working directory and
// names the default directories for no profile.
type Place struct {
	Root    string
	Profile string
}

// Resolve is printer device's settings from get: each its own key's, the
// default key's, or the platform's default, its queue directory placed
// by place.
func Resolve(device string, get Settings, place Place) (Printer, error) {
	return resolve(device, get, place, runtime.GOOS)
}

// resolve is Resolve for the operating system goos.
func resolve(device string, get Settings, place Place, goos string) (Printer, error) {
	unit, ok := Unit(device)
	if !ok {
		return Printer{}, fmt.Errorf("%s is not a printer", device)
	}

	p := Printer{
		Device:  fmt.Sprintf("LPA%d", unit),
		Command: get.value(unit, FieldCommand),
		Banner:  get.value(unit, FieldBanner),
		GOOS:    goos,
	}

	if p.Command == "" {
		p.Command = defaultCommand(goos)
	}

	dir := get.value(unit, FieldQueue)
	if dir == "" {
		dir = filepath.Join(os.TempDir(), DefaultQueueName(place.Profile, unit))
	}

	dir, err := absolute(dir, place.Root)
	if err != nil {
		return Printer{}, err
	}

	p.Directory = dir

	return p, nil
}

// defaultCommand is the print command when no key gives one: the system's
// own print command, lp, on macOS and Linux, and on Windows PowerShell's
// Out-Printer, which prints to the default printer.
func defaultCommand(goos string) string {
	if goos == "windows" {
		return `Get-Content -Path "%FILE%" | Out-Printer`
	}

	return "lp %FILE%"
}

// DefaultQueueName is the name of printer unit's default queue
// directory, in the host's temporary directory, for profile:
// govax-PROFILE-lpaN-queue, or govax-lpaN-queue for no profile.
func DefaultQueueName(profile string, unit int) string {
	if profile == "" {
		return fmt.Sprintf("govax-lpa%d-queue", unit)
	}

	return fmt.Sprintf("govax-%s-lpa%d-queue", profile, unit)
}

// absolute is a queue directory's absolute path: a leading "~/" is the
// user's home directory, and a relative path is from root, the profile's
// root, or, with no root, from govax's working directory.
func absolute(dir, root string) (string, error) {
	if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		dir = filepath.Join(home, rest)
	} else if root != "" && !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}

	return filepath.Abs(dir)
}
