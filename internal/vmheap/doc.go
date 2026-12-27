// Package vmheap implements the memory allocators beneath the VMS run-time
// library: a pool of pages, and zones that divide pages into blocks.
//
// A VMS program allocates memory by calling the LIB$ routines, such as
// LIB$GET_VM. internal/librtl contains those routines, internal/corevms connects
// them to the address space of a process, and this package decides which
// addresses they return. The package is plain Go. Every address is a uint32, and
// nothing here reads or writes the memory that it manages, so the allocators can
// be tested without a VAX.
//
// # Background
//
// Chapter 5 of the LIB$ manual for VMS 5.0 describes three levels of memory
// allocation, each built on the one below:
//
//   - The system services. $EXPREG adds pages of 512 bytes at the end of P0, the
//     region of a process that holds its program and data.
//   - The page routines, LIB$GET_VM_PAGE and LIB$FREE_VM_PAGE. They keep one
//     pool of pages for the process, reuse pages that were freed, and call
//     $EXPREG when no free pages fit. [PagePool] is this level.
//   - The heap routines, LIB$GET_VM and LIB$FREE_VM. They allocate blocks of any
//     size from a zone. A zone obtains pages in contiguous groups, called areas,
//     and divides them into blocks. [Zone] is this level.
//
// A program can create zones of its own with [Attributes] that suit it, and can
// free a whole zone in one call. Each zone uses one [Algorithm]. FirstFit takes
// the lowest free space that is large enough. The other three (QuickFit,
// FrequentSizes, and FixedSize) also keep lookaside lists, which hold freed
// blocks of particular sizes so that they can be reused quickly.
//
// # Sources of pages
//
// A PagePool obtains new pages from a [Region], which in govax is the P0 region
// of the process. A Zone obtains its areas from a [Pages] value. That value is
// usually the PagePool. It is a [Borrowed] when the program supplied its own
// routines to allocate and free pages. The pool records the pages that a zone
// holds, so that a program cannot free them separately with LIB$FREE_VM_PAGE.
//
// # Bookkeeping
//
// VMS keeps its record of free memory inside the free memory. This package keeps
// all its records in Go. A program that writes past the end of its block
// therefore damages only its own data, never the heap.
//
// Free space is kept as lists of address ranges, sorted by address. A range that
// is freed is merged with its neighbors on both sides, so free space never stays
// split into pieces that could be one. A block on a lookaside list is the
// exception, because it stays whole until it is reused.
//
// # Files
//
// The files are pages.go (PagePool), borrowed.go (Pages and Borrowed), zone.go
// (Zone), report.go (the data for LIB$SHOW_VM_ZONE and LIB$VERIFY_VM_ZONE), and
// check.go. This file also defines the errors, which the run-time library
// converts to VMS condition values.
//
// # Rules for maintainers
//
// [PagePool.Check] and [Zone.Check] verify every list and the accounting, and
// their comments state the invariants. The tests call them after operations, and
// new code must keep them true.
//
// The addresses that an allocator returns are visible to programs. Do not change
// the order in which it finds blocks for the sake of speed. The tests in
// vms71_test.go hold the package to the behavior that VMS 7.1 showed in the probe
// testdata/lib59.
//
// The design is in docs/planning/PHASE-59 - LIB VM zones.md.
package vmheap

import (
	"errors"
	"fmt"
)

// PageSize is the VAX page: 512 bytes.
const PageSize = 512

// The errors the pool and zones report. The RTL routines turn them into
// their condition values (LIB$_BADBLOSIZ, LIB$_BADBLOADR,
// LIB$_INSVIRMEM, LIB$_PAGLIMEXC).
var (
	// ErrBadSize is a size of zero (a block or page count must be
	// positive), or more than a fixed-size zone's blocks hold.
	ErrBadSize = errors.New("vmheap: bad block size")

	// ErrBadAddress is an address that isn't the start of an allocated
	// block, or pages that aren't allocated (never, or freed already).
	ErrBadAddress = errors.New("vmheap: bad block address")

	// ErrNoMemory means the region can't supply the pages a request
	// needs. Nothing is allocated in part.
	ErrNoMemory = errors.New("vmheap: insufficient virtual memory")

	// ErrBadAttributes is a zone's attributes breaking their rules
	// (NewZone). The RTL reports LIB$_INVARG.
	ErrBadAttributes = errors.New("vmheap: bad zone attributes")

	// ErrPageLimit means a request would take a zone past its page
	// limit. Nothing is allocated.
	ErrPageLimit = errors.New("vmheap: zone's page limit exceeded")

	// ErrFreedAgain is a block freed while it waits on a lookaside list,
	// freed already. The zone is left as it was. The 5.0 LIB$ manual
	// (chapter 6) says VMS returns SS$_NORMAL then, its lists damaged;
	// the RTL returns SS$_NORMAL too, and damages the list as VMS does
	// (Zone.FreeAgain).
	ErrFreedAgain = errors.New("vmheap: block freed already")

	// ErrDoubleFree is bytes freed that are free already, in an area's
	// free space: ErrBadAddress to the RTL (LIB$_BADBLOADR), but a call
	// VMS 7.1 counts, where it doesn't count a free of bytes outside the
	// zone's areas (testdata/lib59). It wraps ErrBadAddress.
	ErrDoubleFree = fmt.Errorf("%w: freed already", ErrBadAddress)
)

// span is the address range [start, end): start is its first byte, end
// the byte after its last.
type span struct {
	start, end uint32
}

func (s span) size() uint32 {
	return s.end - s.start
}

// alignUp rounds n up to a multiple of align, a power of 2.
func alignUp(n, align uint32) uint32 {
	return (n + align - 1) &^ (align - 1)
}

// isPowerOf2 reports whether n is 1, 2, 4, 8, ...
func isPowerOf2(n uint32) bool {
	return n != 0 && n&(n-1) == 0
}
