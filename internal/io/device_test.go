package io

import (
	"strings"
	"testing"
)

func TestDeviceClassName(t *testing.T) {
	cases := []struct {
		class DeviceClass
		want  string
	}{
		{DeviceClassNone, "none"},
		{DeviceClassDisk, "disk"},
		{DeviceClassTT, "terminal"},
		{DeviceClassTape, "tape"},
		{DeviceClass(200), "<unknown>"},
	}
	for _, c := range cases {
		if got := DeviceClassName(c.class); got != c.want {
			t.Errorf("DeviceClassName(%d) = %q, want %q", c.class, got, c.want)
		}
	}
}

func TestDeviceTableDefineAndFind(t *testing.T) {
	dt := NewDeviceTable()

	dt.Define("TTA0", DeviceOptions{DevClass: DeviceClassTT})
	dt.Define("DKA0", DeviceOptions{
		DevClass:  DeviceClassDisk,
		Cylinders: 1024,
		VolName:   "SYSTEM",
	})

	d, ok := dt.Find("dka0")
	if !ok {
		t.Fatalf("Find(dka0): not found")
	}

	if d.Cylinders != 1024 || d.VolName != "SYSTEM" || d.DevClass != DeviceClassDisk {
		t.Errorf("Find(dka0) = %+v, unexpected fields", d)
	}

	// Trailing ':' must be stripped, matching find_device.
	if _, ok := dt.Find("TTA0:"); !ok {
		t.Errorf("Find(TTA0:) not found")
	}

	if _, ok := dt.Find("NOSUCH"); ok {
		t.Errorf("Find(NOSUCH) unexpectedly found")
	}
}

func TestDeviceTableDefineDuplicateNameShadowsOlder(t *testing.T) {
	dt := NewDeviceTable()
	dt.Define("DKA0", DeviceOptions{Cylinders: 100})
	dt.Define("DKA0", DeviceOptions{Cylinders: 200})

	d, ok := dt.Find("DKA0")
	if !ok {
		t.Fatalf("Find(DKA0): not found")
	}

	if d.Cylinders != 200 {
		t.Errorf("Find(DKA0).Cylinders = %d, want 200 (most recent definition should win)", d.Cylinders)
	}

	if len(dt.All()) != 2 {
		t.Errorf("All() len = %d, want 2 (both definitions kept, not replaced)", len(dt.All()))
	}
}

func TestDeviceTableAllOrder(t *testing.T) {
	dt := NewDeviceTable()
	dt.Define("FIRST", DeviceOptions{})
	dt.Define("SECOND", DeviceOptions{})

	all := dt.All()
	if len(all) != 2 || all[0].Name != "SECOND" || all[1].Name != "FIRST" {
		t.Errorf("All() = %v, want [SECOND, FIRST] (most-recently-Defined first)", names(all))
	}
}

func names(ds []*Device) []string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.Name
	}
	
	return out
}

func TestDeviceTableRemove(t *testing.T) {
	tab := NewDeviceTable()
	a := tab.Define("MBA1", DeviceOptions{DevClass: DeviceClassMailbox})
	b := tab.Define("MBA2", DeviceOptions{DevClass: DeviceClassMailbox})

	if !tab.Remove(a) || tab.Remove(a) {
		t.Fatal("Remove: want true once, then false")
	}

	if _, found := tab.Find("MBA1"); found {
		t.Error("MBA1 still found")
	}

	if d, found := tab.Find("MBA2"); !found || d != b {
		t.Error("MBA2 lost")
	}

	if got := DeviceClassName(DeviceClassMailbox); got != "mailbox" {
		t.Errorf("DeviceClassName(mailbox) = %q", got)
	}
}

// TestSortedOrdersByClassThenUnit checks that SHOW DEVICE's order groups
// devices by class and puts units in numeric order, whatever order they
// were defined in.
func TestSortedOrdersByClassThenUnit(t *testing.T) {
	table := NewDeviceTable()

	for _, name := range []string{"TTA0", "DUA2", "MBA10", "DUA10", "NLA0", "DUA1", "MBA2", "DUA0", "DUB0", "OPA0"} {
		table.Define(name, DeviceOptions{})
	}

	var got []string
	for _, d := range table.Sorted() {
		got = append(got, d.Name)
	}

	want := []string{"DUA0", "DUA1", "DUA2", "DUA10", "DUB0", "MBA2", "MBA10", "NLA0", "OPA0", "TTA0"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("Sorted() = %v, want %v", got, want)
	}
}

