package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// EDT's files (docs/planning/PHASE-166 - EDT plan and core.md, subtask 4):
// the input read at the start, and the files EXIT makes, through DCL and
// RMS, as VMS 7.1's EDT read and made them (testdata/edt166's E01 to E03,
// X01 to X04, Q01 to Q04, N01, F02, F03, B07, B12).

// edtFilesProcedure is the procedure TestEDTFiles runs; HOST stands for a
// host directory.
var edtFilesProcedure = []string{
	"$ SET DEFAULT DUA1:[EXP]",
	"$ SET NOON",
	"$ CONVERT/FDL=F.FDL T20.TXT FIXED.DAT",
	"$ EDIT/EDT LETTER.TXT",
	"EXIT",
	"$ EDIT/EDT LETTER.TXT;1",
	"EXIT [NOSUCHDIR]OTHER.TXT",
	"EXIT OTHER",
	"$ EDIT/EDT LETTER.TXT;1",
	"EXIT .DOC",
	"$ EDIT/EDT NEW.TXT",
	"EXIT",
	"$ EDIT/EDT/NOCREATE MISSING.TXT",
	"$ SHOW SYMBOL $STATUS",
	"$ EDIT/EDT [NOSUCHDIR]X.TXT",
	"$ SHOW SYMBOL $STATUS",
	"$ EDIT/EDT *.TXT",
	"$ SHOW SYMBOL $STATUS",
	"$ EDIT/EDT/NOOUTPUT LETTER.TXT;1",
	"EXIT",
	"SET NOSUMMARY",
	"EXIT RO.TXT",
	"$ EDIT/EDT/OUTPUT=OUT.TXT LETTER.TXT;1",
	"EXIT",
	"$ EDIT/EDT LETTER.TXT;1",
	"EXIT SEQ.TXT /SEQUENCE:100:10",
	`$ WRITE SYS$OUTPUT F$FILE("SEQ.TXT","RFM")," ",F$FILE("SEQ.TXT","FSZ")," ",F$FILE("SEQ.TXT","MRS")`,
	"$ TYPE SEQ.TXT",
	"$ EDIT/EDT SEQ.TXT",
	"EXIT SEQ2.TXT /SEQUENCE",
	"$ EDIT/EDT SEQ2.TXT",
	"EXIT PLAIN.TXT",
	`$ WRITE SYS$OUTPUT F$FILE("PLAIN.TXT","RFM")," ",F$FILE("PLAIN.TXT","MRS")," ",F$FILE("PLAIN.TXT","LRL")`,
	"$ EDIT/EDT FIXED.DAT",
	"EXIT",
	`$ WRITE SYS$OUTPUT F$FILE("FIXED.DAT;2","RFM")," ",F$FILE("FIXED.DAT;2","MRS")`,
	"$ EDIT/EDT FIXED.DAT",
	"INSERT;short",
	"EXIT",
	"TYPE WHOLE",
	"QUIT",
	`$ EDIT/EDT "HOST/h.txt"`,
	"EXIT",
	`$ EDIT/EDT "HOST/h.txt"`,
	"EXIT HOUT",
	`$ EDIT/EDT "HOST/nodir/h.txt"`,
	"$ DIRECTORY",
}

// edtFilesOutput is what the procedure shows.
const edtFilesOutput = `    1       Dear Pat,
DUA1:[EXP]LETTER.TXT;2 3 lines
    1       Dear Pat,
Output file could not be created
File name:[NOSUCHDIR]OTHER.TXT
%RMS-E-DNF, directory not found
-SYSTEM-W-NOSUCHFILE, no such file
DUA1:[EXP]OTHER.TXT;1 3 lines
    1       Dear Pat,
DUA1:[EXP]LETTER.DOC;1 3 lines
Input file does not exist
[EOB]
DUA1:[EXP]NEW.TXT;1 No lines
Input file does not exist
%EDT-W-INPFILNEX, Input file does not exist
  $STATUS == "%X00858148"
%EDT-F-OPENIN, error opening DUA1:[NOSUCHDIR]X.TXT; as input
-RMS-E-DNF, directory not found
-SYSTEM-W-NOSUCHFILE, no such file
  $STATUS == "%X1085109C"
%EDT-F-OPENIN, error opening DUA1:[EXP]*.TXT; as input
-RMS-F-WLD, invalid wildcard operation
  $STATUS == "%X1085109C"
    1       Dear Pat,
File specification required
    1       Dear Pat,
DUA1:[EXP]OUT.TXT;1 3 lines
    1       Dear Pat,
DUA1:[EXP]SEQ.TXT;1 3 lines
VFC 2 255
Dear Pat,
The meeting
Regards
  100       Dear Pat,
DUA1:[EXP]SEQ2.TXT;1 3 lines
  100       Dear Pat,
DUA1:[EXP]PLAIN.TXT;1 3 lines
VAR 255 11
Input file does not have standard text file format
    1       exactly twenty chars
DUA1:[EXP]FIXED.DAT;2 2 lines
FIX 20
Input file does not have standard text file format
    1       exactly twenty chars
    1       exactly twenty chars
Error writing to output file
File name:DUA1:[EXP]FIXED.TMP;1
%RMS-F-RSZ, invalid record size
No output file written
    0.1     short
    1       exactly twenty chars
    2       twenty chars again..
[EOB]
    1       host one
HOST/h.txt 2 lines
    1       host one
HOST/HOUT.txt 2 lines
%EDT-F-OPENIN, error opening "HOST/nodir/h.txt" as input
-RMS-E-DNF, directory not found
-SYSTEM-W-NOSUCHFILE, no such file

Directory DUA1:[EXP]

E.COM;1             F.FDL;1             FIXED.DAT;2         FIXED.DAT;1        
LETTER.DOC;1        LETTER.TXT;2        LETTER.TXT;1        NEW.TXT;1          
OTHER.TXT;1         OUT.TXT;1           PLAIN.TXT;1         RO.TXT;1           
SEQ.TXT;1           SEQ2.TXT;1          T20.TXT;1           

Total of 15 files.
`

// TestEDTFiles runs edtFilesProcedure: EXIT's new versions and names, its
// summary, its failures (EDT staying), the start's messages and $STATUS,
// sequence numbers written and read, a fixed-length file kept and a line
// it can't take (EDT staying, no .TMP file left), and host files.
func TestEDTFiles(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	host := t.TempDir()
	if err := os.WriteFile(filepath.Join(host, "h.txt"), []byte("host one\nhost two\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{Homes: true})
	s.Dispatch("CREATE/DIRECTORY DUA1:[EXP]")
	s.WriteFile("DUA1:[EXP]LETTER.TXT", "Dear Pat,", "The meeting", "Regards")
	s.WriteFile("DUA1:[EXP]F.FDL", "FILE", "ORGANIZATION sequential", "RECORD", "FORMAT fixed", "SIZE 20",
		"CARRIAGE_CONTROL carriage_return")
	s.WriteFile("DUA1:[EXP]T20.TXT", "exactly twenty chars", "twenty chars again..")

	proc := make([]string, len(edtFilesProcedure))
	for i, l := range edtFilesProcedure {
		proc[i] = strings.ReplaceAll(l, "HOST", host)
	}

	s.WriteFile("DUA1:[EXP]E.COM", proc...)

	got := s.Dispatch("@DUA1:[EXP]E.COM")
	if want := strings.ReplaceAll(edtFilesOutput, "HOST", host); got != want {
		t.Errorf("output:\n%s\nwant:\n%s", got, want)
	}
}
