package multitest_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/tapehost"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// ms203Dir is the tapes milestone's probe directory.
var ms203Dir = filepath.Join("..", "..", "testdata", "ms203")

// ms203Start is when VMS's run of the probe began (its capture's
// dates): govax's clock starts there.
var ms203Start = time.Date(2026, 12, 22, 14, 41, 30, 0, time.Local)

// ms203Differ are the cases govax doesn't yet run as VMS 7.1 did, each
// with the reason; the oracle checks the list for stale entries.
var ms203Differ = map[string]string{}

// ms203Failing are the probe's failures that a case govax doesn't yet
// run as VMS did brings, by a piece of the reason, with the case.
var ms203Failing = map[string]string{}

// ms203Reels are the reels the cases write, which the probe brings back.
var ms203Reels = []string{"files.tap", "week.tap", "mv1.tap", "mv2.tap"}

// TestMS203Oracle holds the tapes milestone, testdata/ms203
// (docs/planning/PHASE-203 - tapes milestone.md, Decision 1 and subtask
// 8), to VMS 7.1's run on simh. It runs the whole probe at govax, a
// multiuser system named as the VAX was and dated as its run was, and
// compares each case but S00 with VMS's capture after ms203Masks, and
// the reels govax wrote with VMS's, their labels and tape marks byte
// for byte and each save set block by its shape. The reels govax wrote
// are read on the host too (internal/tapehost): FILES holds the files
// F01 and F02 copied to it, the same bytes, and GOVAX, mounted
// read-only, comes back as the fixture went in.
//
// TestMS203VMSReels is the other direction: the reels VMS wrote, read
// at a govax.
//
// With MS203_DUMP naming a file, govax's capture is written there; with
// MS203_CASES naming a directory, each case's masked text is written
// there, as ID.vms and ID.govax, and the reels and disks govax wrote;
// MS203_ONLY names the cases to run (a selection), the others not
// compared.
func TestMS203Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newRMS200bSystem(t)
	s.C.RTL.System.Clock = clockFrom(ms203Start)

	fetched := t.TempDir()
	only := os.Getenv("MS203_ONLY")
	res, _ := s.RunProbeSelecting(filepath.Join(ms203Dir, "ms203.probe"), fetched,
		termscript.Selection{Cases: only})

	if dump := os.Getenv("MS203_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, f := range res.Failures {
		if !ms203Expected(f.Reason) {
			t.Errorf("the probe's failure: %+v", f)
		}
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := ms203Cases(rec)
	want := ms203Cases(mustReadRecord(t, filepath.Join(ms203Dir, "vax", "ms203.capture")))

	if dir := os.Getenv("MS203_CASES"); dir != "" {
		for id, text := range got {
			_ = os.WriteFile(filepath.Join(dir, id+".govax"), []byte(text), 0o644)
			_ = os.WriteFile(filepath.Join(dir, id+".vms"), []byte(want[id]), 0o644)
		}

		for _, name := range append(append([]string{}, ms203Reels...), "govax.tap", "source.dsk", "target.dsk") {
			if data, err := os.ReadFile(filepath.Join(fetched, "vax", name)); err == nil {
				_ = os.WriteFile(filepath.Join(dir, name), data, 0o644)
			}
		}
	}

	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	for _, id := range ids {
		if id == "S00" || only != "" && !strings.Contains(","+only+",", ","+id+",") {
			continue
		}

		reason, listed := ms203Differ[id]

		g, ok := got[id]
		if !ok {
			if !listed {
				t.Errorf("%s: govax's run has no such case", id)
			}

			continue
		}

		switch {
		case g == want[id] && listed:
			t.Errorf("%s matches VMS's record now: take it out of ms203Differ (%s)", id, reason)
		case g != want[id] && !listed:
			t.Errorf("%s differs from VMS's record:\n%s", id, lineDiff(want[id], g))
		}
	}

	if only != "" {
		return
	}

	for _, reel := range ms203Reels {
		w, err := os.ReadFile(filepath.Join(ms203Dir, "vax", reel))
		if err != nil {
			t.Fatal(err)
		}

		g, err := os.ReadFile(filepath.Join(fetched, "vax", reel))
		if err != nil {
			t.Errorf("%s: %v", reel, err)

			continue
		}

		compareReels(t, reel, bck201Shapes(tapRecords(dataOf(t, g))), bck201Shapes(tapRecords(dataOf(t, w))), nil)
	}

	// FILES, as govax wrote it, read back on the host.
	checkMS203Files(t, filepath.Join(fetched, "vax", "files.tap"))

	// GOVAX, mounted read-only, is the fixture still.
	fixture, _ := os.ReadFile(filepath.Join(ms203Dir, "fixtures", "govax.tap"))
	if g, _ := os.ReadFile(filepath.Join(fetched, "vax", "govax.tap")); !bytes.Equal(g, fixture) {
		t.Errorf("GOVAX came back changed: %d bytes, the fixture %d", len(g), len(fixture))
	}
}

