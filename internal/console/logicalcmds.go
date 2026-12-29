package console

import (
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/lnm"
)

// bindLogicalCommands binds the logical-name commands' grammar entries
// (internal/bootdata/files/console.dcl) to c.
func bindLogicalCommands(g *dcl.Grammar, c *Console) {
	define := func(assign bool) dcl.Handler {
		return func(r *dcl.Result) error {
			name := r.String("NAME")
			if assign {
				// ASSIGN removes one trailing colon; DEFINE keeps it.
				name = strings.TrimSuffix(name, ":")
			}

			var attrs uint32

			for _, a := range r.List("TRANSLATION_ATTRIBUTES") {
				switch a {
				case "CONCEALED":
					attrs |= lnm.AttrConcealed

				case "TERMINAL":
					attrs |= lnm.AttrTerminal
				}
			}

			return c.cmd().DefineLogicalName(logicalTableQualifier(r), name, r.List("VALUE"),
				logicalModeQualifier(r), attrs, !r.Negated("LOG"))
		}
	}

	g.Bind("DEFINE", define(false))
	g.Bind("ASSIGN", define(true))

	g.Bind("DEASSIGN", func(r *dcl.Result) error {
		// Like ASSIGN, DEASSIGN removes one trailing colon.
		name := strings.TrimSuffix(r.String("NAME"), ":")

		return c.cmd().DeassignLogicalName(logicalTableQualifier(r), name, logicalModeQualifier(r), r.Present("ALL"))
	})

	// A bare CREATE makes a text file from SYS$INPUT (createfile.go);
	// /FDL (createfdl.go), /DIRECTORY (create.go), and /NAME_TABLE are
	// below.
	//
	// CREATE is CREATE.EXE's, which leaves SS$_NORMAL, %X00000001, not
	// DCL's CLI$_NORMAL (testdata/vol194's F04 and F06).
	g.Bind("CREATE", func(r *dcl.Result) error {
		err := c.cmd().CreateFile(dclcmd.CreateFileRequest{
			File: r.String("FILE"), Host: r.ParamPresent("FILE", "HOST"), Log: r.Present("LOG") && !r.Negated("LOG"),
			OwnerUIC: r.String("OWNER_UIC"), Protection: r.List("PROTECTION"),
		})
		if err == nil {
			c.SetCommandStatus(ssNormal, nil)
		}

		return err
	})

	g.Bind("CREATE_FDL", func(r *dcl.Result) error {
		return c.cmd().CreateFDL(dclcmd.CreateFDLRequest{
			FDL: r.String("FDL"), File: r.String("FILE"), Log: r.Present("LOG") && !r.Negated("LOG"),
		})
	})

	g.Bind("CONVERT", func(r *dcl.Result) error {
		on := func(name string) bool { return r.Present(name) && !r.Negated(name) }
		off := func(name string) bool { return r.Present(name) && r.Negated(name) }
		given := func(name string) bool { return on(name) && !r.Defaulted(name) }

		return c.cmd().Convert(dclcmd.ConvertRequest{
			Inputs: r.List("INPUT"), Output: r.String("OUTPUT"),
			Append: on("APPEND"), NoCreate: off("CREATE"),
			Exceptions: given("EXCEPTIONS_FILE"), ExceptionsFile: r.String("EXCEPTIONS_FILE"),
			Exit: on("EXIT"), NoFastLoad: off("FAST_LOAD"), FDL: r.String("FDL"),
			FillBuckets: on("FILL_BUCKETS"), FixedControl: on("FIXED_CONTROL"),
			HasKey: r.Present("KEY"), Key: int(r.Int("KEY")), Merge: on("MERGE"),
			Pad: given("PAD"), PadValue: r.String("PAD"), Prolog: int(r.Int("PROLOG")),
			Share: on("SHARE"), NoSort: off("SORT"), Statistics: on("STATISTICS"),
			Truncate: on("TRUNCATE"), HasWorkFiles: r.Present("WORK_FILES"), WorkFiles: int(r.Int("WORK_FILES")),
		})
	})

	g.Bind("CREATE_DIRECTORY", func(r *dcl.Result) error {
		req := dclcmd.CreateDirectoryRequest{
			Directories: r.List("DIRECTORIES"),
			OwnerUIC:    r.String("OWNER_UIC"),
			Protection:  r.List("PROTECTION"),
			Allocation:  int(r.Int("ALLOCATION")),
			Log:         r.Present("LOG") && !r.Negated("LOG"),
		}

		if r.Present("VERSION_LIMIT") {
			n := int(r.Int("VERSION_LIMIT"))
			req.VersionLimit = &n
		}

		return c.cmd().CreateDirectory(req)
	})

	g.Bind("CREATE_NAME_TABLE", func(r *dcl.Result) error {
		return c.cmd().CreateNameTable(dclcmd.CreateNameTableRequest{
			Table: r.String("TABLE"), Parent: r.String("PARENT_TABLE"), Mode: logicalModeQualifier(r),
			Protection: r.List("PROTECTION"), Quota: uint32(r.Int("QUOTA")), Log: !r.Negated("LOG"),
		})
	})

	g.Bind("SHOW_LOGICAL", func(r *dcl.Result) error {
		if r.Present("STRUCTURE") {
			c.cmd().ShowLogicalStructure()

			return nil
		}

		var tables []string

		switch {
		case r.Present("PROCESS"):
			tables = []string{"LNM$PROCESS"}

		case r.Present("JOB"):
			tables = []string{"LNM$JOB"}

		case r.Present("GROUP"):
			tables = []string{"LNM$GROUP"}

		case r.Present("SYSTEM"):
			tables = []string{"LNM$SYSTEM"}

		case r.Present("TABLE"):
			tables = r.List("TABLE")
		}

		return c.cmd().ShowLogical(r.List("NAME"), tables, r.Present("FULL"))
	})

	g.Bind("SHOW_TRANSLATION", func(r *dcl.Result) error {
		return c.cmd().ShowTranslation(r.String("TABLE"), r.String("NAME"))
	})
}

