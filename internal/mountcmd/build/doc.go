// Package build compiles and links VMOUNT.EXE and DISMOUNT.EXE from the
// sources in internal/mountcmd.
//
// It does in Go what these commands in BUILDMOUNT.COM do on a running govax,
// and the same for DISMOUNT:
//
//	$ PLI VMOUNT
//	$ LINK/NOTRACEBACK VMOUNT
//
// Command mkmount calls [Build] to write the committed images, and the tests
// call it to check them. The source is compiled with the default qualifiers,
// which include /OPTIMIZE. Its %INCLUDE modules, such as $MNTDEF and
// SYS$MOUNT, come from the PL/I system definitions of govax. The images are
// linked with /NOTRACEBACK, as the system programs of VMS are.
//
// The same source and version must always produce the same bytes, on any
// machine. For that reason the compile, assembly, and link times are fixed,
// the version of govax is a parameter, and the libraries that the link uses
// are the ones inside govax (dclcmd.BuiltinSources), not files on a volume.
// TestCommittedImages depends on this. It rebuilds each committed image with
// the version that the image names, and compares the bytes.
//
// The code is a separate package because of an import cycle. It needs the
// symbol tables of the LINK command in internal/dclcmd, and dclcmd needs
// internal/mountcmd, through internal/sysvol, for the images.
package build
