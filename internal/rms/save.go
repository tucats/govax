package rms

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/tucats/ods2/vmstime"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// This file is docs/planning/PHASE-69 - backup save sets.md's subtask 11, RMS's
// side of saving: finding the files an input specifier names on a
// mounted volume, each with the attributes and data a save set keeps of
// it, and making the save set's file. BACKUP's command (internal/dclcmd)
// selects among the files and lays out the save set (internal/backup).
//
// # The order of a save
//
// VMS's BACKUP goes through a directory in its entries' order (by name,
// each name's versions newest first), and in a [dir...] save goes into a
// subdirectory where its directory file's entry is: SUB1.DIR is saved
// after STMLF.TXT and before [B69.SUB1]'s files, and TEXT.TXT comes after
// them (testdata/backup69's log and B69.BCK). Every directory such a
// search goes into is saved as a file, whatever the input's
// file-selection qualifiers say: /BEFORE=TODAY saved only SUB1.DIR and
// SUB2.DIR (B69NONE.BCK), and /BY_OWNER=[200,201] saved them beside
// OWNED.TXT (B69BYO.BCK). A directory file a search without "..." matches
// by name is saved as a file, and not gone into.

// dirStatusSaved is a directory file's DIR_STATUS attribute, as every
// directory in the probe's save sets has it; what its bits mean isn't
// known.
const dirStatusSaved = 0x0F

// SaveFile is one file an input specifier found for a save.
type SaveFile struct {
	// Name is the file's full name, "DUA1:[B69]ACL.TXT;1", as BACKUP's
	// messages name it.
	Name string

	// Attributes are what the save set keeps of the file's header, its
	// directory entry, and its directory (backup.Attributes).
	Attributes backup.Attributes

	// Walked is true for a subdirectory a [dir...] search went into
	// that the name pattern matches, saved whatever the file selection
	// says. One the pattern doesn't match is gone into without being
	// found (VMS 7.1: [.T196...]*.TXT saved no directory file,
	// [.T196...]*.*;* SUB1.DIR and SUB2.DIR, testdata/bck196's D01 to
	// D04). The MFD's entry for itself is one too, though the search
	// doesn't go into it twice (VMS 7.1: [000000...]*.*;*/SINCE=BACKUP
	// saved [000000]000000.DIR;1 with nothing changed, testdata/inc202's
	// N03).
	Walked bool

	// HeaderOnly is a reserved file an image save keeps only the header
	// of (image.go), and Root the master file directory in an image
	// save, whose data records have no directory flag.
	HeaderOnly, Root bool

	mounts *MountTable
	device string
	vol    *volume.Volume
	fid    ondisk.Fid

	// creds are the saving process's, which Read checks the file gives R.
	creds security.Credentials
}

// RecordBackup sets the file's backup date to t, as BACKUP/RECORD's
// recording pass does once the save set is written; its revision date
// is left alone, as VMS 7.1's was (testdata/sel139's fixture). The
// process needs write access to the file (unconfirmed: the probe ran as
// SYSTEM): a *DeniedError if not.
func (f *SaveFile) RecordBackup(t uint64) error {
	file, err := f.vol.OpenFID(f.fid)
	if err != nil {
		return err
	}

	if !unchecked(f.creds) && !may(f.creds, f.vol, &file.Header, security.Write) {
		return &DeniedError{Name: f.Name}
	}

	return volume.UpdateHeader(file, func(_ *ondisk.FileHeader, id *ondisk.Ident) {
		id.BackupDate = vmstime.VMSTime(t)
	})
}

