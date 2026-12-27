package console

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
)

// The Phase 33 oracle's reconciliation (docs/planning/PHASE-33 - NAM and
// XAB.md, subtask 6): each probe runs under govax on a copy of the container
// the author's VMS 7.3 system ran it on (testdata/mar/rms3/README.md), and what
// it writes is compared with what it wrote there.

// rms3VAXDisk is the container, after BUILD.COM and RUN.COM on VMS:
// testdata/mar/rms3/vax/rms3-vax.dsk.gz, unless the environment variable
// RMS3_VAX_DISK names another.
var rms3VAXDisk = func() string {
	if p := os.Getenv("RMS3_VAX_DISK"); p != "" {
		return p
	}

	return filepath.Join("..", "..", "testdata", "mar", "rms3", "vax", "rms3-vax.dsk.gz")
}()

// rms3Probes are the probes, in RUN.COM's order.
var rms3Probes = []string{"parse", "search", "open", "xab", "namfid", "create"}

// copyFile copies a host file, decompressing it when its name ends in
// ".gz".
func copyFile(t *testing.T, from, to string) {
	t.Helper()

	in, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}

	defer in.Close()

	var src io.Reader = in

	if strings.HasSuffix(from, ".gz") {
		zr, err := gzip.NewReader(in)
		if err != nil {
			t.Fatal(err)
		}

		defer zr.Close()

		src = zr
	}

	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := io.Copy(out, src); err != nil {
		t.Fatal(err)
	}

	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

// vaxDevice is the device VMS ran the probes on, and its node name, from
// the device ID ("_SIMVAX$DUA1") of PARSE's first case.
func vaxDevice(t *testing.T, recs []probeRecord) (device, node string) {
	t.Helper()

	for _, r := range recs {
		if r.Tag == "NAM_" && r.Step == 1 {
			dvi := string(r.Data[0x15 : 0x15+int(r.Data[0x14])])

			node, device, ok := strings.Cut(strings.TrimPrefix(dvi, "_"), "$")
			if !ok {
				t.Fatalf("PARSE case 1's device ID %q has no node name", dvi)
			}

			return device, node
		}
	}

	t.Fatal("PARSE has no case 1")

	return "", ""
}

// readDump reads a probe's highest-version dump from the mounted volume.
func readDump(t *testing.T, c *Console, device, probe string) []probeRecord {
	t.Helper()

	records, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: device + ":[OUT]" + strings.ToUpper(probe) + ".DMP"}, rms.VariableRecords)
	if err != nil {
		t.Fatal(err)
	}

	return decodeProbe(t, records)
}

// runOracleProbe runs probe under govax on a copy of the VAX container
// mounted as device, as RUN.COM ran it, and returns VMS's records and
// govax's.
func runOracleProbe(t *testing.T, device, node, probe string) (vms, govax []probeRecord) {
	t.Helper()

	disk := filepath.Join(t.TempDir(), "rms3.dsk")
	copyFile(t, rms3VAXDisk, disk)

	c := newBootableConsole(t)
	c.HostLibrary = t.TempDir()
	c.RTL.NodeName = node

	if err := c.Mounts.Mount(device, disk, true); err != nil {
		t.Fatal(err)
	}

	vms = readDump(t, c, device, probe)

	// RUN.COM empties [CRE] before the probes run.
	if _, err := c.ContainerSession.Delete(device + ":[CRE]*.*;*"); err != nil && !strings.Contains(err.Error(), "no files") {
		t.Logf("emptying [CRE]: %v", err)
	}

	if err := c.cmd().SetDefault(device + ":[000000]"); err != nil {
		t.Fatal(err)
	}

	for n, eqv := range map[string][]string{
		"TST": {device + ":[TEST]"},
		"TSL": {device + ":[TEST.SUB]", device + ":[TEST]"},
	} {
		var e []lnm.Equivalence
		for _, v := range eqv {
			e = append(e, lnm.Equivalence{Value: v})
		}

		if _, err := c.Logicals.Define(lnm.ProcessTableName, n, lnm.Supervisor, 0, e); err != nil {
			t.Fatal(err)
		}
	}

	src := filepath.Join("..", "..", "testdata", "mar", "rms3", probe+".mar")
	dir := t.TempDir()

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: filepath.Join(dir, probe+".obj")}); err != nil {
		t.Fatalf("MACRO: %v", err)
	}

	if err := c.cmd().Link(dclcmd.LinkOptions{Objects: []string{filepath.Join(dir, probe)}, Executable: filepath.Join(dir, probe+".exe")}); err != nil {
		t.Fatalf("LINK: %v", err)
	}

	if r0 := runImage(t, c, filepath.Join(dir, probe+".exe")); r0&1 != 1 {
		t.Fatalf("R0 = %#x, want a success status", r0)
	}

	return vms, readDump(t, c, device, probe)
}

