package jsonrtl_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/jsonrtl"
)

// The tests here are of the library's directory on the system volume,
// SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON] (docs/planning/PHASE-213 - JSON
// library.md, subtask 8): the library's sources and the procedure that
// builds it from them, and the sample program in three languages.

// examples is the directory.
const examples = "SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]"

// report is what each sample program prints of SAMPLE.JSON. It was
// worked by hand from the file, not copied from a run: the three
// programs are held to it, and so to one another.
var report = []string{
	"Site: Computer Center, updated 1985-06-01",
	"3 systems",
	"",
	"VAX-11/780    1977  1.0 MIPS  in the cluster  disks: RP06 RM03",
	"VAX 8600      1984  4.2 MIPS  in the cluster  disks: RA81 RA81 RA60",
	"MicroVAX II   1985  0.9 MIPS  standalone      disks: RD53",
	"              note: office system",
	"",
	"Total: 6.1 MIPS",
	"",
	"The members of the first system:",
	"  name     string",
	"  year     integer",
	"  mips     real",
	"  cluster  boolean",
	"  disks    array",
	"",
	"A text in the program: [10, 20, 12] adds up to 42",
	"",
	// The message comes from the message section of JSONRTL.EXE, which
	// the Message utility compiled from JSONMSG.MSG.
	"A status and its message:",
	"%JSON-E-WRONGTYPE, JSON item is not of the requested type",
}

// exists says whether a file that matches spec is there.
func exists(s *consoletest.System, spec string) bool {
	return s.Run(`WRITE SYS$OUTPUT F$SEARCH("`+spec+`") .NES. ""`) == "1\n"
}

// TestExampleFiles checks that the directory holds every file that
// README.TXT names, and that README.TXT names every file it holds.
func TestExampleFiles(t *testing.T) {
	t.Parallel()

	s := newSystem(t)

	readme, err := fs.ReadFile(jsonrtl.Files, jsonrtl.ExampleDir+"/readme.txt")
	if err != nil {
		t.Fatal(err)
	}

	names := jsonrtl.ExampleFiles()
	if len(names) != 15 {
		t.Errorf("%d files, expected 15: %v", len(names), names)
	}

	for _, name := range names {
		volume := jsonrtl.VolumeName(name)

		if !exists(s, examples+volume) {
			t.Errorf("%s%s is not on the system volume", examples, volume)
		}

		if volume != "README.TXT" && !strings.Contains(string(readme), "  "+volume+" ") {
			t.Errorf("README.TXT's lists leave out %s", volume)
		}
	}
}

// TestBuildProcedure runs BUILDJSONRTL.COM on govax: it builds
// JSONRTL.EXE from the sources in the directory, with govax's own
// LIBRARY, MACRO, and LINK, and leaves no objects behind; the image it
// builds holds what the committed one holds, section for section; and
// with INSTALL it makes a new version in SYS$SHARE, which a program then
// runs with.
func TestBuildProcedure(t *testing.T) {
	t.Parallel()

	s := newSystem(t)

	if out := s.Run("@" + examples + "BUILDJSONRTL INSTALL"); out != "JSONRTL.EXE built\n" {
		t.Fatalf("BUILDJSONRTL printed:\n%s", out)
	}

	for spec, want := range map[string]bool{
		examples + "JSONRTL.EXE":    true,
		examples + "JSONMSG.EXE":    true,
		"SYS$SHARE:JSONRTL.EXE;2":   true,
		"SYS$MESSAGE:JSONMSG.EXE;2": true,
		examples + "*.OBJ":          false,
		examples + "*.MLB":          false,
		"SYS$SYSDEVICE:[TEST]*.*;*": false, // the procedure built in its own directory
	} {
		if exists(s, spec) != want {
			t.Errorf("F$SEARCH of %s: found %v", spec, !want)
		}
	}

	if got := s.Run("SHOW DEFAULT"); !strings.Contains(got, "[TEST]") {
		t.Errorf("the default directory afterwards: %s", got)
	}

	// The image the procedure built, against the committed one: the same
	// sections, mapped at the same places, holding the same bytes. Their
	// headers differ: the link's time and the tools' names, which the
	// committed image has fixed (internal/jsonrtl/build).
	host := filepath.Join(t.TempDir(), jsonrtl.ImageFile)
	s.Quietly(`COPY/BINARY ` + examples + `JSONRTL.EXE "` + host + `"/HOST`)

	built, err := os.ReadFile(host)
	if err != nil {
		t.Fatal(err)
	}

	committed, err := fs.ReadFile(jsonrtl.Files, jsonrtl.ImageFile)
	if err != nil {
		t.Fatal(err)
	}

	consoletest.SameSections(t, "JSONRTL.EXE", built, committed)

	// The message file that the procedure built, against the committed
	// one, in the same way.
	host = filepath.Join(t.TempDir(), jsonrtl.MessageFile)
	s.Quietly(`COPY/BINARY ` + examples + `JSONMSG.EXE "` + host + `"/HOST`)

	if built, err = os.ReadFile(host); err != nil {
		t.Fatal(err)
	}

	consoletest.SameSections(t, "JSONMSG.EXE", built, jsonrtl.MessageImage())

	// A program runs with the new SYS$SHARE:JSONRTL.EXE.
	got := s.Run("@" + examples + "JSONDEMO MACRO")
	if want := "\nJSONDEMO in MACRO-32:\n\n" + strings.Join(report, "\n") + "\n"; got != want {
		t.Errorf("JSONDEMO MACRO with the built library:\n%s", got)
	}
}

