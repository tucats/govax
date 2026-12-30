package rtlbuild

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/message"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/vmsdef"
)

// Library describes one run-time library's sources.
type Library struct {
	// Name is the image's name (FTNRTL).
	Name string

	// OptionsFile and SourceDir are where, in the file system Build is
	// given, the LINK options file and the MACRO modules are.
	OptionsFile, SourceDir string

	// Time is each module's creation time and the link time.
	Time time.Time

	// MacroLibrary, if it isn't empty, is a MACRO source in SourceDir
	// (rtlshim.mar) of macro definitions that every module may use: it
	// is built into a macro library, as LIBRARY/CREATE/MACRO would, and
	// searched before the system macros, as "MACRO X+RTLSHIM/LIBRARY"
	// searches it (docs/planning/PHASE-175 - RTL images.md, B.7).
	MacroLibrary string

	// NoTraceback links the image /NOTRACEBACK, with no traceback
	// records, as VMS's own run-time libraries are (B.5): a condition
	// inside one shows blank module and routine columns.
	NoTraceback bool
}

// Build builds lib's image from the sources in fsys and returns it,
// naming the assembler in each module's header and the linker in the
// image header with govax's version ("1.3-1777"; "" for none).
func Build(fsys fs.FS, lib Library, version string) ([]byte, error) {
	options, err := readOptions(fsys, lib)
	if err != nil {
		return nil, err
	}

	system, err := asm.SystemMacros()
	if err != nil {
		return nil, err
	}

	macros := []asm.MacroLibrary{system}

	if lib.MacroLibrary != "" {
		own, err := sourceMacros(fsys, path.Join(lib.SourceDir, lib.MacroLibrary), lib.Time, version)
		if err != nil {
			return nil, err
		}

		macros = append([]asm.MacroLibrary{own}, macros...)
	}

	var modules []link.Input

	for _, f := range options.Files {
		if f.Library || f.Shareable || len(f.Include) > 0 {
			return nil, fmt.Errorf("%s: %s: only object modules may be named", lib.OptionsFile, f.Name)
		}

		m, err := module(fsys, lib, moduleName(f.Name), macros, version)
		if err != nil {
			return nil, err
		}

		modules = append(modules, link.Input{File: f.Name, Module: m, Cluster: f.Cluster})
	}

	img, err := link.Link(modules, link.Options{
		ImageName:  lib.Name,
		Time:       lib.Time,
		LinkerID:   buildver.LinkerID(version),
		Traceback:  !lib.NoTraceback,
		Sources:    []link.SymbolSource{dclcmd.GovaxSymbols(nil)},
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

	// Any message from LINK (an undefined symbol, say) is a mistake in
	// the sources.
	if len(img.Messages) > 0 {
		text := make([]string, len(img.Messages))
		for i, m := range img.Messages {
			text[i] = fmt.Sprint(m)
		}

		return nil, fmt.Errorf("LINK: %s", strings.Join(text, "\n"))
	}

	return img.Bytes, nil
}

// readOptions reads lib's options file.
func readOptions(fsys fs.FS, lib Library) (*link.OptionsFile, error) {
	text, err := fs.ReadFile(fsys, lib.OptionsFile)
	if err != nil {
		return nil, err
	}

	p := link.OptionsParser{Shareable: true}

	for line := range strings.SplitSeq(strings.TrimRight(string(text), "\n"), "\n") {
		if err := p.Line(line); err != nil {
			return nil, fmt.Errorf("%s: %w", lib.OptionsFile, err)
		}
	}

	o, err := p.End()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", lib.OptionsFile, err)
	}

	if names := o.Unimplemented(); len(names) > 0 {
		return nil, fmt.Errorf("%s: %s isn't supported", lib.OptionsFile, strings.Join(names, ", "))
	}

	return o, nil
}

// sourceMacros builds the macro library LIBRARY/CREATE/MACRO would
// make of the MACRO source file in fsys, at time when, its librarian
// named with govax's version, and returns it for the assembler to search. A warning from the librarian is an
// error: a library's own sources should draw none.
func sourceMacros(fsys fs.FS, file string, when time.Time, version string) (asm.MacroLibrary, error) {
	text, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}

	b, err := lbr.Create(lbr.TypeMacro)
	if err != nil {
		return nil, err
	}

	stamp := vmsdef.Time(when)
	b.Librarian = buildver.Librarian(version)
	b.Created, b.Updated = stamp, stamp

	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n"), "\n")

	entries, warns, err := b.MacroModules(lines, true)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	if len(warns) > 0 {
		return nil, fmt.Errorf("%s: %w", file, errors.Join(warns...))
	}

	for _, e := range entries {
		e.Inserted = stamp

		if err := b.Insert(e); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}

	l, err := lbr.Open(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	return asm.NewMacroLibrary(l)
}

// moduleName is the source's name for an options file's object file
// name: ftn_vector for FTN_VECTOR.OBJ.
func moduleName(file string) string {
	if dot := strings.IndexByte(file, '.'); dot >= 0 {
		file = file[:dot]
	}

	return strings.ToLower(file)
}

// module makes the object module that an options file names: of
// <SourceDir>/<name>.mar, a MACRO source, or, when there is no such
// file, of <SourceDir>/<name>.msg, a message source file, which the
// Message utility compiles (compileMessages).
func module(fsys fs.FS, lib Library, name string, macros []asm.MacroLibrary, version string) (*obj.Module, error) {
	if _, err := fs.Stat(fsys, path.Join(lib.SourceDir, name+".mar")); err == nil {
		return assemble(fsys, lib, name, macros, buildver.Tool("MACRO", version))
	}

	if _, err := fs.Stat(fsys, path.Join(lib.SourceDir, name+messageType)); err == nil {
		return compileMessages(fsys, lib, name, version)
	}

	return nil, fmt.Errorf("%s: no source for %s (%s.mar or %s%s)", lib.OptionsFile, strings.ToUpper(name), name, name, messageType)
}

// messageType is the file type of a message source file.
const messageType = ".msg"

// compileMessages compiles <SourceDir>/<name>.msg, a message source
// file, into an object module, as the MESSAGE command does. The module
// holds the library's messages as a message section, which LINK puts in
// the image, so that a program that uses the library finds the text of
// the library's conditions with no table in govax
// (docs/planning/PHASE-214 - message utility.md, Decision 15). A
// diagnostic is an error here: a library's own sources should draw
// none.
func compileMessages(fsys fs.FS, lib Library, name, version string) (*obj.Module, error) {
	file := path.Join(lib.SourceDir, name+messageType)

	text, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}

	// The source's lines end with line feeds, whatever the host.
	text = []byte(strings.ReplaceAll(string(text), "\r\n", "\n"))

	r := message.Compile([]message.Source{{Name: strings.ToUpper(name), Spec: strings.ToUpper(name + messageType), Text: text, Revised: lib.Time}})
	if !r.OK() {
		var problems []error

		for _, d := range r.Diagnostics {
			problems = append(problems, fmt.Errorf("%v", d))
		}

		if r.NoMessages {
			problems = append(problems, errors.New("the source defines no messages"))
		}

		return nil, fmt.Errorf("%s: %w", file, errors.Join(problems...))
	}

	m, err := r.Object(message.ObjectOptions{
		Module:   r.ModuleName(),
		Language: buildver.Tool("MESSAGE", version),
		Created:  lib.Time,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	return m, nil
}

// MessageFile builds a message file: the image that LINK/SHAREABLE makes
// of the message module of <SourceDir>/<name>.msg alone, which SET
// MESSAGE takes as a process message file. image is the image's name
// (JSONMSG). The times and the tools' names are lib's and version's, as
// Build's are.
func MessageFile(fsys fs.FS, lib Library, name, image, version string) ([]byte, error) {
	m, err := compileMessages(fsys, lib, name, version)
	if err != nil {
		return nil, err
	}

	img, err := link.Link([]link.Input{{File: strings.ToUpper(name) + ".OBJ", Module: m}}, link.Options{
		ImageName: image,
		Time:      lib.Time,
		LinkerID:  buildver.LinkerID(version),
		Traceback: true,
		Shareable: true,
	})
	if err != nil {
		return nil, err
	}

	if len(img.Messages) > 0 {
		text := make([]string, len(img.Messages))
		for i, m := range img.Messages {
			text[i] = fmt.Sprint(m)
		}

		return nil, fmt.Errorf("LINK: %s", strings.Join(text, "\n"))
	}

	return img.Bytes, nil
}

// assemble assembles <SourceDir>/<name>.mar into an object module, its
// language processor header language. A warning is an error here: a
// library's own sources should draw none.
func assemble(fsys fs.FS, lib Library, name string, macros []asm.MacroLibrary, language string) (*obj.Module, error) {
	file := path.Join(lib.SourceDir, name+".mar")

	text, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}

	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(macros...)

	if _, err := a.Assemble(string(text)); err != nil {
		var list *asm.Errors
		if errors.As(err, &list) {
			err = errors.Join(list.List...)
		}

		return nil, fmt.Errorf("%s: %w", file, err)
	}

	if w := a.Warnings(); len(w) > 0 {
		return nil, fmt.Errorf("%s: %w", file, errors.Join(w...))
	}

	m, err := a.Object(asm.ObjectOptions{Created: lib.Time, Language: language})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	return m, nil
}
