package console

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// docs/planning/PHASE-214 - message utility.md, subtask 5.
// TestLink214Oracle builds what Phase 214's two probes built at VMS V7.1
// (testdata/msg214, the cases named A, F, and L, and testdata/msg214b's
// MSG214B.COM): MESSAGE of the sources, MACRO of the programs, LINK of
// each image, and ANALYZE of the object modules and images that VMS's
// run reported on. Then it holds each file to the one that VMS made: the
// object modules record for record, the images byte for byte but for
// their link times and the linker's name, and the maps and the reports
// line for line with the times and the tools' names masked.
//
// Between them the probes link a message file with and without symbols,
// a program with one message module, with two in each order, with a
// pointer to a message file, and with the symbols alone, a message
// module alone as a program, a module from an object library, and a
// shareable image that holds a transfer vector and a message module.

// link214Step is one command of a probe. A command that ends with a
// message says so in shows: the text that govax must show, which is
// VMS's.
type link214Step struct{ command, shows string }

// link214Probe is one probe's build.
type link214Probe struct {
	// dir is the probe's directory in testdata, and directory the
	// directory on DUA1: that the probe ran in, which the maps name.
	dir, directory string

	// sources are the probe's files that the commands read.
	sources []string

	// steps are the commands, in the probe's order.
	steps []link214Step

	// skip lists the files of VMS's run that the commands don't make,
	// each with the reason, and elsewhere matches the names of those
	// that another test holds govax to: the probe's compile cases, which
	// are internal/message's (TestVMSObjectFiles, TestVMSListingFiles).
	skip      map[string]string
	elsewhere *regexp.Regexp
}

