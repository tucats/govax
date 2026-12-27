// Package buildver puts the version of govax into the names of its tools, and
// decides when a committed image or library must be rebuilt.
//
// # The version
//
// The version of govax has the form MAJOR.MINOR-BUILD, such as 1.3-1777. The
// file cmd/govax/tools/buildver.txt holds it. The build script passes it to the
// govax program when it compiles the program. A generator, which is a separate
// program, reads the file with [Current].
//
// VMS tools record their names and versions in the files that they create. The
// govax tools do the same, with these functions:
//
//   - [Tool] names a compiler or assembler in an object module, as in
//     "GOVAX MACRO V1.3-1777".
//   - [LinkerID] names the linker in the header of an image. The field holds
//     only 15 characters, so a long version displaces first the "V" and then
//     the "GOVAX".
//   - [Librarian] names the librarian in the header of a library.
//
// [Of] reads the version back from an image or a library.
//
// # Committed images
//
// govax ships images that it builds itself, such as the FORTRAN run-time
// library. They are VAX programs, built from sources in this repository with
// the govax compilers, assembler, and linker. The images are committed to the
// repository, so that "go build" needs no extra step. The danger is that a
// source changes and the image does not. Each such package avoids it with the
// same four parts, described here once. For the package ftnrtl they are:
//
//   - The package itself (internal/ftnrtl) holds the sources and the committed
//     image, embeds them in govax, and has a go:generate line. It does no work,
//     so that any package can import it.
//   - A build package (internal/ftnrtl/build) has a function Build, which
//     compiles the sources and returns the image. It is separate because it
//     imports the tools in package dclcmd, and dclcmd imports the first package
//     to find the image.
//   - A generator command (internal/ftnrtl/mkftnrtl) calls Build and writes the
//     image. "go generate ./internal/ftnrtl" runs it.
//   - A test in the build package, usually TestCommittedImage, builds the image
//     again and compares it with the committed file. It fails if someone
//     changed a source, or a tool, and did not run the generator.
//
// The packages ftnrtl, plirtl, rtlimage, fcalc, pcalc, dclshr, mountcmd, and
// what follow this pattern. The libraries in sysdeflib and bootdata follow it
// with small differences.
//
// # Reproducible builds
//
// The comparison works only if the same sources always produce the same bytes.
// A Build function must therefore not depend on the time or on the machine that
// runs it. It uses a fixed time for every date in the image, and it finds
// symbols in the tables of govax and not in the VMS libraries that a developer
// may have. Its one other input is the version, which it receives as a
// parameter.
//
// # Stamping
//
// The version would cause a problem if every new build of govax changed every
// image. An image therefore keeps the version of the govax that last changed
// it. [Generate] applies this rule:
//
//  1. It builds the image with the version that the committed image names.
//  2. If the result is identical to the committed image, nothing has changed,
//     and the file is left alone.
//  3. Otherwise, it builds the image with the current version and writes the
//     file.
//
// The test uses [Committed], which also builds with the version in the image.
// Raising the build number therefore changes no image and breaks no test. To
// stamp every image with the current version, set an environment variable:
//
//	GOVAX_RESTAMP=1 go generate ./...
//
// # Changes that affect the images
//
// A change to a compiler, to its optimizer, to the assembler, or to the linker
// can change the images even when their sources have not changed. Run "go
// generate ./..." after such a change, and commit the results with it. Do not
// delete an image to force a rebuild. The package embeds the file, so its
// generator does not compile without it.
//
// docs/planning/PHASE-195 - build versions.md records the design.
package buildver