// TestRedefine: a device defined again is changed in place, keeping its
// counts and allocation, and is still one record.
func TestRedefine(t *testing.T) {
	table := NewDeviceTable()
	d := table.Define("MDA0", DeviceOptions{DevClass: DeviceClassDisk, MaxBlock: 100})
	d.RefCnt = 2
	d.Allocate(0x20, 3)

	again := table.Redefine("mda0:", DeviceOptions{DevClass: DeviceClassDisk, DevType: DeviceTypeRAMDisk, MaxBlock: 500})
	if again != d || len(table.All()) != 1 {
		t.Fatalf("Redefine made a second record")
	}

	if d.MaxBlock != 500 || d.DevType != DeviceTypeRAMDisk || d.RefCnt != 2 || !d.Allocated() || d.PID != 0x20 {
		t.Errorf("redefined device = %+v", d)
	}

	if n := table.Redefine("MDA1", DeviceOptions{MaxBlock: 7}); n.MaxBlock != 7 || len(table.All()) != 2 {
		t.Errorf("Redefine of a new name didn't define it")
	}
}

// TestRedefineKnownDevice: a well-known device redefined in place takes
// its known class and geometry where the new settings leave them zero, as
// a first definition does.
func TestRedefineKnownDevice(t *testing.T) {
	table := NewDeviceTable()
	table.Define("RX50", DeviceOptions{})

	d := table.Redefine("RX50", DeviceOptions{DevType: 7})
	if len(table.All()) != 1 {
		t.Fatalf("Redefine made a second record")
	}

	if d.DevType != 7 || d.MaxBlock != 800 || d.Cylinders != 80 || d.Sectors != 10 || d.DevClass != DeviceClassDisk {
		t.Errorf("redefined RX50 = %+v, want its known geometry kept", d)
	}
}

// TestDeviceFileStructured: a disk holds files whatever its DEVCHAR, and
// another device only with DEV$M_FOD; the null device, a mailbox, and a
// terminal don't. NL finds the null device, NLA0.
func TestDeviceFileStructured(t *testing.T) {
	dt := NewDeviceTable()

	dt.Define("DUA0", DeviceOptions{DevClass: DeviceClassDisk})
	dt.Define("NLA0", DeviceOptions{DevClass: DeviceClassMailbox})
	dt.Define("MBA1", DeviceOptions{DevClass: DeviceClassMailbox})
	dt.Define("TTA0", DeviceOptions{DevClass: DeviceClassTT})
	dt.Define("XYA0", DeviceOptions{DevChar: devFOD})

	for name, want := range map[string]bool{"DUA0": true, "XYA0": true, "NL": false, "MBA1": false, "TTA0": false} {
		d, ok := dt.Find(name)
		if !ok {
			t.Errorf("Find(%s): not found", name)

			continue
		}

		if got := d.FileStructured(); got != want {
			t.Errorf("%s: FileStructured() = %v, want %v", name, got, want)
		}
	}
}

// TestTapeTypes: a tape's types are named by VMS's DT$_ codes, within the
// tape class: TU81 is 8 there, while disk type 8 is another device.
func TestTapeTypes(t *testing.T) {
	t.Parallel()

	if code, ok := DeviceClassCode("tape"); !ok || code != DeviceClassTape {
		t.Fatalf("DC$_TAPE is %d, %v", code, ok)
	}

	code, ok := DeviceTypeCode("TU81")
	if !ok {
		t.Fatal("no DT$_TU81")
	}

	if name, ok := DeviceTypeName(DeviceClassTape, code); !ok || name != "TU81" {
		t.Errorf("tape type %d is %q, %v", code, name, ok)
	}

	if name, _ := DeviceTypeName(DeviceClassDisk, code); name == "TU81" {
		t.Error("a disk type is named TU81")
	}

	for _, n := range tapeTypeNames {
		code, ok := DeviceTypeCode(n)
		if !ok {
			t.Errorf("no DT$_%s", n)

			continue
		}

		if name, _ := DeviceTypeName(DeviceClassTape, code); name != n {
			t.Errorf("tape type %d is %q, want %q (a code listed twice?)", code, name, n)
		}
	}
}
