// Package build builds PLIGRTL.EXE, the PL/I run-time library, from the MACRO-32
// sources in package plirtl.
//
// [Build] does the work of these commands:
//
//	$ MACRO PLIRTL_VECTOR
//	$ MACRO PLIRTL_CONTROL
//	  ... each module that PLIGRTL.OPT names ...
//	$ LINK/SHAREABLE=PLIGRTL/NOSYSLIB PLIGRTL/OPTIONS
//
// Package rtlbuild assembles and links. This package only states where the
// sources are and which fixed time the image records. A new source module needs
// no change here, because the options file names the modules.
//
// Package buildver explains the generator (plirtl/mkplirtl) and
// TestCommittedImage. TestImage checks the offsets of routines in the transfer
// vector.
package build
