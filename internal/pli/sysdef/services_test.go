package sysdef

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/vmsdef"
)

// macroArgs reads govax's MACRO library source for its macros' argument
// names, by macro name ($ASSIGN_S), a continued line joined to the next.
func macroArgs(t *testing.T) map[string][]string {
	t.Helper()

	data, err := fs.ReadFile(bootdata.FS, "starlet.mar")
	if err != nil {
		t.Fatal(err)
	}

	def := regexp.MustCompile(`^\s*\.MACRO\s+(\$[A-Z0-9_]+)\b(.*)$`)
	macros := map[string][]string{}
	lines := strings.Split(string(data), "\n")

	for i := 0; i < len(lines); i++ {
		m := def.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}

		text := strings.TrimSpace(m[2])
		for strings.HasSuffix(text, "-") && i+1 < len(lines) {
			i++
			text = strings.TrimSuffix(text, "-") + strings.TrimSpace(lines[i])
		}

		var args []string

		for piece := range strings.SplitSeq(text, ",") {
			if name, _, _ := strings.Cut(strings.TrimSpace(piece), "="); name != "" {
				args = append(args, name)
			}
		}

		macros[m[1]] = args
	}

	return macros
}

// TestServicesMatchMacros holds each service's arguments to govax's
// $name_S macro, where there is one, and each RMS service's to its macro
// ($OPEN): the same names in the same order, so that what VSI's text says
// has been cut to what a VAX program of VMS 7.3 passes. A service may
// have fewer than its macro ($FAO's P1, which stands for the macro's P1
// to P17), and an argument that is only a place, which VMS names
// differently in different places (NULLARG, RESERVED, ARG12), matches
// another such.
func TestServicesMatchMacros(t *testing.T) {
	t.Parallel()

	macros := macroArgs(t)
	checked := 0

	for _, s := range Services() {
		short := strings.TrimPrefix(s.Name, "SYS$")

		want, ok := macros["$"+short+"_S"]
		if !ok && len(s.Args) > 0 && strings.Contains("fab rab oldfab", s.Args[0].Name) {
			want, ok = macros["$"+short]
		}

		if !ok {
			continue
		}

		checked++

		got := make([]string, len(s.Args))
		for i, a := range s.Args {
			got[i] = strings.ToUpper(a.Name)
		}

		placeholder := regexp.MustCompile(`^(NULLARG|RESERVED|ARG[0-9]+)$`)
		same := len(got) <= len(want)

		for i := 0; same && i < len(got); i++ {
			same = got[i] == want[i] || placeholder.MatchString(got[i]) && placeholder.MatchString(want[i])
		}

		if !same {
			t.Errorf("%s: arguments %v, macro's %v", s.Name, got, want)
		}
	}

	if checked < 100 {
		t.Errorf("only %d services checked against macros", checked)
	}
}

// TestServiceCoverage checks that every service in govax's vector that
// a program calls by name has a module, but for the ones no manual at
// hand documents.
func TestServiceCoverage(t *testing.T) {
	t.Parallel()

	undocumented := map[string]bool{}
	for _, name := range strings.Fields(`ABORT_RU ALCDNP BRDCST CALL_HANDL_JACKET CANCEL_SELECTIVE
		CANEVTAST CANRNH CANRUH CFS_SERVICE CHECK_AUDIT CLI CLRPAR CNTREG COMMIT_RU
		CREATE_BRANCH CREATE_BRANCHW CREATE_BUFOBJ DCLEVT DCLRNH DCLRUH DERLMB DIAGNOSE
		DISABLE_VP_USE DISABLE_VP_USE_INT DLCDNP DNS DNSW EMAA ENABLE_VP_USE
		ENABLE_VP_USE_INT END_RU EVDPOSTEVENT EXCMSG EXTRNH FINISH_RMOP FINISH_RMOPW
		FORGE_WORD GETCHN GETDEV GETEVI GETLUI GETPTI GETSECI GET_RUID GRANT_LICENSE
		IMGACT IMGFIX IMGSTA IPC IPCW JOIN_RU LOOKUP_LICENSE MAKE_REF MODIFY
		NETWORK_LOGIN POSIX_FORK_CONTROL POSIX_IOSERVICE POSIX_SERVICE POSIX_UMSERVICE
		PRCTERM PREPARE_RU RECOVER RECOVERW RELEASE_LICENSE RELEASE_VP RELEASE_VP_INT
		REMOVE_REF REPORT_EVENT RESTORE_VP_EXCEPTION RESTORE_VP_EXC_INT
		RESTORE_VP_STATE RUNDOWN_RU RUNDWN SAVE_VP_EXCEPTION SAVE_VP_EXC_INT SETEVTAST
		SETEVTASTW SETPFM SETSFM SETSSF SIGPRC SNDACC SNDSMB SSVEXC START_RU SYNCH_INT
		UNJOIN_RU WAIT_FORM`) {
		undocumented["SYS$"+name] = true
	}

	have := map[string]bool{}
	for _, s := range Services() {
		have[s.Name] = true
	}

	skip := regexp.MustCompile(`SPARE|DUMMY|_[0-9]$`)

	for _, e := range vmsdef.P1VectorTable {
		if e.DataCell() || e.Jmp || skip.MatchString(e.Name) || undocumented[e.Name] {
			continue
		}

		if _, ok := Module(e.Name); !ok {
			t.Errorf("no module for %s", e.Name)
		}

		delete(undocumented, e.Name)
	}

	for _, s := range Services() {
		if undocumented[s.Name] {
			t.Errorf("%s has a module but is listed as undocumented", s.Name)
		}
	}

	// The services VMS puts in shareable images have modules too, but for
	// the ones VSI's text leaves out.
	imageUndocumented := map[string]bool{}
	for _, name := range strings.Fields(`AUTHENTICATE AUTHENTICATEW CHANGE_ACL CHANGE_CLASS
		CREATE_PROXY FORMAT_CLASS LOGON LOGONW PARSE_CLASS SEND_SECSRV_MESSAGE SET_PASSWORD
		SET_PASSWORDW`) {
		imageUndocumented["SYS$"+name] = true
	}

	for _, name := range vmsdef.ImageServiceNames() {
		_, ok := Module(name)
		if !ok && !imageUndocumented[name] {
			t.Errorf("no module for %s", name)
		} else if ok && imageUndocumented[name] {
			t.Errorf("%s has a module but is listed as undocumented", name)
		}
	}

	for _, name := range []string{"SYS$MOUNT", "SYS$DISMOU"} {
		if _, ok := Module(name); !ok {
			t.Errorf("no module for %s", name)
		}
	}
}

