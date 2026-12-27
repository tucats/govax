// Command gen adds VMS definitions to the tables of internal/vmsdef.
//
// It reads definition files of the kinds that VMS ships and merges what they
// define into the tables that govax already has. It then rewrites the
// generated files in sorted order, so a merge appears as a small diff:
//
//   - symbols_generated.go has the symbolic constants (Symbols).
//   - messages_generated.go has the message texts and the facility names
//     (Messages and MessageFacilities).
//   - images_generated.go has the symbol tables of the shareable images
//     (SharedImages and ImageSymbols).
//   - library_generated.go has the symbols of the object libraries' definition
//     modules (LibrarySymbols).
//
// A maintainer runs gen by hand when govax needs a definition that it does not
// have. Neither go build nor go generate runs it, because the VMS files that
// it reads are licensed and are not in the repository. The generated files are
// committed. Run it from the repository root:
//
//	go run ./internal/vmsdef/gen -bliss ~/vms/ssdef.txt -sdl ~/vms/iodef.sdl
//
// # Inputs
//
// Each input is an option that names a file. The files are read in the order
// given:
//
//	-h FILE      a C header's "#define NAME value" lines (fabdef.h; see header.go)
//	-sdl FILE    an SDL source's modules (lnmdef.sdl; see sdl.go)
//	-bliss FILE  a BLISS LITERAL listing (ssdef.txt; see bliss.go)
//	-msg FILE    a message file's listing (sysmsg.txt; see msg.go)
//	-image FILE  a shareable image's global symbol table (librtl.exe; see images.go)
//	-olb FILE    an object library's definition modules (starlet.olb; see library.go)
//	-values FILE "NAME = value" lines (testdata/mar/rms/defined.txt; see values.go)
//
// # Settings for later inputs
//
// Three options change how the inputs after them are read:
//
//	-prefix P         keep only the names that begin with P ("" keeps all)
//	-sdl-stop MODULE  read an SDL source only as far as "module MODULE;"
//	-into TABLE       merge into "symbols" (Symbols) or "library" (LibrarySymbols)
//
// Without -into, an object library is merged into LibrarySymbols and a -values
// list into Symbols. This command corrects Symbols from an object library:
//
//	go run ./internal/vmsdef/gen -replace -into symbols -prefix 'SS$_' -olb starlet.olb
//
// # Other options
//
//	-drop NAME  remove a name from Symbols, which may be repeated
//	-replace    let an input change a value that a table already has
//	-n          report what would change, and write nothing
//	-dir DIR    the directory of the generated files (default internal/vmsdef)
//
// # Merging
//
// A name that a table already has with the same value is left alone. A name
// with a different value is a conflict. Without -replace, gen lists every
// conflict and writes nothing. Messages are merged by condition value,
// facilities by number, and images and symbols by name. The name of each input
// file is added to SymbolSources, MessageSources, ImageSources, or
// LibrarySources, which record what each table was built from.
//
// With no inputs, gen rewrites the tables as they are. The round-trip tests,
// such as TestGenerateSymbols_roundTrip, check that the result is the committed
// file, byte for byte. A generated file that was edited by hand usually fails
// them. A constant that only govax has does not belong in these tables. See
// govaxdefs.go in internal/vmsdef.
package main
