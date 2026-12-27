// Package build compiles and links DCLSHR.EXE and TYPE.EXE from the sources in
// internal/dclshr.
//
// It does in Go what these commands in BUILDDCLSHR.COM do on a running govax:
//
//	$ MACRO DCLSHR_VECTOR
//	$ PLI DCLFILES
//	$ PLI DCLSELECT
//	$ LINK/SHAREABLE=DCLSHR DCLSHR/OPTIONS
//	$ PLI TYPE
//	$ LINK TYPE/OPTIONS
//
// Command mkdclshr calls it to write the committed images, and the tests call
// it to check them.
//
// # The build
//
// The options files name the object modules. For each module, [Shareable]
// assembles src/NAME.mar if that file exists, and otherwise compiles
// src/NAME.pli and assembles the MACRO that the compiler produces. [Type]
// links TYPE against the DCLSHR.EXE that its caller passes, so build DCLSHR
// first.
//
// PL/I sources are compiled with the default qualifiers, which include
// /OPTIMIZE. Their %INCLUDE files come from the same tree. Their %INCLUDE
// modules, such as $FABDEF, come from the PL/I system definitions of govax.
//
// # Reproducible images
//
// The same sources and version must always produce the same bytes, on any
// machine. For that reason the compile, assembly, and link times are a fixed
// date, the version of govax is a parameter, and the libraries that the link
// uses are the ones inside govax (dclcmd.BuiltinSources), not files on a
// volume. TestCommittedImage depends on this. It rebuilds each committed image
// with the version that the image names, and compares the bytes.
//
// The code is a separate package because of an import cycle. It needs the
// symbol tables of the LINK command in internal/dclcmd, and dclcmd needs
// internal/dclshr for the image itself.
package build