// Read reads the file's used blocks, VBN 1 up to its end of file (all
// its blocks for a relative or indexed file). The
// file is accessed for reading with others allowed to read it but not
// to write it, so a file some process has open for writing is
// ErrACPAccessConflict (VMS's ACCONFLICT); with ignoreInterlock (BACKUP's
// /IGNORE=INTERLOCK) it's read as it stands, and conflict says so.
//
// The file must give the process R: a *DeniedError if not, as VMS 7.1's
// BACKUP said OPENIN over SS$_NOPRIV (the probe's A.4).
func (f *SaveFile) Read(ignoreInterlock bool) (data []byte, conflict bool, err error) {
	if !unchecked(f.creds) {
		if h, err := f.vol.OpenFID(f.fid); err == nil && !may(f.creds, f.vol, &h.Header, security.Read) {
			return nil, false, &DeniedError{Name: f.Name}
		}
	}

	a, err := f.mounts.ACPAccessWith(f.device, fileIDFrom(f.fid), ACPAccessMode{NoWrite: true})

	switch {
	case errors.Is(err, ErrACPAccessConflict) && ignoreInterlock:
		file, err := f.vol.OpenFID(f.fid)
		if err != nil {
			return nil, true, err
		}

		data, err := f.blocks(file)

		return data, true, err

	case err != nil:
		return nil, errors.Is(err, ErrACPAccessConflict), err
	}

	data, err = f.blocks(a.file)
	if dErr := a.Deaccess(); dErr != nil && err == nil {
		err = dErr
	}

	return data, false, err
}

// blocks reads file's used blocks, or for a relative or indexed file
// every block it has: VMS saved all 9 of INDEXED.IDX's, its end of file
// at the start of block 9 (whether it saves up to the end-of-file block
// or the allocation, the same here, is unconfirmed).
//
// Both counts are the header's record attributes, which the file's owner
// can set to anything with IO$_MODIFY, as on VMS, and a restore can leave
// past the allocation. Neither is read past the blocks the file's map
// holds: a forged end of file would otherwise size the buffer, up to
// 2 TB (SECURITY.md, S2-3).
func (f *SaveFile) blocks(file *volume.File) ([]byte, error) {
	used := file.UsedBlocks()
	if f.Attributes.Organization() != 0 {
		used = file.Blocks()
	}

	used = min(used, mappedBlocks(file))
	data := make([]byte, int(used)*ondisk.BlockSize)

	for vbn := uint32(1); vbn <= used; vbn++ {
		start := int(vbn-1) * ondisk.BlockSize
		if err := file.ReadBlock(vbn, data[start:start+ondisk.BlockSize]); err != nil {
			// A block mapped past the end of the device, as BADBLK.SYS's
			// partial last cluster is, is SS$_IVADDR, "invalid media
			// address", the status of a transfer to a block that isn't
			// there (unconfirmed for BACKUP).
			if errors.Is(err, diskimage.ErrBlockOutOfRange) {
				return nil, &DCLFileError{Name: f.Name, Status: vmsdef.Symbols["SS$_IVADDR"]}
			}

			return nil, fmt.Errorf("rms: reading block %d of %s: %w", vbn, f.Name, err)
		}
	}

	return data, nil
}

// mappedBlocks is how many blocks file's map holds: its real allocation,
// whatever its record attributes say.
func mappedBlocks(file *volume.File) uint32 {
	var n uint64

	for _, e := range file.Extents {
		n += uint64(e.Count)
	}

	return uint32(min(n, math.MaxUint32))
}

// ErrSaveFromHost is an input specifier that names host files: a save
// reads files on mounted volumes only.
var ErrSaveFromHost = errors.New("BACKUP saves files from a mounted volume only")

// SaveSearch finds the files spec names on a mounted volume, in the
// order VMS's BACKUP saves them, calling visit for each. An omitted name,
// type, or version is "*" (the manual's 7.3.3: "if you omit the version
// number, BACKUP processes all versions"). With "...", the search goes
// into every subdirectory below the directories spec names, each found
// first as a Walked file when the pattern matches it. A directory that
// isn't there is a *DCLFileError with RMS$_DNF, and a search without
// "..." that finds no file one with RMS$_FNF (NotFound's); a [dir...]
// search may find nothing, and calls visit for nothing. visit's error
// ends the search.
func (s *Session) SaveSearch(spec string, visit func(*SaveFile) error) error {
	found := false

	err := s.firstSpec(spec, func(vol *volume.Volume, r resolvedSpec) error {
		pattern := r.Spec
		if pattern.Version == "" {
			pattern.Version = "*"
		}

		matches, err := s.globChecked(vol, pattern)
		if _, denied := IsDenied(err); denied {
			return err
		}

		if err != nil || len(matches) == 0 && !pattern.Recursive {
			return &NotFoundError{Spec: spec}
		}

		search := &saveSearch{
			mounts: s.Mounts, device: r.Spec.Device, vol: vol, name: r, recursive: pattern.Recursive, visit: visit, matched: map[string]bool{},
			creds: s.Identity(),
		}
		for _, m := range matches {
			search.matched[matchKey(m.Dirs, m.Name+"."+m.Type, m.Version)] = true
		}

		tops, err := s.saveTops(vol, pattern, matches)
		if err != nil {
			return err
		}

		found = true

		for _, top := range tops {
			if err := search.directory(top.path, top.dir); err != nil {
				return err
			}
		}

		return nil
	})

	var notFound *NotFoundError

	switch {
	case found:
		return err
	case err == nil, errors.As(err, &notFound):
		return s.NotFound(spec)
	}

	return err
}