// printedModules are the service modules the manuals print, each as its
// parameter descriptors and whether it is OPTIONS(VARIABLE): the 1983
// manual's B.4 (SYS$TRNLOG, SYS$BINTIM, SYS$CLREF, SYS$SETIMR,
// SYS$WAITFR) and the User's Guide's 19.4 (SYS$CREMBX, SYS$ASSIGN,
// SYS$DELMBX, SYS$QIO, SYS$GETJPI), and its 14.3 (SYS$READEF). govax's modules have these
// descriptors first; a module may have more after them, for arguments VMS
// added later ($ASSIGN's flags).
var printedModules = map[string]struct {
	descriptors []string
	variable    bool
}{
	"SYS$TRNLOG": {[]string{"char(*)", "fixed bin(15)", "char(*)", "fixed bin(7)", "fixed bin(7)", "fixed bin(31) value"}, true},
	"SYS$BINTIM": {[]string{"char(*)", "bit(64) aligned"}, false},
	"SYS$CLREF":  {[]string{"fixed bin(31) value"}, false},
	"SYS$SETIMR": {[]string{"fixed bin(31) value", "bit(64) aligned", "entry value", "fixed bin(31) value"}, true},
	"SYS$WAITFR": {[]string{"fixed bin(31) value"}, false},
	"SYS$CREMBX": {[]string{"fixed bin(31) value", "fixed bin(15)", "fixed bin(31) value", "fixed bin(31) value",
		"bit(32) aligned value", "fixed bin(31) value", "char(*)"}, true},
	"SYS$ASSIGN": {[]string{"char(*)", "fixed bin(15)", "fixed bin(31) value", "char(*)"}, true},
	"SYS$DELMBX": {[]string{"fixed bin(31) value"}, false},
	"SYS$QIO":    {[]string{"fixed bin(31) value", "fixed bin(31) value", "fixed bin(31) value", "any", "entry value", "any value"}, true},
	"SYS$GETJPI": {[]string{"fixed bin(31) value", "fixed bin(31)", "char(*)", "any", "any", "entry value", "any value"}, true},
	"SYS$READEF": {[]string{"fixed bin(31) value", "bit(32) aligned"}, false}, // the User's Guide's 14.3
}

