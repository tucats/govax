// Package vmsimage decodes VAX/VMS image files, the executable programs and
// shareable libraries that the linker writes (file type .EXE).
//
// The package only reads. It neither maps nor runs an image. The image loader
// (internal/machine) does that, and internal/link writes images. Other users
// include ANALYZE/IMAGE (internal/anl) and the reader of debug symbols
// (internal/dbgsym). The package is not named "image", to avoid confusion with
// the standard Go package.
//
// # The layout of an image
//
// An image file is a sequence of 512-byte blocks, numbered from 1. A block
// number is called a virtual block number (VBN). The file contains the following
// parts:
//
//   - The header, in the first block or blocks. Its fixed part ($IHD) holds the
//     offsets of the other parts of the header: the activation block ($IHA) with
//     the addresses at which the program starts, the symbol table and debug
//     block ($IHS), the identification block ($IHI) with the name of the image
//     and the time it was linked, and the patch block ($IHP).
//   - The image section descriptors ($ISD), also in the header. Each describes
//     one range of pages: its address, its size, its protection attributes, and
//     its first block in the file. Some sections have no blocks, such as a
//     section of zeros or a section that belongs to a shareable image.
//   - The contents of the sections.
//   - The fixup section ($IAF), which is one of the sections. An image can call
//     routines in shareable images whose addresses are not known until they are
//     loaded. The fixup section lists the places that need those addresses.
//   - Optional symbol tables: the debug symbol table, and the global symbol table
//     of a shareable image, from which the linker reads its entry points.
//
// # Decoding
//
// [ReadImage] decodes the contents of a file into an [Image]. An Image holds the
// header fields, a list of [ISD] values, and the [Fixups]. [Image.At] returns the
// bytes that the file places at a virtual address, and [Blocks] returns a range
// of blocks.
//
// ReadImage fails only if the data cannot be an image at all. Any later problem
// is recorded in the Problems field as a [Problem], so that ANALYZE/IMAGE can
// report it and continue. A caller that must have a sound image checks that
// field.
//
// The offsets of the fields are exported constants, with the names that VMS uses
// (IHD, ISD, IAF, and SHL prefixes). Code that needs a layout must use them, so
// that each offset is written once.
//
// Two header formats exist. VMS V4 and later write format 02.05. The first
// version of VMS wrote 02.01, in which some blocks are shorter.
// [Image.Legacy] identifies it, and the layouts table in image.go describes both.
//
// # Rules for maintainers
//
// An image file can come from anywhere, so every offset and count in it is
// untrusted. Check each one against the length of the data before you use it or
// allocate memory for it. FuzzReadImage and TestForgedGSTCount hold the package
// to this rule.
//
// The offsets were read from images that the VMS linker wrote and from the
// output of ANALYZE/IMAGE on VMS. A comment marks a field that no image has
// confirmed as unconfirmed.
//
// # Further reading
//
// The formats are described in docs/planning/PHASE-40 - ANALYZE IMAGE.md, and
// format 02.01 in docs/planning/PHASE-72 - legacy images.md.
package vmsimage
