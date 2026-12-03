package dclcmd

import (
	"errors"
	"strings"
	"time"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET DIRECTORY (docs/planning/PHASE-139 - file selection qualifiers.md,
// subtask 11): a directory's default version limit and owner, as the DCL
// Dictionary describes the command.
//
//	SET DIRECTORY [device:]directory-spec[,...]
//
// A directory is changed through its directory file, [A.B]'s [A]B.DIR;1:
// "[A.*]" is each directory one level below [A], and "[A...]" is [A] and
// every directory below it (the Dictionary's example). The file
// selection qualifiers test the directory files, and /CONFIRM asks
// "Modify directory DUA1:[A.B] ? [N]: ", as VMS 7.1's did
// (testdata/sel139's K18); none selected says nothing (E11, E13). /LOG's
// line, a directory not found's message, and SET DIRECTORY with neither
// /VERSION_LIMIT nor /OWNER_UIC are govax's (unconfirmed), SET
// SECURITY's.

// SetDirectoryOptions are SET DIRECTORY's parameters and qualifiers.
type SetDirectoryOptions struct {
	// Directories is the parameter's list.
	Directories []string

	// VersionLimit is /VERSION_LIMIT's value ("" for none given, which
	// is 0, no limit); HasVersionLimit whether it was given.
	VersionLimit    string
	HasVersionLimit bool

	// Owner is /OWNER_UIC's UIC ("" for the process's), HasOwner
	// whether it was given.
	Owner    string
	HasOwner bool

	// Log is /LOG: each directory changed is reported.
	Log bool

	// Selection is the file selection qualifiers and /CONFIRM.
	Selection SelectionQualifiers
}

// SetDirectory is SET DIRECTORY.
func (c *Context) SetDirectory(o SetDirectoryOptions) error {
	if c.ContainerSession == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	sel, err := c.FileSelection(o.Selection)
	if err != nil {
		return err
	}

	// /VERSION_LIMIT with no value is 32767, as VMS 7.1 set it
	// (testdata/sel139's G06).
	limit := uint16(rms.MaxVersionLimit)

	if o.HasVersionLimit && strings.TrimSpace(o.VersionLimit) != "" {
		n, ok := parseVersionLimit(o.VersionLimit)
		if !ok {
			return vmserrors.NewSegment(vmserrors.CLI_NUMBER, strings.ToUpper(o.VersionLimit))
		}

		limit = n
	}

	// /OWNER_UIC's UIC, the process's with none, a bad one SET's syntax
	// error, as SET SECURITY/OWNER's is.
	owner := c.ContainerSession.Identity().UIC

	if o.HasOwner && o.Owner != "" {
		uic, err := security.ParseUIC(o.Owner, c.identifierLookup())
		if err != nil {
			return syntaxError(o.Owner)
		}

		owner = uic
	}

	report := &securityReport{c: c}
	specs := c.ContainerSession.ListElements(o.Directories)

	for _, spec := range specs {
		if sel.Confirm.Quit() {
			break
		}

		for _, file := range directoryFiles(spec) {
			objects, err := c.ContainerSession.SecurityObjects(file)

			// A directory not there is SET's SYNTAX over RMS$_DNF, the
			// specification as given, and ends the command, as VMS 7.1's
			// did (testdata/sel139's G03).
			var fileErr *rms.DCLFileError
			if errors.As(err, &fileErr) && (fileErr.Status == rmsDNF || fileErr.Status == rmsFileNotFound) &&
				!strings.ContainsAny(spec, "*%") {
				text := "SET-F-SYNTAX, error parsing '" + strings.ToUpper(spec) + "'\n" + ConditionLine(rmsDNF)
				c.Printf("%%%s\n", text)

				return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: setSyntax | stsInhibitMsg, Text: text})
			}

			if err != nil {
				(&securityChange{}).notFound(report, c, spec, err)

				continue
			}

			for _, obj := range objects {
				if !obj.IsDirectory() || !sel.Empty() && !sel.Selects(obj.SelectFile()) {
					continue
				}

				name := directoryName(obj.Name)
				if !sel.Confirm.Confirm("Modify directory " + name) {
					continue
				}

				c.changeDirectory(report, obj, name, o, limit, owner)
			}
		}
	}

	return report.result()
}

