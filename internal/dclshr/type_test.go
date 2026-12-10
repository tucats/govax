package dclshr_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
)

// carriageControlFiles makes, in [TEST] on s, a file of each kind of
// carriage control TYPE shows differently, by CONVERT/FDL from text:
// FTN.DAT (FORTRAN: blank, 0, +, $, 1, an empty record, NUL, and a "$"
// left open at the end), NOCC.DAT (none: one line), PRN.DAT (print-file,
// VFC with two bytes of control, among them line feeds before and after,
// a form feed, and a line left open), VFC.SRC (VFC with carriage return
// attributes: its control isn't shown), and IDX.DAT (indexed: by its
// key).
func carriageControlFiles(t *testing.T, s *consoletest.System) {
	t.Helper()

	s.WriteText("[TEST]FTN.SRC", " first", "0second after a blank", "+over", "$prompt ", "+answer",
		"1page", "", "\x00nul", "$left open")
	s.WriteText("[TEST]FTN.FDL", "RECORD", "  CARRIAGE_CONTROL FORTRAN", "  FORMAT VARIABLE")
	s.WriteText("[TEST]NOCC.SRC", "ONE", "TWO", "", "THREE")
	s.WriteText("[TEST]NOCC.FDL", "RECORD", "  CARRIAGE_CONTROL NONE", "  FORMAT VARIABLE")
	s.WriteText("[TEST]PRN.FDL", "RECORD", "  CARRIAGE_CONTROL PRINT", "  FORMAT VFC", "  CONTROL_FIELD_SIZE 2")
	s.WriteText("[TEST]IDX.SRC", "CCC three", "AAA one", "BBB two")
	s.WriteText("[TEST]IDX.FDL", "FILE", "  ORGANIZATION INDEXED", "RECORD", "  CARRIAGE_CONTROL CARRIAGE_RETURN",
		"  FORMAT VARIABLE", "KEY 0", "  SEG0_LENGTH 3", "  SEG0_POSITION 0", "  TYPE STRING")

	// Each record's first two bytes are its fixed control: a prefix, then
	// a postfix (^X8D a carriage return, ^X8C a form feed).
	if _, err := s.Console.ContainerSession.CreateVFCFile(rms.FileLocation{Name: "DUA0:[TEST]VFC.SRC"}, 2, [][]byte{
		[]byte("\x01\x8Dline one"), []byte("\x02\x8Dafter a blank"), []byte("\x8C\x8Dnew page"),
		[]byte("\x01\x00open"), []byte("\x00\x8D more"), []byte("\x00\x02two after"),
	}); err != nil {
		t.Fatal(err)
	}

	s.Quietly("CONVERT/FDL=FTN.FDL FTN.SRC FTN.DAT", "CONVERT/FDL=NOCC.FDL NOCC.SRC NOCC.DAT",
		"CONVERT/FDL=PRN.FDL VFC.SRC PRN.DAT", "CONVERT/FDL=IDX.FDL IDX.SRC IDX.DAT")
}

// typeSystems are a system whose TYPE is TYPE.EXE and one whose TYPE is
// the Go handler, each with its default directory [TEST] and the files
// make makes there.
func typeSystems(t *testing.T, make func(*testing.T, *consoletest.System)) (image, handler *consoletest.System) {
	t.Helper()

	image = typeSystem(t)
	make(t, image)

	handler = handlerSystem(t)
	make(t, handler)

	return image, handler
}

// TestTypeCarriageControl: TYPE.EXE shows each kind of carriage control
// as the Go handler does, a file at a time and under a wildcard's
// headings; a few spelled out.
func TestTypeCarriageControl(t *testing.T) {
	t.Parallel()

	image, handler := typeSystems(t, carriageControlFiles)

	spelled := map[string]string{
		"TYPE FTN.DAT":  "first\n\nsecond after a blank\nover\nprompt answer\n\fpage\n\nnul\nleft open\n",
		"TYPE NOCC.DAT": "ONETWOTHREE\n",
		"TYPE PRN.DAT":  "line one\n\nafter a blank\n\fnew page\nopen more\ntwo after\n\n\n",
		"TYPE IDX.DAT":  "AAA one\nBBB two\nCCC three\n",
	}

	for _, command := range []string{
		"TYPE FTN.DAT", "TYPE NOCC.DAT", "TYPE PRN.DAT", "TYPE VFC.SRC", "TYPE IDX.DAT", "TYPE *.DAT",
		"TYPE NOCC.DAT,FTN.DAT",
	} {
		got, want := image.Run(command), handler.Run(command)
		if got != want {
			t.Errorf("%s:\nTYPE.EXE   %q\nGo's TYPE  %q", command, got, want)
		}

		if s, ok := spelled[command]; ok && got != s {
			t.Errorf("%s:\n got %q\nwant %q", command, got, s)
		}
	}
}

