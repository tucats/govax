package dclcmd

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/builtinimage"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/vmsdef"
)

// This file is where LINK's symbols come from (docs/planning/PHASE-30 - LINK.md,
// "Where external symbols come from"). The sources are searched in real LINK's
// order:
//
//  0. govax's CLI$INTERFACE module (clirtn.go), for the CLI$ routines,
//     before VMS's libraries, whose module asks DCL in a way govax doesn't
//     answer (docs/planning/PHASE-142 - DCL API support.md, Decision 6).
//  1. IMAGELIB.OLB, which says which shareable image defines a routine.
//     Its offset comes from the image's own global symbol table
//     (SYS$SHARE:LIBRTL.EXE, say), or, with no such file, from govax's
//     own tables.
//  2. STARLET.OLB, whose module that defines a symbol is added to the
//     link: the system services' and status codes' definitions, say.
//  3. govax's own tables, which need no VMS files: the shareable images'
//     global symbol tables captured in vmsdef.SharedImages and
//     vmsdef.ImageSymbols, and STARLET.OLB's definition modules' symbols
//     captured in vmsdef.LibrarySymbols (docs/planning/PHASE-31 - clean room.md), and
//     govax's own constants (vmsdef.GovaxDefinitions); the routines
//     the shims stand for (shimTable) in images not captured; and the
//     system services at their addresses in the P1 vector. Before them,
//     the run-time libraries of govax's compilers, FTNRTL for FORTRAN
//     (docs/planning/PHASE-74 - FORTRAN plan.md, Decision 13) and
//     PLIGRTL for PL/I (docs/planning/PHASE-119 - PLI support.md,
//     Decision 14), each read from the image the locator finds, govax's own
//     built-in one if no other (builtinSource, a source per row of
//     internal/builtinimage's table), so a compiled program links against
//     its library with no options file. After them,
//     govax's LIB$INITIALIZE module (libinit.go), for a program with no
//     STARLET.OLB.
//
// Each library is looked for through SYS$LIBRARY on a mounted volume
// first, then in the host library directory the vax.library setting
// names (readLibraryFile, syslib.go), and each shareable image as the
// image activator finds it (openSharedImage). A file that isn't there is
// skipped; a file that's there but can't be read is an error. /NOSYSLIB
// skips the libraries.
//
// The image a link writes is the same whichever source defined a routine,
// since it refers to the routine by its image and offset: govax's RUN
// resolves that against the real image if it's there, and against the
// shim registered for that offset otherwise.

// GovaxSymbols returns govax's own symbol source. The shareable images
// captured in vmsdef.SharedImages are described as their headers describe
// them. An image the shims stand for that isn't captured (DECC$SHR, say)
// isn't known, so an image records it by name only, with a match control
// that accepts any ident; govax's RUN doesn't check them. A shim for a
// captured image adds nothing, since the image's own symbols include the
// routine; TestShimOffsetsMatchCapturedImages checks that the two agree.
//
// A shareable image's symbol comes before a library's of the same name,
// as IMAGELIB.OLB is searched before STARLET.OLB. The P1 vector's
// addresses come last and take precedence: they are where govax's RUN
// puts the system services, and they match STARLET's SYS$P1_VECTOR for
// every service it has (TestLibrarySymbolsMatchP1Vector).
func GovaxSymbols(shims []corevms.ShimLink) *link.TableSource {
	src := &link.TableSource{Symbols: map[string]link.Definition{}, Images: map[string]link.SharedImage{}}

	for name, i := range mergedImages() {
		src.Images[name] = capturedImage(name, i)
	}

	for name, s := range vmsdef.ImageSymbols {
		src.Symbols[name] = link.Definition{Image: s.Image, Value: s.Value, Order: s.Order}
	}

	for name, v := range vmsdef.LibrarySymbols {
		if _, ok := src.Symbols[name]; !ok {
			src.Symbols[name] = link.Definition{Value: v}
		}
	}

	// VMS's names that only a probe gave values ($TRMDEF's), and govax's
	// own constants (SYI$_BUILD_TIME), as if STARLET.OLB had them.
	for name, v := range vmsdef.ProbedDefinitions {
		if _, ok := src.Symbols[name]; !ok {
			src.Symbols[name] = link.Definition{Value: v}
		}
	}

	// govax's own constants (SYI$_BUILD_TIME), as if STARLET.OLB had them.
	for name, v := range vmsdef.GovaxDefinitions {
		if _, ok := src.Symbols[name]; !ok {
			src.Symbols[name] = link.Definition{Value: v}
		}
	}

	for _, e := range vmsdef.P1VectorTable {
		src.Symbols[e.Name] = link.Definition{Value: e.Addr}
	}

	for _, e := range shims {
		if _, ok := src.Symbols[e.Name]; !ok {
			src.Symbols[e.Name] = link.Definition{Image: e.Library, Value: e.Offset}
		}
	}

	return src
}

