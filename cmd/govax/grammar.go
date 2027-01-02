package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/vmserrors"
)

var (
	instructionLimit int
	timeLimit        time.Duration
	paths            []string
	stats            bool

	// mountRequests are the --mount, --mount-write, --attach, and
	// --attach-nowrite options, in order, which put containers in drives
	// (and mount the first two's) before anything else but the system
	// volume.
	mountRequests []mountRequest

	// systemOptions are the --system-file, --system-device,
	// --system-initialize, and --system-refresh options
	// (docs/planning/PHASE-87 - system volume.md), which take precedence
	// over the vax.default.system.* settings.
	systemOptions systemFlags

	// macro holds the macro subcommand's options.
	macro macroFlags

	// messageOpts holds the message subcommand's options.
	messageOpts messageFlags

	// fortran holds the fortran subcommand's options.
	fortran fortranFlags

	// pliOpts holds the pli subcommand's options.
	pliOpts pliFlags

	// link holds the link subcommand's options.
	link linkFlags

	// runOpts holds the run subcommand's options.
	runOpts runFlags

	// library holds the library subcommand's options.
	library libraryFlags
)

// libraryFlags are the library subcommand's options, which become the
// LIBRARY command's qualifiers.
type libraryFlags struct {
	create, insert, replace bool     // --create, --insert, --replace
	delete, extract         []string // --delete, --extract: module names
	output                  string   // --output
	list                    bool     // --list, or --list-file
	listFile                string   // --list-file
	full, names             bool     // --full, --names
	macro, object, share    bool     // --macro, --object, --share
	text                    bool     // --text
	noSqueeze               bool     // --no-squeeze
	selective               bool     // --selective-search
	log                     bool     // --log
}

// fortranFlags are the fortran subcommand's options, which become the
// FORTRAN command's qualifiers (docs/planning/PHASE-74 - FORTRAN plan.md).
type fortranFlags struct {
	macro        string // --macro: write the MACRO file too, of this name
	noMacro      bool   // --no-macro
	extendSource bool   // --extend-source
	dLines       bool   // --d-lines
	noI4         bool   // --no-i4
	noF77        bool   // --no-f77
	f90          bool   // --f90
	noF90        bool   // --no-f90
	sourceForm   string // --source-form: FREE or FIXED
	recursive    bool   // --recursive
	gFloating    bool   // --g-floating
	align        string // --align: /ALIGN's value
	noAlign      bool   // --no-align
	optimize     bool   // --optimize
	noOptimize   bool   // --no-optimize
	list         bool   // --list, or --list-file
	listFile     string // --list-file: the listing's name
	show         string // --show: /SHOW's keywords
	crossRef     bool   // --cross-reference: /CROSS_REFERENCE
	check        string // --check: /CHECK's keywords, separated by commas
	warnings     string // --warnings: /WARNINGS's keywords, separated by commas
	standard     string // --standard: /STANDARD's keywords, separated by commas
	debug        string // --debug: /DEBUG's keywords, separated by commas
	object       bool   // --object: /OBJECT, the default
	objectFile   string // --object-file: /OBJECT=file
	noObject     bool   // --no-object: /NOOBJECT
	module       string // --module: /MODULE=directory
	modulePath   string // --module-path: /MODULE_PATH's directories, separated by commas

	// continuations is --continuations: the most continuation lines a
	// statement may have, and whether it was given.
	continuations      int
	continuationsGiven bool
}

// pliFlags are the pli subcommand's options, which become the PLI
// command's qualifiers (docs/planning/PHASE-119 - PLI support.md, Decision
// 17).
type pliFlags struct {
	object   string // --object: the object file's name
	noObject bool   // --no-object
	macro    string // --macro: write the MACRO file too, of this name
	noMacro  bool   // --no-macro
	variant  string // --variant: /VARIANT's value
	gFloat   bool   // --g-float: /G_FLOAT

	optimize   bool // --optimize: /OPTIMIZE
	noOptimize bool // --no-optimize: /NOOPTIMIZE

	list     bool   // --list: /LIST
	listFile string // --list-file: /LIST=
	show     string // --show: /SHOW=(...)
	crossRef bool   // --cross-reference: /CROSS_REFERENCE
	check    string // --check: /CHECK=(...)

	noWarnings  bool   // --no-warnings: /NOWARNINGS
	errorLimit  string // --error-limit: /ERROR_LIMIT=n
	machineCode string // --machine-code: /MACHINE_CODE=option
	debug       string // --debug: /DEBUG=(...)
}

// macroFlags are the macro subcommand's options, which become the MACRO
// command's qualifiers.
type macroFlags struct {
	object    string   // --object
	noObject  bool     // --no-object
	list      bool     // --list, or --list-file
	listFile  string   // --list-file
	show      []string // --show: MACRO's /SHOW=
	noShow    []string // --no-show: MACRO's /NOSHOW=
	xref      bool     // --cross-reference, or --cross-reference-kinds
	xrefKinds []string // --cross-reference-kinds: MACRO's /CROSS_REFERENCE=
	enable    []string // --enable: MACRO's /ENABLE=
	disable   []string // --disable: MACRO's /DISABLE=
	debug     []string // --debug: MACRO's /DEBUG=
	noDebug   bool     // --no-debug: MACRO's /NODEBUG
	libraries []string // --library, repeatable: MACRO's /LIBRARY=
}

// messageFlags are the message subcommand's options, which become the
// MESSAGE command's qualifiers.
type messageFlags struct {
	object    string // --object
	noObject  bool   // --no-object
	list      bool   // --list, or --list-file
	listFile  string // --list-file
	noSymbols bool   // --no-symbols: MESSAGE's /NOSYMBOLS
	noText    bool   // --no-text: MESSAGE's /NOTEXT
	fileName  string // --file-name: MESSAGE's /FILE_NAME=
}

// linkFlags are the link subcommand's options, which become the LINK
// command's qualifiers.
type linkFlags struct {
	executable   string // --executable
	noExecutable bool   // --no-executable
	shareable    bool   // --shareable: a shareable image (LINK/SHAREABLE)
	symbolTable  string // --symbol-table: the global symbol table file (LINK/SYMBOL_TABLE=)
	noTraceback  bool   // --no-traceback
	debug        bool   // --debug
	noSysLib     bool   // --no-syslib
	noUserLib    bool   // --no-userlibrary
	mapWanted    bool   // --map, or --map-file
	mapFile      string // --map-file
	brief        bool   // --brief
	full         bool   // --full
	// libraries and options are --library and --options, each of which
	// can be repeated: files LINK gets with /LIBRARY and /OPTIONS.
	libraries, options []string
}