// TestPrintedModules holds govax's modules to the manuals' printed ones.
func TestPrintedModules(t *testing.T) {
	t.Parallel()

	services := map[string]Service{}
	for _, s := range Services() {
		services[s.Name] = s
	}

	for name, want := range printedModules {
		s, ok := services[name]
		if !ok {
			t.Errorf("no service %s", name)

			continue
		}

		got, _ := serviceDescriptors(s)
		if len(got) < len(want.descriptors) || !slices.Equal(got[:len(want.descriptors)], want.descriptors) {
			t.Errorf("%s: descriptors %q, printed %q", name, got, want.descriptors)
		}

		lines, _ := Module(name)
		if variable := strings.Contains(strings.Join(lines, "\n"), "options(variable)"); variable != want.variable {
			t.Errorf("%s: OPTIONS(VARIABLE) %v, printed %v", name, variable, want.variable)
		}
	}

	// The QIO module's text, as a whole.
	lines, _ := Module("SYS$QIO")
	want := []string{
		"/* SYS$QIO: govax's declaration of the system service */",
		"declare sys$qio external entry (",
		"    fixed bin(31) value,    /* [efn] */",
		"    fixed bin(31) value,    /* chan */",
		"    fixed bin(31) value,    /* func */",
		"    any,                    /* [iosb] */",
		"    entry value,            /* [astadr] */",
		"    any value)              /* [astprm], and [p1]...[pn] */",
		"    options(variable) returns(fixed bin(31));",
	}

	if !slices.Equal(lines, want) {
		t.Errorf("SYS$QIO:\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// TestServiceIncludes checks the User's Guide's Table 19-3: SYS$GETJPI's
// module includes $JPIDEF, so a program has the item codes.
func TestServiceIncludes(t *testing.T) {
	t.Parallel()

	for name, module := range map[string]string{"SYS$GETJPI": "$JPIDEF", "SYS$CREPRC": "$PRVDEF", "SYS$CRMPSC": "$SECDEF"} {
		lines, _ := Module(name)
		if !slices.Contains(lines, "%include "+module+";") {
			t.Errorf("%s doesn't include %s", name, module)
		}
	}

	r := compileWith("T: PROCEDURE OPTIONS(MAIN);",
		"%INCLUDE SYS$GETJPI;",
		"DECLARE CODE FIXED BINARY(15) STATIC INITIAL(JPI$_BUFIO);",
		"END T;")
	if r.Errors != 0 || r.Warnings != 0 {
		t.Errorf("%s", messages(r))
	}
}

// TestManualCalls compiles calls of the services as the manuals write
// them, each through its module: arguments omitted between commas, a
// FIXED BINARY(31) VALUE descriptor given a FIXED DECIMAL constant, P1
// to P6 of $QIO as ANY VALUE, an AST routine by ENTRY VALUE.
func TestManualCalls(t *testing.T) {
	t.Parallel()

	r := compileWith(
		"T: PROCEDURE OPTIONS(MAIN);",
		"%INCLUDE SYS$TRNLOG; %INCLUDE SYS$BINTIM; %INCLUDE SYS$SETIMR; %INCLUDE SYS$WAITFR;",
		"%INCLUDE SYS$QIOW; %INCLUDE SYS$ASSIGN; %INCLUDE SYS$GETJPI; %INCLUDE SYS$FAO;",
		"%INCLUDE SYS$HIBER; %INCLUDE SYS$ASCTIM; %INCLUDE $STSDEF;",
		"DECLARE IO$_READVBLK GLOBALREF FIXED BINARY(31) VALUE;",
		"DECLARE (NAMELEN, CHAN, OUTLEN) FIXED BINARY(15), NAME CHARACTER(63),",
		"    WHEN BIT(64) ALIGNED, LINE CHARACTER(80), IOSB(4) FIXED BINARY(15),",
		"    1 JPI_LIST STATIC, 2 LEN FIXED BINARY(15) INITIAL(4),",
		"      2 CODE FIXED BINARY(15) INITIAL(JPI$_BUFIO), 2 BUF POINTER, 2 RET POINTER,",
		"      2 STOP FIXED BINARY(31) INITIAL(0), BUFIO FIXED BINARY(31);",
		"STS$VALUE = SYS$TRNLOG('CYGNUS', NAMELEN, NAME,,,,);",
		"STS$VALUE = SYS$BINTIM('0 00:00:10.00', WHEN);",
		"STS$VALUE = SYS$SETIMR(5, WHEN,,);",
		"STS$VALUE = SYS$WAITFR(5);",
		"STS$VALUE = SYS$ASSIGN('TT', CHAN,,);",
		"STS$VALUE = SYS$QIOW(1, CHAN, IO$_READVBLK, IOSB,,, ADDR(LINE), LENGTH(LINE),,,,);",
		"STS$VALUE = SYS$GETJPI(,,,JPI_LIST,,,);",
		"STS$VALUE = SYS$FAO('!UL at !XL', OUTLEN, LINE, 42, ADDR(NAME));",
		"STS$VALUE = SYS$ASCTIM(,NAME,,);",
		"STS$VALUE = SYS$SETIMR(5, WHEN, AST,);",
		"STS$VALUE = SYS$HIBER();",
		"AST: PROCEDURE;",
		"END AST;",
		"END T;")
	if r.Errors != 0 || r.Warnings != 0 {
		t.Errorf("%s", messages(r))
	}

	// Too few arguments to a service that has no optional ones.
	r = compileWith("T: PROCEDURE OPTIONS(MAIN);", "%INCLUDE SYS$BINTIM;",
		"DECLARE S FIXED BINARY(31);", "S = SYS$BINTIM('1-JAN-2000');", "END T;")
	if r.Errors == 0 {
		t.Error("SYS$BINTIM with one argument compiled")
	}
}