// saveTop is a directory a save's search starts in.
type saveTop struct {
	path []string
	dir  *volume.Directory
}

// saveTops are the directories pattern's directory part names: the one
// it names, or with wildcards the ones holding a file it matched, in the
// order the matches found them (a matched directory with no file in it
// is passed over; unconfirmed).
func (s *Session) saveTops(vol *volume.Volume, pattern filespec.Spec, matches []filespec.Match) ([]saveTop, error) {
	if !strings.ContainsAny(strings.Join(pattern.Dirs, "."), "*%") {
		dir, err := filespec.ResolveDirectory(vol, pattern.Dirs)
		if err != nil {
			return nil, &NotFoundError{Spec: pattern.String()}
		}

		return []saveTop{{path: pattern.Dirs, dir: dir}}, nil
	}

	var (
		tops []saveTop
		seen = map[string]bool{}
	)

	for _, m := range matches {
		path := m.Dirs
		if pattern.Recursive {
			path = path[:min(len(path), len(pattern.Dirs))]
		}

		key := strings.Join(path, ".")
		if seen[key] {
			continue
		}

		seen[key] = true

		dir, err := filespec.ResolveDirectory(vol, path)
		if err != nil {
			return nil, err
		}

		tops = append(tops, saveTop{path: path, dir: dir})
	}

	return tops, nil
}

// saveSearch is one search's state.
type saveSearch struct {
	mounts    *MountTable
	device    string
	vol       *volume.Volume
	name      resolvedSpec
	recursive bool
	all       bool // every file found, as an image save takes them
	visit     func(*SaveFile) error
	matched   map[string]bool
	creds     security.Credentials
}

// matchKey names a file by its directory, name, and version.
func matchKey(dirs []string, name string, version uint16) string {
	return strings.ToUpper(strings.Join(dirs, ".") + "]" + dottedName(name) + fmt.Sprintf(";%d", version))
}

// dottedName is a directory entry's name with its dot, "NOTYPE." for one
// with no type, as a save set names it ("[R3].;1" for VMS 7.1's file of no
// name or type, testdata/idx88's round 3): govax's directory entries may
// leave the dot out.
func dottedName(name string) string {
	if !strings.Contains(name, ".") {
		return name + "."
	}

	return name
}

