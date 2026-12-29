package rms

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	odsrms "github.com/tucats/ods2/rms"
	"github.com/tucats/ods2/volume"
)

// This file implements docs/planning/PHASE-23 - Files-11 console cmds.md subtask
// 9 (COPY's core direction logic and its /HOST qualifier, single-match-only)
// and subtask 10 (the remaining qualifier parity -- /BINARY, /QUIET, /VERBOSE,
// /TEST, /TIME, /IGNORE, /DIRS, /STREAM, /VFC, /CRLF, /LF -- plus lifting the
// single-match restriction for a wildcarded source copied onto a directory
// destination, resolving the design section's own open question in favor
// of landing it alongside /DIRS) -- the operator-console command that
// moves one or more files
// between a mounted ODS-2 volume and the host filesystem, or between two
// locations on mounted volumes. Its behavioral reference is the sibling
// ods2 module's own cmd/ods2/internal/session/copy.go (read-only, per
// this phase's own "behavioral spec, not code to link against" framing --
// see docs/planning/PHASE-23 - Files-11 console cmds.md's "Why this phase looks
// different from most others"); the functions below follow its shape closely
// (the same CreateFile-then-reframe-as-text approach, the same Stream_LF
// default, the same per-qualifier restrictions) without being a literal port.
//
// # A note for a reader new to Go and to this project's COPY design
//
// Real VMS's own COPY (and ods2's own version of it) only ever has one
// "direction switch": is the destination a plain host path, or VMS syntax
// naming a mounted volume? govax's own COPY works differently -- see docs/
// PHASE-23 - Files-11 console cmds.md's "COPY direction and the /HOST
// qualifier" design section --
// SOURCE and SOURCE alone decides whether *it* is a host path (via its own
// /HOST qualifier, attached to the SOURCE parameter specifically -- see
// internal/dcl's parameter-scoped-qualifier feature), and
// DESTINATION decides the same for itself, completely independently. With
// neither /HOST present, both sides are VMS syntax naming a mounted
// volume. That gives four combinations, each handled by its own function
// below: copyVolumeToVolume, copyFromHost, copyToHost, and the one
// combination that's rejected outright, both sides /HOST at once (see
// Copy's own doc comment).
//
// # Multi-file ("wildcard") copying
//
// A SOURCE naming a container file spec (never a /HOST source -- host
// paths aren't VMS-wildcarded in this project, matching ods2's own
// cmdCopyFromHost, which only ever takes a single host path) may match
// more than one file. That's only accepted when DESTINATION "is a
// directory": for a volume destination, a spec naming no file of its own
// at all (just a device/directory, e.g. "DUA0:[SUBDIR]"); for a host
// destination, an already-existing host directory. Every matched file is
// then copied into that directory under its own name/type (and, on the
// host side, its own version too, since a host directory can hold several
// files sharing a VMS name that would otherwise collide as different
// versions of the same file). A source matching several files against
// any other kind of destination fails with a *MultipleMatchesError --
// matching ods2's own destAcceptsMultiple restriction. On a volume, a
// destination name or type written as "*" is the input file's own, as in
// VMS's COPY: "COPY *.TXT [SAVE]*.OLD" copies each .TXT file to an .OLD
// file of the same name, and "COPY X.MAR *" keeps X.MAR's name and type.
// Partial wildcards in the output (A*, %) are refused.
//
// # Qualifier scope, per direction
//
// Matching ods2's own cmdCopy/cmdCopyFromHost doc comments almost exactly
// (see docs/planning/PHASE-23 - Files-11 console cmds.md's "COPY qualifier
// parity" design section):
//
//   - /BINARY, /QUIET, /VERBOSE, /TEST apply to every direction.
//   - /TIME, /IGNORE, /DIRS, /STREAM, /CRLF, /LF only have an effect when
//     the destination is a plain host path (copyToHost) -- a volume
//     destination has no host mtime to preserve, no "corrupt record,
//     fall back to raw bytes" recovery concept of its own (a volume
//     destination is always written from an in-memory rendering, not
//     re-parsed), no subdirectory-mirroring host path segments to create,
//     no notion of "the source's original Stream framing" worth
//     preserving verbatim, and no host-text-file line-ending convention
//     to choose between (its records are always Stream_LF on disk
//     regardless).
//   - /VFC is accepted everywhere for command-line compatibility but has
//     no effect anywhere: unlike ods2 (where VFC interpretation is
//     opt-in), this project's default text-mode copy always expands a
//     VFC file's carriage control the same way TYPE does -- there's no
//     "un-interpreted" text mode /VFC could opt out of. It isn't even
//     read by Go code here; see CopyOptions' own doc comment.

// CopyOptions collects COPY's own qualifiers (docs/planning/PHASE-23 - Files-11
// console cmds.md subtask 10), gathered into one value rather than a long,
// easy-to-transpose list of bool parameters -- matching ods2's own copyOptions
// in spirit, though this one also carries Quiet/Verbose/Test, which ods2's
// version doesn't (ods2's cmdCopy reads those three straight off its own
// Qualifiers value instead).
//
// Quiet and Verbose are deliberately never read anywhere in this file:
// they only affect which lines Console.Copy prints once Session.Copy
// returns (internal/dclcmd/copy.go), not what actually gets copied, so
// they're carried here purely so dispatch.go (internal/console/
// dispatch.go) only has to build one CopyOptions value from the parsed
// command line and thread it straight through Console.Copy into
// Session.Copy unchanged -- simpler than two separate options types with
// the same qualifiers split awkwardly between them. The grammar's own VFC
// qualifier isn't even represented here at all, for the same "accepted
// but never consulted" reason its own doc comment above explains --
// dispatch.go reads r.Present("VFC") only to note in its own comment why
// it's discarded, not to populate any field here.
type CopyOptions struct {
	// NoConcatenate is /NOCONCATENATE: several inputs to an output naming
	// one file make an output each (internal/dclcmd's COPY).
	NoConcatenate bool

	// Selection is the file selection qualifiers (/EXCLUDE, /BY_OWNER,
	// /SINCE, /BEFORE, and the date kind): which of the input's files are
	// copied. Nothing selected is the *NotFoundError of nothing found; a
	// host input not selected is a host file not found (hostSelected).
	Selection FileSelection

	// Binary requests a raw, byte-for-byte copy to or from the host (an
	// Undefined-format destination file on a volume, or the source's
	// exact on-disk bytes verbatim on a host destination) instead of the
	// default text reframing. A copy from one volume file to another is
	// always the file as it is (copyVolumeToVolume).
	Binary bool

	// Log is /LOG: VMS's message for each file copied, its name in full and
	// its size (a host file's short form). Without it COPY says nothing of
	// a file copied, as VMS's doesn't.
	Log bool

	// Records is /RECORD_FORMAT and its companions: what a host source's file
	// is to be on the volume (copyformat.go). Only from a host file to a volume.
	Records HostRecords

	// Protection is /PROTECTION's code, "S:RWED,W:R", laid over the
	// protection a volume output would otherwise get (MergedProtection;
	// VMS 7.1's COPY/PROTECTION=(W:R) made (RWED,RWED,RE,R) where the
	// process default was (RWED,RWED,RE,)); "" for none. A host output
	// has no protection to give.
	Protection string

	// Contiguous is /CONTIGUOUS: a volume output must be one run of blocks,
	// marked contiguous (FCH$V_CONTIG); with no run long enough the copy fails
	// at its open, as one on a full volume does. Only from a volume file to a
	// volume.
	Contiguous bool

	// Allocation is /ALLOCATION's number: the blocks that a volume output
	// is given when it is made, if the input has fewer; 0 for the input's
	// size alone. Only from a volume file to a volume.
	Allocation uint32

	// Quiet suppresses the per-file "%COPY-S-COPIED" (or
	// "...materialized as directory...") confirmation line /LOG or
	// Verbose would print. Never read by this file -- see this type's
	// own doc comment above.
	Quiet bool

	// Verbose additionally prints a "%COPY-I-COPYING" (or "...creating
	// directory...") line before each file/directory is actually
	// touched. Never read by this file -- see this type's own doc
	// comment above.
	Verbose bool

	// Test previews what Copy would do -- for each match, a single
	// "%COPY-I-TEST" line describing the copy or directory-creation that
	// would happen -- without actually reading, writing, or creating
	// anything at all.
	Test bool

	// Time preserves a copied file's VMS revision date as the resulting
	// host file's modification time (os.Chtimes) -- only meaningful for
	// a host destination (copyToHost); ignored everywhere else, matching
	// ods2's own cmdCopy doc comment ("no host mtime to preserve" for a
	// volume destination). A failure to preserve the time is not fatal
	// (matching ods2's own "%COPY-W-NOTIME" warning, which doesn't stop
	// the copy from being reported as successful) -- see CopyResult.
	// Warning.
	Time bool

	// Ignore recovers from a corrupt record encountered while rendering
	// a container source's content as text (records.go's writeRecords)
	// by restarting the destination host file from scratch as an exact,
	// unrendered byte copy instead of leaving a partially written text
	// file behind. Only meaningful for a host destination.
	Ignore bool

	// Dirs, for a host destination only, does two things at once,
	// matching ods2's own cmdCopy exactly: (1) a directory entry among
	// the matched files (e.g. a subdirectory named by a recursive source
	// spec) is materialized as an empty host directory instead of being
	// silently skipped; (2) an ordinary matched file found in a
	// subdirectory of the source has that same subdirectory path
	// mirrored under the destination directory, instead of every match
	// being flattened directly into it.
	Dirs bool

	// Stream, for a host destination only, copies a Stream-format source
	// file's exact on-disk bytes rather than re-splitting it into
	// records and reinserting a (possibly different) line ending --
	// "don't look for a line end character and don't insert anything in
	// output", matching ods2's own doc comment. Has no effect on a
	// non-Stream source format, or once /BINARY has already selected a
	// full raw copy.
	Stream bool

	// CRLF selects "\r\n" as the line ending records.go's writeRecords
	// inserts while rendering a container source as text onto a host
	// destination, in place of the default "\n" (LF). Only meaningful
	// for a host destination, and only when neither /BINARY nor /STREAM
	// (for a Stream-format source) is already copying raw bytes
	// verbatim. Mutually exclusive with /LF -- enforced by
	// internal/bootdata/files/evax.dcl's own "disallow crlf and lf"
	// grammar statement, not by this Go code, so CRLF and an eventual
	// "LF" field would never both need representing here; LF has no
	// field of its own since it's simply CRLF's absence (the default).
	CRLF bool
}