// runFlags are the run subcommand's options, which become RUN's qualifiers.
type runFlags struct {
	debug   bool // --debug: RUN/DEBUG
	noDebug bool // --no-debug: RUN/NODEBUG
}

// mountRequest is one --mount DEVICE=container option.
type mountRequest struct {
	device, path string
	write        bool

	// attachOnly is --attach's and --attach-nowrite's: the container put
	// in the drive, its volume not mounted.
	attachOnly bool

	// create is --attach-create's: a tape drive's reel, made empty when
	// its file doesn't exist (docs/planning/PHASE-197 - tapes plan and
	// containers.md, Decision 6).
	create bool

	// step is --attach-step's and --attach-step-create's: the reel the
	// first of a series the drive's stacker loads in turn
	// (docs/planning/PHASE-203 - tapes milestone.md, Decision 3).
	step bool
}

// systemFlags are the system volume's options. An empty string is an
// option not given, which leaves its setting (or default) in force.
type systemFlags struct {
	file, device        string
	initialize, refresh bool
}

// systemVolume is the system volume to mount: each option given, else
// its vax.default.system.* setting, else its default (the container in
// the profile's root, MountSystemVolume's device and type). The
// option's file is from the working directory, as a shell's are, and the
// setting's from the root (fromRoot).
func systemVolume() dclcmd.SystemVolume {
	pick := func(option, key string) string {
		if strings.TrimSpace(option) != "" {
			return option
		}

		return settings.Get(key)
	}

	file := strings.TrimSpace(systemOptions.file)
	if file == "" {
		file = strings.TrimSpace(settings.Get("vax.default.system.file"))
		if file != "" && !strings.EqualFold(file, dclcmd.NoSystemVolume) {
			if path, err := fromRoot(file); err == nil {
				file = path
			}
		}
	}

	if file == "" {
		file = defaultSystemFile()
	}

	return dclcmd.SystemVolume{
		File:       file,
		Device:     pick(systemOptions.device, "vax.default.system.device"),
		Type:       settings.Get("vax.default.system.type"),
		Initialize: systemOptions.initialize,
		Refresh:    systemOptions.refresh,
		Identity:   executableIdentity(),
	}
}

// executableIdentity names this govax for the system volume's refresh
// stamp (dclcmd's sysstamp.go): its version and build time, and its
// executable's path, size, and modification time, so a new build, an
// upgrade, or another copy is another govax, whose files may differ. It
// is empty, and the volume refreshed at every start, when the executable
// can't be found.
func executableIdentity() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}

	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}

	info, err := os.Stat(exe)
	if err != nil {
		return ""
	}

	return fmt.Sprintf("%s %s %s %d %d", BuildVersion, BuildTime, exe, info.Size(), info.ModTime().UnixNano())
}

var grammar = []cli.Option{
	{
		LongName:    "stats",
		ShortName:   "s",
		Description: "Display execution statistics when done",
		OptionType:  cli.BooleanType,
		Action:      setStats,
	},
	{
		LongName:             "cpu-profile",
		Description:          "Write a Go CPU profile of the run to this file",
		ParameterDescription: "file",
		OptionType:           cli.StringType,
		Action:               setCPUProfile,
	},
	{
		LongName:    "path",
		Description: "Search path for file names",
		OptionType:  cli.StringListType,
		Action:      setPaths,
	},
	{
		LongName:    "instruction-limit",
		ShortName:   "i",
		Aliases:     []string{"instructions"},
		Description: "Stop after this many instructions (exit status 124)",
		OptionType:  cli.IntType,
		Action:      setInstructionLimit,
	},
	{
		LongName:    "time-limit",
		ShortName:   "t",
		Aliases:     []string{"time", "duration"},
		Description: "Stop after this much time, such as 10s (exit status 124)",
		OptionType:  cli.StringType,
		Action:      setTimeLimit,
	},
	{
		LongName:             "mount",
		ShortName:            "m",
		Description:          "Mount DEVICE=file container read-only",
		ParameterDescription: "device=container",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addMount(c, "mount", false) },
	},
	{
		LongName:             "mount-write",
		Description:          "Mount DEVICE=file container for writing",
		ParameterDescription: "device=container",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addMount(c, "mount-write", true) },
	},
	{
		LongName:             "attach",
		Description:          "Attach DEVICE=file container without mounting it",
		ParameterDescription: "device=container",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach", true) },
	},
	{
		LongName:             "attach-nowrite",
		Description:          "Attach DEVICE=file container write-locked",
		ParameterDescription: "device=container",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach-nowrite", false) },
	},
	{
		LongName:             "attach-create",
		Description:          "Attach DEVICE=file tape reel, created if missing",
		ParameterDescription: "device=file",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach-create", true) },
	},
	{
		LongName:             "attach-step",
		Description:          "Attach DEVICE=file tape reel, the first of a series",
		ParameterDescription: "device=file",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach-step", true) },
	},
	{
		LongName:             "attach-step-create",
		Description:          "Same as --attach-step, creating missing reels",
		ParameterDescription: "device=file",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach-step-create", true) },
	},
	{
		LongName:             "vault",
		Description:          "Reel vault directory, or none (overrides vax.vault.path)",
		ParameterDescription: "path",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			vaultPath, _ = c.String("vault")
			vaultGiven = true

			return nil
		},
	},
	{
		LongName:             "user",
		ShortName:            "u",
		Description:          "Account to log in at the console at startup",
		ParameterDescription: "name",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			// Its defaults, GOVAX_DEFAULT_USER and vax.default.user, are
			// loginAccount's and planConsole's to apply.
			loginUser, _ = c.String("user")

			return nil
		},
	},
	multiuserOption,
	sshOption,
	webOption,
	headlessOption,
	verboseOption,
	allowRootOption,
	repairPermissionsOption,
	scriptOption,
	scriptOutputOption,
	scriptCaseOption,
	scriptFromOption,
	scriptRerunOption,
	{
		LongName:             "system-file",
		Description:          "System volume file, or none (default govax-system.dsk)",
		ParameterDescription: "file",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			systemOptions.file, _ = c.String("system-file")

			return nil
		},
	},
	{
		LongName:             "system-device",
		Description:          "Device for the system volume (default DUA0)",
		ParameterDescription: "device",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			systemOptions.device, _ = c.String("system-device")

			return nil
		},
	},
	{
		LongName:    "system-refresh",
		Description: "Force an update of the system volume files at startup",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			systemOptions.refresh = true

			return nil
		},
	},
	{
		LongName:    "system-initialize",
		Description: "Re-create the system volume, keeping the old as FILE.old",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			systemOptions.initialize = true

			return nil
		},
	},
	{
		LongName:             "console",
		Description:          "Execute VAX console commands",
		OptionType:           cli.Subcommand,
		ParametersExpected:   -99,
		ParameterDescription: "command...",
		Action:               consoleCmd,
		DefaultVerb:          true,
	},
	{
		LongName:             "macro",
		Description:          "Assemble MACRO-32 source files into object modules",
		OptionType:           cli.Subcommand,
		Action:               macroCmd,
		ParametersExpected:   -99,
		ParameterDescription: "source...",
		Value:                macroGrammar,
	},
	{
		LongName:             "message",
		Description:          "Compile message source files into one object module",
		OptionType:           cli.Subcommand,
		Action:               messageCmd,
		ParametersExpected:   -99,
		ParameterDescription: "source...",
		Value:                messageGrammar,
	},
	{
		LongName:             "fortran",
		Description:          "Compile FORTRAN source files into object modules",
		OptionType:           cli.Subcommand,
		Action:               fortranCmd,
		ParametersExpected:   -99,
		ParameterDescription: "source...",
		Value:                fortranGrammar,
	},
	{
		LongName:             "pli",
		Description:          "Compile PL/I source files into object modules",
		OptionType:           cli.Subcommand,
		Action:               pliCmd,
		ParametersExpected:   -99,
		ParameterDescription: "source...",
		Value:                pliGrammar,
	},
	{
		LongName:             "link",
		Description:          "Link object modules into a VMS executable image",
		OptionType:           cli.Subcommand,
		Action:               linkCmd,
		ParametersExpected:   -99,
		ParameterDescription: "object...",
		Value:                linkGrammar,
	},
	{
		LongName:             "analyze",
		Description:          "Analyze object modules, images, or ODS-2 volumes",
		OptionType:           cli.Subcommand,
		Action:               analyzeCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file...",
		Value:                analyzeGrammar,
	},
	{
		LongName:    "tape",
		Description: "Examine, create, and change tape images (simh .tap files)",
		OptionType:  cli.Subcommand,
		Value:       tapeGrammar,
	},
	{
		LongName:             "library",
		Description:          "Create, change, list, or extract from a library",
		OptionType:           cli.Subcommand,
		Action:               libraryCmd,
		ParametersExpected:   -99,
		ParameterDescription: "library [input...]",
		Value:                libraryGrammar,
	},
	// script is left out of "govax -h" (Private), as a developer's tool;
	// docs/SCRIPTING.md documents it.
	{
		LongName:             "script",
		Description:          "Run a terminal script at a VMS system over a connection",
		OptionType:           cli.Subcommand,
		Action:               hostScriptCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file",
		Value:                hostScriptGrammar,
		Private:              true,
	},
	// probe is left out of "govax -h" (Private), as a developer's tool;
	// docs/SCRIPTING.md documents it.
	{
		LongName:             "probe",
		Description:          "Run the probe in each directory over a connection to VMS",
		OptionType:           cli.Subcommand,
		Action:               probeCmd,
		ParametersExpected:   -99,
		ParameterDescription: "directory...",
		Value:                probeGrammar,
		Private:              true,
	},
	{
		LongName:             "run",
		Description:          "Run a VAX/VMS executable image",
		OptionType:           cli.Subcommand,
		Action:               runCmd,
		ParametersExpected:   -99,
		ParameterDescription: "filename [text...]",
		Value:                runGrammar,
	},
}