// changeDirectory makes one directory's changes: its version limit and
// its owner, the process needing control access (SET SECURITY's rule)
// and, for another owner, the privilege SET SECURITY/OWNER needs.
func (c *Context) changeDirectory(report *securityReport, obj *rms.SecurityObject, name string, o SetDirectoryOptions, limit uint16, owner security.UIC) {
	if !obj.MayChange() {
		report.message(setOpenIn, "SET-E-OPENIN, error opening "+name+" as input", rmsPRV)

		return
	}

	if o.HasVersionLimit {
		if err := obj.SetVersionLimit(limit); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+name, ssNOPRIV)

			return
		}
	}

	if o.HasOwner {
		if err := obj.SetOwnerProtection(owner, obj.Profile().Protection); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+name, ssNOPRIV)

			return
		}
	}

	// A change revises the directory file, once, as VMS 7.1's SET
	// DIRECTORY did (testdata/sel139's G01, G04 to G07).
	if o.HasVersionLimit || o.HasOwner {
		if err := obj.Revise(vmsdef.Time(time.Now())); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+name, ssNOPRIV)

			return
		}
	}

	if o.Log && (o.HasVersionLimit || o.HasOwner) {
		report.message(setDirModified, "SET-I-MODIFIED, "+name+" modified")
	}
}

// parseVersionLimit reads /VERSION_LIMIT's value: 0 (none) up to a
// word's 65535, VMS 7.1 taking even 40000 (testdata/sel139's G07).
func parseVersionLimit(text string) (uint16, bool) {
	n := 0

	for _, r := range strings.TrimSpace(text) {
		if r < '0' || r > '9' {
			return 0, false
		}

		n = n*10 + int(r-'0')
		if n > 0xFFFF {
			return 0, false
		}
	}

	return uint16(n), true
}

// directoryFiles is the directory files a directory specification names:
// "DUA1:[A.B]" is DUA1:[A]B.DIR;1 and "[A]" [000000]A.DIR;1; a wildcard
// in the last component, [A.*], is [A]*.DIR;1; "[A...]" is [A] itself and
// [A...]*.DIR;1, every directory below it. A specification with a file
// name, or with no brackets (a logical name), is taken as it is.
func directoryFiles(spec string) []string {
	open := strings.IndexAny(spec, "[<")
	end := strings.LastIndexAny(spec, "]>")

	if open < 0 || end < open || end != len(spec)-1 {
		return []string{spec}
	}

	dev, inner := spec[:open], spec[open+1:end]

	if base, ok := strings.CutSuffix(inner, "..."); ok {
		base = strings.TrimSuffix(base, ".")

		return []string{dirFile(dev, base), dev + "[" + base + "...]*.DIR;1"}
	}

	return []string{dirFile(dev, inner)}
}

// dirFile is directory path's file on dev: [A.B]'s [A]B.DIR;1.
func dirFile(dev, path string) string {
	i := strings.LastIndex(path, ".")
	if i < 0 {
		return dev + "[000000]" + path + ".DIR;1"
	}

	return dev + "[" + path[:i] + "]" + path[i+1:] + ".DIR;1"
}

// directoryName is a directory file's name, "DUA1:[A]B.DIR;1", as the
// directory it is, "DUA1:[A.B]" ("DUA1:[B]" for one in [000000]).
func directoryName(file string) string {
	open := strings.IndexAny(file, "[<")
	end := strings.IndexAny(file, "]>")

	if open < 0 || end < open {
		return file
	}

	name, _, _ := strings.Cut(file[end+1:], ".")
	parent := file[open+1 : end]

	if parent == "000000" || parent == "" {
		return file[:open] + "[" + name + "]"
	}

	return file[:open] + "[" + parent + "." + name + "]"
}

// rmsDNF is RMS$_DNF, a directory not found.
var rmsDNF = vmsdef.Symbols["RMS$_DNF"]