// CopyResultKind distinguishes the four different confirmation/preview
// message shapes Console.Copy needs to print for one CopyResult -- see
// its own constants' doc comments for each one's exact wording, and
// Console.Copy (internal/dclcmd/copy.go) for where they're actually
// rendered. Kept as a small enum rather than, say, a pre-rendered message
// string on CopyResult itself, so the "%COPY-..." status-line text stays
// owned by the console layer (matching how Console.Delete/Console.Purge
// build their own confirmation lines from a plain data list, rather than
// internal/rms handing back already-formatted VMS status text).
type CopyResultKind int

const (
	// CopyCopied reports an ordinary file actually copied --
	// Console.Copy prints "%COPY-I-COPYING, copying SOURCE to DEST"
	// first if Verbose, then "%COPY-S-COPIED, SOURCE copied to DEST"
	// under Log or Verbose, unless Quiet.
	CopyCopied CopyResultKind = iota

	// CopyTested reports what an ordinary file copy would have done,
	// under /TEST -- Console.Copy always prints "%COPY-I-TEST, would
	// copy SOURCE to DEST", regardless of Quiet/Verbose (matching ods2's
	// own cmdCopy, which checks /TEST before either of those).
	CopyTested

	// CopyDirCreated reports a matched directory entry materialized as
	// an empty host directory (/DIRS on a host destination) --
	// Console.Copy prints "%COPY-I-COPYING, creating directory DEST for
	// SOURCE" first if Verbose, then "%COPY-S-COPIED, SOURCE
	// materialized as directory DEST" under Log or Verbose, unless Quiet.
	CopyDirCreated

	// CopyDirTested mirrors CopyDirCreated under /TEST -- Console.Copy
	// always prints "%COPY-I-TEST, would create directory for SOURCE at
	// DEST".
	CopyDirTested

	// CopyExists reports a file not copied because its output's version
	// was there already: COPY says
	// OPENOUT over RMS$_FEX and NOTCOPIED, and goes on with the next, as
	// VMS 7.1's did (testdata/sel139's Y04).
	CopyExists
)

// CopyResult reports one file (or directory entry) Copy actually acted
// on, as ready-to-print display text, for the console layer's own
// confirmation messages (Console.Copy, internal/dclcmd/copy.go) -- the
// same "rms computes, console prints" split Session.Directory/Session.
// Type already established, just as a list (one entry per matched file)
// instead of a single value, matching Session.Delete's own []DeletedFile
// convention for the same reason: a wildcarded COPY can touch several
// files in one call.
//
// Source and Dest are each either a plain host path (used verbatim) or a
// VMS file specification of the shape "NAME.TYPE;version" (for a matched
// source file, which carries no device/directory of its own worth
// repeating) or "DEVICE:[DIRS]NAME.TYPE;version" (for a freshly created
// destination file, whose full location is worth showing, and with no
// ";version" suffix at all under /TEST, since no version has actually
// been assigned yet) -- whichever shape ods2's own cmdCopy confirmation
// messages use for the same case.
type CopyResult struct {
	Kind   CopyResultKind
	Source string
	Dest   string

	// SourceHost and DestHost say Source and Dest are host files, which
	// a message names in double quotes (ShownSource, ShownDest).
	SourceHost, DestHost bool

	// FullSource and FullDest are a volume-to-volume copy's files as COPY/LOG
	// names them, and Blocks how many blocks it copied.
	FullSource, FullDest string
	Blocks               uint32

	// Records, set for a copy to a record device (NL:), is how many
	// records it copied, which COPY/LOG counts in place of blocks:
	// "copied to NL: (12 records)", as VMS 7.1's did (testdata/mu151's
	// case V04).
	Records    int
	RecordCopy bool

	// HigherVersion is set for a copy made at a version below one of
	// its name already there: COPY says HIGHVER before COPIED, as VMS
	// 7.1's did (testdata/sel139's Y04, Y06).
	HigherVersion bool

	// Warning, non-empty only for a Kind == CopyCopied result with /TIME
	// set whose file's dates couldn't be set, says so, in words for the
	// user (no "%COPY-W-..." prefix: the caller adds that). A /TIME
	// failure never fails the whole copy; COPY shows the warning only
	// under /VERBOSE.
	Warning string
}

// ShownSource is the source as a message names it: a host file's path
// in double quotes (QuoteHost).
func (r CopyResult) ShownSource() string { return shownName(r.Source, r.SourceHost) }

// ShownDest is ShownSource for the destination.
func (r CopyResult) ShownDest() string { return shownName(r.Dest, r.DestHost) }

// shownName is name as a message names it, in double quotes for a host
// file.
func shownName(name string, host bool) string {
	if host {
		return QuoteHost(name)
	}

	return name
}

// MultipleMatchesError reports that a COPY source specification's name/
// type pattern matched more than one file when the destination doesn't
// accept more than one -- either a volume destination naming a specific
// file of its own (rather than just a directory), or a host destination
// that isn't an existing directory. Given its own type (rather than a
// plain fmt.Errorf string, for the same reason type.go's AmbiguousError
// has one: so the console layer can recognize it via errors.As and report
// a specific status rather than falling back to a generic one), kept
// separate from AmbiguousError because that type's own Error() text is
// hardcoded to say "TYPE does not support wildcards" -- wrong wording for
// a COPY-triggered failure, and (since subtask 10) not even accurate for
// COPY itself anymore: COPY does support copying several matched files at
// once, just only onto a directory destination.
type MultipleMatchesError struct {
	Spec  string
	Count int
}

func (e *MultipleMatchesError) Error() string {
	return fmt.Sprintf("rms: %s matches %d files; destination must be a directory to copy more than one file", e.Spec, e.Count)
}

// HostToHostError reports that both SOURCE and DESTINATION carried /HOST
// on the same COPY command line -- a combination with no container
// endpoint at all, and therefore not this command's job: an ordinary
// host-to-host file copy is what the operating system's own file-copy
// tools are for, matching ods2's own cmdCopyFromHost doc comment's
// reasoning for the same restriction. Given its own type so the console
// layer can report it as CLI_BADQUALIFIERCOMBO (the existing "two
// qualifiers can't both be set" status internal/dcl's own
// DISALLOW checking already uses) rather than falling back to a generic
// bad-file-specification error that would misdescribe what's actually
// wrong.
type HostToHostError struct{}

func (e *HostToHostError) Error() string {
	return "copy: /HOST on both SOURCE and DESTINATION has no container endpoint; COPY always needs at least one file on a mounted volume"
}

// explicit is what the options ask for of a volume output's profile.
func (o CopyOptions) explicit() ExplicitProfile {
	if o.Protection == "" {
		return ExplicitProfile{}
	}

	return ExplicitProfile{Protection: MergedProtection(o.Protection)}
}

// Copy copies one or more files from source to destination, in whichever
// of the four directions sourceHost/destHost select:
//
//   - Neither set: source and destination are both VMS file
//     specifications on mounted volumes (copyVolumeToVolume). source may
//     be wildcarded if destination names no file of its own (just a
//     device/directory).
//   - sourceHost only: source is a plain host path (never wildcarded),
//     destination is VMS syntax naming a location on a mounted volume
//     (copyFromHost).
//   - destHost only: source is VMS syntax on a mounted volume, possibly
//     wildcarded if destination is an existing host directory,
//     destination is a plain host path (copyToHost).
//   - Both set: rejected with a *HostToHostError -- see its own doc
//     comment for why.
//
// opts carries every qualifier from docs/planning/PHASE-23 - Files-11 console
// cmds.md subtask 10 -- see CopyOptions' own doc comment for exactly which ones
// apply to which direction.
func (s *Session) Copy(sourceText string, sourceHost bool, destText string, destHost bool, opts CopyOptions) ([]CopyResult, error) {
	if sourceHost && destHost {
		return nil, fmt.Errorf("copy: %w", &HostToHostError{})
	}

	if opts.Records.Given() && !sourceHost {
		return nil, fmt.Errorf("copy: %w", &HostRecordsError{Reason: "it is for a copy from a host file"})
	}

	switch {
	case sourceHost:
		return s.copyFromHost(sourceText, destText, opts)
	case destHost:
		return s.copyToHost(sourceText, destText, opts)
	default:
		return s.copyVolumeToVolume(sourceText, destText, opts)
	}
}

// nullSource is how COPY names the null device as its input.
const nullSource = "_NLA0:"