// TestSamples builds each sample program by hand, as README.TXT says to,
// and runs it: each must compile and link with nothing said and print
// the report.
func TestSamples(t *testing.T) {
	t.Parallel()

	for _, sample := range []struct{ command, file string }{
		{"MACRO", "JSONDEMO.MAR"},
		{"FORTRAN", "JSONDEMO.F90"},
		{"PLI", "JSONDEMO.PLI"},
	} {
		t.Run(sample.command, func(t *testing.T) {
			t.Parallel()

			s := newSystem(t)
			s.Quietly("COPY " + examples + sample.file + ",SAMPLE.JSON []")

			for _, command := range []string{sample.command + " JSONDEMO", "LINK JSONDEMO"} {
				if out := s.Run(command); out != "" {
					t.Fatalf("%s printed:\n%s", command, out)
				}
			}

			got := strings.Split(strings.TrimSuffix(s.Run("RUN JSONDEMO"), "\n"), "\n")
			compareLines(t, got, report)

			// A file that is not JSON: where it went wrong, and the
			// status the program ends with.
			s.WriteText("[TEST]SAMPLE.JSON", `{"site": "Computer Center",`, ` "systems": [1, 2,, 3]}`)

			got = strings.Split(strings.TrimSuffix(s.Run("RUN JSONDEMO"), "\n"), "\n")
			if got[0] != "SAMPLE.JSON is not JSON at line 2, column 19" {
				t.Errorf("a file that is not JSON:\n%s", strings.Join(got, "\n"))
			}

			if status := s.Run("WRITE SYS$OUTPUT $STATUS"); !strings.Contains(status, "FF9800A") {
				t.Errorf("$STATUS after a file that is not JSON: %s", status)
			}
		})
	}
}

// TestSampleProcedure runs JSONDEMO.COM: the three programs, one after
// another, each printing the report, with nothing left in the default
// directory but what was there: the procedure deletes the versions that
// it made, and a JSONDEMO.OBJ and JSONDEMO.EXE of the user's own stay.
func TestSampleProcedure(t *testing.T) {
	t.Parallel()

	s := newSystem(t)
	s.WriteText("[TEST]JSONDEMO.OBJ", "mine")
	s.WriteText("[TEST]JSONDEMO.EXE", "mine")

	var want []string

	for _, language := range []string{"MACRO-32", "Fortran 90", "PL/I"} {
		want = append(want, "", "JSONDEMO in "+language+":", "")
		want = append(want, report...)
	}

	got := strings.Split(strings.TrimSuffix(s.Run("@"+examples+"JSONDEMO"), "\n"), "\n")
	compareLines(t, got, want)

	if got := s.Run("DIRECTORY/NOHEADING/NOTRAILING [TEST]*.*;*"); strings.Count(got, "\n") != 2 ||
		!strings.Contains(got, "JSONDEMO.EXE;1") || !strings.Contains(got, "JSONDEMO.OBJ;1") {
		t.Errorf("the default directory after JSONDEMO.COM:\n%s", got)
	}

	for _, file := range []string{"JSONDEMO.OBJ", "JSONDEMO.EXE"} {
		if got := s.Run("TYPE " + file); got != "mine\n" {
			t.Errorf("TYPE %s after JSONDEMO.COM:\n%s", file, got)
		}
	}
}