// runGrammar is the run subcommand's own options.
var runGrammar = []cli.Option{
	{
		LongName:    "debug",
		Description: "Run the image under the debugger (/DEBUG)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			runOpts.debug = true

			return nil
		},
	},
	{
		LongName:    "no-debug",
		Description: "Run the image without the debugger (/NODEBUG)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			runOpts.noDebug = true

			return nil
		},
	},
}

// pliGrammar is the pli subcommand's own options.
var pliGrammar = []cli.Option{
	{
		LongName:    "list",
		Description: "Write a listing file (/LIST)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.list = true

			return nil
		},
	},
	{
		LongName:    "list-file",
		Description: "Write a listing to this file (/LIST=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.list = true
			pliOpts.listFile, _ = c.String("list-file")

			return nil
		},
	},
	{
		LongName:    "show",
		Description: "Select the listing contents (/SHOW=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.show, _ = c.String("show")

			return nil
		},
	},
	{
		LongName:    "cross-reference",
		Description: "Add a cross-reference to the listing (/CROSS_REFERENCE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.crossRef = true

			return nil
		},
	},
	{
		LongName:    "check",
		Description: "Generate run-time checks (/CHECK=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.check, _ = c.String("check")

			return nil
		},
	},
	{
		LongName:    "no-warnings",
		Description: "Omit warnings from the terminal output (/NOWARNINGS)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.noWarnings = true

			return nil
		},
	},
	{
		LongName:    "error-limit",
		Description: "Stop after n errors and warnings (/ERROR_LIMIT=n)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.errorLimit, _ = c.String("error-limit")

			return nil
		},
	},
	{
		LongName:    "machine-code",
		Description: "List the generated code (/MACHINE_CODE=option)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.machineCode, _ = c.String("machine-code")

			return nil
		},
	},
	{
		LongName:    "debug",
		Description: "Write debugger records (/DEBUG=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.debug, _ = c.String("debug")

			return nil
		},
	},
	{
		LongName:    "object",
		ShortName:   "o",
		Description: "Write the object module to this file (/OBJECT=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.object, _ = c.String("object")

			return nil
		},
	},
	{
		LongName:    "no-object",
		Description: "Write no object file (/NOOBJECT)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.noObject = true

			return nil
		},
	},
	{
		LongName:    "macro",
		Description: "Also write MACRO-32 source to this file (/MACRO=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.macro, _ = c.String("macro")

			return nil
		},
	},
	{
		LongName:    "no-macro",
		Description: "Write no MACRO-32 source file, the default (/NOMACRO)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.noMacro = true

			return nil
		},
	},
	{
		LongName:    "variant",
		Description: "Set the value that VARIANT() returns (/VARIANT=value)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.variant, _ = c.String("variant")

			return nil
		},
	},
	{
		LongName:    "g-float",
		Description: "Use G_floating for double-precision FLOAT (/G_FLOAT)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.gFloat = true

			return nil
		},
	},
	{
		LongName:    "optimize",
		Description: "Optimize the compiled code, the default (/OPTIMIZE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.optimize = true

			return nil
		},
	},
	{
		LongName:    "no-optimize",
		Description: "Do not optimize the compiled code (/NOOPTIMIZE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.noOptimize = true

			return nil
		},
	},
}

