package dclcmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// SHOW DEVICE of a tape drive (docs/planning/PHASE-197 - tapes plan and
// containers.md, subtask 4). A tape drive, MUA0: to MUA3: as STARTUP.COM
// defines them, is a TU81 in tape class (DC$_TAPE). Before a volume is
// mounted on it, VMS 7.1 showed one, loaded with a reel or empty, the
// same way (testdata/tp197's D01):
//
//	Magtape SIMVAX$MUA0:, device type TU81, is online, file-oriented device,
//	    available to cluster, error logging is enabled.
//
//	    Error count                    0    Operations completed                  0
//	    Owner process                 ""    Owner UIC                      [SYSTEM]
//	    Owner process ID        00000000    Dev Prot            S:RWPL,O:RWPL,G:R,W
//	    Reference count                0    Default buffer size                2048
//	    Density                     1600    Format                        Normal-11
//
//	  Volume status:  no-unload on dismount, odd parity.
//
// with a blank line before and after, as a disk's has. The density and
// format are the drive's DEVDEPEND fields (MT$M_DENSITY and MT$M_FORMAT,
// $MTDEF's), the parity its MT$M_PARITY bit. A mounted tape's lines are
// Phase 199's.

// The $MTDEF fields of a tape drive's DEVDEPEND that SHOW DEVICE/FULL
// shows, as VMS 7.1's MACRO gave them (testdata/tp197's S01;
// vmsdef.ProbedDefinitions).
var (
	mtDensityMask  = vmsdef.ProbedDefinitions["MT$M_DENSITY"]
	mtDensityShift = vmsdef.ProbedDefinitions["MT$V_DENSITY"]
	mtFormatMask   = vmsdef.ProbedDefinitions["MT$M_FORMAT"]
	mtFormatShift  = vmsdef.ProbedDefinitions["MT$V_FORMAT"]
	mtParity       = vmsdef.ProbedDefinitions["MT$M_PARITY"]
)

// tapeDensityNames are the densities SHOW DEVICE/FULL writes for each
// MT$K_ code: bits per inch. VMS 7.1 showed 1600 for MT$K_PE_1600
// (testdata/tp197's D01); the others, by their names, are unconfirmed,
// and a code not here is written as its number.
var tapeDensityNames = map[uint32]string{
	vmsdef.ProbedDefinitions["MT$K_DEFAULT"]:  "default",
	vmsdef.ProbedDefinitions["MT$K_NRZI_800"]: "800",
	vmsdef.ProbedDefinitions["MT$K_PE_1600"]:  "1600",
	vmsdef.ProbedDefinitions["MT$K_GCR_6250"]: "6250",
	vmsdef.ProbedDefinitions["MT$K_BLK_833"]:  "833",
}

// tapeFormatNames are the formats SHOW DEVICE/FULL writes for each MT$K_
// format code: the way a drive packs a PDP-11's or a VAX's bytes on tape.
// VMS 7.1 showed Normal-11 (testdata/tp197's D01); no other has been
// seen, and a code not here is written as its number.
var tapeFormatNames = map[uint32]string{
	vmsdef.ProbedDefinitions["MT$K_NORMAL11"]: "Normal-11",
}

// tapeDensity and tapeFormat are a tape drive's density and format as
// SHOW DEVICE/FULL writes them, from its DEVDEPEND.
func tapeDensity(devDepend uint32) string {
	code := devDepend & mtDensityMask >> mtDensityShift
	if name, ok := tapeDensityNames[code]; ok {
		return name
	}

	return fmt.Sprint(code)
}

func tapeFormat(devDepend uint32) string {
	code := devDepend & mtFormatMask >> mtFormatShift
	if name, ok := tapeFormatNames[code]; ok {
		return name
	}

	return fmt.Sprint(code)
}

// tapeVolumeStatus is the "Volume status:" line's list for a tape drive
// with nothing mounted: "no-unload on dismount", as VMS 7.1 wrote it for
// a loaded drive and an empty one alike, and the parity, odd unless
// DEVDEPEND has MT$M_PARITY (testdata/tp197's D01; what sets the first,
// and "even parity", unconfirmed).
func tapeVolumeStatus(devDepend uint32) string {
	parity := "odd parity"
	if devDepend&mtParity != 0 {
		parity = "even parity"
	}

	return "no-unload on dismount, " + parity
}