// CopyFromNull is COPY NL: dest: the null device's input is at its end
// at once, so the copy is a new, empty file, dest (LocateOutput's), on a
// volume or the host. The file is a text file, variable-length records
// with carriage-return carriage control, as CREATE makes one: NL: has no
// record attributes of its own to copy (govax's choice; unconfirmed).
// COPY's /PROTECTION and /OWNER apply, and /TEST only reports.
func (s *Session) CopyFromNull(dest FileLocation, opts CopyOptions) ([]CopyResult, error) {
	if opts.Test {
		return []CopyResult{{Kind: CopyTested, Source: nullSource, Dest: dest.Name, DestHost: dest.Host}}, nil
	}

	if !opts.Selection.Confirm.Confirm("COPY " + nullSource + " to " + dest.Name) {
		return nil, nil
	}

	created, err := s.CreateRecordFileAs(dest, TextRecords, nil, opts.explicit())
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	r := CopyResult{Kind: CopyCopied, Source: nullSource, Dest: created.Name, DestHost: created.Host}
	if !created.Host {
		r.FullSource, r.FullDest = nullSource, created.Name
	}

	return opts.Selection.Confirm.reportCopy(r), nil
}

// inputSource is how COPY/LOG names the process's input as its source
// (govax's choice, unconfirmed: VMS's COPY names the file or the terminal
// that SYS$INPUT leads to).
const inputSource = "SYS$INPUT:"

// CopyFromInput is COPY SYS$INPUT dest: records, the lines that the
// command read from the process's input up to its end, become a new
// file, dest (LocateOutput's), on a volume, on the host, or on a printer.
// The file is a text file, variable-length records with carriage-return
// carriage control, as CREATE makes one from the same lines. COPY's
// /PROTECTION and /OWNER apply, and /TEST only reports. COPY/LOG counts
// the records, as it does for any copy from a record device.
func (s *Session) CopyFromInput(dest FileLocation, records [][]byte, opts CopyOptions) ([]CopyResult, error) {
	return s.CopyFromStream(inputSource, dest, records, opts)
}

// CopyFromStream is CopyFromInput for an input that COPY names
// inputSource in its messages: SYS$INPUT, or the terminal by its own
// name ("_GOVAX$OPA0:").
func (s *Session) CopyFromStream(inputSource string, dest FileLocation, records [][]byte, opts CopyOptions) ([]CopyResult, error) {
	if opts.Test {
		return []CopyResult{{Kind: CopyTested, Source: inputSource, Dest: dest.Name, DestHost: dest.Host}}, nil
	}

	if !opts.Selection.Confirm.Confirm("COPY " + inputSource + " to " + dest.Name) {
		return nil, nil
	}

	created, err := s.CreateRecordFileAs(dest, TextRecords, records, opts.explicit())
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	r := CopyResult{
		Kind: CopyCopied, Source: inputSource, Dest: created.Name, DestHost: created.Host,
		Records: len(records), RecordCopy: true,
	}
	if !created.Host {
		r.FullSource, r.FullDest = inputSource, created.Name
	}

	return opts.Selection.Confirm.reportCopy(r), nil
}

// CopyToNull is COPY input NL:: each file sourceText names (on a
// volume, with wildcards as COPY's input may have, or a host file when
// sourceHost) is read and thrown away, as the null device discards what
// is written to it. A file the process may not read is OPENIN over
// RMS$_PRV, as any COPY's input is, so the copy is a test of who may read
// what. Directories are passed over.
//
// A volume file is copied record by record, as to any record device:
// COPY/LOG names the output as destText gave it ("NL:"), and counts the
// records (VMS 7.1, testdata/mu151's case V04; the name for another
// spelling of the device, NLA0: or a logical name, is unconfirmed).
func (s *Session) CopyToNull(sourceText string, sourceHost bool, destText string, opts CopyOptions) ([]CopyResult, error) {
	if sourceHost {
		if err := s.hostSelected(sourceText, opts.Selection); err != nil {
			return nil, fmt.Errorf("copy: %w", err)
		}

		if _, err := s.readHostFile(sourceText, ShareReaders); err != nil {
			return nil, fmt.Errorf("copy: %w", err)
		}

		if opts.Test {
			return []CopyResult{{Kind: CopyTested, Source: sourceText, Dest: nullSource, SourceHost: true}}, nil
		}

		return opts.Selection.Confirm.reportCopy(CopyResult{Kind: CopyCopied, Source: sourceText, Dest: nullSource, SourceHost: true}), nil
	}

	srcFound, err := expandSpec(s.Logicals, sourceText, s.Default)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	srcVol, srcSpec, err := s.mounted(srcFound[0])
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	matches, err := s.globChecked(srcVol, srcSpec)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	found := len(matches)

	matches = selectMatches(srcVol, matches, opts.Selection)
	if found > 0 && len(matches) == 0 {
		return nil, fmt.Errorf("copy: %w", &NotFoundError{Spec: sourceText, LeftOut: true})
	}

	if err := requireMatchable(matches, true, sourceText); err != nil {
		return nil, err
	}

	results := make([]CopyResult, 0, len(matches))

	for _, m := range matches {
		if strings.EqualFold(m.Type, "DIR") {
			continue
		}

		shown := srcFound[0].shownFile(m)

		if !opts.Selection.Confirm.Confirm("COPY " + shown + " to " + nullSource) {
			continue
		}

		if opts.Test {
			r := CopyResult{Kind: CopyTested, Source: matchDisplay(m), Dest: nullSource}
			results = append(results, r)
			opts.Selection.Confirm.acted(r)

			continue
		}

		if _, err := s.openChecked(srcVol, m, security.Read, shown); err != nil {
			if denied, ok := IsDenied(err); ok && denied != nil {
				return results, &InputOpenError{Spec: denied.MessageName(), Status: rmsPrivilegeViolation}
			}

			return results, fmt.Errorf("copy: %w", err)
		}

		src, records, err := s.readCopyInput(srcSpec.Device, m, shown)
		if err != nil {
			return results, err
		}

		r := CopyResult{
			Kind: CopyCopied, Source: matchDisplay(m), Dest: nullSource,
			FullSource: shown, FullDest: strings.ToUpper(destText), Blocks: lastUsedBlock(src),
			Records: len(records), RecordCopy: true,
		}
		results = append(results, r)
		opts.Selection.Confirm.acted(r)
	}

	return results, nil
}

// requireMatchable enforces COPY's own "several matches only allowed onto
// a directory destination" rule, shared by copyVolumeToVolume and
// copyToHost (copyFromHost's source is never wildcarded in the first
// place, so it never needs this check).
func requireMatchable(matches []filespec.Match, destAcceptsMultiple bool, specText string) error {
	if len(matches) == 0 {
		return fmt.Errorf("copy: %w", &NotFoundError{Spec: specText})
	}

	if len(matches) > 1 && !destAcceptsMultiple {
		return fmt.Errorf("copy: %w", &MultipleMatchesError{Spec: specText, Count: len(matches)})
	}

	return nil
}