// fortranGrammar is the fortran subcommand's own options.
var fortranGrammar = []cli.Option{
	{
		LongName:    "macro",
		ShortName:   "o",
		Description: "Also write MACRO-32 source to this file (/MACRO=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.macro, _ = c.String("macro")

			return nil
		},
	},
	{
		LongName:    "no-macro",
		Description: "Write no MACRO-32 source file (/NOMACRO)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noMacro = true

			return nil
		},
	},
	{
		LongName:    "extend-source",
		Description: "Read fixed-form lines to column 132 (/EXTEND_SOURCE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.extendSource = true

			return nil
		},
	},
	{
		LongName:    "d-lines",
		Description: "Compile lines with D in column 1 (/D_LINES)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.dLines = true

			return nil
		},
	},
	{
		LongName:    "no-f77",
		Description: "Use FORTRAN-66 semantics (/NOF77)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noF77 = true

			return nil
		},
	},
	{
		LongName:    "f90",
		Description: "Use Fortran 90 rules where VAX FORTRAN differs (/F90)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.f90 = true

			return nil
		},
	},
	{
		LongName:    "no-f90",
		Description: "Use VAX FORTRAN rules where Fortran 90 differs (/NOF90)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noF90 = true

			return nil
		},
	},
	{
		LongName:    "source-form",
		Description: "Set the source form, free or fixed (/SOURCE_FORM=form)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.sourceForm, _ = c.String("source-form")

			return nil
		},
	},
	{
		LongName:    "recursive",
		Description: "Compile every subprogram as recursive (/RECURSIVE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.recursive = true

			return nil
		},
	},
	{
		LongName:    "no-i4",
		Description: "Use 2-byte default INTEGER and LOGICAL (/NOI4)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noI4 = true

			return nil
		},
	},
	{
		LongName:    "g-floating",
		Description: "Use G_floating for REAL*8 (/G_FLOATING)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.gFloating = true

			return nil
		},
	},
	{
		LongName:    "optimize",
		Description: "Optimize the compiled code, the default (/OPTIMIZE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.optimize = true

			return nil
		},
	},
	{
		LongName:    "no-optimize",
		Description: "Do not optimize the compiled code (/NOOPTIMIZE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noOptimize = true

			return nil
		},
	},
	{
		LongName:    "align",
		Description: "Align structure and common fields (/ALIGN=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.align, _ = c.String("align")

			return nil
		},
	},
	{
		LongName:    "no-align",
		Description: "Pack structures and common blocks (/NOALIGN)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noAlign = true

			return nil
		},
	},
	{
		LongName:    "list",
		Description: "Write a listing file (/LIST)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.list = true

			return nil
		},
	},
	{
		LongName:    "list-file",
		Description: "Write a listing to this file (/LIST=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.list = true
			fortran.listFile, _ = c.String("list-file")

			return nil
		},
	},
	{
		LongName:    "cross-reference",
		Description: "Add a cross-reference to the listing (/CROSS_REFERENCE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.crossRef = true

			return nil
		},
	},
	{
		LongName:    "show",
		Description: "Select the listing contents (/SHOW=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.show, _ = c.String("show")

			return nil
		},
	},
	{
		LongName:    "check",
		Description: "Generate run-time checks (/CHECK=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.check, _ = c.String("check")

			return nil
		},
	},
	{
		LongName:    "warnings",
		Description: "Select the warnings to issue (/WARNINGS=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.warnings, _ = c.String("warnings")

			return nil
		},
	},
	{
		LongName:    "standard",
		Description: "Flag nonstandard source (/STANDARD=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.standard, _ = c.String("standard")

			return nil
		},
	},
	{
		LongName:    "debug",
		Description: "Write debugger records (/DEBUG=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.debug, _ = c.String("debug")

			return nil
		},
	},
	{
		LongName:    "object",
		Description: "Write the object file, the default (/OBJECT)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.object = true

			return nil
		},
	},
	{
		LongName:    "no-object",
		Description: "Write no object file (/NOOBJECT)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noObject = true

			return nil
		},
	},
	{
		LongName:    "object-file",
		Description: "Write the object module to this file (/OBJECT=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.object = true
			fortran.objectFile, _ = c.String("object-file")

			return nil
		},
	},
	{
		LongName:    "module",
		Description: "Directory for module files (/MODULE=directory)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.module, _ = c.String("module")

			return nil
		},
	},
	{
		LongName:    "module-path",
		Description: "Module search path (/MODULE_PATH=(directory,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.modulePath, _ = c.String("module-path")

			return nil
		},
	},
	{
		LongName:    "continuations",
		Description: "Maximum continuation lines (/CONTINUATIONS=n)",
		OptionType:  cli.IntType,
		Action: func(c *cli.Context) error {
			fortran.continuations, _ = c.Integer("continuations")
			fortran.continuationsGiven = true

			return nil
		},
	},
}

// messageGrammar is the message subcommand's own options.
var messageGrammar = []cli.Option{
	{
		LongName:    "object",
		ShortName:   "o",
		Description: "Write the object module to this file (/OBJECT=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			messageOpts.object, _ = c.String("object")

			return nil
		},
	},
	{
		LongName:    "no-object",
		Description: "Write no object file (/NOOBJECT)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			messageOpts.noObject = true

			return nil
		},
	},
	{
		LongName:    "list",
		Description: "Write a listing file (/LIST)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			messageOpts.list = true

			return nil
		},
	},
	{
		LongName:    "list-file",
		Description: "Write a listing to this file (/LIST=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			messageOpts.list = true
			messageOpts.listFile, _ = c.String("list-file")

			return nil
		},
	},
	{
		LongName:    "no-symbols",
		Description: "Omit the global symbols from the module (/NOSYMBOLS)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			messageOpts.noSymbols = true

			return nil
		},
	},
	{
		LongName:    "no-text",
		Description: "Omit the message text from the module (/NOTEXT)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			messageOpts.noText = true

			return nil
		},
	},
	{
		LongName:    "file-name",
		Description: "Write a pointer to this message file (/FILE_NAME=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			messageOpts.fileName, _ = c.String("file-name")

			return nil
		},
	},
}

