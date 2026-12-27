package rms

import "github.com/tucats/govax/internal/vmsdef"

// This file defines the real, literal RMS$_ completion-status values that
// this package's service handlers write into a FAB's or RAB's status
// fields (fabSTS/fabSTV, rabSTS/rabSTV — see fab.go/rab.go) after every
// call.
//
// # Why these have to be the *real* VMS values
//
// A real, unmodified VAX/VMS program checks the status a system service
// returns against symbolic names like RMS$_NORMAL or RMS$_EOF, which its
// compiler or assembler has already turned into specific fixed numbers
// before govax ever sees the resulting binary. If this package invented
// its own numbering instead of using VMS's real ones, a real program's
// "if status is RMS$_EOF, stop reading" check would silently never match,
// even though this package's own Go-side error handling looked
// internally consistent. So — unlike, say, the small integer file-handle
// numbers ifi.go's FileTable hands out, which are purely this package's
// own bookkeeping and never need to match anything else — these numbers
// are not this project's to choose.
//
// The RMS$_ statuses are VMS's RMS facility's, a numbering apart from the
// system services' SS$_ ones, which internal/corevms uses; keeping them
// apart makes it hard to write an SS$_ number into an RMS$_ field or the
// other way round.
//
// # Where these numbers come from
//
// The values below are the real, literal $RMSDEF completion codes. Read
// from internal/vmsdef.Symbols (Phase 24, docs/planning/PHASE-24 - RAB and FAB.md
// — the complete 267-entry RMS$_ table, machine-generated from VMS 7.3's
// rmsdef.h) rather than their own literal copies; cross-checked one-for-one
// against the values this file carried before that migration, which were
// themselves cross-checked directly against a real VAX/VMS 7.3 system's
// own rmsdef.h during Phase 22's implementation
// (docs/planning/PHASE-22 - ODS2.md) — not derived from reference/eVAX (which
// has no RMS$_ status table at all; its rms.c only ever returns the generic
// SS$_NORMAL) and not guessed. Only the statuses the handlers use are named
// here and beside them; the full set is in internal/vmsdef.Symbols.
var (
	// rmsNormal is RMS$_NORMAL (== RMS$_SUC): ordinary success. This is
	// the value storeStatus (below) writes for every call that completed
	// with nothing to report.
	rmsNormal = vmsConst("RMS$_NORMAL")

	// rmsCreated is RMS$_CREATED: an alternate *success* status (not an
	// error!) SYS$CREATE returns to specifically say "a new file was
	// created" — as opposed to, say, SYS$OPEN's ordinary RMS$_NORMAL for
	// opening one that already existed. A real VAX program can tell
	// these apart if it cares to.
	rmsCreated = vmsConst("RMS$_CREATED")

	// rmsSupersede is RMS$_SUPERSEDE, another success: $CREATE with FOP
	// SUP replaced an existing file of the same name and version.
	rmsSupersede = vmsConst("RMS$_SUPERSEDE")

	// rmsEOF is RMS$_EOF: SYS$GET returns this once a sequential file's
	// records have all been read — the RMS equivalent of Go's io.EOF.
	rmsEOF = vmsConst("RMS$_EOF")

	// rmsTerminatorNotStandard is RMS$_TNS, a warning: a terminal $GET
	// whose buffer filled before a line's end, the record what it holds.
	rmsTerminatorNotStandard = vmsConst("RMS$_TNS")

	// rmsFileExists is RMS$_FEX: the target of SYS$CREATE already
	// exists and the caller didn't ask to supersede it.
	rmsFileExists = vmsConst("RMS$_FEX")

	// rmsFileLocked is RMS$_FLK: the target file is already open in a
	// way that conflicts with the requested access (real VMS's file-
	// sharing rules — see FAB$B_SHR in fab.h/the RMS manual).
	rmsFileLocked = vmsConst("RMS$_FLK")

	// rmsNotAtEOF is RMS$_NEF: a sequential $PUT on a stream that isn't
	// at the end of the file.
	rmsNotAtEOF = vmsConst("RMS$_NEF")

	// rmsRecordLocked is RMS$_RLK, a record another stream has locked;
	// rmsOKRecordLocked RMS$_OK_RLK, a record read with a query lock that
	// another stream holds; rmsRecordNotLocked RMS$_RNL, $FREE or
	// $RELEASE with nothing to unlock (recordlock.go). rmsInvalidISI is
	// RMS$_ISI, a RAB connected to no stream.
	rmsRecordLocked    = vmsConst("RMS$_RLK")
	rmsOKRecordLocked  = vmsConst("RMS$_OK_RLK")
	rmsRecordNotLocked = vmsConst("RMS$_RNL")
	rmsInvalidISI      = vmsConst("RMS$_ISI")

	// rmsOKWaited is RMS$_OK_WAT, a record a $GET had to wait for
	// (RAB$V_WAT); rmsOKAlreadyLocked RMS$_OK_ALK, a record the stream
	// had locked already.
	rmsOKWaited        = vmsConst("RMS$_OK_WAT")
	rmsOKAlreadyLocked = vmsConst("RMS$_OK_ALK")

	// The record operations' own failures (stream.go, Phase 49):
	// rmsFACNotAllowed is RMS$_FAC, an operation the file wasn't opened
	// for (FAB$B_FAC); rmsNoCurrent RMS$_CUR, $UPDATE or $TRUNCATE with
	// no current record; rmsInvalidRFA RMS$_RFA, an RFA that names no
	// record; rmsTimedOut RMS$_TMO, a record lock not granted within
	// RAB$B_TMO's seconds, or a terminal $GET whose time between keys
	// ran out (terminal.go).
	rmsFACNotAllowed = vmsConst("RMS$_FAC")
	rmsNoCurrent     = vmsConst("RMS$_CUR")
	rmsInvalidRFA    = vmsConst("RMS$_RFA")
	rmsTimedOut      = vmsConst("RMS$_TMO")

	// rmsExEnqLm is RMS$_EXENQLM: a record lock past the job's ENQLM
	// quota.
	rmsExEnqLm = vmsConst("RMS$_EXENQLM")

	// rmsDeadlock is RMS$_DEADLOCK: a record lock wait refused to break
	// a deadlock.
	rmsDeadlock = vmsConst("RMS$_DEADLOCK")

	// rmsFileNotFound is RMS$_FNF: SYS$OPEN's target file spec doesn't
	// exist. Also the natural error for looking a name up in an
	// ods2 volume.Directory and not finding it.
	rmsFileNotFound = vmsConst("RMS$_FNF")

	// rmsPrivilegeViolation is RMS$_PRV: the caller lacks the access
	// (real VMS file protection, or in this phase's simpler terms:
	// asking to write through a device mounted read-only) needed for
	// the requested operation.
	rmsPrivilegeViolation = vmsConst("RMS$_PRV")

	// rmsRecordNotFound is RMS$_RNF: a requested record doesn't exist
	// (never was in the file, or has been deleted). Not reachable by
	// this phase's sequential-only SYS$GET (which only ever advances
	// forward until EOF), but named here since a well-formed status
	// table should include it alongside rmsEOF for future indexed/
	// keyed-access work.
	rmsRecordNotFound = vmsConst("RMS$_RNF")

	// rmsDeviceNotReady is RMS$_DNR: the target device isn't ready —
	// this phase's handlers use it when a file spec names a device that
	// has no volume currently mounted on it at all (see mount.go's
	// MountTable.Lookup).
	rmsDeviceNotReady = vmsConst("RMS$_DNR")

	// rmsDeviceError is RMS$_DEV: a generic device error, for problems
	// this phase's handlers can detect but that don't fit one of the
	// more specific codes above (for instance, an ods2 volume/diskimage
	// call failing for a reason that isn't "not found" or "locked").
	rmsDeviceError = vmsConst("RMS$_DEV")

	// rmsACPLookupFailed is RMS$_FND, "ACP file or directory lookup
	// failed": a tape set's lookup whose volume the operator refused
	// (rmstape.go's tapeACPStatus).
	rmsACPLookupFailed = vmsConst("RMS$_FND")

	// rmsInvalidIFI is RMS$_IFI: the IFI (internal file index) a call
	// supplied doesn't identify a currently open file — this package's
	// own ifi.go FileTable.Lookup failing is reported this way.
	rmsInvalidIFI = vmsConst("RMS$_IFI")

	// rmsInvalidOrg is RMS$_ORG: the FAB's FAB$B_ORG (fab.go's fabORG)
	// named no organization RMS has (sequential, relative, indexed).
	rmsInvalidOrg = vmsConst("RMS$_ORG")

	// rmsInvalidRAC is RMS$_RAC: the RAB's RAB$B_RAC (rab.go's rabRAC)
	// named a record access mode the file or device can't be read by
	// (keyed access to a stream file, anything but sequential access to
	// a terminal or mailbox), or no mode at all.
	rmsInvalidRAC = vmsConst("RMS$_RAC")

	// rmsInvalidRFM is RMS$_RFM: the FAB's FAB$B_RFM (fab.go's fabRFM)
	// named a record format SYS$CREATE doesn't recognize.
	rmsInvalidRFM = vmsConst("RMS$_RFM")

	// rmsInvalidVersion is RMS$_VER: a file specification's version field
	// (the text after ';') isn't a version: a number from -32767 to 32767,
	// where 0 or none is the highest version and -n the nth below it
	// (namopen.go's lookupVersion). Wildcard versions are $SEARCH's.
	rmsInvalidVersion = vmsConst("RMS$_VER")

	// rmsInvalidRLF is RMS$_RLF: a NAM's NAM$L_RLF names a block that
	// isn't a NAM.
	rmsInvalidRLF = vmsConst("RMS$_RLF")

	// rmsMarkDeleteFailed is RMS$_MKD: the ACP couldn't mark the file for
	// deletion (a directory that still has entries, SS$_DIRNOTEMPTY).
	rmsMarkDeleteFailed = vmsConst("RMS$_MKD")
	ssDirNotEmpty       = vmsConst("SS$_DIRNOTEMPTY")

	// rmsRecordTooBig is RMS$_RSZ: a SYS$PUT record was longer than the
	// file's own declared maximum record size (fab.go's fabMRS).
	rmsRecordTooBig = vmsConst("RMS$_RSZ")

	// rmsInvalidMRS is RMS$_MRS: a FIX file with no record size, or one
	// past maxFixedRecord.
	rmsInvalidMRS = vmsConst("RMS$_MRS")

	// rmsRecordTruncated is RMS$_RTB, a warning: a SYS$GET record was
	// longer than the caller's user buffer (RAB$W_USZ), so only the part
	// that fits was stored, and RAB$L_STV holds the record's whole size
	// (the message's "!UL byte record too large for user's buffer").
	rmsRecordTruncated = vmsConst("RMS$_RTB")

	// rmsInvalidUBF and rmsInvalidUSZ are RMS$_UBF and RMS$_USZ: a
	// SYS$GET's user buffer (RAB$L_UBF) is missing, or its size
	// (RAB$W_USZ) is 0. "The Get service always requires the presence of
	// a user record area" (OpenVMS RMS Reference Manual, $GET).
	rmsInvalidUBF = vmsConst("RMS$_UBF")
	rmsInvalidUSZ = vmsConst("RMS$_USZ")

	// rmsSystemError is RMS$_SYS: RMS's catch-all "the underlying
	// system/device reported an error" code, used when an ods2 call
	// fails for a reason this package's handlers can't map onto any
	// more specific RMS$_ value above.
	rmsSystemError = vmsConst("RMS$_SYS")

	// rmsXABNotFound is RMS$_XNF, "required XAB not found": RAB$V_ETO
	// with no XABTRM (eto.go).
	rmsXABNotFound = vmsConst("RMS$_XNF")

	// rmsLogicalNameError is RMS$_LNE: the file specification's logical
	// names couldn't be translated — a circular definition, or more than
	// lnm.MaxDepth levels (docs/planning/PHASE-25 - logical names.md).
	rmsLogicalNameError = vmsConst("RMS$_LNE")

	// The statuses SYS$RENAME (rename.go) adds, in the order its doc
	// comment lists the checks that return them.

	// rmsInvalidFAB is RMS$_FAB: the block passed as a FAB isn't one
	// (FAB$B_BID is wrong); rmsInvalidBLN is RMS$_BLN: it's too short
	// (FAB$B_BLN).
	rmsInvalidFAB = vmsConst("RMS$_FAB")
	rmsInvalidBLN = vmsConst("RMS$_BLN")

	// rmsWildcardError is RMS$_WLD: a wildcard in a file specification
	// for a service that works on exactly one file.
	rmsWildcardError = vmsConst("RMS$_WLD")

	// rmsRecordSize is RMS$_RSZ: a record of a size the file can't take,
	// such as a short record in a file of fixed-length records.
	rmsRecordSize = vmsConst("RMS$_RSZ")

	// rmsWriteLocked is RMS$_WLK: a file to be made or written on a
	// device mounted read-only.
	rmsWriteLocked = vmsConst("RMS$_WLK")

	// rmsRecordError is RMS$_RER: a record that can't be read, such as a
	// tape block whose D records' counts don't parse.
	rmsRecordError = vmsConst("RMS$_RER")

	// rmsInvalidOperation is RMS$_IOP: an operation the device can't do,
	// such as renaming the terminal.
	rmsInvalidOperation = vmsConst("RMS$_IOP")

	// rmsDirNotFound is RMS$_DNF: the directory a file specification
	// names doesn't exist.
	rmsDirNotFound = vmsConst("RMS$_DNF")

	// rmsSyntaxError is RMS$_SYN: a file specification that can't be
	// parsed.
	rmsSyntaxError = vmsConst("RMS$_SYN")

	// rmsFileNameError is RMS$_FNM: a file specification with no file
	// name where one is required.
	rmsFileNameError = vmsConst("RMS$_FNM")

	// rmsInvalidDirRename is RMS$_IDR: renaming a directory into itself
	// or one of its own subdirectories.
	rmsInvalidDirRename = vmsConst("RMS$_IDR")

	// rmsRemoveFailed, rmsEnterFailed, and rmsReenterFailed are RMS$_RMV,
	// RMS$_ENT, and RMS$_REENT: the file system (the ACP) failed to remove
	// the old directory entry, failed to enter the new one (the old one
	// was put back), or failed both to enter the new one and to put the
	// old one back -- the file has no name. The first two carry the file
	// system's own SS$_ reason in STV.
	rmsRemoveFailed  = vmsConst("RMS$_RMV")
	rmsEnterFailed   = vmsConst("RMS$_ENT")
	rmsReenterFailed = vmsConst("RMS$_REENT")

	// SS$_ values the file system reports, which an RMS$_RMV/RMS$_ENT
	// carries in STV: the volume is write-locked (mounted read-only), the
	// file's access conflicts with another's (RMS$_FLK's STV), the name
	// and version are already in the directory, the version is out of
	// range. ssInsufficientArgs is SS$_INSFARG, a service called with
	// too few arguments, returned in R0 alone.
	ssWriteLocked       = ssConst("SS$_WRITLCK")
	ssAccessConflict    = ssConst("SS$_ACCONFLICT")
	ssDuplicateFileName = ssConst("SS$_DUPFILENAME")
	ssBadFileVersion    = ssConst("SS$_BADFILEVER")
	ssInsufficientArgs  = ssConst("SS$_INSFARG")

	// Name processing's failures (docs/planning/PHASE-33 - NAM and XAB.md): a
	// block passed as a NAM isn't one (RMS$_NAM), a directory, type, or device
	// that isn't well formed (RMS$_DIR, RMS$_TYP, RMS$_DEV), and an expanded or
	// resultant string too long for its buffer (RMS$_ESS, RMS$_RSS).
	rmsInvalidNAM = vmsConst("RMS$_NAM")
	rmsDirError   = vmsConst("RMS$_DIR")
	rmsTypeError  = vmsConst("RMS$_TYP")
	rmsESSError   = vmsConst("RMS$_ESS")

	// rmsInvalidXABCode is RMS$_COD: a XAB whose type code isn't one.
	rmsInvalidXABCode = vmsConst("RMS$_COD")

	// rmsInvalidXAB is RMS$_XAB: a XAB shorter than its type's length;
	// rmsDuplicateXAB is RMS$_IMX: a second XAB of a type there can be
	// only one of.
	rmsInvalidXAB   = vmsConst("RMS$_XAB")
	rmsDuplicateXAB = vmsConst("RMS$_IMX")
	rmsRSSError     = vmsConst("RMS$_RSS")

	// $SEARCH's: no more files match (RMS$_NMF), a search with no
	// expanded string to work from (RMS$_ESL), and a WCC that names no
	// context (RMS$_WCC).
	rmsNoMoreFiles = vmsConst("RMS$_NMF")
	rmsInvalidESL  = vmsConst("RMS$_ESL")
	rmsInvalidWCC  = vmsConst("RMS$_WCC")

	// SS$_ values name processing reports in STV: no such device, no
	// such directory or file, and no more files.
	ssNoSuchDevice = ssConst("SS$_NOSUCHDEV")
	ssNoSuchFile   = ssConst("SS$_NOSUCHFILE")
	ssNoMoreFiles  = ssConst("SS$_NOMOREFILES")

	// XABPRO's ACL status: an empty ACL ($OPEN), or success.
	ssNormal   = ssConst("SS$_NORMAL")
	ssACLEmpty = ssConst("SS$_ACLEMPTY")
)

