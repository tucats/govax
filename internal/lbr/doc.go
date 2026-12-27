// Package lbr reads, writes, and updates VMS library files.
//
// A library is one file that holds many small files, called modules, with an
// index to find each one by name. VMS keeps several kinds of thing in
// libraries, and they all share one format:
//
//   - Object libraries (.OLB) hold object modules. The linker takes from them
//     only the modules that a program needs.
//   - Shareable image symbol table libraries, such as IMAGELIB.OLB, record
//     which shareable image defines each symbol.
//   - Macro libraries (.MLB) hold MACRO-32 macros, one in each module.
//   - Help libraries (.HLB) hold the text that HELP displays.
//   - Text libraries (.TLB) hold any text, such as include files.
//
// The LIBRARY command in package dclcmd uses this package for all of them.
// Other callers include packages asm and link (macros and object modules),
// help, and lbrrtl, which implements the LBR$ routines that a VAX program can
// call. The package works on the bytes of a library in memory. Its callers
// find, read, and write the files.
//
// # The file format
//
// A library is a sequence of 512-byte blocks, numbered from 1. A block number
// is called a VBN (virtual block number). An RFA (record file address) is a
// VBN and a byte offset, and is how one part of the file points to another.
//
//	block 1        the library header, with a descriptor for each index
//	index blocks   the indexes: B-trees that map a key to an RFA
//	data blocks    the modules, as records in chains of linked blocks
//
// Every library has an index of module names (index 1). An object library also
// has an index of the global symbols that the modules define (index 2), so
// that the linker can find the module that defines a name. In an upper-level
// index block, an entry points to a lower block and holds the highest key in
// it. In a leaf block, an entry points to the start of a module.
//
// A record is a length word and its bytes, and can continue in the next block
// of the chain. A module is a header written by the librarian, the records of
// the module, and an end-of-text record.
//
// A data-reduced library is a compressed one. Its records are encoded with
// DCX, a VMS compression facility, except for the module headers. dcx.go
// expands them. The older VMS V2 index format can be read. The VMS V1 format
// is not supported.
//
// # Three ways to use a library
//
//   - [Open] returns a [Library] for reading. [Library.Lookup] finds a module
//     by name, [Library.Module] returns its records, and [Library.List]
//     produces the listing of LIBRARY/LIST.
//   - [Create] and [Edit] return a [Builder], which holds all the modules in
//     memory. [Builder.Bytes] lays out the whole file at once. Use it to create
//     a library. The generators of the committed libraries use it too.
//   - [NewUpdater] and [OpenUpdater] return an [Updater], which changes the
//     blocks of a library in place. The LBR$ routines use it, and so does the
//     LIBRARY command when it changes a library that already exists.
//
// The builder and the updater are separate because VMS leaves different bytes
// in the two cases. A test can then compare a library from govax with one from
// VMS block by block.
//
// # Organization
//
//   - lbr.go reads the format, and dcx.go expands compressed records.
//   - write.go is the [Builder], and update.go is the [Updater].
//   - input.go splits a macro source file or an object file into modules.
//     help.go does the same for help files, and shareable.go for shareable
//     images.
//   - librarian.go holds what the LIBRARY command adds to an update, and
//     history.go the record of changes that a library keeps.
//   - list.go produces listings, match.go finds names with wildcards, and
//     info.go returns the header as the LBR$ routines report it.
//
// # Rules for maintainers
//
// A library can come from any user, and can be damaged or forged. A chain of
// blocks that loops must not make a reader run forever, so a reader limits the
// blocks that it follows by the size of the file and returns [ErrChainLoop].
// Any other bad input must also give an error and never a panic. chain_test.go
// and the fuzz test FuzzOpen enforce these rules.
//
// # Sources of the format
//
// The first version of the reader and the builder was written from the VMS
// 7.3 librarian sources, whose files some comments still name. The project no
// longer permits their use (see the clean-room rules in CLAUDE.md). A new rule
// must come from a manual or from a library that VMS wrote. testdata/help90,
// testdata/for83, and testdata/link68 hold such libraries, and the tests rebuild
// them.
//
// # Further reading
//
// Section 10 of docs/USERS-GUIDE.md describes the LIBRARY command. The phase
// documents docs/planning/PHASE-28 - MACRO32 macros.md, PHASE-30 - LINK.md, and
// PHASE-90 - VMS help.md record the evidence for the format, and PHASE-155 -
// library updates.md describes updates by several processes.
package lbr