// capturedImage describes the shareable image name as VMS's own image's
// header described it, i: its first section's pages, its ident and match
// control, its counts, the images it uses, and its sections' layout where
// govax knows it (vmsdef.SharedImageSections).
func capturedImage(name string, i vmsdef.SharedImage) link.SharedImage {
	img := link.SharedImage{
		Name: name, Pages: i.Pages, MajorID: i.MajorID, MinorID: i.MinorID, Match: link.Match(i.Match),
		Symbols: i.Symbols, Psects: i.Psects, Sections: i.Sections, Uses: vmsdef.ImageUses[name],
	}

	for _, sec := range vmsdef.SharedImageSections[name] {
		img.Layout = append(img.Layout, link.SharedSection{Offset: sec.Offset, Pages: sec.Pages, Flags: sec.Flags})
	}

	return img
}

// mergedImages are the shareable images govax knows the headers of: those
// gen captured (vmsdef.SharedImages) and those kept by hand from VMS's
// output (vmsdef.KnownImages).
func mergedImages() map[string]vmsdef.SharedImage {
	images := maps.Clone(vmsdef.SharedImages)
	maps.Copy(images, vmsdef.KnownImages)

	return images
}

// LinkSources returns LINK's symbol sources: the system libraries, unless
// sysLib is false, then govax's own tables.
func (c *Context) LinkSources(sysLib bool) ([]link.SymbolSource, error) {
	govax := GovaxSymbols(c.ShimLinks)

	builtins := builtinSources(func(image builtinimage.Image) (link.SymbolSource, error) {
		return c.openSharedImage(image.Name, govax)
	})

	tables := &rtlFileSource{tables: govax, open: func(lib string) (link.SymbolSource, error) {
		return c.openSharedImage(lib, govax)
	}}

	if !sysLib {
		return slices.Concat([]link.SymbolSource{clirtnSource{}}, builtins, []link.SymbolSource{tables, libinitSource{}}), nil
	}

	sources := []link.SymbolSource{clirtnSource{}}

	data, loc, err := c.readLibraryFile("SYS$LIBRARY", "IMAGELIB.OLB")
	if err != nil {
		return nil, err
	}

	if data != nil {
		lib, err := lbr.Open(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", loc.Name, err)
		}

		sources = append(sources, c.imageLibrary(lib, loc, govax))
	}

	data, loc, err = c.readLibraryFile("SYS$LIBRARY", "STARLET.OLB")
	if err != nil {
		return nil, err
	}

	if data != nil {
		lib, err := lbr.Open(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", loc.Name, err)
		}

		sources = append(sources, &link.ObjectLibrarySource{File: loc.Name, Library: lib, System: true})
	}

	sources = append(sources, builtins...)

	return append(sources, tables, libinitSource{}), nil
}

// rtlFileSource is govax's own tables as LINK's source of last resort,
// and, for a name they don't define, the files of VMS's run-time
// libraries govax has images of (internal/rtlimage: LIBRTL, ...), each
// the file the image activator would find (SYS$SHARE's, or the copy built
// into govax). The tables hold VMS's own images' symbols, which govax's
// images define at the same offsets (rtlimage/build's
// TestLibrariesMatchGovax), so every routine VMS's library has resolves
// as it did before govax had the files, the image described as VMS's
// LINK saw VMS's (asVMSImage). Only an entry that isn't VMS's, one a user
// added to a library's sources and rebuilt it with, comes from a file
// (docs/planning/PHASE-175 - RTL images.md, B.9). Each file is read the
// first time a name the tables lack is looked up. A library with no VMS
// image to describe it, govax's own HFSRTL, is described from its file.
type rtlFileSource struct {
	tables *link.TableSource
	open   func(lib string) (link.SymbolSource, error)
	files  map[string]link.SymbolSource
	used   map[string]bool
}