// copyVolumeToVolume implements the plain "COPY FOO.TXT BAR.TXT" case:
// both source and destination are VMS file specifications resolved
// against the session's current Default, exactly like any other command
// in this phase (see resolveVolume) -- possibly the same mounted volume,
// possibly two different ones. destText may name no file of its own (just
// a device/directory), in which case source may match several files, each
// copied in under its own name/type; a directory entry among the matches
// is always skipped (there's no "create an empty directory" operation a
// plain file copy could perform on a volume destination), regardless of
// /DIRS -- matching ods2's own cmdCopy exactly.
//
// Each file is copied as it is, whatever its type and with or without
// /BINARY: its record attributes and its bytes (createBinaryFile), as
// VMS's COPY keeps the input file's organization and record format. A
// text reframing to Stream_LF made a copied image (fixed-length 512-byte
// records) a different file, which no longer ran (docs/planning/PHASE-66 - mapped
// image activation.md, subtask 7).
func (s *Session) copyVolumeToVolume(sourceText, destText string, opts CopyOptions) ([]CopyResult, error) {
	inputVersionGiven := versionGiven(sourceText)

	srcFound, err := expandSpec(s.Logicals, sourceText, s.Default)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	srcVol, srcSpec, err := s.mounted(srcFound[0])
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	matches, err := s.globChecked(srcVol, srcSpec)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	found := len(matches)

	matches = selectMatches(srcVol, matches, opts.Selection)
	if found > 0 && len(matches) == 0 {
		return nil, fmt.Errorf("copy: %w", &NotFoundError{Spec: sourceText, LeftOut: true})
	}

	destFound, err := expandSpec(s.Logicals, destText, s.Default)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	destVol, destSpec, err := s.mounted(destFound[0])
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	if err := checkDestWildcards(destSpec, destText); err != nil {
		return nil, err
	}

	if err := requireMatchable(matches, destTakesInputNames(destSpec), sourceText); err != nil {
		return nil, err
	}

	var (
		destDir *volume.Directory
		destBm  *volume.Bitmap
		destIb  *volume.IndexBitmap
	)

	if !opts.Test {
		destDir, destBm, destIb, err = resolveVolumeDest(s.Identity(), destVol, destSpec)
		if err != nil {
			return nil, fmt.Errorf("copy: %w", err)
		}
	}

	results := make([]CopyResult, 0, len(matches))

	// The output's profile is its own, never the input's (profile.go;
	// VMS 7.1, A.4's answer 9).
	who := s.creator(opts.explicit())

	// Each input is held from its open until the next is opened, or the
	// copy ends (inputHold).
	var held *ACPFile

	defer func() { releaseRead(held) }()

	for i, m := range matches {
		if strings.EqualFold(m.Type, "DIR") {
			continue
		}

		releaseRead(held)
		held = nil

		// Between two files the machine may be given up (yield.go), after
		// which the output directory is opened again.
		if i > 0 && s.yieldPoint() && destDir != nil {
			if err := reopenDirectory(destVol, &destDir); err != nil {
				return results, fmt.Errorf("copy: %w", err)
			}
		}

		name, typ := destNameType(destSpec, ExplicitNullType(destText), m.Name, m.Type)
		sourceDisplay := matchDisplay(m)

		// /CONFIRM names both files, the output's version the one it will
		// get, as VMS 7.1's COPY asked (testdata/sel139's K08).
		asked := filespec.Spec{Device: destSpec.Device, Dirs: destSpec.Dirs, Name: name, Type: typ, Version: destSpec.Version}
		if opts.Selection.Confirm != nil {
			asked.Version = strconv.Itoa(int(copyVersion(destSpec, destDir, name, typ, m.Version)))
		}

		if !opts.Selection.Confirm.Confirm("COPY " + srcFound[0].shownFile(m) + " to " + destFound[0].name.resultFor(asked)) {
			continue
		}

		if opts.Test {
			dest := filespec.Spec{Device: destSpec.Device, Dirs: destSpec.Dirs, Name: name, Type: typ}
			if v, err := destVersion(destSpec, m.Version); err == nil && v != 0 {
				dest.Version = fmt.Sprint(v)
			}

			r := CopyResult{Kind: CopyTested, Source: sourceDisplay, Dest: dest.String()}
			results = append(results, r)
			opts.Selection.Confirm.acted(r)

			continue
		}

		// The input must give R: VMS 7.1's COPY said OPENIN over RMS$_PRV.
		if _, err := s.openChecked(srcVol, m, security.Read, srcFound[0].shownFile(m)); err != nil {
			if denied, ok := IsDenied(err); ok && denied != nil {
				return results, &InputOpenError{Spec: denied.MessageName(), Status: rmsPrivilegeViolation}
			}

			return results, fmt.Errorf("copy: %w", err)
		}

		if held, err = s.inputHold(srcSpec.Device, m, srcFound[0].shownFile(m)); err != nil {
			return results, err
		}

		src := held.file

		// VMS's COPY opens its input through RMS, which refuses an indexed file whose
		// prolog it can't read (testdata/vms88's E85: RMS$_PLV).
		if isIndexed(src) {
			if _, err := openIndexed(src, false); err != nil {
				return results, &InputOpenError{
					Spec:   filespec.Spec{Device: srcSpec.Device, Dirs: m.Dirs, Name: m.Name, Type: m.Type, Version: fmt.Sprint(m.Version)}.String(),
					Status: prologStatus(err),
				}
			}
		}

		version, err := destVersion(destSpec, m.Version)
		if err != nil {
			return results, fmt.Errorf("copy: %w", err)
		}

		dest := filespec.Spec{Device: destSpec.Device, Dirs: destSpec.Dirs, Name: name, Type: typ}

		// With no version given, the input's, unless that version is
		// there already, then one past the highest (the DCL Dictionary;
		// testdata/vms88's E103.IDX;2; testdata/sel139's Y06, V.TXT;3
		// made below V.TXT;4).
		highest := uint16(0)
		if e, err := destDir.Lookup(name+"."+typ, 0); err == nil {
			highest = e.Version
		}

		// The DCL Dictionary's rule (COPY, "Version Numbers"): with no
		// output version, an input whose version was given (";*", ";1")
		// gives its own, an equal one there not superseded, as VMS 7.1's
		// did (testdata/sel139's Y04, Y06); an input given without one,
		// its own or one past the highest.
		chosen := version == 0
		if chosen {
			if inputVersionGiven {
				version = m.Version
			} else {
				version = inputVersion(destDir, name, typ, m.Version, highest)
			}
		}

		wanted := version

		y := s.blocks()
		version, err = createBinaryFile(who, destVol, destDir, destBm, destIb, name, typ, version, src, opts.Contiguous, opts.Allocation, y)

		// The copy gave the machine up (yield.go): the directory is opened
		// again for the next file.
		if y.gaveUp() {
			if rerr := reopenDirectory(destVol, &destDir); rerr != nil && err == nil {
				err = rerr
			}
		}

		var exists *OutputExistsError
		if err != nil && errors.As(err, &exists) {
			full := filespec.Spec{Device: destSpec.Device, Dirs: destSpec.Dirs, Name: name, Type: typ, Version: fmt.Sprint(wanted)}
			results = append(results, CopyResult{
				Kind: CopyExists, FullSource: srcFound[0].shownFile(m), FullDest: destFound[0].name.resultFor(full),
			})

			continue
		}

		if err != nil {
			asked := dest
			if destSpec.Version != "" && destSpec.Version != "*" {
				asked.Version = destSpec.Version
			}

			err = outputDenied(err, asked, srcFound[0].shownFile(m))

			// An output the volume had no room for at its open is named as
			// asked for, with no version, as VMS's COPY names it.
			var full *DeviceFullError
			if errors.As(err, &full) && full.Open {
				full.Spec, full.Source = asked.String()+";", srcFound[0].shownFile(m)
				if asked.Version != "" {
					full.Spec = asked.String()
				}
			}

			// A header the volume couldn't make is named the same way
			// (testdata/err113, round 2's HDRFULL).
			var created *CreateError
			if errors.As(err, &created) {
				created.Spec, created.Source = asked.String()+";", srcFound[0].shownFile(m)
				if asked.Version != "" {
					created.Spec = asked.String()
				}
			}

			return results, fmt.Errorf("copy: %w", fullOutputName(err, dest, destDir))
		}

		dest.Version = fmt.Sprint(version)

		r := CopyResult{
			Kind: CopyCopied, Source: sourceDisplay, Dest: dest.String(),
			FullSource:    srcFound[0].shownFile(m),
			FullDest:      destFound[0].name.resultFor(dest),
			Blocks:        lastUsedBlock(src),
			HigherVersion: version < highest && (destSpec.Version != "*" && !chosen || chosen && inputVersionGiven),
		}
		results = append(results, r)
		opts.Selection.Confirm.acted(r)
	}

	return results, nil
}

// copyFromHost implements COPY's /HOST-on-SOURCE case ("COPY foo.txt/HOST
// BAR.TXT"): hostPath names a single plain host file (never wildcarded --
// see this file's own top-of-file "Multi-file" doc comment for why), copied
// onto destText, a VMS file specification naming a location on a mounted
// (and writable) volume.
func (s *Session) copyFromHost(hostPath, destText string, opts CopyOptions) ([]CopyResult, error) {
	if err := s.hostSelected(hostPath, opts.Selection); err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	data, err := s.readHostFile(hostPath, ShareReaders)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	destVol, destSpec, err := s.resolveVolume(destText)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	if err := checkDestWildcards(destSpec, destText); err != nil {
		return nil, err
	}

	var layout hostLayout

	if opts.Records.Given() {
		if layout, err = opts.Records.layout(data, opts.Binary); err != nil {
			return nil, fmt.Errorf("copy: %s: %w", hostPath, &HostRecordsError{Reason: err.Error()})
		}
	}

	hostName, hostType := hostBaseNameType(hostPath)
	name, typ := destNameType(destSpec, ExplicitNullType(destText), hostName, hostType)

	if !opts.Selection.Confirm.Confirm("COPY " + hostPath + " to " + filespec.Spec{Device: destSpec.Device, Dirs: destSpec.Dirs, Name: name, Type: typ, Version: destSpec.Version}.String()) {
		return nil, nil
	}

	if opts.Test {
		dest := filespec.Spec{Device: destSpec.Device, Dirs: destSpec.Dirs, Name: name, Type: typ}
		if v, err := destVersion(destSpec, 0); err == nil && v != 0 {
			dest.Version = fmt.Sprint(v)
		}

		return opts.Selection.Confirm.reportCopy(CopyResult{Kind: CopyTested, Source: hostPath, Dest: dest.String(), SourceHost: true}), nil
	}

	destDir, destBm, destIb, err := resolveVolumeDest(s.Identity(), destVol, destSpec)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	// A host file has no version, so ";*" keeps none: the next is made.
	version, err := destVersion(destSpec, 0)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	who := s.creator(opts.explicit())

	switch kind, ok := hostRecordTypes[hostType]; {
	case opts.Records.Given():
		version, err = createLaidOutFile(who, destVol, destDir, destBm, destIb, name, typ, version, layout, data)
	case ok:
		version, err = createRecordFileFromHost(who, destVol, destDir, destBm, destIb, name, typ, version, hostPath, data, kind)
	case opts.Binary:
		version, err = createBinaryFileFromHost(who, destVol, destDir, destBm, destIb, name, typ, version, bytes.NewReader(data), int64(len(data)))
	default:
		version, err = createTextFile(who, destVol, destDir, destBm, destIb, name, typ, version, func(w *odsrms.Writer) error {
			return copyHostLinesAsRecords(w, bytes.NewReader(data))
		})
	}

	dest := filespec.Spec{Device: destSpec.Device, Dirs: destSpec.Dirs, Name: name, Type: typ}
	if err != nil {
		return nil, fmt.Errorf("copy: %w", fullOutputName(err, dest, destDir))
	}

	dest.Version = fmt.Sprint(version)

	return opts.Selection.Confirm.reportCopy(CopyResult{Kind: CopyCopied, Source: hostPath, Dest: dest.String(), SourceHost: true}), nil
}