// macroGrammar is the macro subcommand's own options.
var macroGrammar = []cli.Option{
	{
		LongName:    "object",
		ShortName:   "o",
		Description: "Write the object module to this file (/OBJECT=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			macro.object, _ = c.String("object")

			return nil
		},
	},
	{
		LongName:    "no-object",
		Description: "Write no object file (/NOOBJECT)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			macro.noObject = true

			return nil
		},
	},
	{
		LongName:    "list",
		Description: "Write a listing file (/LIST)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			macro.list = true

			return nil
		},
	},
	{
		LongName:    "list-file",
		Description: "Write a listing to this file (/LIST=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			macro.list = true
			macro.listFile, _ = c.String("list-file")

			return nil
		},
	},
	{
		LongName:    "show",
		Description: "Turn on listing options (/SHOW=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("show")
			macro.show = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "no-show",
		Description: "Turn off listing options (/NOSHOW=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("no-show")
			macro.noShow = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "cross-reference",
		Description: "Add a cross-reference to the listing (/CROSS_REFERENCE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			macro.xref = true

			return nil
		},
	},
	{
		LongName:    "cross-reference-kinds",
		Description: "Limit the cross-reference (/CROSS_REFERENCE=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("cross-reference-kinds")
			macro.xref = true
			macro.xrefKinds = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "enable",
		Description: "Turn on assembler functions (/ENABLE=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("enable")
			macro.enable = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "disable",
		Description: "Turn off assembler functions (/DISABLE=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("disable")
			macro.disable = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "debug",
		Description: "Write debugger records (/DEBUG=(option,...))",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("debug")
			macro.debug = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "no-debug",
		Description: "Write no debugger or traceback records (/NODEBUG)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			macro.noDebug = true

			return nil
		},
	},
	{
		LongName:    "library",
		Description: "Search this macro library (/LIBRARY=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			name, _ := c.String("library")
			macro.libraries = append(macro.libraries, name)

			return nil
		},
	},
}

// linkGrammar is the link subcommand's own options.
var linkGrammar = []cli.Option{
	{
		LongName:    "executable",
		ShortName:   "e",
		Description: "Write the image to this file (/EXECUTABLE=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			link.executable, _ = c.String("executable")

			return nil
		},
	},
	{
		LongName:    "no-executable",
		Description: "Write no image file (/NOEXECUTABLE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.noExecutable = true

			return nil
		},
	},
	{
		LongName:    "shareable",
		Description: "Link a shareable image (/SHAREABLE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.shareable = true

			return nil
		},
	},
	{
		LongName:    "symbol-table",
		Description: "Write the global symbols to this file (/SYMBOL_TABLE=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			link.symbolTable, _ = c.String("symbol-table")

			return nil
		},
	},
	{
		LongName:    "no-traceback",
		Description: "Link without traceback (/NOTRACEBACK)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.noTraceback = true

			return nil
		},
	},
	{
		LongName:    "debug",
		Description: "Include the debugger records in the image (/DEBUG)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.debug = true

			return nil
		},
	},
	{
		LongName:    "no-syslib",
		Description: "Do not search the system libraries (/NOSYSLIB)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.noSysLib = true

			return nil
		},
	},
	{
		LongName:    "no-userlibrary",
		Description: "Do not search the LNK$LIBRARY libraries (/NOUSERLIBRARY)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.noUserLib = true

			return nil
		},
	},
	{
		LongName:    "map",
		Description: "Write a map file (/MAP)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.mapWanted = true

			return nil
		},
	},
	{
		LongName:    "map-file",
		Description: "Write a map to this file (/MAP=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			link.mapWanted = true
			link.mapFile, _ = c.String("map-file")

			return nil
		},
	},
	{
		LongName:    "library",
		Description: "Search this library (/LIBRARY)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			name, _ := c.String("library")
			link.libraries = append(link.libraries, name)

			return nil
		},
	},
	{
		LongName:    "options",
		Description: "Read this options file (/OPTIONS)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			name, _ := c.String("options")
			link.options = append(link.options, name)

			return nil
		},
	},
	{
		LongName:    "brief",
		Description: "Write a brief map (/BRIEF)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.mapWanted, link.brief = true, true

			return nil
		},
	},
	{
		LongName:    "full",
		Description: "Write a full map (/FULL)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.mapWanted, link.full = true, true

			return nil
		},
	},
}

// libraryGrammar is the library subcommand's own options.
var libraryGrammar = []cli.Option{
	libraryBool("create", "Create a new library (/CREATE)", &library.create),
	libraryBool("insert", "Insert the input modules (/INSERT)", &library.insert),
	libraryBool("replace", "Replace modules, the default (/REPLACE)", &library.replace),
	libraryList("delete", "Delete modules (/DELETE=(module,...))", &library.delete),
	libraryList("extract", "Extract modules (/EXTRACT=(module,...))", &library.extract),
	{
		LongName:    "output",
		Description: "Write extracted modules here (/OUTPUT=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			library.output, _ = c.String("output")

			return nil
		},
	},
	libraryBool("list", "List the library (/LIST)", &library.list),
	{
		LongName:    "list-file",
		Description: "List the library to this file (/LIST=file)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			library.list = true
			library.listFile, _ = c.String("list-file")

			return nil
		},
	},
	libraryBool("full", "List the details of each module (/FULL)", &library.full),
	libraryBool("names", "List the global symbols by module (/NAMES)", &library.names),
	libraryBool("macro", "Macro library (/MACRO)", &library.macro),
	libraryBool("object", "Object library, the default (/OBJECT)", &library.object),
	libraryBool("share", "Shareable image library (/SHARE)", &library.share),
	libraryBool("text", "Text library (/TEXT)", &library.text),
	libraryBool("no-squeeze", "Keep macro comments and blanks (/NOSQUEEZE)", &library.noSqueeze),
	libraryBool("selective-search", "Mark modules as selective (/SELECTIVE_SEARCH)", &library.selective),
	libraryBool("log", "Report each change to the library (/LOG)", &library.log),
}

// libraryBool is a library subcommand option that sets a flag.
func libraryBool(name, description string, flag *bool) cli.Option {
	return cli.Option{
		LongName:    name,
		Description: description,
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			*flag = true

			return nil
		},
	}
}

// libraryList is a library subcommand option holding comma-separated
// module names; it can also be repeated.
func libraryList(name, description string, list *[]string) cli.Option {
	return cli.Option{
		LongName:    name,
		Description: description,
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			text, _ := c.String(name)
			*list = append(*list, strings.Split(text, ",")...)

			return nil
		},
	}
}

