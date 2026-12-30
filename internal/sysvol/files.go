package sysvol

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/fcalc"
	"github.com/tucats/govax/internal/ftnrtl"
	"github.com/tucats/govax/internal/jsonrtl"
	"github.com/tucats/govax/internal/mountcmd"
	"github.com/tucats/govax/internal/pcalc"
	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/sysdeflib"
	"github.com/tucats/govax/internal/what"
)

// The system volume's label, and its default device and disk type
// (Decision 0). The label is at most 12 characters, ODS-2's limit.
const (
	Label         = "GOVAXSYS"
	DefaultDevice = "DUA0"
	DefaultType   = "RD54"
)

// The directories on the volume. Root is [SYSTEM], which govax's
// SYS$SYSROOT names; the others are its subdirectories, each the place a
// system logical name leads (STARTUP.COM defines them, Decision 5).
const (
	Root    = "[SYSTEM]"
	Rooted  = "[SYSTEM.]"        // Root as SYS$SYSROOT's equivalence has it, the root of the names below
	SysExe  = "[SYSTEM.SYSEXE]"  // SYS$SYSTEM: the page file, the images
	SysMgr  = "[SYSTEM.SYSMGR]"  // SYS$MANAGER: the startup procedures, the grammars
	SysHlp  = "[SYSTEM.SYSHLP]"  // SYS$HELP: the help libraries
	SysLib  = "[SYSTEM.SYSLIB]"  // SYS$LIBRARY and SYS$SHARE: libraries, FTNRTL.EXE, PLIGRTL.EXE
	SysMsg  = "[SYSTEM.SYSMSG]"  // SYS$MESSAGE: message files, for SET MESSAGE and message pointers
	Sources = "[SYSTEM.SOURCES]" // SYS$SOURCES: FTNRTL's, PLIGRTL's, the run-time library images', the kernel's, and STARLET's sources
)

// HelpSources holds HELPLIB.HLB's help files, and DebugHelpSources, below
// it, DBG$HELP.HLB's, UAFHelpSources UAFHELP.HLB's, SysmanHelpSources
// SYSMANHELP.HLB's, DiskquotaHelpSources DISKQUOTAHELP.HLB's, and
// EDTHelpSources EDTHELP.HLB's (BUILDHELP.COM builds the libraries from
// them).
const (
	HelpSources      = "[SYSTEM.SYSHLP.SOURCES]"
	DebugHelpSources = "[SYSTEM.SYSHLP.SOURCES.DEBUG]"
	UAFHelpSources   = "[SYSTEM.SYSHLP.SOURCES.AUTHORIZE]"

	SysmanHelpSources    = "[SYSTEM.SYSHLP.SOURCES.SYSMAN]"
	DiskquotaHelpSources = "[SYSTEM.SYSHLP.SOURCES.DISKQUOTA]"
	EDTHelpSources       = "[SYSTEM.SYSHLP.SOURCES.EDT]"
)