var link214Probes = []link214Probe{
	{
		dir:       "msg214",
		directory: "[MSG214]",
		sources:   []string{"ma.msg", "mf.msg", "ml.msg", "mn214.mar"},
		steps: []link214Step{
			// A01 to A05, F01, and F03: the object modules.
			{"MESSAGE/LIST=MA.LIS/OBJECT=MA.OBJ MA", ""},
			{"MESSAGE/NOSYMBOLS/LIST=MA_NS.LIS/OBJECT=MA_NS.OBJ MA", ""},
			{"MESSAGE/NOTEXT/LIST=MA_NT.LIS/OBJECT=MA_NT.OBJ MA", ""},
			{"MESSAGE/FILE_NAME=PROBE_DIR:MAFILE/LIST=MA_FN.LIS/OBJECT=MA_FN.OBJ MA", ""},
			{"MESSAGE/FILE_NAME=MSG214NF/LIST=MA_FS.LIS/OBJECT=MA_FS.OBJ MA", ""},
			{"MESSAGE/LIST=MF.LIS/OBJECT=MF.OBJ MF", ""},
			{"MESSAGE/LIST=ML.LIS/OBJECT=ML.OBJ ML", ""},

			// L01 and L02: a message file.
			{"LINK/SHAREABLE=MAFILE.EXE/MAP=MAFILE.MAP/FULL MA_NS.OBJ", ""},
			{"LINK/SHAREABLE=MAFILS.EXE/MAP=MAFILS.MAP/FULL MA.OBJ", ""},

			// L03 to L06: a program with its messages, with a
			// pointer, and with the symbols alone.
			{"MACRO/OBJECT=MN214.OBJ MN214.MAR", ""},
			{"LINK/EXECUTABLE=MAMAIN.EXE/MAP=MAMAIN.MAP/FULL MN214.OBJ,MA.OBJ", ""},
			{"LINK/EXECUTABLE=MAPTR.EXE/MAP=MAPTR.MAP/FULL MN214.OBJ,MA_FN.OBJ", ""},
			{"LINK/EXECUTABLE=MAPTS.EXE/MAP=MAPTS.MAP/FULL MN214.OBJ,MA_FS.OBJ", ""},
			{"LINK/EXECUTABLE=MANT.EXE/MAP=MANT.MAP/FULL MN214.OBJ,MA_NT.OBJ", ""},

			// L08: the larger sources.
			{"LINK/SHAREABLE=MFFILE.EXE/MAP=MFFILE.MAP/FULL MF.OBJ", ""},
			{"LINK/SHAREABLE=MLFILE.EXE/MAP=MLFILE.MAP/FULL ML.OBJ", ""},

			// L10: a message module alone as a program.
			{
				"LINK/EXECUTABLE=MAONLY.EXE/MAP=MAONLY.MAP/FULL MA.OBJ",
				"%LINK-W-USRTFR, image DUA1:[MSG214]MAONLY.EXE;1 has no user transfer address\n",
			},
			{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X10648268\"\n"},

			// L11: the module taken from an object library.
			{"LIBRARY/CREATE/OBJECT MSGLIB.OLB MA.OBJ", ""},
			{"LINK/EXECUTABLE=MALIB.EXE/MAP=MALIB.MAP/FULL MN214.OBJ,MSGLIB.OLB/LIBRARY", ""},
		},
		skip: map[string]string{
			"forrtl.anl": "VMS's report on its own FORRTL.EXE",
		},
		elsewhere: regexp.MustCompile(`^[ce][0-9]`),
	},
	{
		dir:       "msg214b",
		directory: "[MSG214B]",
		sources: []string{
			"ba.msg", "bb.msg", "bo.msg", "mb214.mar", "mbs214.mar",
			"mbshrdef.mar", "mbfordef.mar", "mb2.opt", "mbshr.opt",
		},
		// MSG214B.COM's commands, but for MBF's link, which takes VMS's
		// FORTRAN library.
		steps: []link214Step{
			{"MESSAGE/OBJECT=BA.OBJ BA", ""},
			{"MESSAGE/NOSYMBOLS/OBJECT=BA_NS.OBJ BA", ""},
			{"MESSAGE/NOSYMBOLS/OBJECT=BB_NS.OBJ BB", ""},
			{"MESSAGE/NOSYMBOLS/OBJECT=BO_NS.OBJ BO", ""},
			{"MESSAGE/FILE_NAME=PROBE_DIR:BAFILE/OBJECT=BA_FN.OBJ BA", ""},
			{"MESSAGE/FILE_NAME=MSG214PF/OBJECT=BA_FS.OBJ BA", ""},
			{"MACRO/OBJECT=MB214.OBJ MB214", ""},
			{"MACRO/OBJECT=MB214S.OBJ MBSHRDEF+MB214", ""},
			{"MACRO/OBJECT=MB214F.OBJ MBFORDEF+MB214", ""},
			{"MACRO/OBJECT=MBS214.OBJ MBS214", ""},
			{"LINK/SHAREABLE=BAFILE.EXE BA_NS.OBJ", ""},
			{"LINK/SHAREABLE=BBFILE.EXE BB_NS.OBJ", ""},
			{"LINK/SHAREABLE=BOFILE.EXE BO_NS.OBJ", ""},
			{"LINK/SHAREABLE=MBSHR.EXE/MAP=MBSHR.MAP/FULL MBSHR.OPT/OPTIONS", ""},
			{"LINK/NOTRACEBACK/EXECUTABLE=MB0.EXE MB214.OBJ", ""},
			{"LINK/NOTRACEBACK/EXECUTABLE=MB1.EXE/MAP=MB1.MAP/FULL MB214.OBJ,BA.OBJ,BB_NS.OBJ", ""},
			{"LINK/NOTRACEBACK/EXECUTABLE=MB1R.EXE/MAP=MB1R.MAP/FULL MB214.OBJ,BB_NS.OBJ,BA.OBJ", ""},
			{"LINK/NOTRACEBACK/EXECUTABLE=MB2.EXE/MAP=MB2.MAP/FULL MB2.OPT/OPTIONS", ""},
			{"LINK/NOTRACEBACK/EXECUTABLE=MBO.EXE MB214.OBJ,BO_NS.OBJ", ""},
			{"LINK/NOTRACEBACK/EXECUTABLE=MBP.EXE/MAP=MBP.MAP/FULL MB214.OBJ,BA_FN.OBJ", ""},
			{"LINK/NOTRACEBACK/EXECUTABLE=MBQ.EXE MB214.OBJ,BA_FS.OBJ", ""},
		},
		skip: map[string]string{
			"mbf.exe": "linked with VMS's FORTRAN library",
			"mbf.map": "linked with VMS's FORTRAN library",
		},
	},
}

// link214Masks are the masks that the Message utility's files add to
// Phase 68's: the compiler's name, in a map's list of modules and in a
// report on an object module.
var link214Masks = []link68Mask{
	{regexp.MustCompile(`(Message T02-12|GOVAX MESSAGE( V[^\s"]*)?) *`), "<message> "},
}

// link214Differences are the lines of VMS's maps and reports, masked,
// that govax's needn't match.
var link214Differences = append([]link68Difference{}, link68TextDifferences...)