// Lookup implements link.SymbolSource.
func (r *rtlFileSource) Lookup(name string) (link.Definition, bool, error) {
	if d, ok, err := r.tables.Lookup(name); ok || err != nil {
		return d, ok, err
	}

	for _, lib := range rtlimage.Libraries {
		src, err := r.file(lib.Name)
		if err != nil {
			return link.Definition{}, false, err
		}

		if d, ok, err := src.Lookup(name); ok || err != nil {
			r.used[lib.Name] = r.used[lib.Name] || ok

			return d, ok, err
		}
	}

	return link.Definition{}, false, nil
}

// file returns the symbols of library lib's file, read once.
func (r *rtlFileSource) file(lib string) (link.SymbolSource, error) {
	if src, ok := r.files[lib]; ok {
		return src, nil
	}

	src, err := r.open(lib)
	if err != nil {
		return nil, err
	}

	if r.files == nil {
		r.files, r.used = map[string]link.SymbolSource{}, map[string]bool{}
	}

	r.files[lib] = src

	return src, nil
}

// Image implements link.SymbolSource: the tables' description of an
// image, which for each of VMS's libraries is VMS's; otherwise, for a
// library govax has an image of (HFSRTL), its file's: its pages, and the
// ident and match control the library's options file gave it.
func (r *rtlFileSource) Image(name string) (link.SharedImage, bool) {
	if img, ok := r.tables.Image(name); ok {
		return img, true
	}

	if _, ok := rtlimage.Find(name); ok {
		if src, err := r.file(name); err == nil {
			return src.Image(name)
		}
	}

	return link.SharedImage{}, false
}

// Files implements link.FileCounter: each library file a symbol came
// from.
func (r *rtlFileSource) Files() int {
	n := 0

	for lib, used := range r.used {
		if used {
			if fc, ok := r.files[lib].(link.FileCounter); ok {
				n += fc.Files()
			}
		}
	}

	return n
}

// BuiltinSources returns LINK's symbol sources for a link made with no
// volume or host to search, as govax's own builds of its images are
// (internal/fcalc/build): the run-time libraries' symbols from the images
// built into govax, then govax's own tables (GovaxSymbols), as LinkSources
// gives them where there are no system libraries.
func BuiltinSources(shims []corevms.ShimLink) []link.SymbolSource {
	builtins := builtinSources(func(image builtinimage.Image) (link.SymbolSource, error) {
		return sharedImageSource(image.Bytes(), rms.BuiltinSpec(image.Name), image.Name)
	})

	// The run-time library images' files are the copies built into
	// govax, so a library with no VMS image to describe it (HFSRTL) is
	// described as a link on a system volume describes it.
	tables := &rtlFileSource{tables: GovaxSymbols(shims), open: func(lib string) (link.SymbolSource, error) {
		data, ok := rtlimage.Image(lib)
		if !ok {
			return nil, fmt.Errorf("no image of %s is built into govax", lib)
		}

		return sharedImageSource(data, rms.BuiltinSpec(lib), lib)
	}}

	return slices.Concat([]link.SymbolSource{clirtnSource{}}, builtins, []link.SymbolSource{tables, libinitSource{}})
}

// builtinSources returns a builtinSource for each image built into govax
// (builtinimage.Images), in the table's order, each opened by open.
func builtinSources(open func(builtinimage.Image) (link.SymbolSource, error)) []link.SymbolSource {
	sources := make([]link.SymbolSource, 0, len(builtinimage.Images))

	for _, image := range builtinimage.Images {
		sources = append(sources, &builtinSource{
			prefix: image.Prefix,
			open:   func() (link.SymbolSource, error) { return open(image) },
		})
	}

	return sources
}

