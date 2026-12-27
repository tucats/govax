// Package build compiles and links WHAT.EXE from the source in internal/what.
//
// It does in Go what these commands in BUILDWHAT.COM do on a running govax:
//
//	$ PLI WHAT
//	$ LINK/NOTRACEBACK WHAT
//
// Command mkwhat calls [Build] to write the committed image, and the tests
// call it to check the image. The source is compiled with the default
// qualifiers, which include /OPTIMIZE. Its %INCLUDE modules, such as $JPIDEF
// and SYS$GETJPIW, come from the PL/I system definitions of govax.
//
// The /NOTRACEBACK qualifier is required. WHAT is installed with a privilege,
// and the INSTALL command refuses to give one to an image that was linked with
// traceback (the IMGTRACED message).
//
// The same source and version must always produce the same bytes, on any
// machine. For that reason the compile, assembly, and link times are fixed,
// the version of govax is a parameter, and the libraries that the link uses
// are the ones inside govax (dclcmd.BuiltinSources), not files on a volume.
// TestCommittedImage depends on this. It rebuilds the committed image with the
// version that the image names, and compares the bytes.
//
// The code is a separate package because of an import cycle. It needs the
// symbol tables of the LINK command in internal/dclcmd, and dclcmd needs
// internal/what, through internal/sysvol, for the image.
package build
