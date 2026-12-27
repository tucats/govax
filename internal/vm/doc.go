// Package vm implements the memory of the emulated VAX: physical memory, the
// translation of virtual addresses, the caches that make translation fast, and
// the typed loads and stores that the rest of govax uses.
//
// The central type is [Memory]. It owns the bytes of RAM. It does not own the
// registers that control translation, so nearly every method takes a
// *registers.CPU as its first parameter. internal/cpu calls the package for
// every instruction, and the console, the debugger, and the VMS services in
// internal/corevms call it to read and write the memory of programs. The
// package knows nothing of instructions or of VMS. VMS paging plugs in through
// an interface that is described below.
//
// # Virtual addresses
//
// A program on a VAX does not use the addresses of physical RAM. It uses
// virtual addresses, 32-bit numbers that the processor translates into physical
// addresses at each access. Translation gives each process an address space of
// its own, protects the operating system from programs, and lets pages of memory
// move to disk and back without the program noticing.
//
// The top two bits of a virtual address select one of four regions:
//
//	00 -- P0, the program region: the code and data of a program, which
//	      grows upward
//	01 -- P1, the control region: the user stack, which grows downward, and
//	      data that VMS keeps for the process
//	10 -- S0, the system region: the operating system, the same in every
//	      process
//	11 -- S1, reserved by the architecture. Every access to it fails.
//
// Memory is divided into pages of 512 bytes. A page of physical memory is
// called a page frame, or a frame, and its number is a page frame number (PFN).
// Each region has a page table, an array of 32-bit page table entries (PTEs)
// with one entry for each virtual page. A [PTE] holds the frame of the page,
// whether the page is valid (present in memory), whether it was modified, and a
// [Protection] code. The code states which access modes (kernel, executive,
// supervisor, and user) can read and write the page.
//
// # Translation
//
// [Memory.Translate] performs the following steps, and it is the best place to
// begin reading the code:
//
//  1. If the MAPEN register is 0, mapping is off, and the address is already
//     physical.
//  2. Split the address into a region, a page number, and an offset within the
//     page.
//  3. Compare the page number with the length register of the region (P0LR,
//     P1LR, or SLR).
//  4. Read the PTE, through the base register of the region (P0BR, P1BR, or
//     SBR). The tables of P0 and P1 are themselves at S0 virtual addresses, so
//     the address of such a PTE is translated first.
//  5. Check the protection against the current access mode.
//  6. If the page is not valid, try to bring it in.
//  7. On the first write to a page, set the modify bit in the PTE.
//  8. Combine the frame number with the offset.
//
// A failure is a [TranslationFault]. Its Mask is the reason mask that the
// architecture passes to an exception handler. An address with no memory behind
// it is a [PhysicalAddressError]. internal/cpu converts both into VAX
// exceptions.
//
// # The right method for an access
//
// Several families of methods read and write memory, and the choice between
// them matters:
//
//   - LoadLongword, StoreByte, and similar methods act as the running process
//     does. They use the current access mode and can bring a page in.
//   - FetchByte, FetchWord, and FetchLongword read the instruction stream. Only
//     the instruction decoder uses them.
//   - LoadIn, StoreIn, and the other methods that end in In act on the process
//     that an [AddressSpace] names. Use them to reach a process that is not
//     running. They check protection as kernel mode, and they do not use the
//     caches.
//   - ProbeAccess and ProbeTranslate ask whether an access is allowed.
//     ProbeAccess never brings a page in, and ProbeTranslate never expands the
//     user stack.
//   - LookupPTE and StorePTE read and change a page table entry itself.
//   - LoadPhysical and StorePhysical use physical addresses. The processor reads
//     a few structures this way, such as the process control block.
//
// # Caches
//
// Three caches hold the results of recent translations. They affect only speed:
//
//   - The translation buffer (TB) has 128 entries, 32 for each region (tb.go).
//   - The sequential translation cache (STC) is a single entry in front of the
//     TB, for the page of the last access (tb.go).
//   - The instruction-fetch window holds the page that the program is executing,
//     so that data accesses cannot evict it (fetch.go).
//
// A cached translation is wrong as soon as anything that it depends on changes.
// Code that changes a page table entry must use StorePTE, which empties the
// matching entry, or call InvalidatePage or InvalidateTB. Code that changes the
// access mode of the CPU must call InvalidateProtection. Code that switches
// processes must call InvalidateProcessTB. A missing call causes errors that
// appear far from their cause.
//
// # Invalid pages and the pager
//
// An invalid PTE does not mean that the access is an error. It can also record
// where the contents of the page are. pager.go describes the forms, such as a
// page of a file, a block of the page file, a page in transition, and a page of
// zeros.
//
// The operating system installs a [Pager] with [Memory.SetPager]. Translate
// calls it for each invalid page that the access mode is allowed to touch, and
// the pager returns a valid PTE or refuses. internal/corevms provides the pager.
// Without one, every invalid page becomes a page of zeros. A second hook,
// [Memory.SetStackExpander], lets VMS extend the user stack when a program
// touches the space below it.
//
// # Page frames
//
// A [FrameAllocator] hands out the frames (frames.go). When VMS paging is off,
// it is a bitmap. When paging is on, it is the page frame database of
// internal/paging. INITIALIZE/MEMORY makes the choice through
// [Memory.SetPaging].
//
// With paging on, the pager can take a frame away from a page to reuse it. An
// instruction that has translated an address must not lose the frame before it
// finishes. The engine therefore calls [Memory.BeginInstruction] at each
// instruction, and the pager asks [Memory.TranslatedThisInstruction] before it
// takes a frame.
//
// # Files
//
// The files are as follows:
//
//   - memory.go: physical memory, and the claiming of frames.
//   - pte.go: page table entries and protection codes.
//   - translate.go: translation, probes, and access to PTEs.
//   - storage.go: loads and stores by size, including accesses that cross a
//     page boundary.
//   - space.go: access to the memory of another process.
//   - tb.go and fetch.go: the caches.
//   - pager.go and frames.go: invalid pages and page frames.
//
// # Concurrency
//
// A Memory has no locks. It belongs to the goroutine that runs its engine.
//
// # Testing
//
// The unit tests build small page tables by hand. TestFetchMatchesLoad compares
// the fetch window with ordinary loads, and TestProtGrantsMatchesAllows compares
// the table of access rights in the TB with the protection rules.
//
// # Further reading
//
// Section 5 of docs/VAX-VMS-INTERNALS.md covers memory with worked examples,
// and section 6 covers paging. Study 1 in docs/PERFORMANCE.md explains the fetch
// window.
package vm