// builtinSource is one run-time library's symbols (FTNRTL's, say), as a
// source among the system's: the global symbol table of the image the
// locator finds (openSharedImage). It is read only when a link looks for a
// name with the library's prefix (FTN$...), and counted among the files a
// map reports only once a routine came from it, so a link that doesn't use
// the library is as it was without it.
type builtinSource struct {
	prefix string
	open   func() (link.SymbolSource, error)
	src    link.SymbolSource
	err    error
	used   bool
}

// Lookup implements link.SymbolSource.
func (f *builtinSource) Lookup(name string) (link.Definition, bool, error) {
	if !strings.HasPrefix(strings.ToUpper(name), f.prefix) {
		return link.Definition{}, false, nil
	}

	if f.src == nil && f.err == nil {
		f.src, f.err = f.open()
	}

	if f.err != nil {
		return link.Definition{}, false, f.err
	}

	d, ok, err := f.src.Lookup(name)
	f.used = f.used || ok

	return d, ok, err
}

// Image implements link.SymbolSource: once read, the library's image.
func (f *builtinSource) Image(name string) (link.SharedImage, bool) {
	if f.src == nil {
		return link.SharedImage{}, false
	}

	return f.src.Image(name)
}

// Files implements link.FileCounter: the image's file, once a routine
// came from it.
func (f *builtinSource) Files() int {
	if !f.used {
		return 0
	}

	if fc, ok := f.src.(link.FileCounter); ok {
		return fc.Files()
	}

	return 0
}

// openSharedImage returns the symbols of the shareable image image: its
// global symbol table, read from the file the image activator's rules
// find (ImageLocator), or else govax's own tables for it. LINK reads an
// image's file even when govax's shims stand for it at RUN, since only
// the file gives its symbols as real LINK sees them.
func (c *Context) openSharedImage(image string, govax *link.TableSource) (link.SymbolSource, error) {
	found, err := c.ImageLocator().Find(image)

	var notFound *rms.ImageNotFoundError

	switch {
	case errors.As(err, &notFound):
		return &shimImage{image: image, file: image + ".EXE", govax: govax}, nil
	case err != nil:
		return nil, err
	}

	loc := found.Location

	var data []byte

	switch {
	case found.Builtin != nil:
		data = found.Builtin
	default:
		data, loc, err = c.ContainerSession.ReadRawFile(loc)
	}

	if err != nil {
		return nil, fmt.Errorf("%s: %w", loc.Name, err)
	}

	return sharedImageSource(data, loc.Name, image)
}

// imageLibrary is the shareable image library lib, read from loc, as a
// symbol source: the images it names are found by openLibraryImage.
func (c *Context) imageLibrary(lib *lbr.Library, loc rms.FileLocation, govax *link.TableSource) *link.ImageLibrarySource {
	return &link.ImageLibrarySource{
		File:    loc.Name,
		Library: lib,
		Open:    func(image string) (link.SymbolSource, error) { return c.openLibraryImage(image, loc, govax) },
	}
}

// openLibraryImage returns the symbols of the shareable image image, which
// the shareable image library at lib names. Real LINK looks for the image
// in the library's device and directory, then in SYS$LIBRARY (the Linker
// manual, 6.3.3.2); each is RMS's parse of the image's name with that
// default, so a logical name of the image's name leads to its file
// first, as testdata/link68's MAIN1L found SHR1. govax then looks where
// the image activator would (openSharedImage): SYS$SHARE, the host, and
// last its own tables.
func (c *Context) openLibraryImage(image string, lib rms.FileLocation, govax *link.TableSource) (link.SymbolSource, error) {
	s := c.ContainerSession

	if lib.Host {
		dir := filepath.Dir(lib.Name)

		for _, name := range []string{image + ".EXE", strings.ToLower(image) + ".exe"} {
			path := filepath.Join(dir, name)

			data, err := s.ReadHostFile(path)
			if err == nil {
				return sharedImageSource(data, path, image)
			}

			if !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
		}
	} else if s != nil {
		for _, def := range []string{libraryDirectory(lib.Name) + ".EXE", "SYS$LIBRARY:.EXE"} {
			found, _, err := s.FindImageFile(image, def)
			if err != nil {
				continue
			}

			data, loc, err := s.ReadRawFile(found)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", found.Name, err)
			}

			return sharedImageSource(data, loc.Name, image)
		}
	}

	return c.openSharedImage(image, govax)
}