// showTapeDeviceFull prints SHOW DEVICE/FULL of a tape drive, as this
// file's comment shows it. The drive is named with its node, as VMS
// names a tape drive, which is available to the cluster (diskName); its
// owner process is the one that allocated it ("SYSTEM", testdata/tp197's
// D02), and its owner and protection its security profile's (the TAPE
// template's S:RWPL,O:RWPL,G:R,W until SET SECURITY says otherwise).
func (c *Context) showTapeDeviceFull(d *iodev.Device) {
	phrases := []string{}
	if typeName, ok := iodev.DeviceTypeName(d.DevClass, d.DevType); ok {
		phrases = append(phrases, "device type "+typeName)
	}

	phrases = append(phrases, "is online")

	if d.Allocated() {
		phrases = append(phrases, "allocated")
	}

	phrases = append(phrases, "file-oriented device", "available to cluster", "error logging is enabled")

	c.Printf("\n")
	c.wrapSentence("Magtape " + c.diskName(d.Name) + ":, " + strings.Join(phrases, ", ") + ".")
	c.Printf("\n")

	owner, ownerUIC, protection := `""`, d.OwnUIC, uint32(diskProtection)
	if ownerUIC == 0 {
		ownerUIC = systemUIC
	}

	if c.RTL != nil {
		p := c.RTL.DeviceProfile(d.Name)
		protection = uint32(p.Protection)

		if d.OwnUIC == 0 {
			ownerUIC = uint32(p.Owner)
		}

		if d.Allocated() {
			if env, found := c.RTL.FindProcess(d.PID); found {
				owner = fmt.Sprintf("%q", env.Process.Name)
			}
		}
	}

	c.vmsRow("Error count", d.ErrCnt, "Operations completed", d.OpCnt)
	c.vmsRow("Owner process", owner, "Owner UIC", c.uicText(ownerUIC))
	c.vmsRow("Owner process ID", fmt.Sprintf("%08X", d.PID), "Dev Prot", protectionText(protection))
	c.vmsRow("Reference count", c.referenceCount(d), "Default buffer size", d.DevBufSize)
	c.vmsRow("Density", tapeDensity(d.DevDepend), "Format", tapeFormat(d.DevDepend))
	c.Printf("\n")
	c.Printf("  Volume status:  %s.\n", tapeVolumeStatus(d.DevDepend))
	c.Printf("\n")
}

// TapeDrivesSetting is the configuration key that says how many tape
// drives STARTUP.COM defines (docs/planning/PHASE-197 - tapes plan and
// containers.md, Decision 4): MUA0: up to MUA(n-1):, 4 when the key is
// unset, none for 0. STARTUP.COM reads it with F$CONFIG; cmd/govax
// checks a value with ParseTapeDrives.
const TapeDrivesSetting = "vax.tape.drives"

// MaxTapeDrives is the most tape drives vax.tape.drives may ask for.
const MaxTapeDrives = 16

// ParseTapeDrives reads vax.tape.drives' value: a number of drives, in
// decimal, from 0 to MaxTapeDrives. It reports false for anything else.
// (DCL's F$INTEGER, which STARTUP.COM reads it with, takes the same.)
func ParseTapeDrives(text string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 0 || n > MaxTapeDrives {
		return 0, false
	}

	return n, true
}

// TapeCapacitySetting is the configuration key that gives a reel's
// capacity when its attach names none (docs/planning/PHASE-198 -
// magtape driver.md, Decision 6): millions of bytes of the reel's file,
// as simh's SET TQn CAPACITY=m counts them, 0 for no end-of-tape marker
// at all. Unset, a reel has a TU81's, rms.DefaultTapeCapacity
// (188,743,680 bytes, simh's own default). cmd/govax checks a value with
// ParseTapeCapacity.
const TapeCapacitySetting = "vax.tape.capacity"

// MaxTapeCapacity is the largest capacity, in millions of bytes, that
// vax.tape.capacity and CONTAINER ATTACH/CAPACITY take: a million
// million bytes, far past any reel.
const MaxTapeCapacity = 1_000_000

// ParseTapeCapacity reads a capacity in millions of bytes, decimal, from
// 0 to MaxTapeCapacity, and gives it as rms.AttachOptions takes one: in
// bytes, or rms.NoTapeCapacity for 0. It reports false for anything
// else.
func ParseTapeCapacity(text string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil || n < 0 || n > MaxTapeCapacity {
		return 0, false
	}

	if n == 0 {
		return rms.NoTapeCapacity, true
	}

	return n * 1_000_000, true
}

// defaultTapeCapacity is a reel's capacity when its attach names none:
// vax.tape.capacity's, or 0 (rms.DefaultTapeCapacity) when the key is
// unset or not a capacity.
func defaultTapeCapacity() int64 {
	if !settings.Exists(TapeCapacitySetting) {
		return 0
	}

	if capacity, ok := ParseTapeCapacity(settings.Get(TapeCapacitySetting)); ok {
		return capacity
	}

	return 0
}