// Examples holds example programs, and FcalcExamples, below it, fcalc's
// sources (internal/fcalc), with BUILDFCALC.COM, which builds the
// SYS$SYSTEM:FCALC.EXE the volume also has (Phase 111's subtask 12);
// PcalcExamples, beside it, PCALC's (internal/pcalc), its PL/I twin, with
// BUILDPCALC.COM and SYS$SYSTEM:PCALC.EXE (Phase 133's subtask 15);
// CLIExamples LEDGER, a PL/I program that defines commands with SET
// COMMAND and parses them with the CLI$ routines, with its command
// definition files and a README.TXT (internal/bootdata's examples/cli;
// docs/planning/PHASE-142 - DCL API support.md, subtask 12);
// DCLSHRExamples the sources of SYS$SHARE:DCLSHR.EXE and
// SYS$SYSTEM:TYPE.EXE (internal/dclshr), with BUILDDCLSHR.COM, MYTYPE.CLD,
// and a README.TXT (docs/planning/PHASE-154 - native TYPE.md, D.8).
// MountExamples the sources of SYS$SYSTEM:VMOUNT.EXE and DISMOUNT.EXE,
// the MOUNT and DISMOUNT commands (internal/mountcmd), with
// BUILDMOUNT.COM (docs/planning/PHASE-193 - mount services.md, Decision
// 12). JSONExamples the sources of SYS$SHARE:JSONRTL.EXE, the JSON
// library (internal/jsonrtl), with BUILDJSONRTL.COM, a sample program in
// MACRO-32, Fortran, and PL/I, the file that it reads, JSONDEMO.COM, and
// a README.TXT (docs/planning/PHASE-213 - JSON library.md, subtask 8).
// Examples itself, SYS$EXAMPLES, holds WHAT's sources, with
// BUILDWHAT.COM, WHAT.CLD, WHAT.HLP, and WHAT.TXT (internal/what;
// docs/planning/PHASE-159 - WHAT utility.md, D.9).
const (
	Examples       = "[SYSTEM.SYSHLP.EXAMPLES]"
	FcalcExamples  = "[SYSTEM.SYSHLP.EXAMPLES.FCALC]"
	PcalcExamples  = "[SYSTEM.SYSHLP.EXAMPLES.PCALC]"
	CLIExamples    = "[SYSTEM.SYSHLP.EXAMPLES.CLI]"
	DCLSHRExamples = "[SYSTEM.SYSHLP.EXAMPLES.DCLSHR]"
	MountExamples  = "[SYSTEM.SYSHLP.EXAMPLES.MOUNT]"
	JSONExamples   = "[SYSTEM.SYSHLP.EXAMPLES.JSON]"
)

// cliExampleFiles are CLIExamples' files, internal/bootdata's
// examples/cli, by their names there.
var cliExampleFiles = []string{"ledger.pli", "ledger.cld", "ledgercmd.cld", "readme.txt"}

// Directories lists every directory on the volume, each after its parent,
// the order they are made in.
var Directories = []string{Root, SysExe, SysMgr, SysHlp, HelpSources, DebugHelpSources, UAFHelpSources,
	SysmanHelpSources, DiskquotaHelpSources, EDTHelpSources, Examples, FcalcExamples, PcalcExamples, CLIExamples, DCLSHRExamples, MountExamples, JSONExamples, SysLib, SysMsg, Sources}

// PageFile is the default page file's place on the volume, by directory
// and name (Decision 8). It isn't one of Files(): the page file's own
// code makes it (internal/rms's pagefile.go), at vax.sysgen.paging.size
// blocks, and nothing in it outlives the session, so it has no contents
// to supply, compare, or refresh.
const PageFile = SysExe + "PAGEFILE.SYS"

// Format is how a file's contents are laid out in records on the volume.
type Format int

const (
	// Text is a text file: variable-length records with carriage-return
	// carriage control, one record per line, as CREATE and EDIT make them.
	Text Format = iota

	// Binary is a file of 512-byte fixed-length records with no carriage
	// control, the form LINK gives an image and LIBRARY a library. Its
	// contents are padded with zeros to a whole number of records.
	Binary
)

// String names a Format as SHOW and the tests do.
func (f Format) String() string {
	switch f {
	case Text:
		return "text"
	case Binary:
		return "binary"
	}

	return fmt.Sprintf("Format(%d)", int(f))
}

// Kind is whose a file is: govax's, kept up to date by later versions of
// govax, or the user's, which govax only starts.
type Kind int

const (
	// Supplied is a file govax supplies: in the manifest, and replaced by
	// a newer govax's copy unless the user has changed it.
	Supplied Kind = iota

	// Seeded is a file govax writes once, if it's missing, and never
	// again: a starting point for the user's own (SYSTARTUP_VMS.COM,
	// SYLOGIN.COM).
	Seeded
)

