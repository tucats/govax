// Package build builds the run-time library images of package rtlimage, and
// checks them.
//
// [Build] does the work of the DCL procedure that ships with each library:
//
//	$ LIBRARY/CREATE/MACRO RTLSHIM RTLSHIM
//	$ MACRO LIB_VECTOR+RTLSHIM/LIBRARY
//	  ... each module that LIBRTL.OPT names ...
//	$ LINK/SHAREABLE=LIBRTL/NOSYSLIB/NOTRACEBACK LIBRTL/OPTIONS
//
// Package rtlbuild assembles and links. Package buildver explains the generator
// and the test that go with a build package.
//
// # Checks
//
// An image can build without errors and still be wrong. An entry at the wrong
// offset makes a program call the wrong routine. [Check] therefore compares an
// image with a description of what it must hold ([Expect]):
//
//   - Every symbol that the VMS image defines is at the same offset.
//   - Each routine that govax implements in Go has a stub of the right kind
//     behind its entry, and the key in the stub names that entry. This catches a
//     line that was copied and not changed.
//   - Each routine in VAX code has code behind its entry, not a stub.
//   - Each table holds the right bytes.
//
// Check recognizes a stub by its bytes, so a change to the stub macros in
// rtlshim.mar needs a change to the patterns in build.go.
//
// TestCommittedImages compares the committed images with a new build, and
// TestLibrariesMatchGovax applies Check with the tables of the Go routines.
package build