// addMount records one --mount or --mount-write option. Each use of the
// option calls its action, so the options can be repeated.
func addMount(c *cli.Context, name string, write bool) error {
	text, _ := c.String(name)

	device, path, ok := strings.Cut(text, "=")
	if !ok || device == "" || path == "" {
		return fmt.Errorf("--%s %q: expected DEVICE=container", name, text)
	}

	mountRequests = append(mountRequests, mountRequest{device: device, path: path, write: write})

	return nil
}

// addAttach records one --attach, --attach-nowrite, --attach-create,
// --attach-step, or --attach-step-create option, as addMount records
// --mount.
func addAttach(c *cli.Context, name string, write bool) error {
	text, _ := c.String(name)

	device, path, ok := strings.Cut(text, "=")
	if !ok || device == "" || path == "" {
		return fmt.Errorf("--%s %q: expected DEVICE=container", name, text)
	}

	mountRequests = append(mountRequests, mountRequest{device: device, path: path, write: write, attachOnly: true,
		create: name == "attach-create" || name == "attach-step-create",
		step:   strings.HasPrefix(name, "attach-step")})

	return nil
}

func setStats(c *cli.Context) error {
	stats = true

	return nil
}

// setCPUProfile starts Go's CPU profiler, writing to the --cpu-profile
// file; main stops it (stopCPUProfile) when govax finishes. The profile is
// read with "go tool pprof" -- see docs/PERFORMANCE.md.
func setCPUProfile(c *cli.Context) error {
	name, _ := c.String("cpu-profile")

	return startCPUProfile(name)
}

func setInstructionLimit(c *cli.Context) error {
	instructionLimit, _ = c.Integer("instruction-limit")

	return nil
}

func setTimeLimit(c *cli.Context) error {
	text, _ := c.String("time-limit")

	if d, err := time.ParseDuration(text); err != nil {
		return noteOptionError(fmt.Errorf("--time-limit %s: %w", text, err))
	} else {
		timeLimit = d
	}

	return nil
}

// optionError is the first error an option's action returned. gopackages
// (v0.1.5) drops such an error when the default verb (console) follows,
// running the console as if the option hadn't been given; so the action
// notes it here too, and run reports it before anything else.
var optionError error

// noteOptionError notes err as an option's error (optionError), and
// returns it.
func noteOptionError(err error) error {
	if optionError == nil {
		optionError = err
	}

	return err
}

func setPaths(c *cli.Context) error {
	list, _ := c.String("paths")
	paths = strings.Split(list, ",")

	return nil
}

func consoleCmd(c *cli.Context) error {
	paths = loadConfigPaths(paths)
	args := c.FindGlobal().Parameters

	// The profile's keys that a multiuser system's start no longer
	// reads, and what replaced them (retired.go).
	writeRetiredKeys(os.Stdout)

	// A profile can make govax a multiuser system, headless or not, with
	// no options (multiuser.go).
	oneShot := len(args) > 0 || scriptOptions.file != "" || instructionLimit != 0 || timeLimit != 0

	m, err := multiuserFromConfig(multiuser, profileMultiuserConfig(), oneShot)
	if err != nil {
		return err
	}

	multiuser = m

	return run(paths, instructionLimit, timeLimit, os.Stdout, nil, args)
}

// fortranCmd runs the console's FORTRAN command for the source files
// given, quoted as macroCmd's are.
func fortranCmd(c *cli.Context) error {
	sources := c.FindGlobal().Parameters
	if len(sources) == 0 {
		return fmt.Errorf("fortran: expected one or more source files")
	}

	paths = loadConfigPaths(paths)

	return run(paths, instructionLimit, timeLimit, os.Stdout, nil, []string{fortranCommand(sources, fortran)})
}

// pliCmd is the pli subcommand: the console's PLI command on the source
// files given (docs/planning/PHASE-119 - PLI support.md).
func pliCmd(c *cli.Context) error {
	sources := c.FindGlobal().Parameters
	if len(sources) == 0 {
		return fmt.Errorf("pli: expected one or more source files")
	}

	paths = loadConfigPaths(paths)

	return run(paths, instructionLimit, timeLimit, os.Stdout, nil, []string{pliCommand(sources, pliOpts)})
}

// pliCommand is the console PLI command for the pli subcommand's source
// files and options. Its elements are FORTRAN's: + joins files, and
// /LIBRARY marks a text library.
func pliCommand(sources []string, f pliFlags) string {
	quoted := make([]string, len(sources))
	for i, name := range sources {
		quoted[i] = fortranElement(name)
	}

	command := "PLI " + strings.Join(quoted, ",")

	switch {
	case f.noObject:
		command += "/NOOBJECT"
	case f.object != "":
		command += "/OBJECT=" + dclQuote(f.object)
	}

	switch {
	case f.noMacro:
		command += "/NOMACRO"
	case f.macro != "":
		command += "/MACRO=" + dclQuote(f.macro)
	}

	if f.variant != "" {
		command += "/VARIANT=" + dclQuote(f.variant)
	}

	if f.gFloat {
		command += "/G_FLOAT"
	}

	switch {
	case f.noOptimize:
		command += "/NOOPTIMIZE"
	case f.optimize:
		command += "/OPTIMIZE"
	}

	switch {
	case f.listFile != "":
		command += "/LIST=" + dclQuote(f.listFile)
	case f.list:
		command += "/LIST"
	}

	if f.show != "" {
		command += "/SHOW=(" + f.show + ")"
	}

	if f.crossRef {
		command += "/CROSS_REFERENCE"
	}

	if f.check != "" {
		command += "/CHECK=(" + f.check + ")"
	}

	if f.noWarnings {
		command += "/NOWARNINGS"
	}

	if f.errorLimit != "" {
		command += "/ERROR_LIMIT=" + f.errorLimit
	}

	if f.machineCode != "" {
		command += "/MACHINE_CODE=" + f.machineCode
	}

	if f.debug != "" {
		command += "/DEBUG=(" + f.debug + ")"
	}

	return command
}

// fortranElement is one of the subcommand's arguments as an element of the
// FORTRAN command's list: a + joins files, each name is quoted, as a host path
// has to be, and /LIBRARY stays outside its name's quotes.
func fortranElement(argument string) string {
	names := strings.Split(argument, "+")

	for i, name := range names {
		qualifier := ""

		if cut := len(name) - len("/LIBRARY"); cut > 0 && strings.EqualFold(name[cut:], "/LIBRARY") {
			name, qualifier = name[:cut], "/LIBRARY"
		}

		names[i] = dclQuote(name) + qualifier
	}

	return strings.Join(names, "+")
}

