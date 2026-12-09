package dclcmd

import (
	"testing"

	iodev "github.com/tucats/govax/internal/io"
)

// TestDefineDeviceAgainIsOneRecord: DEFINE/DEVICE of a device already in
// the table changes it in place. STARTUP.COM defines the console terminal
// after govax has made its record (a driven console makes one as its
// terminal is entered), and SHOW DEVICE listed TTA0: twice when the second
// definition was a second record.
func TestDefineDeviceAgainIsOneRecord(t *testing.T) {
	t.Parallel()

	c := &Context{Devices: iodev.NewDeviceTable()}
	first := c.Devices.Define("TTA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT})
	first.RefCnt = 1

	again := c.DefineDevice("tta0:", iodev.DeviceOptions{
		DevClass: iodev.DeviceClassTT, DevBufSize: 80, OwnUIC: 0x10004,
	})

	if again != first || len(c.Devices.All()) != 1 {
		t.Fatalf("DEFINE/DEVICE TTA0 again made %d records", len(c.Devices.All()))
	}

	if again.OwnUIC != 0x10004 || again.DevBufSize != 80 || again.RefCnt != 1 {
		t.Errorf("redefined TTA0 = %+v", again)
	}
}
