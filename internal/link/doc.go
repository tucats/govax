// Package link implements the VAX linker. It builds an executable image or a
// shareable image from object modules, as the VMS LINK command does.
//
// An assembler or compiler translates one source file at a time. The object
// module that it produces has code whose addresses are not chosen yet, and
// calls to routines that it knows only by name. A linker reads all the modules
// of a program, assigns an address to everything, finds the definition of each
// name, and writes a file that can be loaded and run. VMS calls that file an
// image (.EXE).
//
// The main caller is the LINK command in package dclcmd. The packages that
// build the committed images call [Link] too (package rtlbuild). This package
// reads modules through package obj, so it links modules from govax and from
// real VMS compilers alike. It does not open files. The caller passes the
// modules, and supplies the libraries as symbol sources.
//
// # Terms
//
//   - A program section, or psect, is a named region of code or data. Several
//     modules can contribute to one psect.
//   - A global symbol is a name that one module defines and others can use.
//   - An image section is a run of pages that the system maps with one
//     protection. It holds the psects that have the same attributes.
//   - A cluster is a group of input files that the linker lays out together.
//     Most programs have only the default cluster.
//   - A shareable image is a library of routines in an image of its own. A
//     program refers to its routines, and does not copy them.
//   - The image activator is the part of VMS that loads an image to run it. In
//     govax it is in package machine.
//
// # The steps of a link
//
// [Link] follows chapter 6 of the VMS 5.0 Linker Utility Manual:
//
//  1. Pass 1 reads the symbol directory of each module, cluster by cluster. It
//     collects the psects, and the global symbols that each module defines and
//     refers to (link.go, cluster.go).
//  2. The linker looks for each symbol that no module defines in the symbol
//     sources, in order. A source that is an object library adds a module to
//     the link, and that module may need more symbols (source.go).
//  3. Allocation groups psects into image sections by their attributes, and
//     gives each cluster, psect, and symbol its address. An executable image
//     starts at address 200 (hexadecimal) (pass2.go).
//  4. Pass 2 runs the text information and relocation (TIR) commands of each
//     module. These commands are a program for a stack machine in the linker,
//     and they store the code and data with the addresses filled in (pass2.go).
//  5. The linker writes the image: the header, the image sections, the fixup
//     section, and the debug tables (pass2.go, image.go). Writable pages in which
//     nothing was stored become demand-zero pages, which take no space in the
//     file.
//
// # Shareable images and the fixup section
//
// The address of a shareable image is not known until the program runs. A call
// to one of its routines goes through a cell, a longword in the fixup section
// of the image. The linker records the name of the shareable image and the
// offset of the routine, and the image activator stores the real address in the
// cell (fixup.go).
//
// A link with [Options].Shareable creates a shareable image (shareable.go). It
// starts at address 0, and lists its universal symbols, which are the ones that
// other images can use (universal.go). GSMATCH gives the image a version
// number. The image activator uses it to decide whether a program that was
// linked with one version can run with another.
//
// # Symbol sources
//
// A [SymbolSource] finds the definition of a global symbol. A source can be a
// table in govax, the symbol table of a shareable image, a shareable image
// library (IMAGELIB.OLB), or an object library (libsource.go). The caller
// chooses the sources and their order. dclcmd/linksource.go has the order for
// the LINK command.
//
// # Traceback and debug information
//
// A link with [Options].Traceback, the default for the command, copies the
// traceback (TBT) records of the modules into the debug symbol table (DST) of
// the image. The traceback facility uses them to name routines after an error.
// [Options].Debug also copies the debugger (DBG) records, and adds two tables
// that help the debugger search: the debug module table and the global symbol
// table (debug.go). Package dbgsym reads all three.
//
// # Other files
//
//   - options.go reads an options file (LINK/OPTIONS).
//   - mapfile.go and mapfull.go write the map, a report of the layout.
//   - libinit.go supports LIB$INITIALIZE, which lets a module run a routine
//     before the main program.
//   - badobject.go reports an input file that is not an object module.
//
// # Messages and errors
//
// An undefined symbol does not stop a link. It is a warning in
// [Image].Messages, and the image is still built, as on VMS. An error that
// prevents an image is a [FatalError], which holds the messages to display.
//
// # Rules for maintainers
//
//   - The sizes in an object module come from the user. Check a size before
//     you allocate memory for it. The tests in sizes_test.go enforce this rule.
//   - A long link must let other processes run. Call yield between units of
//     work, as pass 2 does between modules.
//   - The output must depend only on the input and on [Options]. The committed
//     images are compared byte for byte with a new build (package buildver).
//
// # Testing
//
// The tests link object modules from VMS and compare the image with the one
// that the VMS linker built, block by block. TestLinkMatchesRealLINK,
// TestLinkProbeImagesMatchRealLINK, and TestLinkShareableImages are examples.
// The map tests compare maps in the same way. The files are in testdata/mar,
// testdata/link, testdata/link68, and testdata/link82.
//
// # Further reading
//
// Section 9 of docs/USERS-GUIDE.md describes the LINK command. The phase
// documents docs/planning/PHASE-30 - LINK.md and PHASE-68 - link shareable
// images.md record the layouts and the evidence for them.
package link