// fortranCommand is the console FORTRAN command for the fortran
// subcommand's source files and options.
func fortranCommand(sources []string, f fortranFlags) string {
	quoted := make([]string, len(sources))
	for i, name := range sources {
		quoted[i] = fortranElement(name)
	}

	command := "FORTRAN " + strings.Join(quoted, ",")

	switch {
	case f.noMacro:
		command += "/NOMACRO"
	case f.macro != "":
		command += "/MACRO=" + dclQuote(f.macro)
	}

	if f.extendSource {
		command += "/EXTEND_SOURCE"
	}

	if f.dLines {
		command += "/D_LINES"
	}

	if f.noF77 {
		command += "/NOF77"
	}

	switch {
	case f.noF90:
		command += "/NOF90"
	case f.f90:
		command += "/F90"
	}

	if f.sourceForm != "" {
		command += "/SOURCE_FORM=" + strings.ToUpper(f.sourceForm)
	}

	if f.noI4 {
		command += "/NOI4"
	}

	if f.recursive {
		command += "/RECURSIVE"
	}

	if f.gFloating {
		command += "/G_FLOATING"
	}

	switch {
	case f.noAlign:
		command += "/NOALIGN"
	case f.align != "":
		command += "/ALIGN=(" + f.align + ")"
	}

	switch {
	case f.noOptimize:
		command += "/NOOPTIMIZE"
	case f.optimize:
		command += "/OPTIMIZE"
	}

	switch {
	case f.listFile != "":
		command += "/LIST=" + dclQuote(f.listFile)
	case f.list:
		command += "/LIST"
	}

	if f.show != "" {
		command += "/SHOW=(" + f.show + ")"
	}

	if f.crossRef {
		command += "/CROSS_REFERENCE"
	}

	if f.check != "" {
		command += "/CHECK=(" + f.check + ")"
	}

	if f.warnings != "" {
		command += "/WARNINGS=(" + f.warnings + ")"
	}

	if f.standard != "" {
		command += "/STANDARD=(" + f.standard + ")"
	}

	if f.debug != "" {
		command += "/DEBUG=(" + f.debug + ")"
	}

	switch {
	case f.noObject:
		command += "/NOOBJECT"
	case f.objectFile != "":
		command += "/OBJECT=" + dclQuote(f.objectFile)
	case f.object:
		command += "/OBJECT"
	}

	if f.continuationsGiven {
		command += fmt.Sprintf("/CONTINUATIONS=%d", f.continuations)
	}

	if f.module != "" {
		command += "/MODULE=" + dclQuote(f.module)
	}

	if f.modulePath != "" {
		dirs := strings.Split(f.modulePath, ",")
		for i, d := range dirs {
			dirs[i] = dclQuote(d)
		}

		command += "/MODULE_PATH=(" + strings.Join(dirs, ",") + ")"
	}

	return command
}

// messageCmd runs the console's MESSAGE command. The file names are
// quoted, as macroCmd's are.
func messageCmd(c *cli.Context) error {
	params := c.FindGlobal().Parameters
	if len(params) == 0 {
		return fmt.Errorf("message: expected one or more source files")
	}

	paths = loadConfigPaths(paths)

	return run(paths, instructionLimit, timeLimit, os.Stdout, nil, []string{messageCommand(params, messageOpts)})
}

// messageCommand is the console MESSAGE command for the message
// subcommand's source files and options, each name quoted, as a host path
// has to be. All the files are one compilation.
func messageCommand(sources []string, f messageFlags) string {
	quoted := make([]string, len(sources))

	for i, source := range sources {
		names := strings.Split(source, "+")
		for j, name := range names {
			names[j] = dclQuote(name)
		}

		quoted[i] = strings.Join(names, "+")
	}

	command := "MESSAGE " + strings.Join(quoted, ",")

	switch {
	case f.noObject:
		command += "/NOOBJECT"
	case f.object != "":
		command += "/OBJECT=" + dclQuote(f.object)
	}

	switch {
	case f.listFile != "":
		command += "/LIST=" + dclQuote(f.listFile)
	case f.list:
		command += "/LIST"
	}

	if f.noSymbols {
		command += "/NOSYMBOLS"
	}

	if f.noText {
		command += "/NOTEXT"
	}

	// A message file's specification is a VMS one, which the program
	// that shows a message opens. It is not quoted: DCL's upper case is
	// what the module holds.
	if f.fileName != "" {
		command += "/FILE_NAME=" + f.fileName
	}

	return command
}

// macroCmd runs the console's MACRO command. The file names are quoted,
// so DCL keeps their case and a host path's "/" isn't read as a
// qualifier.
func macroCmd(c *cli.Context) error {
	params := c.FindGlobal().Parameters
	if len(params) == 0 {
		return fmt.Errorf("macro: expected one or more source files")
	}

	paths = loadConfigPaths(paths)

	return run(paths, instructionLimit, timeLimit, os.Stdout, nil, []string{macroListCommand(params, macro)})
}

// macroCommand is the console MACRO command for one source file and the
// macro subcommand's options.
func macroCommand(source string, f macroFlags) string {
	return macroListCommand([]string{source}, f)
}

// macroListCommand is the console MACRO command for the macro subcommand's
// source files and options, each name quoted, as a host path has to be. An
// argument's + joins files into one assembly, and stays outside the quotes.
func macroListCommand(sources []string, f macroFlags) string {
	quoted := make([]string, len(sources))

	for i, source := range sources {
		names := strings.Split(source, "+")
		for j, name := range names {
			names[j] = dclQuote(name)
		}

		quoted[i] = strings.Join(names, "+")
	}

	command := "MACRO " + strings.Join(quoted, ",")

	switch {
	case f.noObject:
		command += "/NOOBJECT"
	case f.object != "":
		command += "/OBJECT=" + dclQuote(f.object)
	}

	switch {
	case f.listFile != "":
		command += "/LIST=" + dclQuote(f.listFile)
	case f.list:
		command += "/LIST"
	}

	// DCL takes one of /SHOW and /NOSHOW; --show wins.
	switch {
	case len(f.show) > 0:
		command += "/SHOW=(" + strings.Join(f.show, ",") + ")"
	case len(f.noShow) > 0:
		command += "/NOSHOW=(" + strings.Join(f.noShow, ",") + ")"
	}

	switch {
	case len(f.xrefKinds) > 0:
		command += "/CROSS_REFERENCE=(" + strings.Join(f.xrefKinds, ",") + ")"
	case f.xref:
		command += "/CROSS_REFERENCE"
	}

	if len(f.enable) > 0 {
		command += "/ENABLE=(" + strings.Join(f.enable, ",") + ")"
	}

	if len(f.disable) > 0 {
		command += "/DISABLE=(" + strings.Join(f.disable, ",") + ")"
	}

	// DCL takes one of /DEBUG and /NODEBUG; --debug wins.
	switch {
	case len(f.debug) > 0:
		command += "/DEBUG=(" + strings.Join(f.debug, ",") + ")"
	case f.noDebug:
		command += "/NODEBUG"
	}

	if len(f.libraries) > 0 {
		quoted := make([]string, len(f.libraries))
		for i, name := range f.libraries {
			quoted[i] = dclQuote(name)
		}

		command += "/LIBRARY=(" + strings.Join(quoted, ",") + ")"
	}

	return command
}

