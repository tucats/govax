package rms

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// This file implements docs/planning/PHASE-23 - Files-11 console cmds.md subtask
// 6: DELETE, the operator-
// console command that reclaims a file's storage and removes its directory
// entry. Its behavioral reference is the sibling ods2 module's own
// cmd/ods2/internal/session/delete.go (read-only, per this phase's own
// "behavioral spec, not code to link against" framing -- see docs/
// PHASE-23 - Files-11 console cmds.md's "Why this phase looks different from
// most others"); Session.Delete below follows that file's shape closely (the
// same required-version rule, the same group-by-directory/DeleteFile loop, the
// same deferred bitmap flush) without being a literal port, since ods2's own
// session.Session type lives in an internal/ package this module isn't
// allowed to import.
//
// # A note for a reader new to VMS
//
// Every file on an ODS-2 volume can have several "versions" -- FOO.TXT;1,
// FOO.TXT;2, and so on, each a complete, independent copy of the file kept
// side by side (the same idea as a text editor's numbered backup files, but
// built into the file system itself). DELETE always has to say which
// version(s) it means: a specific number ("FOO.TXT;3"), every version at
// once ("FOO.TXT;*"), or the newest, written as a version of 0
// ("FOO.TXT;0") or as a semicolon with no number after it ("FOO.TXT;").
// Unlike DIRECTORY -- where "no version typed" sensibly means "show me the
// newest one" -- DELETE never guesses when the version is left out
// altogether, because guessing wrong here would silently destroy data: see
// VersionRequiredError below.

// DeletedFile reports one file DELETE actually removed -- Session.Delete's
// own per-match record, giving the console layer (internal/console/
// delete.go) enough to print one "%DELETE-S-DELETED, NAME.TYPE;version
// deleted" confirmation line per file, matching ods2's own cmdDelete
// convention of printing one line per deleted file rather than a single
// summary.
type DeletedFile struct {
	Name    string
	Type    string
	Version uint16

	// Full is the file's full name, "DUA0:[WORK]X.DAT;1", its device as
	// the user named it; Blocks the blocks it had allocated.
	Full   string
	Blocks uint32
}

// VersionRequiredError reports that specText named a file with no specific
// version -- DELETE's own deliberate refusal to default to "the newest
// version", matching ods2's own cmdDelete rule that DIRECTORY's usual "no
// version means the highest one" convenience would be exactly the wrong
// behavior here: it would let a mistyped "DELETE *.TXT" silently delete the
// newest version of every matching name. Given its own type (rather than a
// plain fmt.Errorf string), the console layer can recognize this specific
// failure via errors.As and report it as VMS's DELETE does
// (DELETE-E-DELVER) rather than lumping it in with an ordinary malformed
// file specification.
type VersionRequiredError struct {
	Spec string
}

func (e *VersionRequiredError) Error() string {
	return fmt.Sprintf("rms: %s: a specific version is required, e.g. %s;3 or %s;* (DELETE never defaults to a version)", e.Spec, e.Spec, e.Spec)
}

// NotFoundError reports that specText's name/type/version pattern matched
// no file at all on its resolved volume -- Session.Delete's "nothing to
// delete" failure. Given its own type (matching NotMountedError's own
// reasoning in session.go), the console layer can report this as the real
// SS_NOSUCHFILE status rather than the generic CLI_BADFILESPEC every other
// kind of Session.Delete failure falls back to.
type NotFoundError struct {
	Spec string

	// LeftOut is set when files were found but the file selection
	// qualifiers left out every one (selectFound): most commands say
	// nothing of that, as VMS 7.1's did (docs/planning/PHASE-139 - file
	// selection qualifiers.md's B.3).
	LeftOut bool

	// Tape says Spec is a labeled tape's name as a message names it, its
	// directory "[]" and its version as given: VMS 7.1's COPY said
	// "error opening MUA0:[]M.TXT; as input" (testdata/rms200's C03).
	Tape bool
}

// IsLeftOut reports whether err is a *NotFoundError of files found that
// the file selection qualifiers all left out.
func IsLeftOut(err error) bool {
	var nf *NotFoundError

	return errors.As(err, &nf) && nf.LeftOut
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("rms: %s: not found", e.Spec)
}

