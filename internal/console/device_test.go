package console

import (
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmserrors"
)

func TestConsoleDefineAndShowDevices(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)

	c.cmd().DefineDevice("DKA0", iodev.DeviceOptions{
		DevClass:  iodev.DeviceClassDisk,
		Cylinders: 512,
		VolName:   "SYSTEM",
	})

	if err := c.cmd().ShowDevices("", false); err != nil {
		t.Fatalf("ShowDevices: %v", err)
	}

	// A disk is named with its node, as VMS names one.
	if !strings.Contains(buf.String(), "\nGOVAX$DKA0:             Online               0") {
		t.Errorf("ShowDevices output = %q, want DKA0's line in VMS's brief layout", buf.String())
	}

	buf.Reset()

	if err := c.cmd().ShowDevices("DKA0", true); err != nil {
		t.Fatalf("ShowDevices full: %v", err)
	}

	out := buf.String()

	if !strings.Contains(out, "Disk GOVAX$DKA0:, is online, file-oriented device, shareable, available to\n"+
		"    cluster, error logging is enabled.\n") {
		t.Errorf("ShowDevices /FULL output missing VMS's disk sentence: %q", out)
	}

	// With nothing mounted, VMS shows the device's rows alone
	// (testdata/mnt191's A01).
	if !strings.Contains(out, "    Owner process ID        00000000    Dev Prot            S:RWPL,O:RWPL,G:R,W\n") ||
		strings.Contains(out, "Volume label") {
		t.Errorf("ShowDevices /FULL output not an unmounted disk's rows: %q", out)
	}

	buf.Reset()

	// The message is written, and the failure, its message inhibited,
	// sets $STATUS.
	if err := c.cmd().ShowDevices("NOSUCH", false); err == nil || !vmserrors.MessageInhibited(err) {
		t.Fatalf("ShowDevices NOSUCH: %v, want SS$_NOSUCHDEV, inhibited", err)
	}

	if want := "%SYSTEM-W-NOSUCHDEV, no such device available\n"; buf.String() != want {
		t.Errorf("ShowDevices for a nonexistent name printed output %q, want VMS's %q", buf.String(), want)
	}
}

func TestDispatch_defineAndShowDeviceViaDCL(t *testing.T) {
	t.Parallel()
	d, c := newTestDispatcher(t)

	if err := d.Dispatch(`DEFINE/DEVICE DKA0 /DEVCLASS=DISK /CYLINDERS=1024 /VOLNAME="SYSTEM"`); err != nil {
		t.Fatalf("DEFINE/DEVICE: %v", err)
	}

	dev, ok := c.Devices.Find("DKA0")
	if !ok {
		t.Fatalf("device DKA0 not registered")
	}

	if dev.DevClass != iodev.DeviceClassDisk || dev.Cylinders != 1024 || dev.VolName != "SYSTEM" {
		t.Errorf("DKA0 = %+v, unexpected fields", dev)
	}

	if err := d.Dispatch("SHOW DEVICES"); err != nil {
		t.Fatalf("SHOW DEVICES: %v", err)
	}
}

// TestShowDevices_allocated checks SHOW DEVICE/FULL reports a device
// $ALLOC has allocated, and that image rundown releases a user-mode
// allocation (docs/planning/PHASE-26 - more system services.md).
func TestShowDevices_allocated(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)

	disk := c.cmd().DefineDevice("DKA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})
	term := c.cmd().DefineDevice("TTA1", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT})
	disk.Allocate(c.RTL.Process.PID, 0)
	term.Allocate(c.RTL.Process.PID, 3)

	if err := c.cmd().ShowDevices("", true); err != nil {
		t.Fatalf("ShowDevices: %v", err)
	}

	out := buf.String()

	if !strings.Contains(out, "Disk GOVAX$DKA0:, is online, allocated, file-oriented device, shareable,\n") {
		t.Errorf("SHOW DEVICE/FULL output missing the allocated disk header: %q", out)
	}

	if !strings.Contains(out, "Terminal TTA1:, device type unknown, is online, allocated.") {
		t.Errorf("SHOW DEVICE/FULL output missing the allocated terminal: %q", out)
	}

	c.ImageRundown()

	if term.Allocated() {
		t.Error("user-mode allocation survived image rundown")
	}

	if !disk.Allocated() {
		t.Error("kernel-mode allocation was released by image rundown")
	}
}

// TestShowDevices_prefix: SHOW DEVICE's name is a prefix, as on VMS: "DU"
// shows every DU device, and a name no device begins with is
// %SYSTEM-W-NOSUCHDEV.
func TestShowDevices_prefix(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)

	for _, name := range []string{"DUA0", "DUA1", "DKA0"} {
		c.cmd().DefineDevice(name, iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})
	}

	if err := c.cmd().ShowDevices("du", false); err != nil {
		t.Fatal(err)
	}

	if out := buf.String(); !strings.Contains(out, "DUA0") || !strings.Contains(out, "DUA1") || strings.Contains(out, "DKA0") {
		t.Errorf("SHOW DEVICE DU: %q, want DUA0 and DUA1 only", out)
	}

	buf.Reset()

	if err := c.cmd().ShowDevices("MUA:", false); err == nil {
		t.Fatal("SHOW DEVICE MUA: succeeded")
	}

	if out := buf.String(); out != "%SYSTEM-W-NOSUCHDEV, no such device available\n" {
		t.Errorf("SHOW DEVICE MUA: %q, want NOSUCHDEV", out)
	}
}

// TestShowDevices_briefLayout: SHOW DEVICE without /FULL in VMS 7.3's
// layout (testdata/mp/probe5/vax, step 13): a blank line, the heading,
// and a line per device; a disk with a volume mounted is "Mounted", with
// its label and free blocks.
func TestShowDevices_briefLayout(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	path := newTestContainer(t, "TESTVOL")

	c.cmd().DefineDevice("MBA1", iodev.DeviceOptions{DevClass: iodev.DeviceClassMailbox})
	c.cmd().DefineDevice("DUA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})

	if err := c.cmd().ShowDevices("MB", false); err != nil {
		t.Fatal(err)
	}

	want := "\nDevice                  Device           Error\n" +
		" Name                   Status           Count\n" +
		"MBA1:                   Online               0\n"
	if buf.String() != want {
		t.Errorf("SHOW DEVICE MB:\n%q\nwant\n%q", buf.String(), want)
	}

	if err := c.cmd().Mount("DUA0", path, true); err != nil {
		t.Fatal(err)
	}

	buf.Reset()

	if err := c.cmd().ShowDevices("DUA0", false); err != nil {
		t.Fatal(err)
	}

	if out := buf.String(); !strings.Contains(out, "GOVAX$DUA0:             Mounted              0  TESTVOL") {
		t.Errorf("SHOW DEVICE DUA0, mounted:\n%s", out)
	}
}