// checkMS203Files reads the FILES reel at path on the host
// (internal/tapehost) and holds each file to what F01 and F02 copied
// to it.
func checkMS203Files(t *testing.T, path string) {
	t.Helper()

	r, err := tapehost.Open(path, false)
	if err != nil {
		t.Fatalf("FILES: %v", err)
	}

	out := t.TempDir()
	if _, err := r.Extract("*.*", out); err != nil {
		t.Errorf("FILES: %v", err)
	}

	_ = r.Close()

	for tape, sent := range map[string]string{
		"MS203T.TXT":  "fixtures/notes.txt",
		"INC202M.COM": "../inc202/INC202M.COM",
		"INC202V.COM": "../inc202/INC202V.COM",
	} {
		want, _ := os.ReadFile(filepath.Join(ms203Dir, sent))
		got, _ := os.ReadFile(filepath.Join(out, tape))

		if !bytes.Equal(got, want) {
			t.Errorf("FILES's %s, read on the host, is\n%q\nwant\n%q", tape, got, want)
		}
	}

	// MS203B.BIN reached VMS's disk as undefined records of 512 bytes
	// (the exchange's binary SEND), which the tape holds as one block of
	// 2,048 bytes, padded with zeros, as VMS 7.1 wrote U.BIN
	// (testdata/rms200's scratch.tap); read back, the block is the file.
	data, _ := os.ReadFile(filepath.Join(ms203Dir, "fixtures", "data.bin"))
	data = append(data, make([]byte, 2048-len(data))...)

	if got, _ := os.ReadFile(filepath.Join(out, "MS203B.BIN")); !bytes.Equal(got, data) {
		t.Errorf("FILES's MS203B.BIN, read on the host, is %d bytes, want %d", len(got), len(data))
	}
}

// ms203Expected reports whether a failure's reason is one that a case
// in ms203Differ brings (ms203Failing).
func ms203Expected(reason string) bool {
	for piece, id := range ms203Failing {
		if _, listed := ms203Differ[id]; listed && strings.Contains(reason, piece) {
			return true
		}
	}

	return false
}

// ms203Masks even out what can't read the same on two systems: inc202's
// are enough. Among them, rms200b's drop empty rows, which takes the
// runs of line feeds a form feed and a vertical tab become: their count
// follows the page position each system's session had reached (F02 and
// G01's records of every byte).
var ms203Masks = inc202Masks

// ms203Cases is each case's output, by case id, with ms203Masks
// applied.
func ms203Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	settled := rec.Settled()

	for _, c := range rec.Cases {
		out := settled[c.ID]

		text := string(out)
		for _, m := range ms203Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}