// File is one file on the system volume.
type File struct {
	// Directory is one of the directories above, such as SysLib.
	Directory string

	// Name is the file's name and type, uppercase, such as "FTNRTL.EXE".
	Name string

	// Format is how its contents are recorded.
	Format Format

	// Kind is whose it is.
	Kind Kind

	// HelpLibrary marks a help library, which the refresh treats module by
	// module (helplib.go).
	HelpLibrary bool

	// read returns the file's contents as govax carries them, before
	// they're put in their canonical form (Contents).
	read func() ([]byte, error)
}

// Spec is the file's specification on the volume, without a device or
// version: "[SYSTEM.SYSLIB]FTNRTL.EXE".
func (f File) Spec() string {
	return f.Directory + f.Name
}

// Contents returns the file's contents in their canonical form for its
// format (Canonical): what govax writes, and what a manifest's sum is of.
func (f File) Contents() ([]byte, error) {
	data, err := f.read()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Spec(), err)
	}

	return Canonical(data, f.Format), nil
}

// Files returns every file on the system volume, in the order Populate
// writes them: directory by directory, as Directories lists them.
func Files() []File {
	files := []File{
		{Directory: SysExe, Name: "FCALC.EXE", Format: Binary, read: fcalcFile(fcalc.ImageFile)},
		{Directory: SysExe, Name: "PCALC.EXE", Format: Binary, read: pcalcFile(pcalc.ImageFile)},
		// TYPE (docs/planning/PHASE-154 - native TYPE.md): DCL runs it for
		// the TYPE command while it is there.
		{Directory: SysExe, Name: "TYPE.EXE", Format: Binary, read: dclshrFile(dclshr.TypeImageFile)},
		// WHAT (docs/planning/PHASE-159 - WHAT utility.md): off until a
		// manager installs it and gives SET COMMAND for it (WHAT.TXT).
		{Directory: SysExe, Name: "WHAT.EXE", Format: Binary, read: whatFile(what.ImageFile)},
		// MOUNT and DISMOUNT (docs/planning/PHASE-193 - mount
		// services.md, Decision 12): DCL runs them for the commands.
		{Directory: SysExe, Name: mountcmd.Mount.ImageName(), Format: Binary, read: mountcmdFile(mountcmd.Mount.Image)},
		{Directory: SysExe, Name: mountcmd.Dismount.ImageName(), Format: Binary, read: mountcmdFile(mountcmd.Dismount.Image)},

		{Directory: SysMgr, Name: "STARTUP.COM", Format: Text, read: boot("startup.com")},
		{Directory: SysMgr, Name: "SYSTARTUP_VMS.COM", Format: Text, Kind: Seeded, read: boot("systartup_vms.com")},
		{Directory: SysMgr, Name: "SYLOGIN.COM", Format: Text, Kind: Seeded, read: boot("sylogin.com")},
		{Directory: SysMgr, Name: "SYSHUTDWN.COM", Format: Text, read: boot("syshutdwn.com")},
		{Directory: SysMgr, Name: "ADDUSER.COM", Format: Text, read: boot("adduser.com")},
		{Directory: SysMgr, Name: "CONSOLE.DCL", Format: Text, read: boot("console.dcl")},
		{Directory: SysMgr, Name: "DEBUG.DCL", Format: Text, read: boot("debug.dcl")},

		{Directory: SysHlp, Name: bootdata.HelpLibraryName(bootdata.HelpLibrary), Format: Binary, HelpLibrary: true, read: boot(bootdata.HelpLibrary)},
		{Directory: SysHlp, Name: bootdata.HelpLibraryName(bootdata.DebugHelpLibrary), Format: Binary, HelpLibrary: true, read: boot(bootdata.DebugHelpLibrary)},
		{Directory: SysHlp, Name: bootdata.HelpLibraryName(bootdata.UAFHelpLibrary), Format: Binary, HelpLibrary: true, read: boot(bootdata.UAFHelpLibrary)},
		{Directory: SysHlp, Name: bootdata.HelpLibraryName(bootdata.SysmanHelpLibrary), Format: Binary, HelpLibrary: true, read: boot(bootdata.SysmanHelpLibrary)},
		{Directory: SysHlp, Name: bootdata.HelpLibraryName(bootdata.DiskquotaHelpLibrary), Format: Binary, HelpLibrary: true, read: boot(bootdata.DiskquotaHelpLibrary)},
		{Directory: SysHlp, Name: bootdata.HelpLibraryName(bootdata.EDTHelpLibrary), Format: Binary, HelpLibrary: true, read: boot(bootdata.EDTHelpLibrary)},

		{Directory: SysLib, Name: strings.ToUpper(bootdata.StarletLibrary), Format: Binary, read: boot(bootdata.StarletLibrary)},
		{Directory: SysLib, Name: "FTNRTL.EXE", Format: Binary, read: ftnrtlFile(ftnrtl.ImageFile)},
		{Directory: SysLib, Name: plirtl.Name + ".EXE", Format: Binary, read: plirtlFile(plirtl.ImageFile)},
		{Directory: SysLib, Name: dclshr.Name + ".EXE", Format: Binary, read: dclshrFile(dclshr.ImageFile)},
		{Directory: SysLib, Name: jsonrtl.Name + ".EXE", Format: Binary, read: jsonrtlFile(jsonrtl.ImageFile)},
		// JSONRTL's message file, for SET MESSAGE (the libraries of
		// internal/rtlimage bring theirs in rtlImageFiles).
		{Directory: SysMsg, Name: jsonrtl.MessageName + ".EXE", Format: Binary, read: jsonrtlFile(jsonrtl.MessageFile)},
		// The definition modules' libraries, committed (internal/sysdeflib).
		{Directory: SysLib, Name: "FORSYSDEF.TLB", Format: Binary, read: sysdefFile(sysdeflib.FortranFile)},
		// PL/I's modules, named so that a copy of VMS's PLISYSDEF.TLB put
		// in SYS$LIBRARY is never replaced (docs/planning/PHASE-130 - PLI
		// and VMS.md, A.7).
		{Directory: SysLib, Name: "PLIGSYSDEF.TLB", Format: Binary, read: sysdefFile(sysdeflib.PLIFile)},
	}

	// The help libraries' sources, which BUILDHELP.COM builds them from.
	files = append(files, helpSources(HelpSources, bootdata.HelpSourceDir)...)
	files = append(files, helpSources(DebugHelpSources, bootdata.DebugHelpSourceDir)...)
	files = append(files, helpSources(UAFHelpSources, bootdata.UAFHelpSourceDir)...)
	files = append(files, helpSources(SysmanHelpSources, bootdata.SysmanHelpSourceDir)...)
	files = append(files, helpSources(DiskquotaHelpSources, bootdata.DiskquotaHelpSourceDir)...)
	files = append(files, helpSources(EDTHelpSources, bootdata.EDTHelpSourceDir)...)

	// fcalc's sources, and the procedure that builds FCALC.EXE from them.
	for _, name := range fcalcSources() {
		files = append(files, File{
			Directory: FcalcExamples,
			Name:      strings.ToUpper(path.Base(name)),
			Format:    Text,
			read:      fcalcFile(name),
		})
	}

	files = append(files, File{Directory: FcalcExamples, Name: "BUILDFCALC.COM", Format: Text, read: fcalcFile(fcalc.ProcedureFile)})

	// PCALC's sources, its include files, and the procedure that builds
	// PCALC.EXE from them.
	for _, name := range pcalcSources() {
		files = append(files, File{
			Directory: PcalcExamples,
			Name:      strings.ToUpper(path.Base(name)),
			Format:    Text,
			read:      pcalcFile(name),
		})
	}

	files = append(files, File{Directory: PcalcExamples, Name: "BUILDPCALC.COM", Format: Text, read: pcalcFile(pcalc.ProcedureFile)})

	// The CLI$ routines' example.
	for _, name := range cliExampleFiles {
		files = append(files, File{
			Directory: CLIExamples,
			Name:      strings.ToUpper(name),
			Format:    Text,
			read:      boot("examples/cli/" + name),
		})
	}

	// The vault's sample backup procedure (docs/planning/PHASE-204 -
	// tape vault.md, Decision 15).
	files = append(files, File{Directory: Examples, Name: "VAULT_BACKUP.COM", Format: Text, read: boot("examples/vault_backup.com")})

	// WHAT's sources, its command definition, help, build procedure,
	// and WHAT.TXT, in SYS$EXAMPLES itself.
	for _, name := range what.ExampleFiles() {
		files = append(files, File{
			Directory: Examples,
			Name:      what.VolumeName(name),
			Format:    Text,
			read:      whatFile(name),
		})
	}

	// MOUNT's and DISMOUNT's sources, and the procedure that builds
	// them.
	for _, name := range mountcmd.ExampleFiles() {
		files = append(files, File{
			Directory: MountExamples,
			Name:      mountcmd.VolumeName(name),
			Format:    Text,
			read:      mountcmdFile(name),
		})
	}

	// DCLSHR's and TYPE's sources, the options and procedure that build
	// them, MYTYPE.CLD, and README.TXT.
	for _, name := range dclshrExampleFiles() {
		files = append(files, File{
			Directory: DCLSHRExamples,
			Name:      strings.ToUpper(path.Base(name)),
			Format:    Text,
			read:      dclshrFile(name),
		})
	}

	// JSONRTL's sources, the options and the procedure that build it, the
	// sample program in three languages, the file that it reads, the
	// procedure that runs it, and README.TXT.
	for _, name := range jsonrtl.ExampleFiles() {
		files = append(files, File{
			Directory: JSONExamples,
			Name:      jsonrtl.VolumeName(name),
			Format:    Text,
			read:      jsonrtlFile(name),
		})
	}

	// FTNRTL's sources: every module, then the options that link them, and
	// the procedure that builds the library from them.
	for _, name := range rtlSources(ftnrtl.Files, ftnrtl.SourceDir) {
		files = append(files, File{
			Directory: Sources,
			Name:      strings.ToUpper(path.Base(name)),
			Format:    Text,
			read:      ftnrtlFile(name),
		})
	}

	files = append(files,
		File{Directory: Sources, Name: strings.ToUpper(ftnrtl.OptionsFile), Format: Text, read: ftnrtlFile(ftnrtl.OptionsFile)},
		File{Directory: Sources, Name: "BUILDFTN.COM", Format: Text, read: boot("buildftn.com")},
	)

	// PLIGRTL's sources, the options that link them (named for the
	// image, as the LINK command in BUILDPLIGRTL.COM reads them), and the
	// procedure that builds the library from them.
	for _, name := range rtlSources(plirtl.Files, plirtl.SourceDir) {
		files = append(files, File{
			Directory: Sources,
			Name:      strings.ToUpper(path.Base(name)),
			Format:    Text,
			read:      plirtlFile(name),
		})
	}

	files = append(files,
		File{Directory: Sources, Name: plirtl.Name + ".OPT", Format: Text, read: plirtlFile(plirtl.OptionsFile)},
		File{Directory: Sources, Name: "BUILDPLIGRTL.COM", Format: Text, read: boot("buildpligrtl.com")},

		// The microkernel's sources, which STARTUP.COM assembles.
		File{Directory: Sources, Name: "KERNEL.ASM", Format: Text, read: boot("kernel.asm")},
		File{Directory: Sources, Name: "SSDEF.ASM", Format: Text, read: boot("ssdef.asm")},

		// STARLET's sources, and the procedure that builds the library.
		File{Directory: Sources, Name: strings.ToUpper(bootdata.StarletSource), Format: Text, read: boot(bootdata.StarletSource)},
		File{Directory: Sources, Name: strings.ToUpper(bootdata.StarletDefSource), Format: Text, read: boot(bootdata.StarletDefSource)},
		File{Directory: Sources, Name: "BUILDSTARLET.COM", Format: Text, read: boot("buildstarlet.com")},

		// The procedure that builds the help libraries from their sources.
		File{Directory: Sources, Name: "BUILDHELP.COM", Format: Text, read: boot("buildhelp.com")},

		// The macros the run-time library images' sources are made of
		// (docs/planning/PHASE-175 - RTL images.md, B.7).
		File{Directory: Sources, Name: strings.ToUpper(rtlimage.MacroSource), Format: Text, read: rtlimageFile(path.Join(rtlimage.SourceDir, rtlimage.MacroSource))},
	)

	files = append(files, rtlImageFiles()...)

	// Directory by directory, in Directories' order; within one, as above.
	order := map[string]int{}
	for i, d := range Directories {
		order[d] = i
	}

	sort.SliceStable(files, func(i, j int) bool { return order[files[i].Directory] < order[files[j].Directory] })

	return files
}