// link214Govax is a console with a probe's sources in its directory on
// DUA1:, the default directory, as the probe's volume had them.
func link214Govax(t *testing.T, p link214Probe) (*Dispatcher, *bytes.Buffer) {
	t.Helper()

	c, buf := newTestConsole(t)
	c.Paths = respath.New(nil, bootdata.FS)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	installPlainDebugger(c)

	if err := c.RunHostProcedure("startup.com", d.Dispatch); err != nil {
		t.Fatalf("STARTUP.COM: %v", err)
	}

	path := filepath.Join(t.TempDir(), "msg214.dsk")
	if err := c.cmd().InitializeContainer(path, 21600, "MSG214", 0, "RD51"); err != nil {
		t.Fatal(err)
	}

	if err := c.cmd().Mount("DUA1:", path, true); err != nil {
		t.Fatal(err)
	}

	shareFindRun(t, d, "CREATE/DIRECTORY DUA1:"+p.directory)

	for _, name := range p.sources {
		shareFindRun(t, d, `COPY "`+filepath.Join("..", "..", "testdata", p.dir, name)+`"/HOST DUA1:`+p.directory+strings.ToUpper(name))
	}

	shareFindRun(t, d, "SET DEFAULT DUA1:"+p.directory)
	shareFindRun(t, d, "DEFINE/SYSTEM/EXECUTIVE_MODE/TRANSLATION_ATTRIBUTES=(CONCEALED,TERMINAL) SYS$SYSROOT SIMVAX$DUA0:[SYS0.SYSCOMMON.]")
	shareFindRun(t, d, "DEFINE/SYSTEM/EXECUTIVE_MODE SYS$SHARE SYS$SYSROOT:[SYSLIB]")
	buf.Reset()

	return d, buf
}

// link214Text is a text file of the run, as a host copy has it.
func link214Text(t *testing.T, c *Console, name string) string {
	t.Helper()

	records, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: name}, rms.TextRecords)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	var b strings.Builder

	for _, r := range records {
		b.Write(r)
		b.WriteByte('\n')
	}

	return b.String()
}

// link214MaskText is link68MaskText with the Message utility's masks.
func link214MaskText(text, name, base string) []string {
	lines := link68MaskText(text, name, base)

	for i, line := range lines {
		for _, m := range link214Masks {
			line = m.re.ReplaceAllString(line, m.with)
		}

		lines[i] = line
	}

	return lines
}

func TestLink214Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	for _, p := range link214Probes {
		t.Run(p.dir, func(t *testing.T) { link214Run(t, p) })
	}
}

// link214Run builds one probe's files at govax and compares each with
// VMS's.
func link214Run(t *testing.T, p link214Probe) {
	d, buf := link214Govax(t, p)
	c := d.Console
	vax := filepath.Join("..", "..", "testdata", p.dir, "vax")

	for _, step := range p.steps {
		buf.Reset()

		if err := d.Dispatch(step.command); err != nil && !vmserrors.MessageInhibited(err) {
			buf.WriteString("%" + err.Error() + "\n")
		}

		if got := buf.String(); got != step.shows {
			t.Errorf("%s:\n got %q\nwant %q", step.command, got, step.shows)
		}
	}

	entries, err := os.ReadDir(vax)
	if err != nil {
		t.Fatal(err)
	}

	// VMS's files by name. A report is of the object module of its name,
	// or of the image where the run made no such module.
	names := map[string]bool{}

	for _, entry := range entries {
		names[entry.Name()] = true
	}

	compared := 0

	for _, entry := range entries {
		name := entry.Name()
		base := strings.TrimSuffix(name, filepath.Ext(name))
		file := "DUA1:" + p.directory + strings.ToUpper(name)

		switch filepath.Ext(name) {
		case ".exe", ".obj", ".map", ".anl":
		default:
			continue
		}

		if p.skip[name] != "" || (p.elsewhere != nil && p.elsewhere.MatchString(name)) {
			continue
		}

		compared++

		t.Run(name, func(t *testing.T) {
			vaxPath := filepath.Join(vax, name)

			switch filepath.Ext(name) {
			case ".exe":
				link68CompareImage(t, base, link68ReadBytes(t, vaxPath), readVolume(t, c, file))
			case ".obj":
				got, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: file}, rms.VariableRecords)
				if err != nil {
					t.Fatal(err)
				}

				want, err := obj.ReadRecords(bytes.NewReader(link68ReadBytes(t, vaxPath)))
				if err != nil {
					t.Fatal(err)
				}

				link68CompareRecords(t, got, want)
			case ".anl":
				of, kind := strings.ToUpper(base)+".OBJ", "OBJECT"
				if !names[base+".obj"] {
					of, kind = strings.ToUpper(base)+".EXE", "IMAGE"
				}

				buf.Reset()

				if err := d.Dispatch("ANALYZE/" + kind + "/OUTPUT=" + strings.ToUpper(name) + " " + of); err != nil {
					t.Fatalf("ANALYZE %s: %v\n%s", of, err, buf)
				}

				fallthrough
			default:
				link68CompareLines(t, name, link214MaskText(link214Text(t, c, file), name, base),
					link214MaskText(link68Read(t, vaxPath), name, base), link214Differences)
			}
		})
	}

	if compared == 0 {
		t.Errorf("no file of %s was compared", vax)
	}
}
