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
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/pcalc"
	"github.com/tucats/govax/internal/pli"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/pli/sysdef"
)

// buildTime is each source's compile and creation time and the link time,
// fixed so the same sources always make the same image. The compiler's and
// linker's names carry the govax version Build is given.
var buildTime = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)

// ImageName is the image's name, as its header has it.
const ImageName = "PCALC"

// Build builds PCALC.EXE from the sources in fsys (laid out as
// internal/pcalc's Files are) and returns the image, naming the
// compiler (in the object's header and the MACRO file's heading) and the
// linker with govax's version ("1.3-1777"; "" for none).
func Build(fsys fs.FS, version string) ([]byte, error) {
	order, err := pcalc.Sources(fsys)
	if err != nil {
		return nil, err
	}

	if len(order) == 0 {
		return nil, errors.New(pcalc.OrderFile + ": no sources")
	}

	macros, err := asm.SystemMacros()
	if err != nil {
		return nil, err
	}

	objects := map[string]*obj.Module{}

	for _, name := range order {
		macro, err := compile(fsys, name, version)
		if err != nil {
			return nil, err
		}

		if objects[name], err = assemble(name, macro, macros, buildver.Tool("PL/I", version)); err != nil {
			return nil, err
		}
	}

	// The main program first, so the image is named for it and starts at
	// its transfer address.
	main := order[len(order)-1]
	inputs := []link.Input{{File: main + ".OBJ", Module: objects[main]}}

	for _, name := range order[:len(order)-1] {
		inputs = append(inputs, link.Input{File: name + ".OBJ", Module: objects[name]})
	}

	img, err := link.Link(inputs, link.Options{
		ImageName: ImageName,
		Time:      buildTime,
		LinkerID:  buildver.LinkerID(version),
		Traceback: true,
		Sources:   dclcmd.BuiltinSources(nil),
	})
	if err != nil {
		return nil, err
	}

	// Any message from LINK (an undefined symbol, say) is a mistake in the
	// sources.
	for _, m := range img.Messages {
		return nil, fmt.Errorf("LINK: %s", m)
	}

	return img.Bytes, nil
}

// compile compiles the source name, /G_FLOAT and /OPTIMIZE, and returns its
// MACRO file. Any message is an error: PCALC's sources draw none.
func compile(fsys fs.FS, name string, version string) ([]string, error) {
	file := pcalc.SourceFile(name)

	text, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}

	result := pli.Compile(pli.Options{
		Opener:      includes{fsys: fsys},
		Version:     version,
		Compiled:    buildTime,
		CommandLine: "PLI/G_FLOAT " + name,
		GFloat:      true,
		Optimize:    true,
	}, []pli.File{{
		Spec:  name + ".PLI",
		Name:  name,
		Lines: lines(text),
	}})

	if len(result.Messages) > 0 {
		var list []string
		for _, m := range result.Messages {
			list = append(list, m.String())
		}

		return nil, fmt.Errorf("%s:\n%s", file, strings.Join(list, "\n"))
	}

	return result.MACRO, nil
}

// includes reads the files and modules PCALC's %INCLUDE statements name
// (source.Opener): a file from fsys's source directory, 'PCKINDS.INC' being
// src/pckinds.inc; a module from govax's system definitions.
type includes struct {
	fsys fs.FS
}

// OpenInclude reads the include file name.
func (i includes) OpenInclude(name string, _ *source.File) (*source.File, error) {
	text, err := fs.ReadFile(i.fsys, pcalc.IncludeFile(name))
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

// assemble assembles a source's MACRO file into an object module. A warning
// is an error here, as it is for the compiler.
func assemble(name string, macro []string, macros asm.MacroLibrary, language string) (*obj.Module, error) {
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

	m, err := a.Object(asm.ObjectOptions{Created: buildTime, Language: language})
	if err != nil {
		return nil, fmt.Errorf("%s.MAR: %w", name, err)
	}

	return m, nil
}
