// Package build builds JSONRTL.EXE, the JSON library, from the MACRO-32
// sources in package jsonrtl.
//
// [Build] does the work of these commands:
//
//	$ LIBRARY/CREATE/MACRO JSONMAC JSONMAC
//	$ MACRO JSON_VECTOR+JSONMAC/LIBRARY
//	  ... each module that JSONRTL.OPT names ...
//	$ LINK/SHAREABLE=JSONRTL JSONRTL/OPTIONS
//
// Package rtlbuild assembles and links. This package only states where the
// sources are and which fixed time the image records. A new source module
// needs no change here, because the options file names the modules.
//
// Package buildver explains the generator (jsonrtl/mkjsonrtl) and
// TestCommittedImage. TestImage checks the offset of each routine in the
// transfer vector, and TestDefinitionsAgree checks that the names in the
// library's own macro file have the values that package vmsdef gives them.
package build