// helpSources are the system volume's copies, in the directory dir, of the
// help files in bootdata's directory embedded, sorted.
func helpSources(dir, embedded string) []File {
	entries, err := fs.ReadDir(bootdata.FS, embedded)
	if err != nil {
		panic("sysvol: " + err.Error()) // embedded, so there by construction
	}

	var files []File

	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".hlp") {
			files = append(files, File{
				Directory: dir,
				Name:      strings.ToUpper(e.Name()),
				Format:    Text,
				read:      boot(path.Join(embedded, e.Name())),
			})
		}
	}

	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })

	return files
}

// Resolved maps the names govax reads some of its built-in files by, through
// its resolver (internal/respath), to the system volume's copies that stand
// in for them (Decision 4): the grammars and the help files, read as govax
// starts. A copy on the host (in the current directory or a --path
// directory) still comes first, and govax's own last. (The help libraries
// aren't here: HELP finds SYS$HELP's through RMS, internal/dclcmd's help.go.)
var Resolved = map[string]string{
	"console.dcl": SysMgr + "CONSOLE.DCL",
	"debug.dcl":   SysMgr + "DEBUG.DCL",
}

// Lookup returns the file whose specification is spec (in any case), and
// true, or false if no file on the volume has it.
func Lookup(spec string) (File, bool) {
	for _, f := range Files() {
		if strings.EqualFold(f.Spec(), spec) {
			return f, true
		}
	}

	return File{}, false
}

