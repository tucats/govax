// Package anldisk is ANALYZE/DISK_STRUCTURE's engine: it checks an ODS-2
// volume's structure as VMS's Analyze/Disk_Structure utility does, from
// the volume's raw blocks, and says what each problem is and what /REPAIR
// would do about it (docs/planning/PHASE-163 - ANALYZE DISK_STRUCTURE.md).
//
// It knows nothing of RMS, DCL, or the machine. A caller hands it a Disk
// to read blocks from and gets back a Report: the problems found
// (Findings), each with VMS's ANALDISK message and the repair it calls for,
// in the order VMS reports them, and what the /LIST and /USAGE outputs
// need. It decodes the on-disk structures with ods2's ondisk package, the
// one part of ods2 it uses; carrying out a repair is the caller's, through
// ods2's write paths (internal/rms), so that ods2's caches stay true.
//
// VMS's utility works in eight stages (the System Management Utilities
// Reference Manual, appendix D), and so does this one, minus what a govax
// volume never has (quotas, volume sets):
//
//  1. the volume: home blocks, the storage control block, the index file's
//     headers (stage1.go);
//  2. the quota file: govax volumes have none, which VMS reports;
//  3. every file header INDEXF.SYS holds: its validity, map, dates,
//     characteristics, extension chain, and record attributes' end of file
//     (stage3.go);
//  4. the storage bitmap against the blocks the headers claim (stage4.go);
//  5. the directory tree from the MFD down: each directory's records, each
//     entry's file, each file's back link (stage5.go);
//  6. lost files, those no directory names (stage5.go).
//
// A word on ODS-2 for a reader new to it. Block 1 is the home block, which
// says where the index file, INDEXF.SYS, is. INDEXF.SYS holds the index
// file bitmap (a bit per file number, set while the number is in use) and
// one 512-byte header per file number. A header names its file (the FID:
// number, sequence, relative volume), maps its blocks (retrieval
// pointers: a count of blocks and the logical block, LBN, they start at),
// and holds its name, owner, dates, and RMS's record attributes. A file
// whose map outgrows one header goes on in extension headers, linked from
// the primary one. BITMAP.SYS has a bit per cluster of blocks, set while
// the cluster is free. A directory is a file of 512-byte blocks of
// records, each a name and its versions' FIDs; every file's header has a
// back link, the FID of the directory that names it.
package anldisk

