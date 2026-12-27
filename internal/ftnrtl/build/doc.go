// Package build builds FTNRTL.EXE, the FORTRAN run-time library, from the
// MACRO-32 sources in package ftnrtl.
//
// [Build] does the work of these commands:
//
//	$ MACRO FTN_VECTOR
//	$ MACRO FTN_CONTROL
//	  ... each module that FTNRTL.OPT names ...
//	$ LINK/SHAREABLE=FTNRTL/NOSYSLIB FTNRTL/OPTIONS
//
// Package rtlbuild assembles and links. This package only states where the
// sources are and which fixed time the image records. A new source module needs
// no change here, because the options file names the modules.
//
// Package buildver explains the generator (ftnrtl/mkftnrtl) and
// TestCommittedImage. TestImage checks the offset of each routine in the transfer
// vector.
package build
