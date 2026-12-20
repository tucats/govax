// Package build makes WHAT.EXE from its source (internal/what), with
// internal/pli, internal/asm, and internal/link, as BUILDWHAT.COM's
// commands would:
//
//	$ PLI WHAT
//	$ LINK/NOTRACEBACK WHAT
//
// The source is compiled /OPTIMIZE (the default), its %INCLUDE modules
// ($JPIDEF, SYS$GETJPIW, ...) read from govax's system definitions, as
// SYS$LIBRARY:PLIGSYSDEF.TLB has them, and its MACRO assembled in memory,
// as the PLI command assembles it. The image is linked /NOTRACEBACK: VMS
// refuses to install an image with traceback /PRIVILEGED (INSTALL's
// IMGTRACED), and WHAT is meant to be installed with WORLD.
//
// Everything that would vary from build to build (the compile, assembly,
// and link times, and the tools' names, which carry govax's version) is
// fixed, so the same source always makes the same image, byte for byte,
// and the committed image can be checked against it. The link's symbols
// are govax's own (dclcmd.BuiltinSources): PLIGRTL from the image built
// into govax, and LIBRTL from govax's tables, so the image is the same
// wherever it is built.
//
// It is a package of its own, not part of internal/what, because it
// needs the LINK command's symbol tables, and internal/sysvol, which
// dclcmd uses, needs internal/what for the image.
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
	"github.com/tucats/govax/internal/pli"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/pli/sysdef"
	"github.com/tucats/govax/internal/what"
)

// buildTime is the source's compile and creation time and the link time,
// fixed so the same sources always make the same image. The compiler's and
// linker's names carry the govax version Build is given.
var buildTime = time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC)

// Build builds WHAT.EXE from the source in fsys (laid out as
// internal/what's Files are) and returns the image, naming the
// compiler (in the object's header and the MACRO file's heading) and the
// linker with govax's version ("1.3-1777"; "" for none).
func Build(fsys fs.FS, version string) ([]byte, error) {
	macros, err := asm.SystemMacros()
	if err != nil {
		return nil, err
	}

	macro, err := compile(fsys, version)
	if err != nil {
		return nil, err
	}

	module, err := assemble(macro, macros, buildver.Tool("PL/I", version))
	if err != nil {
		return nil, err
	}

	img, err := link.Link([]link.Input{{File: what.Name + ".OBJ", Module: module}}, link.Options{
		ImageName: what.Name,
		Time:      buildTime,
		LinkerID:  buildver.LinkerID(version),
		Traceback: false,
		Sources:   dclcmd.BuiltinSources(nil),
	})
	if err != nil {
		return nil, err
	}

	// Any message from LINK (an undefined symbol, say) is a mistake in
	// the source.
	if len(img.Messages) > 0 {
		text := make([]string, len(img.Messages))
		for i, m := range img.Messages {
			text[i] = fmt.Sprint(m)
		}

		return nil, fmt.Errorf("LINK: %s", strings.Join(text, "\n"))
	}

	return img.Bytes, nil
}

// compile compiles WHAT.PLI, /OPTIMIZE, and returns its MACRO file. Any
// message is an error: the source draws none.
func compile(fsys fs.FS, version string) ([]string, error) {
	text, err := fs.ReadFile(fsys, what.SourceFile)
	if err != nil {
		return nil, err
	}

	result := pli.Compile(pli.Options{
		Opener:      modules{},
		Version:     version,
		Compiled:    buildTime,
		CommandLine: "PLI " + what.Name,
		Optimize:    true,
	}, []pli.File{{
		Spec:  what.Name + ".PLI",
		Name:  what.Name,
		Lines: lines(text),
	}})

	if len(result.Messages) > 0 {
		list := make([]string, len(result.Messages))
		for i, m := range result.Messages {
			list[i] = m.String()
		}

		return nil, fmt.Errorf("%s:\n%s", what.SourceFile, strings.Join(list, "\n"))
	}

	return result.MACRO, nil
}

// modules reads the modules WHAT.PLI's %INCLUDE statements name
// (source.Opener) from govax's system definitions. WHAT has no include
// files of its own.
type modules struct{}

// OpenInclude refuses every include file: WHAT.PLI names none.
func (modules) OpenInclude(name string, _ *source.File) (*source.File, error) {
	return nil, fmt.Errorf("%s: WHAT.PLI has no include files", name)
}

// OpenModule reads the system definitions' module, as
// SYS$LIBRARY:PLIGSYSDEF.TLB holds it.
func (modules) OpenModule(module string, _ *source.File) (*source.File, error) {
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

// assemble assembles WHAT's MACRO file into an object module. A warning
// is an error here, as it is for the compiler.
func assemble(macro []string, macros asm.MacroLibrary, language string) (*obj.Module, error) {
	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(macros)

	if _, err := a.Assemble(strings.Join(macro, "\n") + "\n"); err != nil {
		var list *asm.Errors
		if errors.As(err, &list) {
			err = errors.Join(list.List...)
		}

		return nil, fmt.Errorf("WHAT.MAR: %w", err)
	}

	if w := a.Warnings(); len(w) > 0 {
		return nil, fmt.Errorf("WHAT.MAR: %w", errors.Join(w...))
	}

	m, err := a.Object(asm.ObjectOptions{Created: buildTime, Language: language})
	if err != nil {
		return nil, fmt.Errorf("WHAT.MAR: %w", err)
	}

	return m, nil
}
