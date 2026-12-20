// Package build makes VMOUNT.EXE and DISMOUNT.EXE from their sources
// (internal/mountcmd), with internal/pli, internal/asm, and
// internal/link, as BUILDMOUNT.COM's commands would:
//
//	$ PLI VMOUNT
//	$ LINK/NOTRACEBACK VMOUNT
//
// and the same for DISMOUNT. Each source is compiled /OPTIMIZE (the
// default), its %INCLUDE modules ($MNTDEF, SYS$MOUNT, ...) read from
// govax's system definitions, as SYS$LIBRARY:PLIGSYSDEF.TLB has them,
// and its MACRO assembled in memory, as the PLI command assembles it.
// The images are linked /NOTRACEBACK, as VMS's system programs are.
//
// Everything that would vary from build to build (the compile, assembly,
// and link times, and the tools' names, which carry govax's version) is
// fixed, so the same source always makes the same image, byte for byte,
// and the committed images can be checked against it. The link's symbols
// are govax's own (dclcmd.BuiltinSources): PLIGRTL from the image built
// into govax, LIBRTL from govax's tables, and the services' images,
// MOUNTSHR and DISMNTSHR, from theirs, so the images are the same
// wherever they are built.
//
// It is a package of its own, not part of internal/mountcmd, because it
// needs the LINK command's symbol tables, and internal/sysvol, which
// dclcmd uses, needs internal/mountcmd for the images.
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
	"github.com/tucats/govax/internal/mountcmd"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/pli"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/pli/sysdef"
)

// buildTime is the sources' compile and creation time and the link time,
// fixed so the same sources always make the same image. The compiler's and
// linker's names carry the govax version Build is given.
var buildTime = time.Date(2026, time.December, 19, 0, 0, 0, 0, time.UTC)

// Build builds the program p from its source in fsys (laid out as
// internal/mountcmd's Files are) and returns the image, naming the
// compiler (in the object's header and the MACRO file's heading) and the
// linker with govax's version ("1.3-1777"; "" for none).
func Build(fsys fs.FS, p mountcmd.Program, version string) ([]byte, error) {
	macros, err := asm.SystemMacros()
	if err != nil {
		return nil, err
	}

	macro, err := compile(fsys, p, version)
	if err != nil {
		return nil, err
	}

	module, err := assemble(p, macro, macros, buildver.Tool("PL/I", version))
	if err != nil {
		return nil, err
	}

	img, err := link.Link([]link.Input{{File: p.Name + ".OBJ", Module: module}}, link.Options{
		ImageName: p.Name,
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

		return nil, fmt.Errorf("LINK %s: %s", p.Name, strings.Join(text, "\n"))
	}

	return img.Bytes, nil
}

// compile compiles p's source, /OPTIMIZE, and returns its MACRO file.
// Any message is an error: the sources draw none.
func compile(fsys fs.FS, p mountcmd.Program, version string) ([]string, error) {
	text, err := fs.ReadFile(fsys, p.Source)
	if err != nil {
		return nil, err
	}

	result := pli.Compile(pli.Options{
		Opener:      modules{},
		Version:     version,
		Compiled:    buildTime,
		CommandLine: "PLI " + p.Name,
		Optimize:    true,
	}, []pli.File{{
		Spec:  p.Name + ".PLI",
		Name:  p.Name,
		Lines: lines(text),
	}})

	if len(result.Messages) > 0 {
		list := make([]string, len(result.Messages))
		for i, m := range result.Messages {
			list[i] = m.String()
		}

		return nil, fmt.Errorf("%s:\n%s", p.Source, strings.Join(list, "\n"))
	}

	return result.MACRO, nil
}

// modules reads the modules the sources' %INCLUDE statements name
// (source.Opener) from govax's system definitions. The programs have no
// include files of their own.
type modules struct{}

// OpenInclude refuses every include file: the sources name none.
func (modules) OpenInclude(name string, _ *source.File) (*source.File, error) {
	return nil, fmt.Errorf("%s: the MOUNT programs have no include files", name)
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

// assemble assembles p's MACRO file into an object module. A warning is
// an error here, as it is for the compiler.
func assemble(p mountcmd.Program, macro []string, macros asm.MacroLibrary, language string) (*obj.Module, error) {
	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(macros)

	if _, err := a.Assemble(strings.Join(macro, "\n") + "\n"); err != nil {
		var list *asm.Errors
		if errors.As(err, &list) {
			err = errors.Join(list.List...)
		}

		return nil, fmt.Errorf("%s.MAR: %w", p.Name, err)
	}

	if w := a.Warnings(); len(w) > 0 {
		return nil, fmt.Errorf("%s.MAR: %w", p.Name, errors.Join(w...))
	}

	m, err := a.Object(asm.ObjectOptions{Created: buildTime, Language: language})
	if err != nil {
		return nil, fmt.Errorf("%s.MAR: %w", p.Name, err)
	}

	return m, nil
}
