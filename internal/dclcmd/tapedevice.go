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
// $MTDEF's), the parity its MT$M_PARITY bit. A tape mounted foreign adds
// its volume's lines (showTapeDeviceFull); a labeled tape's are Phase
// 199's.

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

// The $MTDEF bits of DEVDEPEND that a tape's "Volume status:" line
// tells (vmsdef.ProbedDefinitions).
var (
	mtBOT  = vmsdef.ProbedDefinitions["MT$M_BOT"]
	mtEOF  = vmsdef.ProbedDefinitions["MT$M_EOF"]
	mtEOT  = vmsdef.ProbedDefinitions["MT$M_EOT"]
	mtHWL  = vmsdef.ProbedDefinitions["MT$M_HWL"]
	mtLost = vmsdef.ProbedDefinitions["MT$M_LOST"]
)

// tapeVolumeStatus is the "Volume status:" line's list for a tape drive.
// VMS 7.1 wrote "no-unload on dismount" for a drive with nothing mounted,
// loaded or empty, and left it out for a tape mounted without /NOUNLOAD;
// "beginning-of-tape" with DEVDEPEND's MT$M_BOT, "write-locked" with
// MT$M_HWL; and the parity, odd unless DEVDEPEND has MT$M_PARITY
// (testdata/tp197's D01, D03, F03, U01, and W01), and "position lost"
// with MT$M_LOST, after "write-locked" (testdata/drv198's Q01 and R01).
// A labeled volume is "subject to mount verification", after the
// position and before the parity (tp197's I02; its place among
// "write-locked" and "position lost" unconfirmed). The words for
// MT$M_EOF and MT$M_EOT ("end-of-file", "end-of-tape"), and their
// places, are unconfirmed, as are "even parity" and the phrase for a
// mount made /NOUNLOAD.
func tapeVolumeStatus(devDepend uint32, unload, verified bool) string {
	words := []string{}
	if !unload {
		words = append(words, "no-unload on dismount")
	}

	for _, w := range []struct {
		bit  uint32
		word string
	}{
		{mtBOT, "beginning-of-tape"},
		{mtEOF, "end-of-file"},
		{mtEOT, "end-of-tape"},
		{mtHWL, "write-locked"},
		{mtLost, "position lost"},
	} {
		if devDepend&w.bit != 0 {
			words = append(words, w.word)
		}
	}

	if verified {
		words = append(words, "subject to mount verification")
	}

	parity := "odd parity"
	if devDepend&mtParity != 0 {
		parity = "even parity"
	}

	return strings.Join(append(words, parity), ", ")
}

