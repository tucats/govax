package vmsdef

// The HFS$ routines' constants (docs/planning/PHASE-156 - host file system
// library.md, D.5): an open's mode, the flags the routines take, and the
// item codes of HFS$GET_ATTRIBUTES. They are govax's own; HFSDefinitions
// names them for the definitions a program includes ($HFSDEF).
//
// The item codes have a prefix of their own, HFI$_ ("host file
// information"), as VMS keeps $GETDVI's DVI$_ items apart from the SS$_
// conditions, so that an item and a condition (HFS$_...) never share a
// name.

// An open's mode (HFS$OPEN's third argument).
const (
	HFSKRead   = 1 // HFS$K_READ: read a file that exists
	HFSKWrite  = 2 // HFS$K_WRITE: write a file whole, replacing the old one at the close
	HFSKAppend = 3 // HFS$K_APPEND: write after the end, the file made if missing
	HFSKUpdate = 4 // HFS$K_UPDATE: read and write a file that exists, in place
)

// The flags. Each routine reads those that mean something to it and
// ignores the rest.
const (
	HFSMHost      = 0x001 // HFS$M_HOST: the name is a host file, whatever it looks like (/HOST)
	HFSMNew       = 0x002 // HFS$M_NEW: HFS$K_WRITE refuses a file that exists (RMS$_FEX)
	HFSMDirect    = 0x004 // HFS$M_DIRECT: HFS$K_WRITE writes in place
	HFSMShrGet    = 0x008 // HFS$M_SHRGET: others may read the file while it is open
	HFSMShrPut    = 0x010 // HFS$M_SHRPUT: others may write it
	HFSMVariable  = 0x020 // HFS$M_VARIABLE: records are counted, not text lines
	HFSMDelete    = 0x040 // HFS$M_DELETE: HFS$CLOSE deletes the file (a write: discards it)
	HFSMDirectory = 0x080 // HFS$M_DIRECTORY: HFS$DELETE deletes an empty directory
	HFSMReplace   = 0x100 // HFS$M_REPLACE: HFS$RENAME replaces a file of the new name
	HFSMFold      = 0x200 // HFS$M_FOLD: a name not found as given is looked for regardless of case
)

// HFS$GET_ATTRIBUTES's item codes.
const (
	HFIName      = 1 // HFI$_NAME: the host path (a string)
	HFISize      = 2 // HFI$_SIZE: the size in bytes (a quadword)
	HFIBlocks    = 3 // HFI$_BLOCKS: the size in 512-byte blocks (a longword)
	HFIRevised   = 4 // HFI$_REVISED: the modification time (a quadword VMS time)
	HFIDirectory = 5 // HFI$_DIRECTORY: 1 for a directory, 0 for a file (a longword)
	HFIProtect   = 6 // HFI$_PROTECTION: the host's permission bits (a longword)
)

// HFSDefinitions are the HFS$ routines' constants and HFS's conditions by
// name, for the definitions a program includes.
var HFSDefinitions = map[string]uint32{
	"HFS$K_READ": HFSKRead, "HFS$K_WRITE": HFSKWrite, "HFS$K_APPEND": HFSKAppend, "HFS$K_UPDATE": HFSKUpdate,

	"HFS$M_HOST": HFSMHost, "HFS$M_NEW": HFSMNew, "HFS$M_DIRECT": HFSMDirect,
	"HFS$M_SHRGET": HFSMShrGet, "HFS$M_SHRPUT": HFSMShrPut, "HFS$M_VARIABLE": HFSMVariable,
	"HFS$M_DELETE": HFSMDelete, "HFS$M_DIRECTORY": HFSMDirectory, "HFS$M_REPLACE": HFSMReplace,
	"HFS$M_FOLD": HFSMFold,

	"HFI$_NAME": HFIName, "HFI$_SIZE": HFISize, "HFI$_BLOCKS": HFIBlocks,
	"HFI$_REVISED": HFIRevised, "HFI$_DIRECTORY": HFIDirectory, "HFI$_PROTECTION": HFIProtect,

	"HFS$_HOSTFILE": HFSHostFile, "HFS$_NOTHOSTFILE": HFSNotHostFile, "HFS$_ISDIR": HFSIsDir,
	"HFS$_FACILITY": HFSFacility,
}

// HFSRoutines are HFSRTL's routines, in its transfer vector's order
// (internal/hfsrtl's entries, which its tests hold to this list), for the
// compilers' declarations of them: FORTRAN's $HFSDEF declares each an
// INTEGER*4 function, and PL/I has a module of each's ENTRY
// (internal/pli/sysdef's hfs.go).
var HFSRoutines = []string{
	"HFS$IS_HOST_FILE", "HFS$PARSE", "HFS$OPEN", "HFS$CLOSE", "HFS$GET_RECORD", "HFS$PUT_RECORD",
	"HFS$READ", "HFS$WRITE", "HFS$READ_BLOCK", "HFS$WRITE_BLOCK", "HFS$GET_POSITION",
	"HFS$SET_POSITION", "HFS$FLUSH", "HFS$GET_ATTRIBUTES", "HFS$DELETE", "HFS$RENAME",
	"HFS$CREATE_DIRECTORY", "HFS$SEARCH", "HFS$SEARCH_END", "HFS$GET_ERROR",
}