// logicalTableQualifier returns the table a DEFINE/ASSIGN/DEASSIGN
// command names: /PROCESS, /JOB, /GROUP, /SYSTEM, or /TABLE=, defaulting
// to the process table. A command may give several, and the last one
// typed counts, as VMS 7.1's DCL took them (testdata/dcl211's C04 to C08:
// DEFINE/PROCESS/JOB defined the name in the job table, DEFINE/JOB/PROCESS
// and DEFINE/TABLE=LNM$JOB/PROCESS in the process table, and
// DEASSIGN/PROCESS/JOB deassigned the job table's).
func logicalTableQualifier(r *dcl.Result) string {
	switch r.Last("PROCESS", "JOB", "GROUP", "SYSTEM", "TABLE") {
	case "JOB":
		return "LNM$JOB"

	case "GROUP":
		return "LNM$GROUP"

	case "SYSTEM":
		return "LNM$SYSTEM"

	case "TABLE":
		return r.String("TABLE")

	default:
		return "LNM$PROCESS"
	}
}

// logicalModeQualifier returns the access mode /USER_MODE,
// /SUPERVISOR_MODE, or /EXECUTIVE_MODE selects; supervisor by default.
// Of several, the last one typed counts, as for the tables (VMS 7.1's
// DEFINE/USER_MODE/SUPERVISOR_MODE superseded the supervisor-mode name,
// the probe's C07). CREATE/NAME_TABLE, whose grammar lets one through,
// reads its mode here too.
func logicalModeQualifier(r *dcl.Result) lnm.Mode {
	switch r.Last("USER_MODE", "SUPERVISOR_MODE", "EXECUTIVE_MODE") {
	case "USER_MODE":
		return lnm.User

	case "EXECUTIVE_MODE":
		return lnm.Executive

	default:
		return lnm.Supervisor
	}
}