// maskRecord zeroes the bytes of r that differ between VMS and govax for
// reasons outside RMS's definition (docs/planning/PHASE-33 - NAM and XAB.md,
// subtask 6):
//
//   - a FAB's IFI, an index into RMS's own table, and FAB$L_STV after a
//     success, an I/O channel number (govax has no channels);
//   - in the CREATE probe, the file IDs of the files it makes, which
//     depend on the index file's history, and the creation and revision
//     dates set from the clock as they're made and closed (case 107's
//     revision date is the probe's own, and is compared);
//   - in the SEARCH probe, what a search of "[*]" leaves in the NAM and
//     resultant string buffer when it runs out (case 9): VMS's own search
//     state, not a file ("[.......]*.DIR;1"); case 3's, "[TEST...]", is
//     modeled (rms/search.go's endAtRoot) and compared;
//   - in the XAB probe, the first of two XABDATs (DUP1), into which VMS
//     writes the time as it rejects the second with RMS$_IMX.
func maskRecord(probe string, r probeRecord) probeRecord {
	d := append([]byte{}, r.Data...)
	zero := func(from, to int) {
		for i := from; i < to && i < len(d); i++ {
			d[i] = 0
		}
	}

	switch {
	case r.Tag == "FAB_":
		zero(2, 4)

		if d[8]&1 == 1 {
			zero(12, 16)
		}

	case probe == "create" && r.Tag == "NAM_":
		zero(0x24, 0x2a)

	case probe == "create" && (r.Tag == "CDAT" || r.Tag == "RDAT"):
		zero(0x14, 0x1c)

		if r.Step != 107 {
			zero(0xc, 0x14)
		}

	case probe == "create" && r.Tag == "RRDT" && r.Step != 107:
		zero(0xc, 0x14)

	case probe == "search" && r.Step == 905 && (r.Tag == "NAM_" || r.Tag == "RSA_"):
		zero(0, len(d))

	case probe == "xab" && r.Tag == "DUP1":
		zero(0, len(d))
	}

	r.Data = d

	return r
}

// diffRecords lists where govax's records differ from VMS's.
func diffRecords(vms, govax []probeRecord) []string {
	var out []string

	if len(vms) != len(govax) {
		out = append(out, fmt.Sprintf("%d records, VMS wrote %d", len(govax), len(vms)))
	}

	for i := range min(len(vms), len(govax)) {
		v, g := vms[i], govax[i]

		if v.Tag != g.Tag || v.Step != g.Step || v.Op != g.Op {
			out = append(out, fmt.Sprintf("record %d: %s %d op%d, VMS wrote %s %d op%d", i, g.Tag, g.Step, g.Op, v.Tag, v.Step, v.Op))

			break
		}

		if !bytes.Equal(v.Data, g.Data) {
			var at []string

			for j := range min(len(v.Data), len(g.Data)) {
				if v.Data[j] != g.Data[j] {
					at = append(at, fmt.Sprintf("%#x: %02X/%02X", j, g.Data[j], v.Data[j]))
				}
			}

			out = append(out, fmt.Sprintf("%s %d op%d (govax/VMS) %s", v.Tag, v.Step, v.Op, strings.Join(at, " ")))
		}
	}

	return out
}

// TestRMS3Oracle runs each probe under govax against the VAX run's
// container and compares what it wrote with what VMS wrote.
func TestRMS3Oracle(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat(rms3VAXDisk); err != nil {
		t.Skip("no VAX run's container (" + rms3VAXDisk + ")")
	}

	// The device VMS ran on, from VMS's own PARSE dump.
	c := newBootableConsole(t)
	disk := filepath.Join(t.TempDir(), "rms3.dsk")
	copyFile(t, rms3VAXDisk, disk)

	if err := c.Mounts.Mount("DUA9", disk, false); err != nil {
		t.Fatal(err)
	}

	device, node := vaxDevice(t, readDump(t, c, "DUA9", "parse"))

	for _, probe := range rms3Probes {
		t.Run(probe, func(t *testing.T) {
			vms, govax := runOracleProbe(t, device, node, probe)

			for i := range vms {
				vms[i] = maskRecord(probe, vms[i])
			}

			for i := range govax {
				govax[i] = maskRecord(probe, govax[i])
			}

			for _, d := range diffRecords(vms, govax) {
				t.Error(d)
			}
		})
	}
}
