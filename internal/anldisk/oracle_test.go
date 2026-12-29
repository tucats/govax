package anldisk_test

import (
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/ods2/vmstime"
)

// probeLog is VMS 7.1's log of the Phase 163 probe (testdata/ana163).
const probeLog = "../../testdata/ana163/vax/ana163.raw"

// judgedVolume writes probe volume i as VMS judged it to a file of the
// test's own and returns the file's path.
//
// The probe's log names blocks: where the holes were that MANY.DAT's
// extents took, and the bytes of its retrieval pointers. Those follow
// from where govax's file system put each file and directory block on
// the day the volumes were made, and a volume that
// damage.BuildProbeVolume makes today needn't be laid out the same: the
// file system has come closer to VMS's since. So the five volumes of
// the run are kept, compressed, in testdata/ana163/volumes, and the
// tests that hold govax to the log read those.
func judgedVolume(t *testing.T, i int) string {
	t.Helper()

	packed, err := os.Open(fmt.Sprintf("../../testdata/ana163/volumes/ana163-%d.dsk.gz", i))
	if err != nil {
		t.Fatal(err)
	}

	defer packed.Close()

	unpacked, err := gzip.NewReader(packed)
	if err != nil {
		t.Fatal(err)
	}

	data, err := io.ReadAll(unpacked)
	if err != nil {
		t.Fatal(err)
	}

	if len(data) != damage.SampleBlocks*512 {
		t.Fatalf("probe volume %d is %d bytes, want %d blocks", i, len(data), damage.SampleBlocks)
	}

	path := filepath.Join(t.TempDir(), "probe.dsk")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// vmsScan is what VMS's ANALYZE/DISK_STRUCTURE DUA1: wrote in the probe's
// case named caseID, the first scan after the case starts: its messages,
// after the start line and the blank line, up to DCL's next prompt. The
// log's carriage returns and padding NULs are dropped.
func vmsScan(t *testing.T, log, caseID string) string {
	t.Helper()

	return vmsRun(t, log, caseID, "ANALYZE/DISK_STRUCTURE DUA1:\\r'")
}

// vmsRun is what VMS wrote for the first command in case caseID whose
// SEND line begins with sent (the command as the log quotes it, up to any
// answers typed ahead): its output after the start line and the blank
// line, /CONFIRM's questions and their echoed answers included.
func vmsRun(t *testing.T, log, caseID, sent string) string {
	t.Helper()

	at := strings.Index(log, "#### CASE "+caseID+" ")
	if at < 0 {
		t.Fatalf("no case %s in the probe's log", caseID)
	}

	rest := log[at:]

	send := strings.Index(rest, "#### SEND '"+sent)
	if send < 0 {
		t.Fatalf("case %s has no %s", caseID, sent)
	}

	lines := strings.Split(rest[send:], "\n")

	var out []string

	started := false

	for _, line := range lines[2:] { // the SEND line, then the command's echo
		switch {
		case strings.HasPrefix(line, "$ ") || strings.HasPrefix(line, "#### "):
			return strings.Join(out, "\n") + "\n"
		case !started:
			// The start line, then a blank line.
			if strings.HasPrefix(line, "Analyze/Disk_Structure for ") ||
				strings.HasPrefix(line, "Analyze/Disk_Structure/Repair for ") {
				started = true
			}
		case line == "" && len(out) == 0:
		default:
			out = append(out, line)
		}
	}

	t.Fatalf("case %s's scan has no end", caseID)

	return ""
}

// TestProbeOracle holds the engine to VMS 7.1's verdict on each of the
// probe's volumes, made again as testdata/ana163/gen made them for the
// simh VAX (damage.ProbeVolumes): the clean volume's scan in case V0B,
// each damaged one's in its first case, message for message.
func TestProbeOracle(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(probeLog)
	if err != nil {
		t.Fatal(err)
	}

	log := strings.NewReplacer("\r", "", "\x00", "").Replace(string(raw))

	for i := range damage.ProbeVolumes {
		caseID := fmt.Sprintf("V%dA", i)
		if i == 0 {
			caseID = "V0B"
		}

		t.Run(damage.ProbeVolumes[i].Label, func(t *testing.T) {
			t.Parallel()

			path := judgedVolume(t, i)

			want := vmsScan(t, log, caseID)
			if !strings.HasPrefix(want, "%ANALDISK-I-OPENQUOTA, ") {
				t.Fatalf("case %s's scan, as read from the log, doesn't begin with OPENQUOTA:\n%s", caseID, want)
			}
			if got := messages(analyze(t, path)); got != want {
				t.Errorf("govax:\n%s\nVMS 7.1 (case %s):\n%s", got, caseID, want)
			}
		})
	}
}

// repairRun is one of the probe's /REPAIR runs: the case, the command as
// the log quotes it, /CONFIRM's answer to every question (none asked when
// confirm is false), and the lines govax's run says otherwise, on
// purpose: VMS 7.1's FREESPADRIFT after a lost extension header's repair
// counted each ALLOCEXT extent as one block (ANA1's 473 to 474 is two),
// so its correct value was short by one, as its own next scan said; govax
// gives the count the repaired bitmap has.
type repairRun struct {
	caseID, sent string
	confirm      bool
	answer       anldisk.Answer
	differs      map[string]string
}

// probeRepairs are each damaged probe volume's /REPAIR runs, in the order
// the probe made them, and the files the last left in [SYSLOST].
var probeRepairs = []struct {
	runs []repairRun
	lost []string
}{
	1: {runs: []repairRun{{caseID: "V1B", sent: "ANALYZE/DISK_STRUCTURE/REPAIR DUA1:\\r'",
		differs: map[string]string{"\tthe correct value is 1963": "\tthe correct value is 1964"}}}},
	2: {runs: []repairRun{{caseID: "V2B", sent: "ANALYZE/DISK_STRUCTURE/REPAIR DUA1:\\r'",
		differs: map[string]string{"\tthe correct value is 1961": "\tthe correct value is 1962"}}}},
	3: {runs: []repairRun{
		{caseID: "V3C", sent: "ANALYZE/DISK_STRUCTURE/REPAIR/CONFIRM DUA1:", confirm: true, answer: anldisk.AnswerNo},
		{caseID: "V3B", sent: "ANALYZE/DISK_STRUCTURE/REPAIR DUA1:\\r'"},
	}, lost: []string{"C05.TXT;1", "C06.TXT;1", "C08.TXT;1", "DEEP.TXT;1"}},
	4: {runs: []repairRun{
		{caseID: "V4B", sent: "ANALYZE/DISK_STRUCTURE/REPAIR/CONFIRM DUA1:", confirm: true, answer: anldisk.AnswerYes},
	}, lost: []string{"B.DIR;1", "ONE.TXT;1", "SMALL.TXT;1"}},
}

// TestProbeRepairOracle holds /REPAIR's runs on each damaged probe volume
// to VMS 7.1's, message for message and question for question, then scans
// the repaired volume: clean but for what VMS's repair left too (ANA2's
// two files on one block, MULTALLOC, which nothing repairs), with the
// files VMS put in [SYSLOST] there (ANA3's C07.TXT, whose back link
// [SYSLOST] took, is in [C] too, and found there first).
func TestProbeRepairOracle(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(probeLog)
	if err != nil {
		t.Fatal(err)
	}

	log := strings.NewReplacer("\r", "", "\x00", "").Replace(string(raw))

	for i := 1; i < len(probeRepairs); i++ {
		t.Run(damage.ProbeVolumes[i].Label, func(t *testing.T) {
			t.Parallel()

			path := judgedVolume(t, i)

			for _, run := range probeRepairs[i].runs {
				repairAsVMS(t, log, path, run)
			}

			r := analyze(t, path)

			after := messages(r)
			if i == 2 {
				after = strings.Replace(after, multallocC01C02, "", 1)
			}

			if after != openQuota {
				t.Errorf("the repaired volume still reports:\n%s", after)
			}

			var lost []string

			for _, f := range r.Files {
				if f.Directory == "[SYSLOST]" {
					lost = append(lost, f.Name)
				}
			}

			slices.Sort(lost)

			if !slices.Equal(lost, probeRepairs[i].lost) {
				t.Errorf("[SYSLOST] holds %v, want %v", lost, probeRepairs[i].lost)
			}
		})
	}
}

// repairAsVMS repairs the volume at path as run did on VMS, and holds its
// messages and questions to the log's.
func repairAsVMS(t *testing.T, log, path string, run repairRun) {
	t.Helper()

	want := vmsRun(t, log, run.caseID, run.sent)
	for vms, govax := range run.differs {
		if !strings.Contains(want, vms+"\n") {
			t.Fatalf("case %s's run has no line %q", run.caseID, vms)
		}

		want = strings.Replace(want, vms+"\n", govax+"\n", 1)
	}

	var got strings.Builder

	opts := anldisk.Options{Now: probeNow(t), Emit: func(f anldisk.Finding) {
		got.WriteString(f.Message() + "\n")
	}}

	if run.confirm {
		opts.Confirm = func(f anldisk.Finding) anldisk.Answer {
			prompt, answer := "Repair this error? (Y or N): ", "N"
			if f.Repair.MayDelete {
				prompt = "Repair this error (D to delete)? (D, Y or N): "
			}

			if run.answer == anldisk.AnswerYes {
				answer = "Y"
			}

			got.WriteString(prompt + answer + "\n")

			return run.answer
		}
	}

	_, failed, err := rms.RepairContainer(path, opts)
	if err != nil {
		t.Fatalf("case %s: RepairContainer: %v", run.caseID, err)
	}

	if len(failed) > 0 {
		t.Errorf("case %s: repairs failed: %v", run.caseID, failed)
	}

	if got.String() != want {
		t.Errorf("govax:\n%s\nVMS 7.1 (case %s):\n%s", got.String(), run.caseID, want)
	}
}

// multallocC01C02 is ANA2's block two files claim, which /REPAIR leaves
// (VMS 7.1's second scan reported it too).
const multallocC01C02 = `%ANALDISK-W-MULTALLOC, file (21,1,1) [C]C01.TXT;1
	multiply allocated blocks
	VBN 1 to 1
	LBN 129 to 129, RVN 1
%ANALDISK-W-MULTALLOC, file (22,1,1) [C]C02.TXT;1
	multiply allocated blocks
	VBN 1 to 1
	LBN 129 to 129, RVN 1
`

// probeNow is the time the oracle tests run at, as analyze's.
func probeNow(t *testing.T) vmstime.VMSTime {
	t.Helper()

	now, err := vmstime.ParseVMSTime("01-JAN-2090 00:00:00.00")
	if err != nil {
		t.Fatal(err)
	}

	return now
}