// reportCopy is the one result of a copy from a host file, passed to
// Acted.
func (c *Confirmer) reportCopy(r CopyResult) []CopyResult {
	c.acted(r)

	return []CopyResult{r}
}

// copyToHost implements COPY's /HOST-on-DESTINATION case ("COPY FOO.TXT
// bar.txt/HOST"): sourceText is a VMS file specification naming one or
// more files on a mounted volume, copied onto destPath, a plain host
// path. destPath may only receive several matched files if it already
// names an existing host directory; every qualifier
// docs/planning/PHASE-23 - Files-11 console cmds.md subtask 10 added other than
// /BINARY/QUIET/VERBOSE/TEST only has an effect in this direction -- see
// CopyOptions' own doc comment.
func (s *Session) copyToHost(sourceText, destPath string, opts CopyOptions) ([]CopyResult, error) {
	vol, spec, err := s.resolveVolume(sourceText)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	matches, err := s.globChecked(vol, spec)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	found := len(matches)

	matches = selectMatches(vol, matches, opts.Selection)
	if found > 0 && len(matches) == 0 {
		return nil, fmt.Errorf("copy: %w", &NotFoundError{Spec: sourceText, LeftOut: true})
	}

	destIsDir := destIsDirectory(destPath)

	if err := requireMatchable(matches, destIsDir, sourceText); err != nil {
		return nil, err
	}

	// A host name has no version, so of the versions of a file copied
	// into a host directory only the highest is copied: the others would
	// take the same name (docs/planning/PHASE-157 - normalized
	// messages.md, S.7; govax's choice).
	if destIsDir {
		matches = highestVersions(matches)
	}

	lineEnding := lfLineEnding
	if opts.CRLF {
		lineEnding = crlfLineEnding
	}

	results := make([]CopyResult, 0, len(matches))

	for _, m := range matches {
		sourceDisplay := matchDisplay(m)

		if strings.EqualFold(m.Type, "DIR") {
			if opts.Dirs && !opts.Selection.Confirm.Confirm("COPY "+fullSpecOf(spec, m)+" to "+hostDirPath(destPath, m)) {
				continue
			}

			result, err := s.copyDirEntryToHost(destPath, m, sourceDisplay, opts)
			if err != nil {
				return results, err
			}

			if result != nil {
				results = append(results, *result)
				opts.Selection.Confirm.acted(*result)
			}

			continue
		}

		outPath := resolveHostDestPath(destPath, m, opts.Dirs, destIsDir)

		if !opts.Selection.Confirm.Confirm("COPY " + fullSpecOf(spec, m) + " to " + outPath) {
			continue
		}

		if opts.Test {
			r := CopyResult{Kind: CopyTested, Source: sourceDisplay, Dest: outPath, DestHost: true}
			results = append(results, r)
			opts.Selection.Confirm.acted(r)

			continue
		}

		// The input must give R, as for a copy to a volume.
		if _, err := s.openChecked(vol, m, security.Read, spec.String()); err != nil {
			if denied, ok := IsDenied(err); ok && denied != nil {
				denied.Name = fullSpecOf(spec, m)

				return results, &InputOpenError{Spec: denied.MessageName(), Status: rmsPrivilegeViolation}
			}

			return results, fmt.Errorf("copy: %w", err)
		}

		held, err := s.inputHold(spec.Device, m, fullSpecOf(spec, m))
		if err != nil {
			return results, err
		}

		result, err := s.copyOneFileToHost(held.file, m.Type, outPath, sourceDisplay, opts, lineEnding)

		releaseRead(held)

		if err != nil {
			return results, fmt.Errorf("copy: %w", err)
		}

		results = append(results, result)
		opts.Selection.Confirm.acted(result)
	}

	return results, nil
}

// copyDirEntryToHost handles one matched directory entry (e.g. a
// subdirectory named by a recursive source spec) for copyToHost: without
// /DIRS it's silently skipped (nil, nil -- matching ods2's own default),
// with /DIRS it's materialized as an empty host directory (or, under
// /TEST, only described as if it would be).
func (s *Session) copyDirEntryToHost(destPath string, m filespec.Match, sourceDisplay string, opts CopyOptions) (*CopyResult, error) {
	if !opts.Dirs {
		return nil, nil
	}

	dirPath := hostDirPath(destPath, m)

	if opts.Test {
		return &CopyResult{Kind: CopyDirTested, Source: sourceDisplay, Dest: dirPath, DestHost: true}, nil
	}

	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		return nil, fmt.Errorf("copy: creating directory for %s: %w", sourceDisplay, err)
	}

	return &CopyResult{Kind: CopyDirCreated, Source: sourceDisplay, Dest: dirPath, DestHost: true}, nil
}

// copyOneFileToHost copies src's content onto outPath (creating any
// missing parent directories along the way, relevant when /DIRS produced
// a nested outPath) according to opts, and applies /TIME afterward as a
// non-fatal warning on failure -- see CopyOptions.Time's own doc comment
// for why a /TIME failure doesn't fail the whole copy. The content is
// made first and written whole through the host file layer
// (writeHostFile), so the new file replaces any old one at once, and a
// failure leaves the old one.
func (s *Session) copyOneFileToHost(src *volume.File, typ, outPath, sourceDisplay string, opts CopyOptions, lineEnding []byte) (CopyResult, error) {
	// /DIRS makes the directories its source's tree has; without it, a
	// directory that isn't there is RMS$_DNF, as VMS's COPY to a
	// missing directory is (docs/planning/PHASE-157 - normalized
	// messages.md, question 3).
	if opts.Dirs {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return CopyResult{}, err
		}
	} else if _, err := s.hostContext().Stat(filepath.Dir(outPath)); err != nil && hfs.Status(err) == hfs.StatusFNF {
		return CopyResult{}, &hfs.Error{Op: "create", Path: outPath, Status: hfs.StatusDNF}
	}

	var out bytes.Buffer

	if err := copyToHostFile(&out, src, typ, opts, lineEnding); err != nil {
		return CopyResult{}, err
	}

	if err := s.writeHostFile(outPath, out.Bytes()); err != nil {
		return CopyResult{}, err
	}

	var warning string

	if opts.Time {
		if timeErr := preserveFileTime(outPath, src); timeErr != nil {
			warning = "the date of " + QuoteHost(outPath) + " was not preserved"
		}
	}

	return CopyResult{Kind: CopyCopied, Source: sourceDisplay, Dest: outPath, DestHost: true, Warning: warning}, nil
}

// copyToHostFile writes src's content to out, choosing among /BINARY (an
// exact raw-byte copy), /STREAM on a Stream-format source (also an exact
// raw-byte copy -- see CopyOptions.Stream's own doc comment for why), and
// the default text reframing (records.go's writeRecords). /IGNORE
// recovers from a corrupt record hit while text-reframing by restarting
// out from scratch as a raw-byte copy instead, matching ods2's own
// cmdCopy/copyOneFile.
func copyToHostFile(out *bytes.Buffer, src *volume.File, typ string, opts CopyOptions, lineEnding []byte) error {
	if kind, ok := hostRecordTypes[strings.ToUpper(typ)]; ok && !opts.Binary && src.Header.RecordAttributes.Format == ondisk.RecordFormatVariable {
		records, err := readVolumeRecords(src, kind, nil)
		if err != nil {
			return err
		}

		return obj.WriteRecords(out, records)
	}

	if opts.Binary || isHostRecordType(typ) {
		return copyRawTo(out, src)
	}

	if opts.Stream && isStreamFormat(src.Header.RecordAttributes.Format) {
		return copyRawTo(out, src)
	}

	err := writeRecords(out, src, lineEnding)
	if err != nil && opts.Ignore && errors.Is(err, odsrms.ErrCorruptRecord) {
		out.Reset()

		return copyRawTo(out, src)
	}

	return err
}

// isStreamFormat reports whether format is one of the three Stream record
// formats (as opposed to Fixed, Variable, VFC, or Undefined) -- /STREAM's
// own "does this source file even have exact bytes worth preserving
// as-is" check. Functionally matches ods2's own same-named function.
func isStreamFormat(format ondisk.RecordFormat) bool {
	switch format {
	case ondisk.RecordFormatStreamCRLF, ondisk.RecordFormatStreamLF, ondisk.RecordFormatStreamCR:
		return true
	default:
		return false
	}
}

// copyRawTo copies f's exact valid on-disk bytes (see odsrms.
// FileByteLength) to out with no record interpretation at all, block by
// block -- the shared implementation behind both /BINARY and /STREAM (on
// a Stream-format source) for a host destination, and behind reading a
// raw-copied object module (recordfile.go). Functionally matches ods2's
// own copyBinary.
func copyRawTo(out io.Writer, f *volume.File) error {
	remaining := rawByteLength(f)

	buf := make([]byte, ondisk.BlockSize)
	for vbn := uint32(1); remaining > 0; vbn++ {
		if err := f.ReadBlock(vbn, buf); err != nil {
			return err
		}

		n := int64(len(buf))
		if n > remaining {
			n = remaining
		}

		if _, err := out.Write(buf[:n]); err != nil {
			return err
		}

		remaining -= n
	}

	return nil
}