// showTapeDeviceFull prints SHOW DEVICE/FULL of a tape drive, as this
// file's comment shows it. The drive is named with its node, as VMS
// names a tape drive, which is available to the cluster (diskName); its
// owner process is the one that allocated it ("SYSTEM", testdata/tp197's
// D02), and its owner and protection its security profile's (the TAPE
// template's S:RWPL,O:RWPL,G:R,W until SET SECURITY says otherwise).
//
// A tape mounted foreign (docs/planning/PHASE-198 - magtape driver.md,
// subtask 7) is shown as VMS 7.1 showed one (tp197's D03 and W01):
//
//	Magtape SIMVAX$MUA0:, device type TU81, is online, allocated, deallocate on
//	    dismount, mounted foreign, record-oriented device, file-oriented device,
//	    available to cluster, error logging is enabled.
//
//	    Error count                    0    Operations completed                 24
//	    Owner process           "SYSTEM"    Owner UIC                      [SYSTEM]
//	    Owner process ID        0000020E    Dev Prot            S:RWPL,O:RWPL,G:R,W
//	    Reference count                2    Default buffer size                 512
//
//	    Volume label            "      "    Relative volume no.                   0
//	    Record size                    0    Transaction count                     1
//	    Mount status             Process    Mount count                           1
//	    ACP process name              ""
//	    Density                     6250    Format                        Normal-11
//
//	  Volume status:  beginning-of-tape, odd parity.
//
// "software write-locked" follows "mounted foreign" for a mount that
// can't write, and the drive is "record-oriented" from its first
// foreign mount on (tp197's U01).
func (c *Context) showTapeDeviceFull(d *iodev.Device) {
	m, mounted := c.Mounts.TapeMounted(d.Name)

	phrases := []string{}
	if typeName, ok := iodev.DeviceTypeName(d.DevClass, d.DevType); ok {
		phrases = append(phrases, "device type "+typeName)
	}

	phrases = append(phrases, "is online")

	if d.Allocated() {
		phrases = append(phrases, "allocated")

		if d.AllocMode == mountAllocationMode {
			phrases = append(phrases, "deallocate on dismount")
		}
	}

	if mounted {
		if m.Foreign {
			phrases = append(phrases, "mounted foreign")
		} else {
			phrases = append(phrases, "mounted")
		}

		if !m.Writable {
			phrases = append(phrases, "software write-locked")
		}
	}

	if d.DevChar&devCharRecord != 0 {
		phrases = append(phrases, "record-oriented device")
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

	// A labeled volume's protection is the device's while it is
	// mounted: VMS 7.1 showed S:RWPL,O:RWPL,G:RWPL,W:RWPL for a volume
	// without a VOL2 (testdata/tp197's I02).
	if mounted && m.Labeled() {
		protection = uint32(m.Protection)
	}

	// A mounted volume's owner is the volume's, when it has one: a
	// labeled volume's (testdata/ans199's P01 and P03), or the owner
	// that BACKUP's mount gave a foreign one (/BY_OWNER, testdata/bck201's
	// W05), as $GETDVI's OWNUIC is.
	if mounted && m.VolumeOwner != 0 {
		ownerUIC = m.VolumeOwner
	}

	c.vmsRow("Error count", d.ErrCnt, "Operations completed", d.OpCnt)
	c.vmsRow("Owner process", owner, "Owner UIC", c.uicText(ownerUIC))
	c.vmsRow("Owner process ID", fmt.Sprintf("%08X", d.PID), "Dev Prot", protectionText(protection))
	c.vmsRow("Reference count", c.referenceCount(d), "Default buffer size", d.DevBufSize)

	if mounted {
		// A foreign tape's label is the one MOUNT was given, padded to
		// an ANSI label's six characters (testdata/drv198's M01), its
		// relative volume 0 and its ACP none; a labeled volume's is
		// VOL1's, the volume of its set now loaded, and its ACP the
		// drive's (testdata/tp197's I02; the relative volume past the
		// first unconfirmed).
		volume, acp := 0, `""`
		if m.Labeled() {
			volume, acp = max(m.Relative, 1), fmt.Sprintf("%q", tapeACPName(d.Name))
		}

		c.Printf("\n")
		c.vmsRow("Volume label", fmt.Sprintf("%q", fmt.Sprintf("%-6s", m.Loaded())), "Relative volume no.", volume)
		c.vmsRow("Record size", d.RecSize, "Transaction count", 1)
		c.vmsRow("Mount status", mountStatus(m.Owner.Kind), "Mount count", 1)
		c.Printf("    %s%*s\n", "ACP process name", 32-len("ACP process name"), acp)
	}

	c.vmsRow("Density", tapeDensity(d.DevDepend), "Format", tapeFormat(d.DevDepend))
	c.Printf("\n")
	c.Printf("  Volume status:  %s.\n", tapeVolumeStatus(d.DevDepend, mounted && !m.NoUnload, mounted && m.Labeled()))
	c.Printf("\n")
}

// tapeACPName is the name SHOW DEVICE/FULL gives the ACP process of a
// labeled tape mounted on the drive device: its unit's name and "AACP",
// as VMS 7.1 named MUA0:'s MUA0AACP (testdata/tp197's I02; the other
// units' names, and what the name means, unconfirmed). govax has no ACP
// processes: its tape ACP runs in the process that calls it.
func tapeACPName(device string) string {
	name := strings.TrimSuffix(strings.TrimPrefix(device, "_"), ":")
	if i := strings.LastIndexByte(name, '$'); i >= 0 {
		name = name[i+1:]
	}

	return name + "AACP"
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