import (
	"fmt"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// Disk is what the engine reads a volume through: its logical blocks,
// numbered from 0, and how many there are. ods2's diskimage.Container is
// one.
type Disk interface {
	ReadBlock(lbn uint32, buf []byte) error
	Blocks() uint32
}

// Options are what the engine needs to know beyond the volume.
type Options struct {
	// Now is the time a date in the future is later than.
	Now vmstime.VMSTime

	// OpenForWrite, when not nil, says whether file fid is open for write,
	// so that its end of file, still changing, isn't checked.
	OpenForWrite func(fid ondisk.Fid) bool

	// CanRead, when not nil, says whether the user may read directory fid's
	// entries; a directory that can't be read is skipped, and then no lost
	// file is entered anywhere (NOPRIVDIRSUM).
	CanRead func(fid ondisk.Fid) bool
}

// Date names one of a header's dates, for a repair that sets it.
type Date int

// The dates stage 3 checks.
const (
	Created Date = iota
	Revised
	BackedUp
)

// RepairKind is what /REPAIR does about a finding.
type RepairKind int

// The repairs, each as the messages manual says VMS's utility makes it.
const (
	// NoRepair: the finding is reported only.
	NoRepair RepairKind = iota

	// DeleteHeader: the header is rewritten as a deleted one and its
	// index file bitmap bit cleared (BADHEADER).
	DeleteHeader

	// SetDate: the header's Date is set to now (FUTCREDAT, FUTREVDAT,
	// FUTBAKDAT).
	SetDate

	// DeleteFile: the file is deleted, its blocks freed (DELHEADER).
	DeleteFile

	// SetEndOfFile: the end of file is set to the end of the allocation,
	// EndOfFile, first free byte 0 (BADEFBLK).
	SetEndOfFile

	// SetHighBlock: the highest block is set to the allocation, HighBlock
	// (BADHIBLK).
	SetHighBlock

	// ClearExtension: File's link to its next extension header is cleared
	// (INVEXTHDR).
	ClearExtension

	// SetExtensionBacklink: extension header File's back link is set to
	// its primary header, Fid (INVEXTBACK).
	SetExtensionBacklink

	// DeleteLostExtension: lost extension header File is rewritten as
	// deleted and its bit cleared, and the blocks it maps freed
	// (LOSTEXTHDR; VMS 7.1 reported none of them, counting them in use).
	DeleteLostExtension

	// MarkFree and MarkAllocated: Count blocks from LBN are marked free
	// (ALLOCCLR, ALLOCEXT) or allocated (ALLOCSET) in the storage bitmap.
	MarkFree
	MarkAllocated

	// RemoveEntry: Name;Version is removed from directory Dir (BADDIRENT).
	RemoveEntry

	// SetBacklink: File's back link is set to directory Dir (BACKLINK).
	SetBacklink

	// EnterLost: File, Fid, is entered under Name;Version in [SYSLOST], or,
	// for a lost directory whose parent is known, in that parent, Dir
	// (LOSTHEADER).
	EnterLost

	// RewriteHome: the home block at LBN is rewritten from the valid one
	// (CHKPRIHOME, CHKALTHOME). CopyIndexHeader: INDEXF.SYS's header at LBN
	// is rewritten from its valid copy (PRIIHDBAD, ALTIHDBAD). RewriteSCB:
	// the storage control block at LBN is rebuilt from the home block
	// (CHKSCB). Stage 1's repairs, written raw.
	RewriteHome
	CopyIndexHeader
	RewriteSCB
)

// Repair is what /REPAIR does about one finding.
type Repair struct {
	Kind RepairKind

	// File is the file number repaired, Fid its FID.
	File uint32
	Fid  ondisk.Fid

	// Dir is the directory a repair changes or names.
	Dir ondisk.Fid

	// Name and Version are a directory entry's.
	Name    string
	Version uint16

	// LBN and Count are the blocks a bitmap repair changes.
	LBN, Count uint32

	// Date is SetDate's date.
	Date Date

	// EndOfFile and HighBlock are SetEndOfFile's and SetHighBlock's.
	EndOfFile, HighBlock uint32

	// Confirm says /CONFIRM asks before this repair: the bitmap repairs
	// and a lost extension header's are made without asking (the messages
	// manual: "The /CONFIRM qualifier is ignored").
	Confirm bool
}

// Finding is one problem: its ANALDISK message and the message's $FAO
// arguments, the second messages saying why (BADHEADER's BAD_MPOFFSET, for
// one), and its repair.
type Finding struct {
	Stage   int
	Ident   string
	Args    []any
	Reasons []string
	Repair  Repair

	// Status, when not 0, is a system condition shown as the second
	// message: OPENQUOTA's SS$_NOSUCHFILE.
	Status uint32

	// File is the file number the finding is about, or 0, for /LIST to
	// show a file's problems with it.
	File uint32
}

// FileInfo is a header in use, as /LIST and /USAGE show it.
type FileInfo struct {
	Fid ondisk.Fid

	// Segment is an extension header's place in its file's chain (1 for
	// the first extension), 0 for a primary header.
	Segment uint16

	// Name is the name, type, and version the header records:
	// "INDEXF.SYS;1". An extension header's is its ident area's name
	// field as it stands, each byte that isn't printable ASCII a dot, as
	// VMS's listing showed one (unconfirmed).
	Name string

	// Directory is the directory spec of the first directory found to
	// name the file ("[000000]"), or "" for a lost file.
	Directory string

	Owner ondisk.Uic

	// Allocated is the blocks allocated to the file, its headers'
	// included; Used is its blocks up to and including its end of file
	// block.
	Allocated, Used uint32
}

// Report is what Analyze found.
type Report struct {
	// Home is the volume's home block.
	Home ondisk.HomeBlock

	Findings []Finding

	// Files is every header in use, by file number: a file's primary
	// header and its extension headers each.
	Files []FileInfo

	// DirectoryErrors says stage 5 found a directory or entry it called
	// bad, so lost files aren't entered (LOSTSCAN); Unreadable, that a
	// directory couldn't be read (NOPRIVDIRSUM).
	DirectoryErrors, Unreadable bool

	// BitsToSet are the file numbers whose headers are valid but whose
	// index file bitmap bits are clear: VMS reports nothing, and /REPAIR
	// sets the bits (see checkHeaders).
	BitsToSet []uint32
}

// add records a finding.
func (r *Report) add(f Finding) { r.Findings = append(r.Findings, f) }

// FatalError is a volume the engine can't analyze at all: no valid home
// block, no index file header (FINDHOME, FINDIHD, OPENINDEX,
// OPENBITMAP). Ident is the message.
type FatalError struct {
	Ident string
	Args  []any

	// Status, when not 0, is the system condition under the message: why
	// a file couldn't be opened (SS$_NOPRIV).
	Status uint32
}

func (e *FatalError) Error() string {
	return fmt.Sprintf("anldisk: %s %v", e.Ident, e.Args)
}

// Analyze checks the volume on disk and reports what it finds. The error is
// a *FatalError for a volume too damaged to analyze, or a read error.
func Analyze(disk Disk, opts Options) (*Report, error) {
	s := &scan{disk: disk, opts: opts, report: &Report{}}

	if err := s.volume(); err != nil { // stage 1
		return nil, err
	}

	if err := s.quota(); err != nil { // stage 2
		return nil, err
	}

	if err := s.checkHeaders(); err != nil { // stage 3
		return nil, err
	}

	if err := s.bitmap(); err != nil { // stage 4
		return nil, err
	}

	if err := s.directories(); err != nil { // stages 5 and 6
		return nil, err
	}

	s.files()

	return s.report, nil
}