// directory saves dir's files in its entries' order, going into each
// subdirectory where its entry is when the search is recursive.
func (s *saveSearch) directory(path []string, dir *volume.Directory) error {
	entries, err := dir.List()
	if err != nil {
		return err
	}

	for _, e := range entries {
		matched := s.all || s.matched[matchKey(path, e.Name, e.Version)]

		var sub *volume.Directory

		// A subdirectory the process may not list isn't gone into
		// (unconfirmed: the probe saved no tree with one).
		if s.recursive && e.Version == 1 && strings.HasSuffix(strings.ToUpper(e.Name), ".DIR") && !e.Fid.Equal(dir.Header.Fid) {
			if d, err := s.vol.OpenDirectory(e.Fid); err == nil && needList.allows(s.creds, s.vol, d) {
				sub = d
			}
		}

		if !matched {
			if sub != nil {
				name, _, _ := strings.Cut(e.Name, ".")
				if err := s.directory(append(append([]string(nil), path...), name), sub); err != nil {
					return err
				}
			}

			continue
		}

		f, err := s.vol.OpenFID(e.Fid)
		if err != nil {
			return err
		}

		saved := &SaveFile{
			Name:       s.name.shownDir(path) + dottedName(e.Name) + fmt.Sprintf(";%d", e.Version),
			Attributes: savedAttributes(f, dir, s.name.name.belowRoot(path), e),
			Walked:     sub != nil || s.recursive && e.Fid.Equal(dir.Header.Fid),
			mounts:     s.mounts,
			device:     s.device,
			vol:        s.vol,
			fid:        e.Fid,
			creds:      s.creds,
			// A file save keeps only the headers of the reserved files an
			// image save does (VMS 7.1: [000000...]*.*;* with and without
			// /FAST, testdata/inc202's F01 and N04).
			HeaderOnly: e.Fid.Nmx == 0 && e.Fid.Num == e.Fid.Seq && headerOnlyFiles[e.Fid.Num],
		}

		if err := s.visit(saved); err != nil {
			return err
		}

		if sub != nil {
			name, _, _ := strings.Cut(e.Name, ".")
			if err := s.directory(append(append([]string(nil), path...), name), sub); err != nil {
				return err
			}
		}
	}

	return nil
}

// savedAttributes are what a save set keeps of f, found in dir through
// entry e (dir nil for a lost file, which has no directory's attributes),
// path being dir's path below any root in the name that found it: its header's fields, its version limit (both VERLIMIT
// and DIR_VERLIM, which VMS wrote alike for every file: 3 for VERLIM.TXT,
// 5 for [B69.SUB1]'s files, 32767 for none; the directory entry's, or the
// one govax keeps in a file's header when it has one), and dir's owner
// and protection.
func savedAttributes(f *volume.File, dir *volume.Directory, path []string, e ondisk.DirEntry) backup.Attributes {
	h := f.Header

	limit := e.VersionLimit
	if own := h.RecordAttributes.VersionLimit; own != 0 && !h.IsDirectory() {
		limit = own
	}

	if limit == 0 || limit > ondisk.NoVersionLimit {
		limit = ondisk.NoVersionLimit
	}

	a := backup.Attributes{
		Name:            dirSpec{Elems: path}.String() + dottedName(e.Name) + fmt.Sprintf(";%d", e.Version),
		StructureLevel:  h.StructureLevel,
		FID:             savedFileID(h.Fid, true),
		BackLink:        savedFileID(h.Backlink, false),
		Allocated:       h.RecordAttributes.HighestBlock,
		Owner:           uicValue(h.Owner),
		Protection:      h.FileProtection,
		RecordProt:      h.RecordProtection,
		AccessLevel:     h.AccessMode,
		Characteristics: h.FileCharacteristics,
		VersionLimit:    limit,
		Journal:         h.Journaling,
		RUActive:        h.RecoveryUnitActive,
		Highwater:       h.HighWaterMark,
		DirVersionLimit: limit,
	}

	if dir != nil {
		a.DirOwner = uicValue(dir.Header.Owner)
		a.DirProtection = dir.Header.FileProtection
	}

	copy(a.RecordAttributes[:], h.Raw()[fatOffset:fatOffset+len(a.RecordAttributes)])

	// The record attributes' version limit word is a directory's default
	// limit; VMS's files have 0 there, their limits being their
	// directory entries'. govax keeps a file's own limit there too, which
	// VERLIMIT has taken.
	if !h.IsDirectory() {
		a.RecordAttributes[fatVersions], a.RecordAttributes[fatVersions+1] = 0, 0
	}

	if id, err := h.Ident(); err == nil {
		a.Revision = id.Revision
		a.Created = uint64(id.CreationDate)
		a.Revised = uint64(id.RevisionDate)
		a.Expires = uint64(id.ExpirationDate)
		a.Backup = uint64(id.BackupDate)
	}

	if acl, err := h.ACL(); err == nil {
		a.ACL = acl
	}

	if a.Directory() {
		a.DirStatus = dirStatusSaved
	}

	return a
}