// TestMS203VMSReels reads the reels VMS 7.1 wrote in testdata/ms203 at a
// govax, the milestone's other direction (docs/planning/PHASE-203 -
// tapes milestone.md, subtask 8), each a copy, so the probe's files stay
// as VMS left them:
//
//   - FILES, read on the host (internal/tapehost), holds the files F01
//     and F02 copied to it, the same bytes;
//   - WEEK's save sets, restored as W05 restored them (Monday's image to
//     a blank disk, then Wednesday's and Tuesday's incrementals), make
//     the volume VMS made of them, which BACKUP/IMAGE/COMPARE holds to
//     VMS's own restore, target.dsk;
//   - MV.BCK, across MV1 and MV2, loaded by a stacker, restores BIG1.DAT
//     and BIG2.DAT as testdata/bck201's BCK201M.COM makes them.
func TestMS203VMSReels(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	vax := filepath.Join(ms203Dir, "vax")
	dir := tapeSecDir(t)

	for _, name := range []string{"files.tap", "week.tap", "mv1.tap", "mv2.tap", "target.dsk"} {
		data, err := os.ReadFile(filepath.Join(vax, name))
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	checkMS203Files(t, filepath.Join(dir, "files.tap"))

	blank := filepath.Join(dir, "blank.dsk")
	if err := rms.InitializeContainer(blank, 2400, "BLANK", 0, ""); err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{System: true, SystemVolume: true})

	for drive, path := range map[string]string{"DUA2": blank, "DUA3": filepath.Join(dir, "target.dsk")} {
		if _, err := s.C.RTL.Mounts.Attach(drive, rms.AttachOptions{Name: path, Path: path, Kind: rms.AttachStanding}); err != nil {
			t.Fatalf("%s: %v", drive, err)
		}
	}

	if _, err := s.C.RTL.Mounts.Attach("MUA1", rms.AttachOptions{Name: "week.tap", Path: filepath.Join(dir, "week.tap"),
		Tape: true, Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}

	run := func(cmd string) string {
		t.Helper()

		out := s.Dispatch(cmd)
		if strings.Contains(out, "-W-") || strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s:\n%s", cmd, out)
		}

		return out
	}

	// Thursday's restore from VMS's reel, then govax's volume held to
	// VMS's, both mounted Files-11, as an image compare's output must be
	// (testdata/inc202's C01).
	run("MOUNT/FOREIGN DUA2:")
	run("BACKUP/IMAGE/NOASSIST MUA1:MON.BCK/REWIND DUA2:")
	run("DISMOUNT/NOUNLOAD DUA2:")
	run("MOUNT/OVERRIDE=IDENTIFICATION DUA2:")
	run("BACKUP/INCREMENTAL/NOASSIST MUA1:WED.BCK/REWIND DUA2:")
	run("BACKUP/INCREMENTAL/NOASSIST MUA1:TUE.BCK/REWIND DUA2:")
	run("MOUNT/OVERRIDE=IDENTIFICATION DUA3:")

	if out := run("BACKUP/IMAGE/COMPARE DUA3: DUA2:"); strings.TrimSpace(out) != "" {
		t.Errorf("govax's restore of VMS's WEEK isn't VMS's:\n%s", out)
	}

	run("DISMOUNT/NOUNLOAD DUA3:")
	run("DISMOUNT/NOUNLOAD DUA2:")

	// The save set across two reels: MV1 in the drive, MV2 the next of
	// its series.
	run("DISMOUNT MUA1:")
	run(`MCR SYSMAN CONTAINER ATTACH/STEP MUA1 "` + filepath.Join(dir, "mv1.tap") + `"`)
	run("CREATE/DIRECTORY SYS$SYSDEVICE:[MS203M]")
	run("BACKUP/NOASSIST/LOG MUA1:MV.BCK/REWIND SYS$SYSDEVICE:[MS203M]")

	for _, name := range []string{"BIG1.DAT", "BIG2.DAT"} {
		s.WriteFile("SYS$SYSDEVICE:[MS203M]WANT_"+name, bck201Records(2800)...)

		out := run("DIFFERENCES SYS$SYSDEVICE:[MS203M]" + name + " SYS$SYSDEVICE:[MS203M]WANT_" + name)
		if !strings.Contains(out, "Number of difference records found: 0") {
			t.Errorf("%s restored from VMS's MV1 and MV2:\n%s", name, out)
		}

		// Each of these files is about 1,380 blocks, and the test's
		// system volume, an RD51, has some 5,400 free: the two restored
		// and both of the wanted at once no longer fit beside the
		// system's files, so each wanted file goes once it has been
		// compared.
		run("DELETE SYS$SYSDEVICE:[MS203M]WANT_" + name + ";*")
	}
}

// bck201Records are the records testdata/bck201's BCK201M.COM writes to
// a file of count: each its number in six digits, a space, and 243 of
// the letter the number picks, A for a multiple of 26.
func bck201Records(count int) []string {
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

	records := make([]string, count)
	for n := 1; n <= count; n++ {
		records[n-1] = fmt.Sprintf("%06d ", n) + strings.Repeat(letters[n%26:n%26+1], 243)
	}

	return records
}
