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
		Description: "Display execution stats when done",
		OptionType:  cli.BooleanType,
		Action:      setStats,
	},
	{
		LongName:             "cpu-profile",
		Description:          "Write a Go CPU profile of the whole run to a file (for docs/PERFORMANCE.md)",
		ParameterDescription: "file",
		OptionType:           cli.StringType,
		Action:               setCPUProfile,
	},
	{
		LongName:    "path",
		ShortName:   "p",
		Description: "Search path for file names",
		OptionType:  cli.StringListType,
		Action:      setPaths,
	},
	{
		LongName:    "instruction-limit",
		ShortName:   "i",
		Aliases:     []string{"instructions"},
		Description: "Maximum number of instructions a run may execute (exit status 124 when reached)",
		OptionType:  cli.IntType,
		Action:      setInstructionLimit,
	},
	{
		LongName:    "time-limit",
		ShortName:   "t",
		Aliases:     []string{"time", "duration"},
		Description: "Maximum elapsed time a run may take, e.g. 10s (exit status 124 when reached)",
		OptionType:  cli.StringType,
		Action:      setTimeLimit,
	},
	{
		LongName:             "mount",
		ShortName:            "m",
		Description:          "Mount a container read-only before running (DEVICE=container; repeatable)",
		ParameterDescription: "device=container",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addMount(c, "mount", false) },
	},
	{
		LongName:             "mount-write",
		Description:          "Mount a container for writing before running (DEVICE=container; repeatable)",
		ParameterDescription: "device=container",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addMount(c, "mount-write", true) },
	},
	{
		LongName:             "attach",
		Description:          "Put a container in a disk drive, or a reel in a tape drive, its volume not mounted (DEVICE=container; repeatable)",
		ParameterDescription: "device=container",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach", true) },
	},
	{
		LongName:             "attach-nowrite",
		Description:          "Put a container in a disk drive, or a reel in a tape drive, write-locked, its volume not mounted (DEVICE=container; repeatable)",
		ParameterDescription: "device=container",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach-nowrite", false) },
	},
	{
		LongName:             "attach-create",
		Description:          "Put a reel in a tape drive, making it blank if the file doesn't exist (DEVICE=file; repeatable)",
		ParameterDescription: "device=file",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach-create", true) },
	},
	{
		LongName:             "attach-step",
		Description:          "Put the first reel of a series in a tape drive, the next loaded when one is unloaded (DEVICE=file; repeatable)",
		ParameterDescription: "device=file",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach-step", true) },
	},
	{
		LongName:             "attach-step-create",
		Description:          "The same as --attach-step, each reel made blank if its file doesn't exist (DEVICE=file; repeatable)",
		ParameterDescription: "device=file",
		OptionType:           cli.StringType,
		Action:               func(c *cli.Context) error { return addAttach(c, "attach-step-create", true) },
	},
	{
		LongName:             "vault",
		Description:          "The vault's directory, from which an automated operator loads reels the VAX asks for; \"none\" for no vault (overrides vax.vault.path)",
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
		Description:          "The account to log in as (default SYSTEM); with --multiuser, the account logged in at the console at boot",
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
		Description:          "The system volume's container, or none (default govax-system.dsk in the profile's root)",
		ParameterDescription: "file",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			systemOptions.file, _ = c.String("system-file")

			return nil
		},
	},
	{
		LongName:             "system-device",
		Description:          "The device the system volume is mounted on (default DUA0)",
		ParameterDescription: "device",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			systemOptions.device, _ = c.String("system-device")

			return nil
		},
	},
	{
		LongName:    "system-refresh",
		Description: "Bring the system volume's files up to date with this govax's at this start, even if nothing seems to have changed",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			systemOptions.refresh = true

			return nil
		},
	},
	{
		LongName:    "system-initialize",
		Description: "Make the system volume again from govax's own files, keeping the old one as FILE.old",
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
		Description:          "Compile FORTRAN source files into object modules (and MACRO-32 source files)",
		OptionType:           cli.Subcommand,
		Action:               fortranCmd,
		ParametersExpected:   -99,
		ParameterDescription: "source...",
		Value:                fortranGrammar,
	},
	{
		LongName:             "pli",
		Description:          "Compile PL/I source files into object modules (and MACRO-32 source files)",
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
		Description:          "Analyze object files or object library modules, as ANALYZE/OBJECT does",
		OptionType:           cli.Subcommand,
		Action:               analyzeCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file...",
		Value:                analyzeGrammar,
	},
	{
		LongName:    "tape",
		Description: "List, check, create, or trim tape images (simh's .tap files)",
		OptionType:  cli.Subcommand,
		Value:       tapeGrammar,
	},
	{
		LongName:             "library",
		Description:          "Create, change, extract from, or list a macro or object library",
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
		Description:          "Run a terminal script against a VMS a connection reaches (simh's VAX, a VAX by telnet, govax)",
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
		Description:          "Run a probe, a directory with a NAME.probe file and its scripts and files, through a connection to VMS",
		OptionType:           cli.Subcommand,
		Action:               probeCmd,
		ParametersExpected:   -99,
		ParameterDescription: "directory...",
		Value:                probeGrammar,
		Private:              true,
	},
	{
		LongName:             "run",
		Description:          "Run a VAX/VMS executable",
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
		Description: "Run the image under the debugger (RUN/DEBUG)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			runOpts.debug = true

			return nil
		},
	},
	{
		LongName:    "no-debug",
		Description: "Run the image without the debugger, even if it was linked /DEBUG (RUN/NODEBUG)",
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
		Description: "Write a listing, the source's name with the type LIS (/LIST)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.list = true

			return nil
		},
	},
	{
		LongName:    "list-file",
		Description: "Write a listing to this file (/LIST=)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.list = true
			pliOpts.listFile, _ = c.String("list-file")

			return nil
		},
	},
	{
		LongName:    "show",
		Description: "What a listing holds (/SHOW=): all, none, [no]source, [no]include, [no]map, [no]terminal, [no]statistics, [no]trace, [no]expansion, [no]dictionary, separated by commas",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.show, _ = c.String("show")

			return nil
		},
	},
	{
		LongName:    "cross-reference",
		Description: "End each block's storage map with where its names are mentioned (/CROSS_REFERENCE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.crossRef = true

			return nil
		},
	},
	{
		LongName:    "check",
		Description: "What the compiled code checks (/CHECK=): all, none, [no]bounds, separated by commas",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.check, _ = c.String("check")

			return nil
		},
	},
	{
		LongName:    "no-warnings",
		Description: "Keep warnings off the terminal (/NOWARNINGS)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.noWarnings = true

			return nil
		},
	},
	{
		LongName:    "error-limit",
		Description: "Stop after this many errors and warnings (/ERROR_LIMIT=n; default 100)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.errorLimit, _ = c.String("error-limit")

			return nil
		},
	},
	{
		LongName:    "machine-code",
		Description: "Show the generated code in the listing (/MACHINE_CODE=): after, before, or interspersed",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.machineCode, _ = c.String("machine-code")

			return nil
		},
	},
	{
		LongName:    "debug",
		Description: "What the debugger gets (/DEBUG=): all, none, [no]symbols, [no]traceback, separated by commas",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.debug, _ = c.String("debug")

			return nil
		},
	},
	{
		LongName:    "object",
		ShortName:   "o",
		Description: "Object file name (default: the source's, with type .obj)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.object, _ = c.String("object")

			return nil
		},
	},
	{
		LongName:    "no-object",
		Description: "Write no object file (/NOOBJECT); with no --macro, only compile and report",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.noObject = true

			return nil
		},
	},
	{
		LongName:    "macro",
		Description: "Write the MACRO-32 source file too, of this name (/MACRO=)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.macro, _ = c.String("macro")

			return nil
		},
	},
	{
		LongName:    "no-macro",
		Description: "Write no MACRO-32 source file (/NOMACRO, the default)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.noMacro = true

			return nil
		},
	},
	{
		LongName:    "variant",
		Description: "The value the preprocessor's VARIANT() returns (/VARIANT=)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			pliOpts.variant, _ = c.String("variant")

			return nil
		},
	},
	{
		LongName:    "g-float",
		Description: "FLOAT of double precision is G_floating, and past it H_floating (/G_FLOAT)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.gFloat = true

			return nil
		},
	},
	{
		LongName:    "optimize",
		Description: "Run the optimizer's passes (/OPTIMIZE)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			pliOpts.optimize = true

			return nil
		},
	},
	{
		LongName:    "no-optimize",
		Description: "Don't run the optimizer's passes (/NOOPTIMIZE)",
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
		Description: "Write the MACRO-32 source file too, of this name (/MACRO=)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.macro, _ = c.String("macro")

			return nil
		},
	},
	{
		LongName:    "no-macro",
		Description: "Write no MACRO-32 source file (/NOMACRO, the default but for --debug's symbols)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noMacro = true

			return nil
		},
	},
	{
		LongName:    "extend-source",
		Description: "Statements in fixed-format lines run to column 132, not 72",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.extendSource = true

			return nil
		},
	},
	{
		LongName:    "d-lines",
		Description: "Compile the debugging lines (a D in column 1) as statements",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.dLines = true

			return nil
		},
	},
	{
		LongName:    "no-f77",
		Description: "FORTRAN-66's reading of what FORTRAN-77 changed: /NOF77",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noF77 = true

			return nil
		},
	},
	{
		LongName:    "f90",
		Description: "Fortran 90's reading where it and VAX FORTRAN differ: /F90 (the default for free form)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.f90 = true

			return nil
		},
	},
	{
		LongName:    "no-f90",
		Description: "VAX FORTRAN's reading where it and Fortran 90 differ: /NOF90 (the default for fixed form)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noF90 = true

			return nil
		},
	},
	{
		LongName:    "source-form",
		Description: "The source files' form whatever their types say: free or fixed (/SOURCE_FORM)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.sourceForm, _ = c.String("source-form")

			return nil
		},
	},
	{
		LongName:    "recursive",
		Description: "Every subprogram may be recursive, as if each said RECURSIVE: /RECURSIVE",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.recursive = true

			return nil
		},
	},
	{
		LongName:    "no-i4",
		Description: "INTEGER and LOGICAL with no length are 2 bytes, not 4",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noI4 = true

			return nil
		},
	},
	{
		LongName:    "g-floating",
		Description: "REAL*8 is G_floating, not D_floating",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.gFloating = true

			return nil
		},
	},
	{
		LongName:    "optimize",
		Description: "Run the optimizer's passes on the compiled code (the default)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.optimize = true

			return nil
		},
	},
	{
		LongName:    "no-optimize",
		Description: "Don't run the optimizer's passes",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noOptimize = true

			return nil
		},
	},
	{
		LongName:    "align",
		Description: "Lay out structures and common blocks aligned: all, none, a rule, or class=rule[,class=rule]",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.align, _ = c.String("align")

			return nil
		},
	},
	{
		LongName:    "no-align",
		Description: "Lay out structures and common blocks packed (the default)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noAlign = true

			return nil
		},
	},
	{
		LongName:    "list",
		Description: "Write a listing, the source's name with the type LIS",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.list = true

			return nil
		},
	},
	{
		LongName:    "list-file",
		Description: "Write a listing to this file",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.list = true
			fortran.listFile, _ = c.String("list-file")

			return nil
		},
	},
	{
		LongName:    "cross-reference",
		Description: "End each unit's listing with where its names and labels are mentioned",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.crossRef = true

			return nil
		},
	},
	{
		LongName:    "show",
		Description: "What a listing holds: all, none, [no]include, [no]map, separated by commas",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.show, _ = c.String("show")

			return nil
		},
	},
	{
		LongName:    "check",
		Description: "What the compiled code looks out for: all, none, [no]bounds, [no]overflow, [no]pointers, [no]underflow, separated by commas",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.check, _ = c.String("check")

			return nil
		},
	},
	{
		LongName:    "warnings",
		Description: "What the compiler says beyond errors: all, none, [no]alignment, [no]declarations, [no]general, [no]unused, separated by commas",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.warnings, _ = c.String("warnings")

			return nil
		},
	},
	{
		LongName:    "standard",
		Description: "Flag what a standard doesn't have: all, none, f77, f90, [no]syntax, [no]source_form, [no]obsolescent, separated by commas",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.standard, _ = c.String("standard")

			return nil
		},
	},
	{
		LongName:    "debug",
		Description: "What MACRO is to write for the debugger: all, none, [no]symbols, [no]traceback, separated by commas",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.debug, _ = c.String("debug")

			return nil
		},
	},
	{
		LongName:    "object",
		Description: "Write the object file (/OBJECT, the default)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.object = true

			return nil
		},
	},
	{
		LongName:    "no-object",
		Description: "Write no object file (/NOOBJECT); with no --macro, only compile and report",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			fortran.noObject = true

			return nil
		},
	},
	{
		LongName:    "object-file",
		Description: "Object file name (default: the source's, with type .obj)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.object = true
			fortran.objectFile, _ = c.String("object-file")

			return nil
		},
	},
	{
		LongName:    "module",
		Description: "The directory module files are written to and looked for in first (default: the current directory)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.module, _ = c.String("module")

			return nil
		},
	},
	{
		LongName:    "module-path",
		Description: "Directories to look for module files in last, separated by commas",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			fortran.modulePath, _ = c.String("module-path")

			return nil
		},
	},
	{
		LongName:    "continuations",
		Description: "The most continuation lines a statement may have, 0 to 99 (default 19)",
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
		Description: "Object file name (default: the first source's, with type .obj)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			messageOpts.object, _ = c.String("object")

			return nil
		},
	},
	{
		LongName:    "no-object",
		Description: "Compile and report errors without writing an object file",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			messageOpts.noObject = true

			return nil
		},
	},
	{
		LongName:    "list",
		Description: "Write a listing file (the first source's name, with type .lis)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			messageOpts.list = true

			return nil
		},
	},
	{
		LongName:    "list-file",
		Description: "Write a listing file with this name",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			messageOpts.list = true
			messageOpts.listFile, _ = c.String("list-file")

			return nil
		},
	},
	{
		LongName:    "no-symbols",
		Description: "Leave the messages' global symbols out of the object module",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			messageOpts.noSymbols = true

			return nil
		},
	},
	{
		LongName:    "no-text",
		Description: "Leave the messages' text out of the object module, which then has the symbols only",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			messageOpts.noText = true

			return nil
		},
	},
	{
		LongName:    "file-name",
		Description: "Make the object module a pointer to this message file, in place of the text",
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
		Description: "Object file name (default: the source's, with type .obj)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			macro.object, _ = c.String("object")

			return nil
		},
	},
	{
		LongName:    "no-object",
		Description: "Assemble and report errors without writing an object file",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			macro.noObject = true

			return nil
		},
	},
	{
		LongName:    "list",
		Description: "Write a listing file (the source's name, with type .lis)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			macro.list = true

			return nil
		},
	},
	{
		LongName:    "list-file",
		Description: "Write a listing file with this name",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			macro.list = true
			macro.listFile, _ = c.String("list-file")

			return nil
		},
	},
	{
		LongName:    "show",
		Description: "Listing options to turn on, separated by commas (EXPANSIONS, BINARY, ...)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("show")
			macro.show = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "no-show",
		Description: "Listing options to turn off, separated by commas (CALLS, CONDITIONALS, ...)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("no-show")
			macro.noShow = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "cross-reference",
		Description: "End the listing with a cross reference of symbols and macros",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			macro.xref = true

			return nil
		},
	},
	{
		LongName:    "cross-reference-kinds",
		Description: "What the cross reference lists, separated by commas (SYMBOLS, MACROS, OPCODES, DIRECTIVES, REGISTERS, ALL)",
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
		Description: "Assembler functions to turn on, separated by commas (TRACEBACK, DEBUG, SUPPRESSION, ...)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("enable")
			macro.enable = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "disable",
		Description: "Assembler functions to turn off, separated by commas (TRACEBACK, GLOBAL, ...)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("disable")
			macro.disable = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "debug",
		Description: "Debugger and traceback records to write, separated by commas (ALL, SYMBOLS, TRACEBACK, NONE)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			list, _ := c.String("debug")
			macro.debug = strings.Split(list, ",")

			return nil
		},
	},
	{
		LongName:    "no-debug",
		Description: "Write no debugger or traceback records",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			macro.noDebug = true

			return nil
		},
	},
	{
		LongName:    "library",
		Description: "A macro library to search ahead of STARLET.MLB (repeatable)",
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
		Description: "Image file name (default: the first object's, with type .exe)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			link.executable, _ = c.String("executable")

			return nil
		},
	},
	{
		LongName:    "no-executable",
		Description: "Link and report errors without writing an image",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.noExecutable = true

			return nil
		},
	},
	{
		LongName:    "shareable",
		Description: "Link a shareable image (LINK/SHAREABLE), named as --executable says",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.shareable = true

			return nil
		},
	},
	{
		LongName:    "symbol-table",
		Description: "Write the image's global symbol table to this object file (LINK/SYMBOL_TABLE)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			link.symbolTable, _ = c.String("symbol-table")

			return nil
		},
	},
	{
		LongName:    "no-traceback",
		Description: "Don't start the image through SYS$IMGSTA",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.noTraceback = true

			return nil
		},
	},
	{
		LongName:    "debug",
		Description: "Put the objects' debugger records in the image (LINK/DEBUG)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.debug = true

			return nil
		},
	},
	{
		LongName:    "no-syslib",
		Description: "Don't search IMAGELIB.OLB and STARLET.OLB",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.noSysLib = true

			return nil
		},
	},
	{
		LongName:    "no-userlibrary",
		Description: "Don't search the default user libraries LNK$LIBRARY, LNK$LIBRARY_1, ...",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.noUserLib = true

			return nil
		},
	},
	{
		LongName:    "map",
		Description: "Write a link map (default: the first object's name, with type .map)",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.mapWanted = true

			return nil
		},
	},
	{
		LongName:    "map-file",
		Description: "Write a link map to this file",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			link.mapWanted = true
			link.mapFile, _ = c.String("map-file")

			return nil
		},
	},
	{
		LongName:    "library",
		Description: "An object or shareable image library to search (repeatable)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			name, _ := c.String("library")
			link.libraries = append(link.libraries, name)

			return nil
		},
	},
	{
		LongName:    "options",
		Description: "A LINK options file (repeatable)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			name, _ := c.String("options")
			link.options = append(link.options, name)

			return nil
		},
	},
	{
		LongName:    "brief",
		Description: "Write a brief map: the object modules and the image synopsis",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.mapWanted, link.brief = true, true

			return nil
		},
	},
	{
		LongName:    "full",
		Description: "Write a full map: every section, and what libraries and shareable images contributed",
		OptionType:  cli.BooleanType,
		Action: func(c *cli.Context) error {
			link.mapWanted, link.full = true, true

			return nil
		},
	},
}

