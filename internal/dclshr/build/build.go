// Package build makes DCLSHR.EXE and TYPE.EXE from their sources
// (internal/dclshr), with internal/pli, internal/asm, and internal/link,
// as BUILDDCLSHR.COM's commands would:
//
//	$ MACRO DCLSHR_VECTOR
//	$ PLI DCLFILES
//	$ LINK/SHAREABLE=DCLSHR DCLSHR/OPTIONS
//	$ PLI TYPE
//	$ LINK TYPE/OPTIONS
//
// DCLSHR.OPT names DCLSHR's object modules: each is assembled from
// src/<name>.mar when there is one, and otherwise compiled from
// src/<name>.pli and its MACRO assembled. TYPE.OPT names TYPE's module
// and DCLSHR.EXE, which is the image just built, so TYPE is linked
// against the DCLSHR its sources make.
//
// Each PL/I source is compiled /OPTIMIZE (the default), its %INCLUDE
// files read from the same tree, and its %INCLUDE modules ($FABDEF,
// SYS$OPEN, ...) from govax's system definitions, as
// SYS$LIBRARY:PLIGSYSDEF.TLB has them. Everything that would vary from
// build to build (the compile, assembly, and link times) is fixed, and
// the tools' names carry the govax version each image is built with, so
// the same sources and version always make the same image, byte for
// byte, and the committed images can be checked against them
// (internal/buildver: each image is stamped by its own version, the one
// it names unless it changed). The links' other symbols are govax's own
// (dclcmd.BuiltinSources): PLIGRTL from the image built into govax, and
// LIBRTL and HFSRTL (hfsrtl.Links, the host file routines) from govax's
// tables, so the images are the same wherever they are built.
//
// It is a package of its own, not part of internal/dclshr, because it
// needs the LINK command's symbol tables, and dclcmd needs
// internal/dclshr (through internal/builtinimage) for the image.
package build

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/hfsrtl"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/pli"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/pli/sysdef"
)

// buildTime is each source's compile and creation time and the link
// time, fixed so the same sources always make the same images.
var buildTime = time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)

// TypeName is TYPE.EXE's name, as its image header has it.
const TypeName = "TYPE"

// Shareable builds DCLSHR.EXE from the sources in fsys (laid out as
// internal/dclshr's Files are), naming the tools in its objects' headers
// and the linker in its image header with govax's version ("1.3-1777";
// "" for none).
func Shareable(fsys fs.FS, version string) ([]byte, error) {
	macros, err := asm.SystemMacros()
	if err != nil {
		return nil, err
	}

	return buildShareable(fsys, macros, version)
}

// Type builds TYPE.EXE from the sources in fsys, linked against shr, the
// DCLSHR.EXE Shareable built, naming the tools with version as Shareable
// does. Each image has a version of its own: TYPE.EXE is stamped anew
// only when it changes, and a new DCLSHR.EXE need not change it.
func Type(fsys fs.FS, shr []byte, version string) ([]byte, error) {
	macros, err := asm.SystemMacros()
	if err != nil {
		return nil, err
	}

	return buildType(fsys, macros, shr, version)
}

// buildShareable links DCLSHR.EXE from DCLSHR.OPT's modules.
func buildShareable(fsys fs.FS, macros asm.MacroLibrary, version string) ([]byte, error) {
	options, err := readOptions(fsys, dclshr.OptionsFile, true)
	if err != nil {
		return nil, err
	}

	var modules []link.Input

	for _, f := range options.Files {
		if f.Library || f.Shareable || len(f.Include) > 0 {
			return nil, fmt.Errorf("%s: %s: only object modules may be named", dclshr.OptionsFile, f.Name)
		}

		m, err := module(fsys, moduleName(f.Name), macros, version)
		if err != nil {
			return nil, err
		}

		modules = append(modules, link.Input{File: f.Name, Module: m, Cluster: f.Cluster})
	}

	img, err := link.Link(modules, link.Options{
		ImageName:  dclshr.Name,
		Time:       buildTime,
		LinkerID:   buildver.LinkerID(version),
		Traceback:  true,
		Sources:    dclcmd.BuiltinSources(hfsrtl.Links()),
		Ident:      options.Ident,
		Symbols:    options.Symbols,
		Clusters:   options.Clusters,
		Collects:   options.Collects,
		PsectAttrs: options.PsectAttrs,
		Shareable:  true,
		GSMatch:    options.GSMatch,
		Universals: options.Universals,
	})
	if err != nil {
		return nil, err
	}

	return linked(img)
}

// buildType links TYPE.EXE from TYPE.OPT: its module, and DCLSHR.EXE,
// shr, the image just built.
func buildType(fsys fs.FS, macros asm.MacroLibrary, shr []byte, version string) ([]byte, error) {
	options, err := readOptions(fsys, dclshr.TypeOptions, false)
	if err != nil {
		return nil, err
	}

	var (
		modules []link.Input
		sources []link.SymbolSource
	)

	for _, f := range options.Files {
		switch {
		case f.Shareable && strings.EqualFold(moduleName(f.Name), dclshr.Name):
			src, name, err := link.ReadShareableImage(shr)
			if err != nil {
				return nil, err
			}

			if name != dclshr.Name {
				return nil, fmt.Errorf("%s: the shareable image built is %s, not %s", dclshr.TypeOptions, name, dclshr.Name)
			}

			src.File = strings.ToUpper(f.Name)
			sources = append(sources, src)

			// The options file's cluster for the image gets its name,
			// as LINK names it once it has read the file: the image's
			// clusters, and so its list of shareable images, are then
			// in LINK's order (DCLSHR, then the images DCLSHR uses).
			options.NameImage(name)

		case f.Library || f.Shareable || len(f.Include) > 0:
			return nil, fmt.Errorf("%s: %s: only object modules and DCLSHR may be named", dclshr.TypeOptions, f.Name)

		default:
			m, err := module(fsys, moduleName(f.Name), macros, version)
			if err != nil {
				return nil, err
			}

			modules = append(modules, link.Input{File: f.Name, Module: m})
		}
	}

	img, err := link.Link(modules, link.Options{
		ImageName: TypeName,
		Time:      buildTime,
		LinkerID:  buildver.LinkerID(version),
		Traceback: true,
		Sources:   append(sources, dclcmd.BuiltinSources(hfsrtl.Links())...),
		Clusters:  options.Clusters,
	})
	if err != nil {
		return nil, err
	}

	return linked(img)
}