// fatOffset is where a file header's record attributes area (FH2$W_RECATTR)
// starts, and fatVersions where its version limit word (FAT$W_VERSIONS)
// is in it.
const (
	fatOffset   = 20
	fatVersions = 30
)

// savedFileID is a file ID as a save set's attributes hold it: the file's
// own with relative volume number 1 when it has 0 (as VMS writes FID),
// a backlink as the header has it.
func savedFileID(id ondisk.Fid, own bool) [3]uint16 {
	rvn := id.Rvn
	if own && rvn == 0 {
		rvn = 1
	}

	return [3]uint16{id.Num, id.Seq, uint16(rvn) | uint16(id.Nmx)<<8}
}

// uicValue is a UIC as a save set holds it: group in the high word,
// member in the low.
func uicValue(u ondisk.Uic) uint32 {
	return uint32(u.Group)<<16 | uint32(u.Member)
}

// SaveSetOptions are how CreateSaveSet makes a save set's file.
type SaveSetOptions struct {
	// BlockSize is the save set's block size, its file's record size.
	BlockSize int

	// Owner is the file's owner (the output's /BY_OWNER, or the
	// process's UIC); nil leaves what the file system gives it.
	Owner *ondisk.Uic

	// Protection is the output's /PROTECTION code, "S:RWED,W:R", laid
	// over the protection a volume file would otherwise get
	// (MergedProtection); "" for none.
	Protection string

	// Extend is the file's default extension quantity, 0 for none.
	Extend uint16
}

// SaveSetOutput is a save set's file, made and waiting for its blocks.
type SaveSetOutput struct {
	// Name is the file's full name with its version,
	// "DUA1:[SETS]B69.BCK;1", or the host path; Device the volume's
	// device as named ("DUA1", or "SYS$SYSDEVICE" through a logical
	// name), "" for a host file; Physical the device it is ("DUA0"),
	// which BACKUP's summary records (VMS 7.1: "_SIMVAX$DUA0:" for a
	// save set made at SYS$SYSDEVICE, testdata/bck196's G196.BCK).
	Name     string
	Device   string
	Physical string

	host    *hfs.File    // a host save set's file, whole when it's closed
	hostCtx *hfs.Context // the host file layer's context it was opened in
	file    *volume.File
	bm      *volume.Bitmap
	ib      *volume.IndexBitmap
	opts    SaveSetOptions

	// hold is the creator's hold on a volume file (newfile.go), from
	// CreateSaveSet to Finish or Release.
	hold *ACPFile
}

// CreateSaveSet makes the save set file loc names, empty, for Finish to
// fill: on a volume a new version (or the version loc gives), on the host
// a file through the host file layer (hfs's ModeWrite), which replaces
// any old one when Finish closes it. It's made before the save reads
// anything, so a name that can't be a file fails first, as VMS's OPENOUT
// does.
func (s *Session) CreateSaveSet(loc FileLocation, opts SaveSetOptions) (*SaveSetOutput, error) {
	if loc.Host {
		ctx := s.HostContext()

		f, err := ctx.Open(loc.Name, hfs.ModeWrite, hfs.Options{})
		if err != nil {
			return nil, fmt.Errorf("rms: creating %s: %w", loc.Name, hostFailure(loc.Name, err))
		}

		return &SaveSetOutput{Name: loc.Name, host: f, hostCtx: ctx, opts: opts}, nil
	}

	specs, err := expandSpec(s.Logicals, loc.Name, s.Default)
	if err != nil {
		return nil, err
	}

	r := specs[0]

	vol, spec, err := s.mounted(r)
	if err != nil {
		return nil, err
	}

	if spec.Recursive || spec.Name+spec.Type == "" || strings.ContainsAny(spec.Name+spec.Type+spec.Version+strings.Join(spec.Dirs, "."), "*%") {
		return nil, newDCLFileError(fullName(s, loc.Name), rmsWildcardError)
	}

	if !s.Mounts.Writable(spec.Device) {
		return nil, fmt.Errorf("%s: %w", spec.Device, ErrACPWriteLocked)
	}

	version, ok := parseOpenVersion(spec.Version)
	if !ok || version > MaxVersionLimit {
		return nil, fmt.Errorf("rms: %s: version %q: want 1 to %d", loc.Name, spec.Version, MaxVersionLimit)
	}

	dir, bm, ib, err := resolveVolumeDest(s.Identity(), vol, spec)
	if err != nil {
		return nil, s.NotFound(loc.Name)
	}

	fullName := spec.Name + "." + spec.Type
	attr := ondisk.RecAttr{
		Format:        ondisk.RecordFormatFixed,
		RecordSize:    uint16(opts.BlockSize),
		MaxRecordSize: uint16(opts.BlockSize),
		DefaultExtend: opts.Extend,
	}

	var explicit ExplicitProfile
	if opts.Protection != "" {
		explicit.Protection = MergedProtection(opts.Protection)
	}

	f, hold, err := createVersion(s.creator(explicit), vol, dir, fullName, version, attr, bm, ib)
	if err != nil {
		return nil, err
	}

	made, err := createdVersion(dir, fullName, version)
	if err != nil {
		releaseNewFile(hold, &err)

		return nil, err
	}

	device := spec.Device

	spec.Device = r.Display
	if spec.Device == "" {
		spec.Device = device
	}

	spec.Version = fmt.Sprint(made)

	return &SaveSetOutput{Name: spec.String(), Device: spec.Device, Physical: device, file: f, bm: bm, ib: ib, opts: opts, hold: hold}, nil
}