// dclQuote quotes a file name for a DCL command line.
func dclQuote(s string) string {
	return `"` + s + `"`
}

// linkCmd runs the console's LINK command for the objects given.
func linkCmd(c *cli.Context) error {
	objects := c.FindGlobal().Parameters
	if len(objects) == 0 {
		return fmt.Errorf("link: expected one or more object files")
	}

	paths = loadConfigPaths(paths)

	return run(paths, instructionLimit, timeLimit, os.Stdout, nil, []string{linkCommand(objects, link)})
}

// linkCommand is the console LINK command for the link subcommand's
// objects and options, each file name quoted as macroCommand quotes them.
func linkCommand(objects []string, f linkFlags) string {
	quoted := make([]string, len(objects))
	for i, o := range objects {
		quoted[i] = dclQuote(o)
	}

	for _, name := range f.libraries {
		quoted = append(quoted, dclQuote(name)+"/LIBRARY")
	}

	for _, name := range f.options {
		quoted = append(quoted, dclQuote(name)+"/OPTIONS")
	}

	command := "LINK " + strings.Join(quoted, ",")

	switch {
	case f.noExecutable:
		command += "/NOEXECUTABLE"
	case f.executable != "":
		command += "/EXECUTABLE=" + dclQuote(f.executable)
	}

	if f.shareable {
		command += "/SHAREABLE"
	}

	if f.symbolTable != "" {
		command += "/SYMBOL_TABLE=" + dclQuote(f.symbolTable)
	}

	if f.noTraceback {
		command += "/NOTRACEBACK"
	}

	if f.debug {
		command += "/DEBUG"
	}

	if f.noSysLib {
		command += "/NOSYSLIB"
	}

	if f.noUserLib {
		command += "/NOUSERLIBRARY"
	}

	switch {
	case f.mapFile != "":
		command += "/MAP=" + dclQuote(f.mapFile)
	case f.mapWanted:
		command += "/MAP"
	}

	if f.brief {
		command += "/BRIEF"
	}

	if f.full {
		command += "/FULL"
	}

	return command
}

// libraryCmd runs the console's LIBRARY command for the library and input
// files given.
func libraryCmd(c *cli.Context) error {
	params := c.FindGlobal().Parameters
	if len(params) == 0 {
		return fmt.Errorf("library: expected a library file")
	}

	paths = loadConfigPaths(paths)

	return run(paths, instructionLimit, timeLimit, os.Stdout, nil, []string{libraryCommand(params[0], params[1:], library)})
}

// libraryCommand is the console LIBRARY command for the library
// subcommand's files and options. File and module names are quoted, so
// DCL keeps their case.
func libraryCommand(lib string, inputs []string, f libraryFlags) string {
	command := "LIBRARY " + dclQuote(lib)

	if len(inputs) > 0 {
		quoted := make([]string, len(inputs))
		for i, name := range inputs {
			quoted[i] = dclQuote(name)
		}

		command += " " + strings.Join(quoted, ",")
	}

	for _, q := range []struct {
		set  bool
		name string
	}{
		{f.create, "/CREATE"}, {f.insert, "/INSERT"}, {f.replace, "/REPLACE"},
		{f.macro, "/MACRO"}, {f.object, "/OBJECT"}, {f.share, "/SHARE"}, {f.text, "/TEXT"}, {f.noSqueeze, "/NOSQUEEZE"},
		{f.selective, "/SELECTIVE_SEARCH"}, {f.log, "/LOG"},
	} {
		if q.set {
			command += q.name
		}
	}

	modules := func(names []string) string {
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = dclQuote(n)
		}

		return "(" + strings.Join(quoted, ",") + ")"
	}

	if len(f.delete) > 0 {
		command += "/DELETE=" + modules(f.delete)
	}

	if len(f.extract) > 0 {
		command += "/EXTRACT=" + modules(f.extract)
	}

	if f.output != "" {
		command += "/OUTPUT=" + dclQuote(f.output)
	}

	switch {
	case f.listFile != "":
		command += "/LIST=" + dclQuote(f.listFile)
	case f.list:
		command += "/LIST"
	}

	if f.full {
		command += "/FULL"
	}

	if f.names {
		command += "/NAMES"
	}

	return command
}

// runCmd runs the console's RUN command for an image. Any parameters after
// the image's file name are its command text, which it reads with
// LIB$GET_FOREIGN, as a foreign command's image does.
func runCmd(c *cli.Context) error {
	params := c.FindGlobal().Parameters
	if len(params) == 0 {
		return vmserrors.New(vmserrors.CLI_NOFILE)
	}

	console.RunCommandLine = strings.Join(params[1:], " ")
	paths = loadConfigPaths(paths)

	return run(paths, instructionLimit, timeLimit, os.Stdout, nil, []string{runCommand(params[0], runOpts)})
}

// runCommand is the console RUN command for the run subcommand's image
// and options. DCL takes one of /DEBUG and /NODEBUG; --debug wins.
func runCommand(image string, f runFlags) string {
	command := "run " + dclQuote(image)

	switch {
	case f.debug:
		command += "/DEBUG"
	case f.noDebug:
		command += "/NODEBUG"
	}

	return command
}

// See if there is a "vax.path" config item. If so, add it to the
// provided path list.
func loadConfigPaths(paths []string) []string {
	text := settings.Get("vax.path")
	if text == "" {
		return paths
	}

	// You can specify multiple path names by quoting them and separating
	// them by commas.
	delim := ","

	// Split the string and evaluate each one. If the item is quoted, then
	// strip away the quotes.
	items := strings.Split(text, delim)
	for _, item := range items {
		item = strings.TrimSpace(item)
		if strings.HasPrefix(item, "\"") {
			if unquoted, err := strconv.Unquote(strings.TrimSpace(item)); err == nil {
				item = unquoted
			}
		}

		// Aadd to the path list.
		paths = append(paths, item)
	}

	return paths
}
