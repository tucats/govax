// Package paging implements the bookkeeping beneath VMS paging: the page frame
// database with its page lists, the working set list of each process, and the
// allocation map of the page file.
//
// The package is plain Go with no CPU and no memory of its own, so its rules can
// be tested without a VAX. It does not know the layout of a page table entry,
// and it never reads or writes a page. internal/vm uses the database to
// allocate page frames, and internal/corevms, which contains the pager, drives
// everything else.
//
// # Background
//
// The physical memory of a VAX is divided into page frames of 512 bytes,
// numbered from 0. The number of a frame is its page frame number (PFN). A
// valid page table entry (PTE) holds the PFN of the frame that holds a virtual
// page. If a program touches a page whose PTE is not valid, the processor takes
// a page fault, and VMS finds the contents of the page and a frame to put them
// in.
//
// Memory is limited, so VMS limits the number of valid pages that each process
// can have. Those pages are the working set of the process. When the working
// set is full, a fault on a new page removes an old one.
//
// The rules come from *VAX/VMS Internals and Data Structures* (Kenah and Bate),
// chapters 14 to 16. Section numbers in the comments of this package refer to
// that book.
//
// # The page frame database
//
// VMS keeps one record for each frame, the PFN database, to answer the questions
// that PTEs cannot. The record states which virtual page uses the frame, where
// the contents of the page come from and return to (its backing store), whether
// it was written since it was last saved, and how many reasons there are to keep
// it. [Database] is this database, and [Entry] is one record. A frame moves
// through it as follows:
//
//   - A frame that holds a valid page of some process is active. Its reference
//     count is the number of reasons to keep it. Being in a working set is one
//     reason. For a page that processes share, the share count (the number of
//     processes that map it) adds one more.
//   - When the last reason ends, Release puts the frame at the tail of one of
//     two lists. The frame goes to the free page list if its contents are safe
//     on backing store, or to the modified page list if they must be written
//     first. The frame keeps its contents and its tie to the virtual page. The
//     PTE of the page takes the transition form, which holds the PFN with the
//     valid bit clear.
//   - A fault on a page in transition takes the frame off its list, with no
//     I/O. This is called a soft fault. Reclaim does it.
//   - Allocate takes a new frame from the head of the free list, so the frames
//     that were released longest ago are reused first. If the frame is still
//     tied to a virtual page, Allocate first breaks the tie through the
//     [TieBreaker] that the caller installed. The PTE of that page then returns
//     to its backing store form, and the next fault on the page reads it back.
//   - Delete handles a frame whose virtual page is deleted. The frame loses its
//     tie and goes to the head of the free list, because no fault can need it
//     again.
//   - The modified page writer (mpw.go in internal/corevms) writes frames of the
//     modified list to their backing store. ModifiedFrames lists them in order,
//     and Cleaned moves each one to the free list, where a soft fault can still
//     find it.
//
// # The working set list
//
// [WorkingSet] is the list of valid pages of one process. When the list is
// full, Add chooses a page to remove. The rule is first in, first out, with
// exceptions that depend on the [Conditions] that the caller supplies. Pages
// that a program locked are never removed. The list grows and shrinks between
// the [Bounds] of the process, which come from its quotas. The caller converts
// each removed page into a transition PTE and a released frame.
//
// # The page file map
//
// Some pages have no file of their own, such as a page of zeros that a program
// has written. They are saved in the page file. [PageFileMap] records which
// blocks of that file are in use. It looks for runs of adjacent blocks, so that
// one write can save several pages, and it reports a [Warning] when the file is
// 65 percent and 90 percent full.
//
// # Differences from VMS
//
// The database lives in Go, not in VAX memory, because no program depends on
// its layout. The package also omits the following parts of VMS:
//
//   - The states for a read or a write in progress, the release-pending state,
//     and the collided-page bit. A page fault in govax completes its I/O before
//     the instruction continues, so no frame ever waits for I/O.
//   - The bad page list, because the memory of govax has no bad pages.
//   - The working set list index of each frame. A WorkingSet finds the entry of
//     a page by its address.
//
// # Rules for maintainers
//
// [Database.Check], [WorkingSet.Check], and [PageFileMap.Check] verify the
// invariants of each structure and return the first one that is broken. The
// comment on each lists them. The tests call Check after operations, and
// TestRandomOperations applies random sequences of operations. A new operation
// needs the same treatment. The package has no locks, because one goroutine runs
// every process.
//
// # Further reading
//
// Section 6 of docs/VAX-VMS-INTERNALS.md explains paging as a whole. The design
// decisions are in docs/planning/PHASE-62 - VMS paging.md, PHASE-63 - working
// sets.md, and PHASE-64 - page file.md.
package paging