// linked is a link's image, or an error if LINK had anything to say (an
// undefined symbol, say), which is a mistake in the sources.
func linked(img *link.Image) ([]byte, error) {
	if len(img.Messages) > 0 {
		text := make([]string, len(img.Messages))
		for i, m := range img.Messages {
			text[i] = fmt.Sprint(m)
		}

		return nil, fmt.Errorf("LINK: %s", strings.Join(text, "\n"))
	}

	return img.Bytes, nil
}

// readOptions reads an options file, for a shareable image or not.
func readOptions(fsys fs.FS, file string, shareable bool) (*link.OptionsFile, error) {
	text, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}

	p := link.OptionsParser{Shareable: shareable}

	for line := range strings.SplitSeq(strings.TrimRight(string(text), "\n"), "\n") {
		if err := p.Line(line); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}

	o, err := p.End()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	if names := o.Unimplemented(); len(names) > 0 {
		return nil, fmt.Errorf("%s: %s isn't supported", file, strings.Join(names, ", "))
	}

	return o, nil
}

// moduleName is an options file's file name without its type, in
// capitals: DCLFILES for DCLFILES.OBJ, DCLSHR for DCLSHR.EXE.
func moduleName(file string) string {
	if dot := strings.IndexByte(file, '.'); dot >= 0 {
		file = file[:dot]
	}

	return strings.ToUpper(file)
}

// module makes the object module name: assembled from its MACRO source if
// it has one, else compiled from its PL/I source and assembled. Its
// header names the assembler or the compiler with govax's version, as
// the MACRO and PLI commands name themselves.
func module(fsys fs.FS, name string, macros asm.MacroLibrary, version string) (*obj.Module, error) {
	if text, err := fs.ReadFile(fsys, dclshr.SourceFile(name, true)); err == nil {
		return assemble(name, buildver.Tool("MACRO", version), lines(text), macros)
	}

	macro, err := compile(fsys, name, version)
	if err != nil {
		return nil, err
	}

	return assemble(name, buildver.Tool("PL/I", version), macro, macros)
}

// compile compiles the PL/I source name, /OPTIMIZE, and returns its MACRO
// file. Any message is an error: the sources draw none.
func compile(fsys fs.FS, name string, version string) ([]string, error) {
	file := dclshr.SourceFile(name, false)

	text, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}

	result := pli.Compile(pli.Options{
		Opener:      includes{fsys: fsys},
		Version:     version,
		Compiled:    buildTime,
		CommandLine: "PLI " + name,
		Optimize:    true,
	}, []pli.File{{
		Spec:  name + ".PLI",
		Name:  name,
		Lines: lines(text),
	}})

	if len(result.Messages) > 0 {
		list := make([]string, len(result.Messages))
		for i, m := range result.Messages {
			list[i] = m.String()
		}

		return nil, fmt.Errorf("%s:\n%s", file, strings.Join(list, "\n"))
	}

	return result.MACRO, nil
}

// includes reads the files and modules the sources' %INCLUDE statements
// name (source.Opener): a file from fsys's source directory, 'DCLSHR.INC'
// being src/dclshr.inc; a module from govax's system definitions.
type includes struct {
	fsys fs.FS
}

// OpenInclude reads the include file name.
func (i includes) OpenInclude(name string, _ *source.File) (*source.File, error) {
	text, err := fs.ReadFile(i.fsys, dclshr.IncludeFile(name))
	if err != nil {
		return nil, err
	}

	return &source.File{Spec: strings.ToUpper(name), Lines: lines(text)}, nil
}

// OpenModule reads the system definitions' module, as
// SYS$LIBRARY:PLIGSYSDEF.TLB holds it.
func (i includes) OpenModule(module string, _ *source.File) (*source.File, error) {
	text, ok := sysdef.Module(module)
	if !ok {
		return nil, fmt.Errorf("%w %s", source.ErrNoModule, module)
	}

	return &source.File{Spec: "SYS$LIBRARY:PLIGSYSDEF.TLB(" + module + ")", Lines: text}, nil
}

// lines is a file's text as its records.
func lines(text []byte) []string {
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
}

// assemble assembles a module's MACRO file into an object module, lang
// naming the language processor in its header. A warning is an error
// here, as it is for the compiler.
func assemble(name, lang string, macro []string, macros asm.MacroLibrary) (*obj.Module, error) {
	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(macros)

	if _, err := a.Assemble(strings.Join(macro, "\n") + "\n"); err != nil {
		var list *asm.Errors
		if errors.As(err, &list) {
			err = errors.Join(list.List...)
		}

		return nil, fmt.Errorf("%s.MAR: %w", name, err)
	}

	if w := a.Warnings(); len(w) > 0 {
		return nil, fmt.Errorf("%s.MAR: %w", name, errors.Join(w...))
	}

	m, err := a.Object(asm.ObjectOptions{Created: buildTime, Language: lang})
	if err != nil {
		return nil, fmt.Errorf("%s.MAR: %w", name, err)
	}

	return m, nil
}