// preserveFileTime sets outPath's modification (and access) time to f's
// own VMS revision date, for /TIME. Functionally matches ods2's own
// same-named function.
func preserveFileTime(outPath string, f *volume.File) error {
	ident, err := f.Header.Ident()
	if err != nil {
		return err
	}

	t := ident.RevisionDate.Time()

	return os.Chtimes(outPath, t, t)
}

// destIsDirectory reports whether dest already names an existing host
// directory. Functionally matches ods2's own same-named function.
func destIsDirectory(dest string) bool {
	info, err := os.Stat(dest)

	return err == nil && info.IsDir()
}

// resolveHostDestPath builds the host output path for one matched
// (non-directory-entry) file m:
//
//   - If destIsDir, the file is written under dest as its own
//     "NAME.TYPE" (a host name has no version) -- under a mirrored copy
//     of its source subdirectory path (m.Dirs) too, if preserveDirs
//     (/DIRS) is set and the match came from a subdirectory.
//   - Otherwise dest is used exactly as given, as a literal output path
//     (only reached when exactly one file is being copied --
//     requireMatchable guarantees that before this is ever called for a
//     non-directory destination).
//
// Unlike ods2's own resolveDestination, there is no "dest's base name
// contains '*'" wildcard-substitution case -- this project doesn't
// implement that (see this file's own top-of-file "Multi-file" doc
// comment).
func resolveHostDestPath(dest string, m filespec.Match, preserveDirs, destIsDir bool) string {
	if !destIsDir {
		return dest
	}

	// A host name has no version: NAME.TYPE.
	filename := m.Name + "." + m.Type

	if preserveDirs && len(m.Dirs) > 0 {
		parts := make([]string, 0, len(m.Dirs)+2)
		parts = append(parts, dest)
		parts = append(parts, m.Dirs...)
		parts = append(parts, filename)

		return filepath.Join(parts...)
	}

	return filepath.Join(dest, filename)
}

// hostDirPath builds the host directory path representing matched
// directory entry m under dest: dest, followed by m's own directory path
// (m.Dirs), followed by the directory's own name (m.Name) -- i.e. the
// full path TO and INCLUDING this directory itself. Functionally matches
// ods2's own same-named function.
func hostDirPath(dest string, m filespec.Match) string {
	parts := make([]string, 0, len(m.Dirs)+2)
	parts = append(parts, dest)
	parts = append(parts, m.Dirs...)
	parts = append(parts, m.Name)

	return filepath.Join(parts...)
}

// matchDisplay renders a matched source file as plain "NAME.TYPE;version"
// text (no device/directory -- the same convention Console.Delete's own
// confirmation line already uses), for CopyResult.Source and, in
// resolveHostDestPath, as the literal filename written under a host
// destination directory.
func matchDisplay(m filespec.Match) string {
	return fmt.Sprintf("%s.%s;%d", m.Name, m.Type, m.Version)
}

// destNameType resolves the actual name/type to create for a volume
// destination: destSpec's own Name/Type, if its text supplied one, or
// fallbackName/fallbackType (a matched source file's own name/type, or a
// /HOST source's host-derived name/type) if destText named no file of
// its own at all -- e.g. "COPY FOO.TXT DUA0:[SUBDIR]" naming only a
// directory. A name or type written as "*" is the input file's too, as
// in VMS's COPY: "COPY FOO.TXT *.OLD" makes FOO.OLD, and "COPY FOO.TXT *"
// makes FOO.TXT. (checkDestWildcards refuses any other wildcard first.)
// A type given as nothing, "NOTYPE." or ".;1", stays the null type, where a type
// left out takes the input's: VMS's COPY made COPYNOTYPE.;1 of ODD.FDL
// (testdata/vms88's round 2). nullType says the text gave it so.
func destNameType(destSpec filespec.Spec, nullType bool, fallbackName, fallbackType string) (name, typ string) {
	name, typ = destSpec.Name, destSpec.Type
	if name == "" || name == "*" {
		name = fallbackName
	}

	if (typ == "" && !nullType) || typ == "*" {
		typ = fallbackType
	}

	return name, typ
}

// destTakesInputNames reports whether a volume destination gives each
// input file its own name, so that a wildcarded source matching several
// files can be copied onto it: a destination naming only a device and
// directory, or one whose name is "*" ("*", "*.*", "[SAVE]*.OLD"). Its
// type may be anything: files with different names don't collide,
// whatever type they're given.
func destTakesInputNames(destSpec filespec.Spec) bool {
	return destSpec.Name == "" || destSpec.Name == "*"
}

// checkDestWildcards refuses an output name or type holding a wildcard
// other than a whole "*" field (A*, %, *X*): such a name can't be made
// from the input's, and isn't a file name ODS-2 allows.
func checkDestWildcards(destSpec filespec.Spec, destText string) error {
	for _, field := range []string{destSpec.Name, destSpec.Type} {
		if field != "*" && strings.ContainsAny(field, "*%") {
			return fmt.Errorf("copy: output %q: a wildcard in the output must be a whole name or type", destText)
		}
	}

	return nil
}

// resolveVolumeDest resolves destSpec's target Directory on destVol and
// its device's bitmap caches -- the one-time setup a volume destination
// needs before any file is written into it, shared by every direction
// above that creates a file on a volume. Functionally matches ods2's own
// same-named helper (copy.go), reproduced here since that package's own
// internal/ visibility rules out importing it directly.
//
// The directories above it must let creds look their way down
// (pathAllowed); whether the file may be made there is createVersion's.
func resolveVolumeDest(creds security.Credentials, destVol *volume.Volume, destSpec filespec.Spec) (*volume.Directory, *volume.Bitmap, *volume.IndexBitmap, error) {
	if err := pathAllowed(creds, destVol, destSpec.Dirs); err != nil {
		return nil, nil, nil, err
	}

	destDir, err := filespec.ResolveDirectory(destVol, destSpec.Dirs)
	if err != nil {
		return nil, nil, nil, err
	}

	destBm, err := destDir.Device.Bitmap()
	if err != nil {
		return nil, nil, nil, err
	}

	destIb, err := destDir.Device.IndexBitmap()
	if err != nil {
		return nil, nil, nil, err
	}

	return destDir, destBm, destIb, nil
}

// createTextFile creates a brand-new Stream_LF file name.typ in destDir
// (using destBm/destIb, destDir's device's bitmap caches) at version, or
// at the next version number when version is 0 (see createVersion), calls
// fill to write its content through the freshly opened
// odsrms.Writer, and returns the version actually used (by looking the
// new directory entry back up, the same way ods2's own
// copyOneFileToVolume/copyHostFileToVolume do, rather than threading it
// back out of CreateFile itself).
//
// Stream_LF is the default (non-/BINARY) destination format on a volume,
// matching ods2's own cmdCopy default; createBinaryFile/
// createBinaryFileFromHost below are its /BINARY counterparts.
func createTextFile(who creator, destVol *volume.Volume, destDir *volume.Directory, destBm *volume.Bitmap, destIb *volume.IndexBitmap, name, typ string, version uint16, fill func(*odsrms.Writer) error) (_ uint16, err error) {
	fullName := name + "." + typ

	dst, hold, err := createVersion(who, destVol, destDir, fullName, version, ondisk.RecAttr{Format: ondisk.RecordFormatStreamLF}, destBm, destIb)
	if err != nil {
		return 0, err
	}

	defer dropRefusedOutput(destDir, fullName, version, destBm, destIb, &err)
	defer releaseNewFile(hold, &err)

	w, err := odsrms.NewWriter(dst)
	if err != nil {
		return 0, fmt.Errorf("writing %s: %w", fullName, err)
	}

	if err := fill(w); err != nil {
		return 0, fmt.Errorf("writing %s: %w", fullName, err)
	}

	if err := w.Close(); err != nil {
		return 0, fmt.Errorf("writing %s: %w", fullName, err)
	}

	return createdVersion(destDir, fullName, version)
}