// Delete removes every file matching specText (resolved against the
// session's current Default exactly like any other command in this phase)
// from its volume, reclaiming its storage, and returns one DeletedFile per
// file actually removed.
//
// specText's version field is mandatory: a bare "FOO.TXT" fails with a
// *VersionRequiredError before anything on the volume is touched. A
// specific number ("FOO.TXT;3") deletes just that version; "*"
// ("FOO.TXT;*") deletes every version of that name; 0 ("FOO.TXT;0") or a
// null version ("FOO.TXT;", see nullVersion) deletes the newest; the
// name/type portion may itself be wildcarded ("*.TXT;3") to hit several
// files in one call.
//
// Matching real VMS (and ods2's own DeleteFile/cmdDelete), this only
// supports a single-device volume -- not expected to matter in practice,
// since this project's MountTable never mounts a multi-device volume set.
//
// A search list deletes the matching files in each of its elements
// (User's Manual §11.7.1); it's an error only if none of them has any.
func (s *Session) Delete(specText string) (deleted []DeletedFile, err error) {
	return s.DeleteSelected(specText, FileSelection{})
}

// DeleteSelected is Delete of the files sel selects among those specText
// matches (DELETE's file selection qualifiers). Nothing selected is the
// *NotFoundError of nothing found (unconfirmed: docs/planning/PHASE-139 -
// file selection qualifiers.md's probe).
func (s *Session) DeleteSelected(specText string, sel FileSelection) (deleted []DeletedFile, err error) {
	specText = nullVersion(specText)

	if n, ok := s.TapeNameOf(specText); ok {
		return nil, s.deleteOnTape(n, specText)
	}

	err = s.eachSpec(specText, func(vol *volume.Volume, r resolvedSpec) error {
		files, err := s.deleteOnVolume(vol, r, specText, sel)
		deleted = append(deleted, files...)

		return err
	})
	if err != nil {
		return deleted, fmt.Errorf("delete: %w", err)
	}

	return deleted, nil
}

// nullVersion returns specText with a null version -- a semicolon with no
// number after it, "FOO.TXT;" -- written as version 0, "FOO.TXT;0". DELETE
// reads both as the file's latest version (DCL Dictionary, DELETE), but
// a filespec.Spec can't tell "FOO.TXT;" from a spec with no version at all
// (see filespec.Spec.Version's own doc comment), so the 0 has to be added
// to the text before it is parsed.
func nullVersion(specText string) string {
	trimmed := strings.TrimRight(specText, " \t")
	if strings.HasSuffix(trimmed, ";") {
		return trimmed + "0"
	}

	return specText
}

// DeleteResult is what DeleteList did with one element of its list.
type DeleteResult struct {
	// Spec is the element as Delete was given it: the text typed, with the
	// defaults the elements before it supplied filled in.
	Spec string

	// Deleted is the files removed (even when Err is set, those removed
	// before the failure), and Err why the element failed, as Delete
	// returns them.
	Deleted []DeletedFile
	Err     error
}

// DeleteList deletes the files each element of specs names, in order, as
// DCL's DELETE takes its list of file specifications. As VMS's DELETE,
// each element after the first takes its defaults from the one before it
// (DCL Dictionary, DELETE: "Subsequent file specifications need contain
// only a version number; the defaults will come from the preceding
// specification"): an element that names no device gets the device,
// directory, name, and type it leaves out from the previous element,
// though never its version, which each element must still give. So
// "A.TXT;1,B;2,;3" deletes A.TXT;1, B.TXT;2, and B.TXT;3.
//
// A failing element doesn't stop the list; its result says why it failed,
// and the next element is tried. sel, the file selection qualifiers,
// chooses among every element's files; QUIT at its /CONFIRM question
// ends the list.
func (s *Session) DeleteList(specs []string, sel FileSelection) []DeleteResult {
	var (
		results []DeleteResult
		sticky  *defaultName
	)

	for _, text := range specs {
		// QUIT at a /CONFIRM question ends the list.
		if sel.Confirm.Quit() {
			break
		}

		text = s.listDefaults(nullVersion(text), sticky)

		if next := s.listSticky(text); next != nil {
			sticky = next
		}

		deleted, err := s.DeleteSelected(text, sel)
		results = append(results, DeleteResult{Spec: text, Deleted: deleted, Err: err})
	}

	return results
}