// ssConst looks up name in internal/vmsdef.Symbols, VMS's $SSDEF
// system-service statuses, panicking if it's missing -- vmsConst's
// programming-error guard for the other table.
func ssConst(name string) uint32 {
	v, ok := vmsdef.Symbols[name]
	if !ok {
		panic("rms: no SS$ status named " + name)
	}

	return v
}

// storeStatus writes sts into a control block's status field and clears
// its status value — fabSTS/fabSTV for a FAB, rabSTS/rabSTV for a RAB
// (fab.go/rab.go); base is the block's own VAX address, stsOffset/stvOffset
// are whichever pair applies — and returns sts unchanged as its own first
// result. The STV is RMS's secondary information, 0 unless a service sets it
// after (VMS's RMS$_EOF and RMS$_FAC have none, as VMS's FORTRAN run-time
// library's ERRSNS showed, testdata/for80). That lets
// a handler end a failing branch with a single line like
//
//	return storeStatus(ctx, fabAddr, fabSTS, fabSTV, rmsFileNotFound)
//
// and have sts become both the FAB/RAB's own recorded completion status
// AND the value the calling VAX program sees in R0 (this package's
// handlers return that same (uint32, error) shape services.ServiceFunc
// expects; internal/corevms/rms.go registers them). This mirrors real RMS, where a call's completion code is
// always both of those things at once, never just one: an unmodified VAX
// program is free to check either R0 right after the call, or FAB$L_STS
// later, and both always agree.
func storeStatus(ctx *Context, base, stsOffset, stvOffset uint32, sts uint32) (uint32, error) {
	if err := ctx.storeLongword(base+stsOffset, sts); err != nil {
		return 0, err
	}

	if err := ctx.storeLongword(base+stvOffset, 0); err != nil {
		return 0, err
	}

	return sts, nil
}
