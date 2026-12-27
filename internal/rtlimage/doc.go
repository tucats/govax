// Package rtlimage holds the VMS run-time libraries as images that govax builds:
// LIBRTL.EXE, MTHRTL.EXE, LBRSHR.EXE, and the others in the list [Libraries].
//
// VMS keeps its general-purpose routines in shareable images in the directory
// SYS$SHARE. LIB$GET_VM, for example, is in LIBRTL.EXE. A program refers to the
// routine by the name of the image and an offset in it. govax implements most of
// these routines in Go (packages librtl, mthrtl, lbrrtl, and others). The images
// in this package connect the two. Each has every routine at the offset that it
// has in the VMS image, so a program that was linked on VMS runs with them.
//
// The images run only on govax. Do not copy one to a VMS system.
//
// # The path of a call
//
//  1. The program calls the offset of LIB$GET_VM. The entry there is part of
//     the transfer vector, a table of jumps at the start of the image.
//  2. The entry jumps to a stub, which is a few VAX instructions. The stub
//     loads a key and executes XFC, an instruction whose meaning each system
//     can define.
//  3. The processor passes control to govax. The key holds the number of the
//     library in its high word and the offset of the entry in its low word, and
//     govax uses it to find the Go function (corevms/rtlkey.go).
//
// A few routines are VAX code instead of stubs, such as those in lib_callg.mar
// and dec_crtl.mar. To the caller there is no difference.
//
// # Files
//
// For each library, the directory has:
//
//	src/<prefix>_*.mar    the modules, such as lib_vector.mar and lib_shims.mar
//	<name>.opt            the LINK options that build the image
//	build<name>.com       the DCL procedure that builds the image on govax
//	<name>.exe            the committed image
//
// The file src/rtlshim.mar defines the macros for the entries and stubs that all
// the modules use. Its comments describe each macro.
//
// [Files] embeds everything. [Image] returns an image by name, for package
// builtinimage. Package sysvol copies the images to SYS$SHARE, and the sources
// and build procedures to SYS$SOURCES.
//
// # Rebuilding the images
//
// "go generate ./internal/rtlimage" rebuilds the images. Package buildver
// explains how a generator, a build package, and a test keep a committed image in
// step with its sources. The packages here are rtlimage/build and
// rtlimage/mkrtl.
//
// # Adding a routine or a library
//
// Every routine of a VMS library already has its entry and its stub. Until Go
// code exists for a routine, a call to it signals the condition NOTIMPL. To
// implement the routine in Go, add it to the package of its library. The image
// usually needs no change.
//
// To implement a routine in VAX code, delete its line in the stubs module and
// add a module that contains the routine. Name the module in the options file and
// in the build procedure, and then rebuild the image.
//
// The offsets, and the GSMATCH values in the options files of the VMS libraries,
// are those of VMS. Never change them.
//
// A new library needs a row in Libraries, its files, and a number in
// corevms.RTLImages. The numbers are part of the committed code, so that list
// only grows at its end.
//
// This package must remain a leaf (TestLeaf), so that other packages can read
// the images without importing the Go routines.
//
// docs/planning/PHASE-175 - RTL images.md records the design.
package rtlimage