// createBinaryFile creates a brand-new file name.typ in destDir with
// src's record attributes and copies src's exact on-disk bytes into it
// verbatim (/BINARY, container source, and any file of a hostRecordTypes
// type) -- the volume-destination counterpart of
// createTextFile, sharing its same "look the assigned version back up
// via Directory.Lookup" convention. Functionally matches ods2's own
// copyOneFileToVolume(binary: true).
//
// y, if not nil, counts the blocks copied (yield.go); when the copy gave the
// machine up, destDir is opened again before the new version is looked up.
func createBinaryFile(who creator, destVol *volume.Volume, destDir *volume.Directory, destBm *volume.Bitmap, destIb *volume.IndexBitmap, name, typ string, version uint16, src *volume.File, contig bool, allocation uint32, y *blockYields) (_ uint16, err error) {
	fullName := name + "." + typ

	// The output's blocks: the input's, or /ALLOCATION's when that is
	// more.
	need := max(uint32((rawByteLength(src)+ondisk.BlockSize-1)/ondisk.BlockSize), allocation)

	// /CONTIGUOUS: the output's blocks must be one run, so with no free run
	// that long there's no room for it (ods2's Extend takes the longest run
	// first, so one long enough gives one extent).
	if contig && need > 0 {
		cluster := max(uint32(destVol.Devices[0].Home.ClusterSize), 1)
		if (need+cluster-1)/cluster > destBm.LargestFreeRun() {
			return 0, &DeviceFullError{Err: ErrNoContiguousSpace, Open: true}
		}
	}

	attr := copiedAttributes(src.Header.RecordAttributes)
	attr.Attributes = copyCarriageControl(attr.Format, attr.Attributes)

	dst, hold, err := createVersion(who, destVol, destDir, fullName, version, attr, destBm, destIb)
	if err != nil {
		return 0, err
	}

	// A file deleted below for want of room goes when the hold is let go.
	defer releaseNewFile(hold, &err)

	// The output is given the input's blocks as it is made, as VMS's COPY
	// makes it: on a volume without room for them the copy fails at its
	// open, and no file is left (testdata/err113's FULL, VMS 7.1).
	if need > dst.Blocks() {
		if err := volume.Extend(dst, destBm, destIb, need-dst.Blocks()); err != nil {
			made, lookErr := createdVersion(destDir, fullName, version)
			if lookErr == nil {
				_ = volume.DeleteFile(destDir, fullName, made, destBm, destIb)
			}

			if DeviceFull(err) {
				return 0, &DeviceFullError{Err: err, Open: true}
			}

			// Its owner's quota refused them: the open fails, RMS$_CRE
			// over SS$_EXDISKQUOTA, as VMS 7.1's COPY said it
			// (testdata/dq164).
			if OverQuota(err) {
				return 0, &CreateError{STV: ssExDiskQuota, Err: err}
			}

			return 0, fmt.Errorf("writing %s: %w", fullName, err)
		}
	}

	if err := copyRawToVolume(dst, src, y); err != nil {
		return 0, fmt.Errorf("writing %s: %w", fullName, err)
	}

	if y.gaveUp() {
		if err := reopenDirectory(destVol, &destDir); err != nil {
			return 0, fmt.Errorf("writing %s: %w", fullName, err)
		}
	}

	// A copy asks for the contiguity its input has (testdata/vms88's S64 and
	// S65), and /CONTIGUOUS for FCH$V_CONTIG.
	bits := src.Header.FileCharacteristics & (ondisk.FchContig | ondisk.FchContigB)
	if contig {
		bits = bits&^ondisk.FchContigB | ondisk.FchContig
	}

	if bits != 0 && contiguous(dst.Extents) {
		if err := volume.UpdateHeader(dst, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
			h.FileCharacteristics |= bits
		}); err != nil {
			return 0, fmt.Errorf("writing %s: %w", fullName, err)
		}
	}

	return createdVersion(destDir, fullName, version)
}

// copyCarriageControl is the record attributes COPY gives the copy of a
// file of format and attributes rat: what RMS reports for the input
// (streamAttributes), so the copy of a stream file with no carriage
// control has carriage return carriage control, as VMS 7.1's COPY gave
// its copies on disk and on tape (testdata/fil211's A01, testdata/
// rms200's T.TXT from RMS200T.TXT, tp197's TP197T.TXT on its tape).
func copyCarriageControl(format ondisk.RecordFormat, rat uint8) uint8 {
	return streamAttributes(format, rat)
}

// copiedAttributes is the record attributes a copy of a file with attr
// starts with: the record format and sizes, but none of the size and
// end-of-file fields writing the copy sets.
func copiedAttributes(attr ondisk.RecAttr) ondisk.RecAttr {
	return ondisk.RecAttr{
		Format:            attr.Format,
		Attributes:        attr.Attributes,
		RecordSize:        attr.RecordSize,
		BucketSize:        attr.BucketSize,
		VfcSize:           attr.VfcSize,
		MaxRecordSize:     attr.MaxRecordSize,
		DefaultExtend:     attr.DefaultExtend,
		GlobalBufferCount: attr.GlobalBufferCount,
	}
}

// isHostRecordType reports whether typ is one of hostRecordTypes.
func isHostRecordType(typ string) bool {
	_, ok := hostRecordTypes[strings.ToUpper(typ)]

	return ok
}

// createRecordFileFromHost creates name.typ in destDir from a host file
// of a hostRecordTypes type, reading the host file in kind's layout and
// writing its records with kind's attributes (recordfile.go), so a host
// object module comes back as a real variable-length record file.
func createRecordFileFromHost(who creator, destVol *volume.Volume, destDir *volume.Directory, destBm *volume.Bitmap, destIb *volume.IndexBitmap, name, typ string, version uint16, hostPath string, data []byte, kind RecordKind) (_ uint16, err error) {
	fullName := name + "." + typ

	records, err := hostRecords(hostPath, data, kind)
	if err != nil {
		return 0, err
	}

	dst, hold, err := createVersion(who, destVol, destDir, fullName, version, newRecordAttributes(kind, records), destBm, destIb)
	if err != nil {
		return 0, err
	}

	defer dropRefusedOutput(destDir, fullName, version, destBm, destIb, &err)
	defer releaseNewFile(hold, &err)

	if err := putRecords(dst, records, nil); err != nil {
		return 0, fmt.Errorf("writing %s: %w", fullName, err)
	}

	return createdVersion(destDir, fullName, version)
}

// createBinaryFileFromHost mirrors createBinaryFile for a /HOST source
// (copyFromHost's own /BINARY case), reading a host file's bytes
// with a known size instead of an already-open volume.File whose valid
// length comes from odsrms.FileByteLength. Functionally matches ods2's
// own copyHostFileToVolume(binary: true).
func createBinaryFileFromHost(who creator, destVol *volume.Volume, destDir *volume.Directory, destBm *volume.Bitmap, destIb *volume.IndexBitmap, name, typ string, version uint16, src io.Reader, size int64) (_ uint16, err error) {
	fullName := name + "." + typ

	dst, hold, err := createVersion(who, destVol, destDir, fullName, version, ondisk.RecAttr{Format: ondisk.RecordFormatUndefined, MaxRecordSize: ondisk.BlockSize}, destBm, destIb)
	if err != nil {
		return 0, err
	}

	defer dropRefusedOutput(destDir, fullName, version, destBm, destIb, &err)
	defer releaseNewFile(hold, &err)

	if err := copyHostRawToVolume(dst, src, size); err != nil {
		return 0, fmt.Errorf("writing %s: %w", fullName, err)
	}

	return createdVersion(destDir, fullName, version)
}

// OutputExistsError reports that COPY's output names a version that
// already exists: COPY never supersedes a file. VMS's COPY reports it as
// OPENOUT, with RMS$_FEX.
type OutputExistsError struct {
	// Spec is the output file's full name, "DUA0:[WORK]Z.OBJ;7".
	Spec string

	version string // the version asked for, for fullOutputName
}

func (e *OutputExistsError) Error() string {
	return fmt.Sprintf("rms: %s: file already exists, not superseded", e.Spec)
}

// fullOutputName gives an *OutputExistsError in err the output's full
// name, dest's device and directory with the name and version it has, and
// returns err. A volume that filled while the output was written is a
// *DeviceFullError naming the output with the version it was made with,
// the highest in dir.
func fullOutputName(err error, dest filespec.Spec, dir *volume.Directory) error {
	var exists *OutputExistsError
	if errors.As(err, &exists) {
		dest.Version = exists.version
		exists.Spec = dest.String()
	}

	var full *DeviceFullError
	if DeviceFull(err) && !errors.As(err, &full) {
		if e, lookErr := dir.Lookup(dest.Name+"."+dest.Type, 0); lookErr == nil {
			dest.Version = fmt.Sprint(e.Version)
		}

		return &DeviceFullError{Spec: dest.String(), Err: err}
	}

	// Its owner's quota refused the output's blocks as it was written (a
	// host file's copy, whose blocks aren't known before): reported as
	// the refusal of a volume file's copy at its open is, RMS$_CRE over
	// SS$_EXDISKQUOTA (unconfirmed for a host file, which VMS has none of).
	var ce *CreateError
	if OverQuota(err) && !errors.As(err, &ce) {
		return &CreateError{Spec: dest.String(), STV: ssExDiskQuota, Err: err}
	}

	return err
}

// destVersion is the version COPY gives an output file whose destination
// is destSpec, copied from a file whose own version is source (0 for a
// host file): destSpec's explicit version, the source's for ";*" (as
// VMS's COPY keeps each input's version for an output version of *), or
// 0, meaning the next version, when destSpec has none or ";0". Any other
// version (a negative one, or one past 32767) is an error.
func destVersion(destSpec filespec.Spec, source uint16) (uint16, error) {
	if destSpec.Version == "*" {
		return source, nil
	}

	v, ok := parseOpenVersion(destSpec.Version)
	if !ok || v > 32767 {
		return 0, fmt.Errorf("version %q: an output file needs a version from 1 to 32767", destSpec.Version)
	}

	return v, nil
}

// copyVersion is the version COPY's output name.typ in destDir gets from
// an input of version source: destSpec's, or with none the input's,
// unless that one is there, then one past the highest (inputVersion).
// With no directory (COPY/TEST), the input's.
func copyVersion(destSpec filespec.Spec, destDir *volume.Directory, name, typ string, source uint16) uint16 {
	if v, err := destVersion(destSpec, source); err == nil && v != 0 {
		return v
	}

	if destDir == nil {
		return source
	}

	e, err := destDir.Lookup(name+"."+typ, 0)
	if err != nil {
		return source
	}

	if v := inputVersion(destDir, name, typ, source, e.Version); v != 0 {
		return v
	}

	return e.Version + 1
}

// inputVersion is the version a copy of a file of version source takes
// when neither the input nor the output gave a version, where highest is
// the name's highest version (0 for none): the input's, or 0, the next,
// when there is one as high (the DCL Dictionary's "either").
func inputVersion(_ *volume.Directory, _, _ string, source, highest uint16) uint16 {
	if highest < source {
		return source
	}

	return 0
}

