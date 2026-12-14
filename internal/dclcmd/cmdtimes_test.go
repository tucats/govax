package dclcmd

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/anl"
	"github.com/tucats/govax/internal/rms"
)

// TestCommandTimes times the commands that may hold the machine for long
// (docs/planning/PHASE-146 - commands in Go.md, subtask 2). A DCL command
// is Go, run while the engine is stopped, so its host time is the time it
// holds the machine. Each command runs on a large input, five times, and
// the table printed gives the median. It is a measurement, not a check, so
// it runs only with GOVAX_CMDTIMES set:
//
//	GOVAX_CMDTIMES=1 go test ./internal/dclcmd -run TestCommandTimes -v -count=1
func TestCommandTimes(t *testing.T) {
	if os.Getenv("GOVAX_CMDTIMES") == "" {
		t.Skip("a measurement: set GOVAX_CMDTIMES to run it")
	}

	ftn, ftnOrder := fcalcFiles(t)
	pli, pliOrder, _ := pcalcFiles(t)

	files := map[string][]string{}
	for name, lines := range ftn {
		files[name] = lines
	}

	for name, lines := range pli {
		files[name] = lines
	}

	// BIG.TXT is 40,000 lines of 64 characters (about 5,200 blocks), and
	// BIG2.TXT the same with one line in every 500 changed.
	big, big2 := make([]string, 40000), make([]string, 40000)
	for i := range big {
		big[i] = fmt.Sprintf("%08d The quick brown fox jumps over the lazy dog, line %08d.", i, i)
		big2[i] = big[i]

		if i%500 == 250 {
			big2[i] = fmt.Sprintf("%08d A changed line, number %08d, in the revision of the file.", i, i)
		}
	}

	files["BIG.TXT"], files["BIG2.TXT"] = big, big2

	c, out := newFortranContextSized(t, files, 400000)
	s := c.ContainerSession
	c.TypeDCL = func(string) (bool, error) { return false, nil }

	if _, err := s.CreateDirectory("DUA0:[COPY]", rms.CreateDirectoryOptions{}); err != nil {
		t.Fatal(err)
	}

	// The tree: [TREE.D1] to [TREE.D10], 100 files of 20 lines each.
	small := make([][]byte, 20)
	for i := range small {
		small[i] = []byte(fmt.Sprintf("Line %02d of a small file in the tree, for DIRECTORY and the rest.", i))
	}

	for d := 1; d <= 10; d++ {
		if _, err := s.CreateDirectory(fmt.Sprintf("DUA0:[TREE.D%d]", d), rms.CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}

		for f := 1; f <= 100; f++ {
			name := fmt.Sprintf("DUA0:[TREE.D%d]D%02dF%03d.TXT", d, d, f)
			if _, err := s.CreateRecordFile(rms.FileLocation{Name: name}, rms.TextRecords, small); err != nil {
				t.Fatal(name, err)
			}
		}
	}

	// Compile everything once, so the MACRO, LINK, LIBRARY, and ANALYZE
	// inputs exist.
	for _, name := range ftnOrder {
		if err := c.Fortran(FortranOptions{Sources: FortranSources(name), GFloating: true, Optimize: true, MacroGiven: true}); err != nil {
			t.Fatal(name, err)
		}
	}

	for _, name := range pliOrder {
		if err := c.PLI(PLIOptions{Sources: FortranSources(name), GFloat: true, Optimize: true, MacroGiven: true}); err != nil {
			t.Fatal(name, err)
		}
	}

	containers := t.TempDir()
	runs := 0

	type timing struct {
		command string
		median  time.Duration
		output  int
		failed  bool
	}

	var table []timing

	measure := func(command string, setup func(), run func() error) {
		var (
			times  []time.Duration
			failed bool
		)

		for range 5 {
			if setup != nil {
				setup()
			}

			out.Reset()

			start := time.Now()
			err := run()
			times = append(times, time.Since(start))

			if err != nil {
				failed = true
				t.Logf("%s: %v\n%s", command, err, firstLines(out.String(), 5))
			}
		}

		if dir := os.Getenv("GOVAX_CMDTIMES_OUT"); dir != "" {
			_ = os.WriteFile(filepath.Join(dir, strings.ReplaceAll(strings.Fields(command)[0], "/", "_")+"-"+fmt.Sprint(len(table))+".txt"), out.Bytes(), 0o600)
		}

		slices.Sort(times)
		table = append(table, timing{command, times[2], out.Len(), failed})

		// Keep the volume from filling: one version of each file.
		_ = c.Purge("DUA0:[000000...]", 1, false)
		out.Reset()
	}

	for _, name := range ftnOrder {
		measure("FORTRAN/OPTIMIZE "+name, nil, func() error {
			return c.Fortran(FortranOptions{Sources: FortranSources(name), GFloating: true, Optimize: true, MacroGiven: true})
		})
	}

	for _, name := range pliOrder {
		measure("PLI/OPTIMIZE "+name, nil, func() error {
			return c.PLI(PLIOptions{Sources: FortranSources(name), GFloat: true, Optimize: true, MacroGiven: true})
		})
	}

	measure("MACRO FCMATRIX", nil, func() error {
		return c.Macro(MacroOptions{Source: "FCMATRIX.MAR"})
	})

	measure("MACRO PCMATRIX", nil, func() error {
		return c.Macro(MacroOptions{Source: "PCMATRIX.MAR"})
	})

	measure("LINK fcalc (16 objects)", nil, func() error {
		return c.Link(LinkOptions{Objects: ftnOrder, Executable: "FCALC.EXE", Map: true, Full: true})
	})

	measure("LINK pcalc (15 objects)", nil, func() error {
		return c.Link(LinkOptions{Objects: pliOrder, Executable: "PCALC.EXE", Map: true, Full: true})
	})

	measure("LIBRARY/CREATE/OBJECT (31 objects)", nil, func() error {
		return c.Library(LibraryOptions{Library: "ALL.OLB", Create: true, Object: true,
			Inputs: append(slices.Clone(ftnOrder), pliOrder...)})
	})

	measure("LIBRARY/LIST/FULL/NAMES", nil, func() error {
		return c.Library(LibraryOptions{Library: "ALL.OLB", Object: true, List: true, Full: true, Names: true})
	})

	measure("ANALYZE/OBJECT FCMATRIX", nil, func() error {
		return c.AnalyzeObject(AnalyzeOptions{Files: []string{"FCMATRIX.OBJ"}})
	})

	measure("ANALYZE/IMAGE FCALC", nil, func() error {
		return c.AnalyzeImage(AnalyzeOptions{Files: []string{"FCALC.EXE"}})
	})

	measure("ANALYZE/RMS_FILE BIG.TXT", nil, func() error {
		return c.AnalyzeRMSFile(AnalyzeRMSOptions{Files: []string{"BIG.TXT"}, Mode: anl.RMSCheck})
	})

	measure("DIFFERENCES BIG.TXT BIG2.TXT", nil, func() error {
		return c.Differences(DifferencesRequest{Master: "BIG.TXT", Revision: "BIG2.TXT"})
	})

	measure("DIFFERENCES/SLP BIG.TXT BIG2.TXT", nil, func() error {
		return c.Differences(DifferencesRequest{Master: "BIG.TXT", Revision: "BIG2.TXT",
			SLP: DifferencesValue{Given: true}, Output: DifferencesValue{Given: true, Text: "BIG.SLP"}})
	})

	measure("SUMSLP BIG.TXT/UPDATE=BIG.SLP", nil, func() error {
		return c.EditSum(EditSumRequest{Input: "BIG.TXT", Update: true, UpdateList: []string{"BIG.SLP"},
			Output: DifferencesValue{Given: true, Text: "BIG3.TXT"}})
	})

	measure("CONVERT BIG.TXT", nil, func() error {
		return c.Convert(ConvertRequest{Inputs: []string{"BIG.TXT"}, Output: "BIGC.TXT"})
	})

	if err := createLines(s, "IDX.FDL", []string{
		"FILE", "  ORGANIZATION indexed", "RECORD", "  FORMAT variable", "  SIZE 80",
		"KEY 0", "  SEG0_LENGTH 8", "  SEG0_POSITION 0", "  TYPE string",
	}); err != nil {
		t.Fatal(err)
	}

	measure("CONVERT/FDL BIG.TXT (indexed)", nil, func() error {
		return c.Convert(ConvertRequest{Inputs: []string{"BIG.TXT"}, Output: "BIG.IDX", FDL: "IDX.FDL"})
	})

	measure("COPY BIG.TXT", nil, func() error {
		return c.Copy("BIG.TXT", false, "BIGCOPY.TXT", false, rms.CopyOptions{})
	})

	clearCopy := func() { _ = c.Delete([]string{"[COPY]*.*;*"}, false) }

	measure("COPY [TREE...]*.TXT;* (1,000 files)", clearCopy, func() error {
		return c.Copy("[TREE...]*.TXT;*", false, "[COPY]", false, rms.CopyOptions{})
	})

	measure("APPEND BIG2.TXT BIGAPP.TXT", func() {
		_, _ = s.Copy("BIG.TXT", false, "BIGAPP.TXT", false, rms.CopyOptions{})
	}, func() error {
		return c.Append(AppendOptions{Inputs: []string{"BIG2.TXT"}, Output: "BIGAPP.TXT"})
	})

	measure("TYPE BIG.TXT", nil, func() error { return c.Type("BIG.TXT", false, false) })

	measure("SEARCH BIG.TXT", nil, func() error {
		return c.Search(SearchOptions{Files: []string{"BIG.TXT"}, Strings: []string{"line 0003"}})
	})

	measure("SEARCH [TREE...]*.TXT;* (1,000 files)", nil, func() error {
		return c.Search(SearchOptions{Files: []string{"[TREE...]*.TXT;*"}, Strings: []string{"Line 07"}})
	})

	measure("DUMP BIG.TXT", nil, func() error { return c.Dump("BIG.TXT", DumpOptions{Span: DumpRange{Start: 1}}) })

	measure("DIRECTORY [TREE...] (1,000 files)", nil, func() error {
		return c.Directory("[TREE...]*.*;*", rms.DirectoryOptions{})
	})

	measure("DIRECTORY/FULL [TREE...]", nil, func() error {
		return c.Directory("[TREE...]*.*;*", rms.DirectoryOptions{Full: true})
	})

	measure("BACKUP [TREE...] (1,000 files) to a save set", nil, func() error {
		return c.Backup(BackupCommand{Input: BackupSpecifier{Text: "[TREE...]*.*;*"},
			Inputs: []string{"[TREE...]*.*;*"}, Output: &BackupSpecifier{Text: "TREE.BCK", SaveSet: true}})
	})

	measure("BACKUP TREE.BCK/SAVE to [REST...]", func() {
		if err := c.Delete([]string{"[REST...]*.TXT;*"}, false); err != nil {
			t.Logf("delete [REST...]: %v", err)
		}
	}, func() error {
		return c.Backup(BackupCommand{Input: BackupSpecifier{Text: "TREE.BCK", SaveSet: true},
			Inputs: []string{"TREE.BCK"}, Output: &BackupSpecifier{Text: "[REST...]"}})
	})

	measure("RENAME [COPY]*.*;* (1,000 files)", func() {
		clearCopy()
		_, _ = s.Copy("[TREE...]*.TXT;*", false, "[COPY]", false, rms.CopyOptions{})
	}, func() error {
		runs++
		return c.Rename([]string{"[COPY]*.*;*"}, fmt.Sprintf("[COPY]*.T%02d;*", runs), false, false)
	})

	measure("PURGE [COPY] (1,000 of 2,000 files)", func() {
		clearCopy()
		_, _ = s.Copy("[TREE...]*.TXT;*", false, "[COPY]", false, rms.CopyOptions{})
		_, _ = s.Copy("[COPY]*.TXT;1", false, "[COPY]*.TXT;2", false, rms.CopyOptions{})

		var listing strings.Builder

		saved := c.Out
		c.Out = &listing
		_ = c.Directory("[COPY]*.*;*", rms.DirectoryOptions{})
		c.Out = saved

		if !strings.Contains(listing.String(), "Total of 2000 files") {
			t.Logf("PURGE's setup: %s", lastLines(listing.String(), 2))
		}
	}, func() error {
		return c.Purge("[COPY]", 1, false)
	})

	measure("DELETE [COPY]*.*;* (1,000 files)", func() {
		clearCopy()
		_, _ = s.Copy("[TREE...]*.TXT;*", false, "[COPY]", false, rms.CopyOptions{})
	}, func() error {
		return c.Delete([]string{"[COPY]*.*;*"}, false)
	})

	measure("INITIALIZE/CONTAINER (200,000 blocks)", nil, func() error {
		return c.InitializeContainer(filepath.Join(containers, "big.dsk"), 200000, "BIG", 0, "")
	})

	measure("MOUNT a 200,000-block volume (the table's mount)", nil, func() error {
		_ = s.Mounts.Dismount("DUA1")
		return s.Mounts.Mount("DUA1", filepath.Join(containers, "big.dsk"), true)
	})

	var report strings.Builder

	fmt.Fprintf(&report, "\n| Command | Median | Output |\n|---|---:|---:|\n")

	for _, row := range table {
		mark := ""
		if row.median > 5*time.Millisecond {
			mark = " **"
		}

		if row.failed {
			mark += " (failed)"
		}

		fmt.Fprintf(&report, "| %s | %.1f ms%s | %d |\n", row.command, float64(row.median.Microseconds())/1000, mark, row.output)
	}

	t.Log(report.String())
}

// firstLines is text's first n lines.
func firstLines(text string, n int) string {
	lines := strings.SplitN(text, "\n", n+1)

	return strings.Join(lines[:min(n, len(lines))], "\n")
}

// lastLines is text's last n lines.
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")

	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// createLines writes a text file on the context's volume.
func createLines(s *rms.Session, name string, lines []string) error {
	records := make([][]byte, len(lines))
	for i, line := range lines {
		records[i] = []byte(line)
	}

	_, err := s.CreateRecordFile(rms.FileLocation{Name: name}, rms.TextRecords, records)

	return err
}