// ListElements is specs, a command's list of file specifications, each
// with the defaults the one before it supplies (its device, directory,
// name, and type, as DeleteList takes them), as VMS's commands read a
// list: "SEL$W:A.TXT,B.TXT" is SEL$W:A.TXT and SEL$W:B.TXT.
func (s *Session) ListElements(specs []string) []string {
	var (
		out    []string
		sticky *defaultName
	)

	for _, text := range specs {
		text = s.listDefaults(text, sticky)

		if next := s.listSticky(text); next != nil {
			sticky = next
		}

		out = append(out, text)
	}

	return out
}

// listDefaults returns text with sticky's device, directory, name, and
// type filled in where text leaves them out (see DeleteList), as a full
// specification. Text that names a device of its own (directly, or as a
// logical name that translates to one) is returned as it is, to be
// resolved against the process defaults like any other, as is text that
// doesn't parse: Delete reports its error.
func (s *Session) listDefaults(text string, sticky *defaultName) string {
	if sticky == nil {
		return text
	}

	names, sts := expandNames(s.Logicals, filespec.Spec{}, nameInputs{Primary: text, ThroughPermanent: true, Against: sticky})
	if sts != 0 || names[0].FNB&fnbExpDev != 0 {
		return text
	}

	// A version of ";" alone would say the newest; no version must stay none.
	return strings.TrimSuffix(names[0].String(), ";")
}

// listSticky returns the defaults text supplies to the next element of a
// DeleteList: its device, directory, name, and type, as its first search
// list element resolves them, or nil if text doesn't resolve.
func (s *Session) listSticky(text string) *defaultName {
	specs, err := expandSpec(s.Logicals, text, s.Default)
	if err != nil || len(specs) == 0 {
		return nil
	}

	return specs[0].name.defaults()
}

// deleteOnVolume is Delete for one resolved spec on one volume, returning
// the files it removed (even when it fails partway). Only the files sel
// selects are deleted.
//
// Each file needs D, and its directory R and W (access.go); one the
// process may not delete is passed over, and the others deleted, as VMS
// 7.1's DELETE did, and the files passed over are a *NotDeletedError at
// the end (the probe's A.4).
func (s *Session) deleteOnVolume(vol *volume.Volume, r resolvedSpec, specText string, sel FileSelection) (deleted []DeletedFile, err error) {
	spec := r.Spec

	if spec.Version == "" {
		return nil, &VersionRequiredError{Spec: specText}
	}

	if len(vol.Devices) != 1 {
		return nil, fmt.Errorf("%s is a %d-device volume set; DELETE only supports a single-device volume", spec.Device, len(vol.Devices))
	}

	matches, err := s.globChecked(vol, spec)
	if err != nil {
		return nil, err
	}

	// The file selection qualifiers leave some out; a header is read only
	// for an owner or a date.
	if matches, err = selectFound(vol, matches, sel, specText); err != nil {
		return nil, err
	}

	creds := s.Identity()

	var (
		refused []string
		locked  map[string]bool
	)

	defer func() {
		if err == nil && len(refused) > 0 {
			err = &NotDeletedError{Names: refused, Locked: locked}
		}
	}()

	dev := vol.Devices[0]

	bm, err := dev.Bitmap()
	if err != nil {
		return nil, err
	}

	ib, err := dev.IndexBitmap()
	if err != nil {
		return nil, err
	}

	// Flushed once, however this function returns (success, or an error
	// partway through several matches) -- matching ods2's own cmdDelete,
	// whose own doc comment explains why a deferred flush (rather than one
	// only on the success path) is correct: a DELETE that fails partway
	// through a multi-match glob still keeps whatever storage it already
	// freed, since bm/ib's mutations are in-memory only until Flush runs.
	// A flush failure only replaces err if the loop below didn't already
	// fail for its own reason.
	defer func() {
		if flushErr := bm.Flush(); flushErr != nil && err == nil {
			err = flushErr
		}

		if flushErr := ib.Flush(); flushErr != nil && err == nil {
			err = flushErr
		}
	}()

	for _, group := range groupMatchesByDir(matches) {
		dir, dirErr := filespec.ResolveDirectory(vol, group.dirs)
		if dirErr != nil {
			return deleted, dirErr
		}

		dirAllowed := needChange.allows(creds, vol, dir)

		for _, m := range group.matches {
			// Between two files the machine may be given up (yield.go),
			// after which the directory is opened again.
			if len(deleted)+len(refused) > 0 && s.yieldPoint() {
				if err := reopenDirectory(vol, &dir); err != nil {
					return deleted, err
				}
			}

			fullName := m.Name + "." + m.Type

			var blocks uint32

			// /CONFIRM is asked before the file's access is checked: a
			// file passed over is neither deleted nor refused.
			if !sel.Confirm.Confirm("DELETE " + r.shownFile(m)) {
				continue
			}

			f, openErr := vol.OpenFID(m.Fid)
			if openErr == nil {
				blocks = f.Header.RecordAttributes.HighestBlock
			}

			if !dirAllowed || openErr == nil && !unchecked(creds) && !may(creds, vol, &f.Header, security.Delete) {
				refused = append(refused, r.shownFile(m))

				continue
			}

			// A file a writer has open stays (writerHas).
			if writerHas(vol, m.Fid) {
				refused = append(refused, r.shownFile(m))
				locked = lockedName(locked, r.shownFile(m))

				continue
			}

			if sel.Erase && openErr == nil {
				if eraseErr := eraseBeforeDelete(f); eraseErr != nil {
					return deleted, eraseErr
				}
			}

			if delErr := volume.DeleteFile(dir, fullName, m.Version, bm, ib); delErr != nil {
				return deleted, delErr
			}

			d := DeletedFile{
				Name: m.Name, Type: m.Type, Version: m.Version,
				Full:   r.shownFile(m),
				Blocks: blocks,
			}

			deleted = append(deleted, d)
			sel.Confirm.acted(d)
		}
	}

	return deleted, nil
}