// TestTypeDefaultType: a name with no type is a .LIS file, in TYPE.EXE and
// in the Go handler; TYPE$DEFAULT_FILESPEC gives TYPE.EXE another
// default. A name with a type, or a "." for none, is as given.
func TestTypeDefaultType(t *testing.T) {
	t.Parallel()

	image, handler := typeSystems(t, func(_ *testing.T, s *consoletest.System) {
		s.WriteText("[TEST]A.LIS", "a listing")
		s.WriteText("[TEST]A.TXT", "a text")
		s.WriteText("[TEST]A.", "no type")
	})

	for _, tc := range []struct{ command, want string }{
		{"TYPE A", "a listing\n"},
		{"TYPE A.TXT", "a text\n"},
		{"TYPE A.", "no type\n"},
		{"TYPE A;1", "a listing\n"},
	} {
		for name, s := range map[string]*consoletest.System{"TYPE.EXE": image, "Go's TYPE": handler} {
			if got := s.Run(tc.command); got != tc.want {
				t.Errorf("%s, %s: %q, want %q", name, tc.command, got, tc.want)
			}
		}
	}

	image.Quietly("DEFINE TYPE$DEFAULT_FILESPEC .TXT")

	if got := image.Run("TYPE A"); got != "a text\n" {
		t.Errorf("TYPE.EXE with TYPE$DEFAULT_FILESPEC .TXT: %q", got)
	}
}

// TestTypePage: TYPE.EXE/PAGE shows a screenful, the terminal's page
// less one line, then "Press RETURN to continue": RETURN alone shows the
// next screen, and anything else, or Ctrl/Z, stops the file there, as the
// Go handler does. The Go handler ends the prompt's line itself when no
// terminal has echoed the reply; TYPE.EXE leaves that to the terminal,
// whose echo of RETURN ends it.
func TestTypePage(t *testing.T) {
	t.Parallel()

	lines := make([]string, 30)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}

	image, handler := typeSystems(t, func(_ *testing.T, s *consoletest.System) {
		s.WriteText("[TEST]LONG.TXT", lines...)
	})

	screen := strings.Join(lines[:23], "\n") + "\nPress RETURN to continue"
	rest := strings.Join(lines[23:], "\n") + "\n"

	for _, tc := range []struct{ typed, image, handler string }{
		{"\n", screen + rest, screen + "\n" + rest},
		{"q\n", screen, screen + "\n"},
		{"", screen, screen + "\n"},
	} {
		image.Console.In = strings.NewReader(tc.typed)
		handler.Console.In = strings.NewReader(tc.typed)

		if got := image.Run("TYPE/PAGE LONG.TXT"); got != tc.image {
			t.Errorf("TYPE.EXE, typing %q:\n got %q\nwant %q", tc.typed, got, tc.image)
		}

		if got := handler.Run("TYPE/PAGE LONG.TXT"); got != tc.handler {
			t.Errorf("Go's TYPE, typing %q:\n got %q\nwant %q", tc.typed, got, tc.handler)
		}
	}
}

// TestTypeOpenFile: TYPE of a logical name DCL's OPEN defined types the
// file from where READ has got to, through DCL's own stream, as the Go
// handler does: a VFC file OPEN/WRITE made, its records without their
// fixed control; and an indexed file is OPENIN with RMS$_ORG, named as
// the logical name ("F:.;"), as VMS 7.1 named it.
func TestTypeOpenFile(t *testing.T) {
	t.Parallel()

	image, handler := typeSystems(t, func(t *testing.T, s *consoletest.System) {
		s.Quietly("OPEN/WRITE F V.DAT", `WRITE F "first"`, `WRITE F "second"`, `WRITE F "third"`, "CLOSE F")
		s.WriteText("[TEST]KEYS.FDL", "FILE", "  ORGANIZATION INDEXED", "RECORD", "  FORMAT VARIABLE",
			"KEY 0", "  SEG0_LENGTH 3", "  SEG0_POSITION 0", "  TYPE STRING")
		s.WriteText("[TEST]KEYS.TXT", "AAA one", "BBB two")
		s.Quietly("CONVERT/FDL=KEYS.FDL KEYS.TXT KEYS.IDX")
	})

	spelled := map[string]string{
		"TYPE IN": "second\nthird\n",
		"TYPE K":  "%TYPE-W-OPENIN, error opening K:.; as input\n-RMS-F-ORG, invalid file organization value\n",
	}

	for _, s := range []*consoletest.System{image, handler} {
		s.Quietly("OPEN IN V.DAT", "READ IN R", "OPEN K KEYS.IDX")
	}

	for _, command := range []string{"TYPE IN", "TYPE K"} {
		got, want := image.Run(command), handler.Run(command)
		if got != want {
			t.Errorf("%s:\nTYPE.EXE:\n%q\nGo's TYPE:\n%q", command, got, want)
		}

		if s, ok := spelled[command]; ok && got != s {
			t.Errorf("%s:\n got %q\nwant %q", command, got, s)
		}
	}
}