// libraryGrammar is the library subcommand's own options.
var libraryGrammar = []cli.Option{
	libraryBool("create", "Create a new library", &library.create),
	libraryBool("insert", "Insert the input files' modules; a module already there is a warning", &library.insert),
	libraryBool("replace", "Replace modules with the input files' (the default with input files)", &library.replace),
	libraryList("delete", "Delete these modules (comma-separated; * and % wildcards)", &library.delete),
	libraryList("extract", "Extract these modules (comma-separated; * and % wildcards)", &library.extract),
	{
		LongName:    "output",
		Description: "The file for extracted modules (default: the library's name, with type .obj or .mar)",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			library.output, _ = c.String("output")

			return nil
		},
	},
	libraryBool("list", "List the library", &library.list),
	{
		LongName:    "list-file",
		Description: "List the library to this file",
		OptionType:  cli.StringType,
		Action: func(c *cli.Context) error {
			library.list = true
			library.listFile, _ = c.String("list-file")

			return nil
		},
	},
	libraryBool("full", "List each module's ident, insertion time, and symbol count", &library.full),
	libraryBool("names", "List each object module's global symbols", &library.names),
	libraryBool("macro", "A macro library (.mlb)", &library.macro),
	libraryBool("object", "An object library (.olb, the default)", &library.object),
	libraryBool("share", "A shareable image library (.olb), whose inputs are shareable images", &library.share),
	libraryBool("text", "A text library (.tlb), whose inputs are text files, a module each", &library.text),
	libraryBool("no-squeeze", "Keep macros' comments and trailing blanks", &library.noSqueeze),
	libraryBool("selective-search", "Mark inserted object modules for selective search", &library.selective),
	libraryBool("log", "Report each module inserted, replaced, or deleted", &library.log),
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