// NotDeletedError is the files a DELETE or PURGE passed over because the
// process may not delete them (the files' full names, in the order met):
// each is VMS's FILNOTDEL or FILNOTPUR over RMS$_PRV, or over RMS$_FLK for
// one in Locked, which another process has open to write (writerHas).
// Reason, when not 0, is the status every one was refused with instead:
// RMS$_IOP for a tape's files, which can't be deleted (taperefuse.go).
type NotDeletedError struct {
	Names  []string
	Locked map[string]bool
	Reason uint32
}

// writerHas reports whether the file with ID fid on vol is open to an
// opener that writes it, or keeps readers out: a creator writing it, DCL's
// OPEN/WRITE, OPEN/READ/WRITE, an LBR$OPEN to update. VMS 7.1's DELETE
// and PURGE refused such a file with RMS$_FLK and left it, shared or not,
// and deleted one only read at once, its blocks going at the reader's
// close (testdata/shr155's W1, W2, U1, and R1; ods2's delete-on-close
// does the last). The test is an access that reads and keeps writers out,
// as $ERASE's (erase.go): it can't join such an opener.
func writerHas(vol *volume.Volume, fid ondisk.Fid) bool {
	if !vol.Accessed(fid) {
		return false
	}

	probe, err := vol.Access(fid, volume.AccessMode{NoWrite: true})
	if err != nil {
		return errors.Is(err, volume.ErrAccessConflict)
	}

	_ = probe.Deaccess()

	return false
}

// lockedName is locked with name added, made if it's nil.
func lockedName(locked map[string]bool, name string) map[string]bool {
	if locked == nil {
		locked = map[string]bool{}
	}

	locked[name] = true

	return locked
}

func (e *NotDeletedError) Error() string {
	return "rms: not deleted: " + strings.Join(e.Names, ", ") + ": " + ErrNoPrivilege.Error()
}

// Unwrap makes a NotDeletedError ErrNoPrivilege, unless it has a Reason
// of its own.
func (e *NotDeletedError) Unwrap() error {
	if e.Reason != 0 {
		return nil
	}

	return ErrNoPrivilege
}