// Release lets the save set's file go, as Finish does, for a save that
// ends without it (a process deleted while the save gives the machine
// up). It may be called after Finish, and does nothing then.
func (o *SaveSetOutput) Release() {
	if o.host != nil {
		_ = o.host.Discard(o.hostCtx) // after Finish, a file already closed: nothing to do

		return
	}

	releaseNewFile(o.hold, new(error))
}

// Finish writes data, the save set's blocks, into the file and closes
// it. A volume file gets the blocks data needs, allocated at once (VMS's
// allocation, sets.lst: 441/441), its end of file after them, and the
// owner.
func (o *SaveSetOutput) Finish(data []byte) error {
	if o.host != nil {
		if err := o.host.Write(data); err != nil {
			_ = o.host.Discard(o.hostCtx)

			return fmt.Errorf("rms: writing %s: %w", o.Name, hostFailure(o.Name, err))
		}

		if err := o.host.Close(); err != nil {
			return fmt.Errorf("rms: writing %s: %w", o.Name, hostFailure(o.Name, err))
		}

		return nil
	}

	err := writeSaveSet(o.file, data, o.bm, o.ib, o.opts.Owner)
	releaseNewFile(o.hold, &err)

	if fErr := o.bm.Flush(); fErr != nil && err == nil {
		err = fErr
	}

	if fErr := o.ib.Flush(); fErr != nil && err == nil {
		err = fErr
	}

	if err != nil {
		return fmt.Errorf("rms: writing %s: %w", o.Name, err)
	}

	return nil
}

// writeSaveSet gives f data's blocks, all allocated at once, and owner.
func writeSaveSet(f *volume.File, data []byte, bm *volume.Bitmap, ib *volume.IndexBitmap, owner *ondisk.Uic) error {
	blocks := uint32((len(data) + ondisk.BlockSize - 1) / ondisk.BlockSize)

	if blocks > f.Blocks() {
		if err := volume.Extend(f, bm, ib, blocks-f.Blocks()); err != nil {
			return fmt.Errorf("%w: %v", ErrACPDeviceFull, err)
		}
	}

	buf := make([]byte, ondisk.BlockSize)
	for vbn := uint32(1); vbn <= blocks; vbn++ {
		clear(buf)
		copy(buf, data[int(vbn-1)*ondisk.BlockSize:])

		if err := f.WriteBlock(vbn, buf); err != nil {
			return err
		}
	}

	if err := f.CloseWithFinalByte(uint16(len(data) % ondisk.BlockSize)); err != nil {
		return err
	}

	if owner == nil {
		return nil
	}

	return volume.UpdateHeader(f, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
		h.Owner = *owner
	})
}