// TestTypeOutput: /OUTPUT=file sends the text to the file, in TYPE.EXE
// and in the Go handler alike, its name's missing parts TYPE.LIS's;
// /NOOUTPUT shows nothing; and a file that can't be made, in a directory
// or on a device that isn't there, is TYPE-F-OPENOUT over RMS's
// condition, with nothing typed, as VMS 7.1's TYPE said it
// (testdata/msg157, O20).
func TestTypeOutput(t *testing.T) {
	t.Parallel()

	image, handler := typeSystems(t, func(_ *testing.T, s *consoletest.System) {
		s.WriteText("[TEST]A.TXT", "alpha one", "alpha two")
		s.WriteText("[TEST]B.TXT", "beta")
	})

	for name, s := range map[string]*consoletest.System{"TYPE.EXE": image, "Go's TYPE": handler} {
		for _, tc := range []struct{ command, want string }{
			{"TYPE/OUTPUT=OUT.TXT A.TXT", ""},
			{"TYPE OUT.TXT", "alpha one\nalpha two\n"},
			{"TYPE/OUTPUT=[] A.TXT,B.TXT", ""},
			{"TYPE TYPE.LIS", "alpha one\nalpha two\n \nSYS$SYSDEVICE:[TEST]B.TXT;1\n \nbeta\n"},
			{"TYPE/OUTPUT A.TXT", "alpha one\nalpha two\n"},
			{"TYPE/NOOUTPUT A.TXT", ""},
			{"TYPE/OUTPUT=[.NOSUCHDIR]Y.TXT A.TXT", "%TYPE-F-OPENOUT, error opening SYS$SYSDEVICE:[TEST.NOSUCHDIR]Y.TXT; as output\n" +
				"-RMS-E-DNF, directory not found\n-SYSTEM-W-NOSUCHFILE, no such file\n"},
			{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X109510A4\"\n"},
			{"TYPE/OUTPUT=NOSUCHDEV:Y.TXT A.TXT", "%TYPE-F-OPENOUT, error opening NOSUCHDEV:[TEST]Y.TXT; as output\n" +
				"-RMS-F-DEV, error in device name or inappropriate device type for operation\n"},
		} {
			if got := s.Run(tc.command); got != tc.want {
				t.Errorf("%s, %s:\n got %q\nwant %q", name, tc.command, got, tc.want)
			}
		}
	}
}

// TestTypeNullDevice: TYPE of the null device, a device that holds no
// files, types nothing and succeeds, in TYPE.EXE and in the Go handler,
// as VMS 7.1's TYPE NL: did ($STATUS %X10000001); a wildcard name there
// is OPENIN over RMS$_WLD, as VMS 7.1's TYPE NLA0:*.* was. DIRECTORY of
// it is OPENIN over SS$_NOTFILEDEV, as VMS 7.1 gave it. F$PARSE gives
// the name, and F$SEARCH finds nothing.
func TestTypeNullDevice(t *testing.T) {
	t.Parallel()

	image, handler := typeSystems(t, func(*testing.T, *consoletest.System) {})

	for _, tc := range []struct{ command, want string }{
		{"TYPE NL:", ""},
		{"TYPE NLA0:", ""},
		{"WRITE SYS$OUTPUT $STATUS", "%X10000001\n"},
		{"TYPE NLA0:*.*", "%TYPE-W-OPENIN, error opening NLA0:[TEST]*.*; as input\n" +
			"-RMS-F-WLD, invalid wildcard operation\n"},
		{"DIRECTORY NLA0:", "%DIRECT-E-OPENIN, error opening NLA0:[TEST]*.*;* as input\n" +
			"-SYSTEM-F-NOTFILEDEV, device is not file structured\n"},
		{"WRITE SYS$OUTPUT $STATUS", "%X100001CC\n"},
		// VMS 7.1's lexical functions: the name parses, and no file is
		// found.
		{`WRITE SYS$OUTPUT F$PARSE("NL:")`, "NL:[TEST].;\n"},
		{`WRITE SYS$OUTPUT F$SEARCH("NL:")`, "\n"},
	} {
		for name, s := range map[string]*consoletest.System{"TYPE.EXE": image, "Go's TYPE": handler} {
			if got := s.Run(tc.command); got != tc.want {
				t.Errorf("%s, %s: %q, want %q", name, tc.command, got, tc.want)
			}
		}
	}
}