// boot returns a reader of one of internal/bootdata's files.
func boot(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(bootdata.FS, name) }
}

// fcalcFile returns a reader of one of internal/fcalc's files.
func fcalcFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(fcalc.Files, name) }
}

// fcalcSources returns the names, in fcalc.Files, of fcalc's sources, in
// the order they are compiled (BUILDFCALC.COM's).
func fcalcSources() []string {
	modules, err := fcalc.Modules(fcalc.Files)
	if err != nil {
		panic("sysvol: " + err.Error()) // embedded, so there by construction
	}

	names := make([]string, len(modules))
	for i, m := range modules {
		names[i] = fcalc.SourceFile(m)
	}

	return names
}

// mountcmdFile returns a reader of one of internal/mountcmd's files.
func mountcmdFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(mountcmd.Files, name) }
}

// sysdefFile returns a reader of one of internal/sysdeflib's libraries.
func sysdefFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return sysdeflib.Read(name) }
}

// whatFile returns a reader of one of internal/what's files.
func whatFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(what.Files, name) }
}

// pcalcFile returns a reader of one of internal/pcalc's files.
func pcalcFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(pcalc.Files, name) }
}

// pcalcSources returns the names, in pcalc.Files, of PCALC's sources, in
// the order they are compiled (BUILDPCALC.COM's), then its include files.
func pcalcSources() []string {
	sources, err := pcalc.Sources(pcalc.Files)
	if err != nil {
		panic("sysvol: " + err.Error()) // embedded, so there by construction
	}

	names := make([]string, len(sources))
	for i, s := range sources {
		names[i] = pcalc.SourceFile(s)
	}

	includes, err := pcalc.IncludeFiles(pcalc.Files)
	if err != nil {
		panic("sysvol: " + err.Error())
	}

	return append(names, includes...)
}