// libraryDirectory is a volume file's device and directory: what its
// name has before the file name ("DUA1:[000000]" of
// "DUA1:[000000]MYSHR.OLB;1").
func libraryDirectory(name string) string {
	return name[:strings.LastIndexAny(name, ":]>")+1]
}

// ImageLocator is how LINK finds a shareable image's file
// (rms.ImageLocator), as RUN does but for govax's shims: a logical name
// of the image's name, SYS$SHARE, then the host (the host library
// directory, the current directory), and last
// the images built into govax (FTNRTL, PLIGRTL: internal/builtinimage).
func (c *Context) ImageLocator() rms.ImageLocator {
	return rms.ImageLocator{
		Session: c.ContainerSession, Library: c.HostLibraryDir(),
		Builtin: builtinimage.Find,
	}
}

// usedImages is the source of the shareable images that a shareable image
// the link uses uses itself (testdata/link68's MAIN2, linked against
// SHR2, which uses SHR1): each is read from its file (openSharedImage),
// which real LINK opens as the image activator would.
func (c *Context) usedImages() *link.ImageFileSource {
	govax := GovaxSymbols(c.ShimLinks)

	return &link.ImageFileSource{Open: func(image string) (link.SymbolSource, error) {
		return c.openSharedImage(image, govax)
	}}
}

// sharedImageSource reads the shareable image image's global symbol
// table from its file's bytes, read from file.
func sharedImageSource(data []byte, file, image string) (link.SymbolSource, error) {
	src, got, err := link.ReadShareableImage(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	if got != image {
		return nil, fmt.Errorf("%s is shareable image %s, not %s", file, got, image)
	}

	src.File = file
	asVMSImage(src, image)

	return src, nil
}

// asVMSImage makes src, the file of image, one of VMS's run-time
// libraries govax has an image of (internal/rtlimage: LIBRTL, ...), the
// image VMS's LINK saw: its symbols are the file's, but its description
// is VMS's own image's, as govax captured it (capturedImage), and each of
// VMS's symbols takes its place in VMS's global symbol table
// (vmsdef.ImageSymbols' Order), which orders a program's fixup cells for
// it (internal/link's orderCells).
//
// govax's image has VMS's transfer vector and symbols, but its own size,
// sections, and table order. An image govax links is then the one VMS's
// LINK makes, byte for byte: it names the library with VMS's page count,
// so it runs on VMS against VMS's library as on govax against govax's
// (whose activator doesn't rely on the page count of an image that isn't
// based), and a link that places the library itself (BASE=) lays out
// VMS's sections, within which govax's smaller image is mapped
// (docs/planning/PHASE-175 - RTL images.md, B.9). A symbol only the file
// has, an entry a user added to the library's sources, keeps the file's
// place. VMS's own file, copied into SYS$SHARE, is already all of this.
func asVMSImage(src *link.TableSource, image string) {
	if _, ok := rtlimage.Find(image); !ok {
		return
	}

	captured, ok := mergedImages()[image]
	if !ok {
		return
	}

	src.Images[image] = capturedImage(image, captured)

	for name, d := range src.Symbols {
		if sym, ok := vmsdef.ImageSymbols[name]; ok && sym.Image == image && sym.Order != 0 {
			d.Order = sym.Order
			src.Symbols[name] = d
		}
	}
}

// shimImage is a shareable image whose file LINK can't find: govax's own
// tables give the offsets of its routines, captured from the image or
// those the shims stand for, and any other routine in it is an error.
type shimImage struct {
	image, file string
	govax       *link.TableSource
}

// Lookup implements link.SymbolSource.
func (s *shimImage) Lookup(name string) (link.Definition, bool, error) {
	if d, ok, _ := s.govax.Lookup(name); ok && d.Image == s.image {
		return d, true, nil
	}

	return link.Definition{}, false, fmt.Errorf("it's in shareable image %s, but there's no %s to read, and govax has no record of it", s.image, s.file)
}

// Image implements link.SymbolSource.
func (s *shimImage) Image(name string) (link.SharedImage, bool) { return s.govax.Image(name) }