// createVersion creates fullName in destDir at version, or at the next
// version when version is 0, with attributes attr, its profile chosen for
// who (profile.go). A version that exists already is an
// *OutputExistsError.
//
// The creator must be allowed to make the file there (createAllowed): a
// *DeniedError if not.
//
// The new file comes with its creator's hold (newfile.go), which the
// caller lets go when the file is written (releaseNewFile), in a defer so
// that a command unwound at a yield point lets it go too.
func createVersion(who creator, destVol *volume.Volume, destDir *volume.Directory, fullName string, version uint16, attr ondisk.RecAttr, destBm *volume.Bitmap, destIb *volume.IndexBitmap) (*volume.File, *ACPFile, error) {
	if err := createAllowed(who, destVol, destDir, fullName, version); err != nil {
		return nil, nil, err
	}

	profile, err := newFileProfile(who, destVol, destDir, fullName)
	if err != nil {
		return nil, nil, fmt.Errorf("creating %s: %w", fullName, err)
	}

	dst, err := destVol.CreateFileVersionWith(destDir, fullName, version, attr, profile, destBm, destIb)
	if errors.Is(err, volume.ErrExists) {
		return nil, nil, &OutputExistsError{Spec: fmt.Sprintf("%s;%d", fullName, version), version: fmt.Sprint(version)}
	}

	if stv, ok := createFailure(err); ok {
		return nil, nil, &CreateError{STV: stv, Err: err}
	}

	if err == nil {
		err = retainNewFile(destVol, dst)
	}

	if err != nil {
		return nil, nil, fmt.Errorf("creating %s: %w", fullName, err)
	}

	hold, err := who.mounts.holdNewFile(destVol, dst, who.pid)
	if err != nil {
		return nil, nil, fmt.Errorf("creating %s: %w", fullName, err)
	}

	return dst, hold, nil
}

// createdVersion is the version a file just created at version has:
// version itself, or, when it was 0, the one Directory.Insert assigned
// (lookUpVersion).
func createdVersion(destDir *volume.Directory, fullName string, version uint16) (uint16, error) {
	if version != 0 {
		return version, nil
	}

	return lookUpVersion(destDir, fullName)
}

// lookUpVersion recovers the version CreateFile/Directory.Insert just
// auto-assigned to fullName (the highest that existed before this call,
// plus one) by looking the entry back up, rather than threading it back
// out of CreateFile itself -- keeps that bookkeeping entirely inside
// Directory, where it already lives, matching ods2's own identical choice
// in copyOneFileToVolume/copyHostFileToVolume. Shared by createTextFile
// and both createBinaryFile* helpers above.
func lookUpVersion(destDir *volume.Directory, fullName string) (uint16, error) {
	entry, err := destDir.Lookup(fullName, 0)
	if err != nil {
		return 0, fmt.Errorf("looking up newly created %s: %w", fullName, err)
	}

	return entry.Version, nil
}

// ExplicitNullType reports whether a file specification's text gives its type as
// nothing, a dot with no type after it ("NOTYPE.", ".;1"), which ods2's Spec can't
// tell from a type left out. A spec in quotes, a host name, never does.
func ExplicitNullType(text string) bool {
	if i := strings.LastIndexAny(text, "]>:"); i >= 0 {
		text = text[i+1:]
	}

	if i := strings.IndexAny(text, ";"); i >= 0 {
		text = text[:i]
	}

	// A version after a second dot, NAME.TYP.3, is still a type and a version.
	text = strings.TrimSpace(text)

	return strings.Count(text, ".") == 1 && strings.HasSuffix(text, ".")
}

// inputHold is COPY's hold on its input m, on device and named name, as
// VMS's COPY opens one: a reader sharing it with readers alone
// (readhold.go). One another opener keeps it from is an *InputOpenError
// over RMS$_FLK, as VMS 7.1's COPY said it (testdata/shr155's W1 to W3,
// U1: %COPY-E-OPENIN, with the version).
func (s *Session) inputHold(device string, m filespec.Match, name string) (*ACPFile, error) {
	held, err := s.holdToRead(device, m, shrGet, name)

	var locked *LockedError
	if errors.As(err, &locked) {
		return nil, &InputOpenError{Spec: name, Status: rmsFileLocked}
	}

	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	return held, nil
}

// readCopyInput reads the records of COPY's input m (to the null device),
// on device and named name, under its hold (inputHold), returning the
// file and its records.
func (s *Session) readCopyInput(device string, m filespec.Match, name string) (*volume.File, [][]byte, error) {
	held, err := s.inputHold(device, m, name)
	if err != nil {
		return nil, nil, err
	}

	defer releaseRead(held)

	records, err := readVolumeRecords(held.file, VariableRecords, s.blocks())
	if err != nil {
		return nil, nil, fmt.Errorf("copy: %w", err)
	}

	return held.file, records, nil
}

// InputOpenError is an input file COPY couldn't open: its name, and RMS's status.
type InputOpenError struct {
	Spec   string
	Status uint32
}

func (e *InputOpenError) Error() string {
	return fmt.Sprintf("error opening %s as input: %s", e.Spec, StatusName(e.Status))
}

// rawByteLength is how many bytes of f a copy of its bytes takes. It's the end of
// file a header records, but an indexed file's records are wherever its buckets
// are, all through its allocation, and until RMS first extends it the header has no
// end of file at all (RMS's XABFHC answers past the allocation for such a file:
// testdata/for88's B40). Stopping at the header's would leave an empty file.
func rawByteLength(f *volume.File) int64 {
	if isIndexed(f) {
		return int64(f.Blocks()) * ondisk.BlockSize
	}

	return odsrms.FileByteLength(f.Header.RecordAttributes)
}

// copyRawToVolume copies src's exact valid bytes (see rawByteLength)
// to dst block by block, then records dst's true byte
// length -- which may end partway through its last block -- via
// CloseWithFinalByte rather than Close's own whole-block-only rounding.
// Functionally matches ods2's own same-named function.
//
// y, if not nil, counts the blocks copied (yield.go).
func copyRawToVolume(dst, src *volume.File, y *blockYields) error {
	total := rawByteLength(src)
	remaining := total

	buf := make([]byte, ondisk.BlockSize)
	for vbn := uint32(1); remaining > 0; vbn++ {
		if err := src.ReadBlock(vbn, buf); err != nil {
			return err
		}

		if err := dst.WriteBlock(vbn, buf); err != nil {
			return err
		}

		remaining -= int64(len(buf))

		y.tick()
	}

	return dst.CloseWithFinalByte(uint16(total % ondisk.BlockSize))
}

// copyHostRawToVolume copies src's exact bytes (size bytes long) to dst
// block by block, zero-padding the final partial block the same way a
// whole-block write always must, then records dst's true byte length via
// CloseWithFinalByte. Functionally matches ods2's own same-named
// function.
func copyHostRawToVolume(dst *volume.File, src io.Reader, size int64) error {
	buf := make([]byte, ondisk.BlockSize)
	remaining := size

	for vbn := uint32(1); remaining > 0; vbn++ {
		n, err := io.ReadFull(src, buf)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return err
		}

		for i := n; i < len(buf); i++ {
			buf[i] = 0
		}

		if err := dst.WriteBlock(vbn, buf); err != nil {
			return err
		}

		remaining -= int64(n)
	}

	return dst.CloseWithFinalByte(uint16(size % ondisk.BlockSize))
}

// copyHostLinesAsRecords reframes src's plain host text as a sequence of
// Stream_LF records on w: split on '\n', trimming a trailing '\r' so
// CRLF-terminated host text works the same as LF-terminated text, one
// record per line. Functionally matches ods2's own
// copyHostRecordsToVolume.
func copyHostLinesAsRecords(w *odsrms.Writer, src io.Reader) error {
	reader := bufio.NewReader(src)

	for {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			if err := w.Put([]byte(line)); err != nil {
				return err
			}
		}

		if readErr != nil {
			if readErr == io.EOF {
				return nil
			}

			return readErr
		}
	}
}

// hostBaseNameType splits a host path's base name into a VMS-style
// name/type pair on the LAST '.' (so a name with several dots, e.g.
// "archive.tar.gz", keeps every earlier one as part of the name; a base
// name with no '.' at all gets an empty type), upper-cased since a host
// base name has no VMS convention behind its case at all to begin with.
// Functionally matches ods2's own same-named function; see its own doc
// comment (copy.go, github.com/tucats/ods2) for the fuller reasoning on
// why upper-casing only this one host-sourced name is correct here.
func hostBaseNameType(path string) (name, typ string) {
	base := filepath.Base(path)
	if idx := strings.LastIndexByte(base, '.'); idx != -1 {
		return strings.ToUpper(base[:idx]), strings.ToUpper(base[idx+1:])
	}

	return strings.ToUpper(base), ""
}

// fullSpecOf is m's whole name on spec's device: "DUA1:[A]B.DAT;1".
func fullSpecOf(spec filespec.Spec, m filespec.Match) string {
	return filespec.Spec{Device: spec.Device, Dirs: m.Dirs, Name: m.Name, Type: m.Type, Version: fmt.Sprint(m.Version)}.String()
}

// versionGiven reports whether a file specification's text gives a
// version (";1", ";*", ";"), after its device and directory.
func versionGiven(text string) bool {
	if i := strings.LastIndexAny(text, "]>:"); i >= 0 {
		text = text[i+1:]
	}

	return strings.Contains(text, ";")
}