// dclshrFile returns a reader of one of internal/dclshr's files.
func dclshrFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(dclshr.Files, name) }
}

// dclshrExampleFiles returns the names, in dclshr.Files, of
// DCLSHRExamples' files: the sources, sorted, read from the embedded
// directory so that a module added is on the volume without a change
// here; then the options files, the build procedure, MYTYPE.CLD, and
// README.TXT.
func dclshrExampleFiles() []string {
	entries, err := fs.ReadDir(dclshr.Files, dclshr.SourceDir)
	if err != nil {
		panic("sysvol: " + err.Error()) // embedded, so there by construction
	}

	names := make([]string, 0, len(entries)+5)

	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, path.Join(dclshr.SourceDir, e.Name()))
		}
	}

	sort.Strings(names)

	return append(names, dclshr.OptionsFile, dclshr.TypeOptions, dclshr.ProcedureFile,
		dclshr.MyTypeFile, dclshr.ReadmeFile)
}

// jsonrtlFile returns a reader of one of the files of internal/jsonrtl.
func jsonrtlFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(jsonrtl.Files, name) }
}

// ftnrtlFile returns a reader of one of internal/ftnrtl's files.
func ftnrtlFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(ftnrtl.Files, name) }
}

// rtlImageFiles are the run-time library images' files: for each
// library of internal/rtlimage's, its image in SYS$SHARE, and in
// SYS$SOURCES its modules, the options that link them, and the procedure
// that builds it (BUILDLIBRTL.COM). A library with messages of its own
// has its message source among its modules and its message file in
// SYS$MESSAGE (HFSMSG.MSG and HFSMSG.EXE).
func rtlImageFiles() []File {
	var files []File

	for _, lib := range rtlimage.Libraries {
		files = append(files, File{Directory: SysLib, Name: lib.Name + ".EXE", Format: Binary, read: rtlimageFile(lib.ImageFile())})

		for _, name := range rtlimage.Sources(lib) {
			files = append(files, File{Directory: Sources, Name: strings.ToUpper(path.Base(name)), Format: Text, read: rtlimageFile(name)})
		}

		files = append(files,
			File{Directory: Sources, Name: lib.Name + ".OPT", Format: Text, read: rtlimageFile(lib.OptionsFile())},
			File{Directory: Sources, Name: "BUILD" + lib.Name + ".COM", Format: Text, read: rtlimageFile(lib.BuildProcedure())},
		)

		if lib.Messages != "" {
			files = append(files, File{Directory: SysMsg, Name: lib.MessageName() + ".EXE", Format: Binary, read: rtlimageFile(lib.MessageFile())})
		}
	}

	return files
}

// rtlimageFile returns a reader of one of internal/rtlimage's files.
func rtlimageFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(rtlimage.Files, name) }
}

// plirtlFile returns a reader of one of internal/plirtl's files.
func plirtlFile(name string) func() ([]byte, error) {
	return func() ([]byte, error) { return fs.ReadFile(plirtl.Files, name) }
}

// rtlSources returns the names, in a run-time library's embedded files
// fsys, of its MACRO modules and its message source file in the
// directory dir, sorted. They are read
// from the embedded directory, so a module added to the library is on the
// volume without a change here.
func rtlSources(fsys fs.FS, dir string) []string {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		panic("sysvol: " + err.Error()) // embedded, so there by construction
	}

	names := make([]string, 0, len(entries))

	for _, e := range entries {
		// The MACRO modules, and the message source file that the
		// Message utility compiles (FTNMSG.MSG).
		if !e.IsDir() && (strings.HasSuffix(e.Name(), ".mar") || strings.HasSuffix(e.Name(), ".msg")) {
			names = append(names, path.Join(dir, e.Name()))
		}
	}

	sort.Strings(names)

	return names
}
