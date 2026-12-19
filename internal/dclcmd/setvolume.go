package dclcmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// SET VOLUME (docs/planning/PHASE-194 - SET VOLUME.md): a mounted
// volume's home block, every copy rewritten, and the mount's own state,
// as VMS 7.1 VAX's SET VOLUME changed them (testdata/vol194).
//
//	SET VOLUME device-name[:][,...]
//
// Every qualifier's value is checked before any device is looked at, a
// bad one ending the command with SET's SYNTAX (and VALERR for a number
// out of range). Then each device is tried in turn and reported:
//
//	%SET-I-MODIFIED, _DUA2: modified                    (with /LOG)
//	%SET-E-NOTMOD, DUA3: not modified                   (nothing mounted)
//	-SYSTEM-F-DEVNOTMOUNT, device is not mounted
//	%SET-E-NOTSET, error modifying _DUA2:               (refused)
//	-RMS-E-PRV, insufficient privilege or file protection violation
//
// and $STATUS is the first device's (C01: DUA2:,DUA3: left MODIFIED,
// DUA3:,DUA2: NOTMOD). Where each value goes:
//
//   - the home block: LABEL, OWNER_UIC, PROTECTION, FILE_PROTECTION,
//     EXTENSION, ACCESSED, WINDOWS, RETENTION, USER_NAME, and the
//     characteristics DATA_CHECK, ERASE_ON_DELETE, and HIGHWATER_MARKING;
//   - SECURITY.SYS's profile too: OWNER_UIC and PROTECTION (not LABEL);
//   - the mount only: MOUNT_VERIFICATION, UNLOAD, SUBSYSTEM, and
//     WRITETHROUGH, gone at the next mount;
//   - nothing: REBUILD, govax keeping no caches to rebuild.

// SetVolumeOptions are SET VOLUME's parameters and qualifiers, as DCL
// parsed them. A Has field says the qualifier was given; its value
// field is "" when it was given without one.
type SetVolumeOptions struct {
	Devices []string

	Accessed    string
	HasAccessed bool

	// DataCheck is /DATA_CHECK's keywords (none: WRITE); NoDataCheck
	// is /NODATA_CHECK.
	DataCheck                 []string
	HasDataCheck, NoDataCheck bool

	Extension    string
	HasExtension bool

	FileProtection    string
	HasFileProtection bool

	Label    string
	HasLabel bool

	Owner    string
	HasOwner bool

	Protection    string
	HasProtection bool

	Rebuild    string
	HasRebuild bool

	Retention    []string
	HasRetention bool

	UserName    string
	HasUserName bool

	Windows    string
	HasWindows bool

	// The negatable switches: each is nil when not given, else whether
	// it was given positive.
	EraseOnDelete     *bool
	HighwaterMarking  *bool
	MountVerification *bool
	Subsystem         *bool
	Unload            *bool
	Writethrough      *bool

	Log bool
}

// SET VOLUME's statuses: SET's messages 53 (MODIFIED, VMS 7.1's
// %X107781AB), 36 (NOTMOD, %X10778122), and 17 (NOTSET, %X1077808A), and
// the shared SYNTAX and VALERR at severity E (%X107710FA). The probe's
// logs give their values (testdata/vol194's B and C cases).
var (
	setVolNotMod = setStatus("", 36, 2)
	setVolNotSet = setStatus("", 17, 2)
	setVolSyntax = setStatus("SYNTAX", 0, 2)
	setVolValErr = setStatus("VALERR", 0, 2)
)

// The other statuses SET VOLUME shows.
var (
	ssDevNotMount = vmsdef.Symbols["SS$_DEVNOTMOUNT"]
	rmsWLK        = vmsdef.Symbols["RMS$_WLK"]
)

// The home block's limits and SET VOLUME's defaults for a qualifier
// given without a value: the DCL Dictionary's, but /EXTENSION's 5, VMS
// 7.1's (testdata/vol194's B05), where the Dictionary says 0.
const (
	maxLabel           = 12
	defaultExtension   = 5
	defaultAccessed    = 3
	defaultWindows     = 7
	minWindows         = 7
	maxWindows         = 80
	retentionWeekTicks = 7 * 86400 * vmsdef.TicksPerSecond
)

// volumeChange is SET VOLUME's options read and checked: what each
// device is to be given.
type volumeChange struct {
	o SetVolumeOptions

	label      string
	owner      security.UIC
	extension  uint16
	accessed   uint8
	windows    uint8
	userName   string
	retainMin  int64
	retainMax  int64
	dataSet    uint16 // characteristics bits /DATA_CHECK sets
	dataClear  uint16 // and clears
	protection protectionChange
	fileProt   protectionChange
}

// protectionChange is a protection code given for some of the four
// categories: mask's nibbles are the ones given, and value their fields.
type protectionChange struct {
	mask, value uint16
}

// apply is p with the change's categories replaced.
func (pc protectionChange) apply(p uint16) uint16 {
	return p&^pc.mask | pc.value&pc.mask
}

// SetVolume is SET VOLUME.
func (c *Context) SetVolume(o SetVolumeOptions) error {
	if c.Mounts == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	// A bad value is SET's own message, shown by SET, so $STATUS has the
	// inhibit bit (B01's %X107710FA).
	ch, err := c.readVolumeChange(o)
	if err != nil {
		var cond vmserrors.ConditionError
		if errors.As(err, &cond) && cond.Status == setVolSyntax {
			c.Printf("%%%s\n", cond.Text)

			return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: cond.Status | stsInhibitMsg, Text: cond.Text})
		}

		return err
	}

	// No qualifier at all changes nothing and says nothing (B15).
	if !ch.anything() && !o.Log {
		return nil
	}

	// /ACCESSED is the operator's, checked before any device (E01, E02:
	// the owner was refused it too).
	if o.HasAccessed && !c.volumeCredentials().Has(security.PrivOPER) {
		return statusFailure(vmsdef.Symbols["SS$_NOOPER"])
	}

	// /SUBSYSTEM needs SECURITY (the DCL Dictionary; unconfirmed, the
	// probe's SYSTEM having every privilege).
	if o.Subsystem != nil && !c.volumeCredentials().Has(security.PrivSECURITY) {
		return vmserrors.New(vmserrors.SS_NOPRIV)
	}

	// Every device is tried; $STATUS is the first one's (C01).
	status := uint32(0)

	for i, text := range o.Devices {
		st := c.setOneVolume(ch, strings.ToUpper(strings.TrimSpace(text)))
		if i == 0 {
			status = st
		}
	}

	if status&1 == 0 {
		return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: "SET failed"})
	}

	// /LOG's MODIFIED is the command's $STATUS (B01); without /LOG the
	// status is SS$_NORMAL (unconfirmed: the probe's changes without
	// /LOG didn't show theirs).
	if status == setDirModified {
		return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: "SET succeeded"})
	}

	return nil
}

// volumeCredentials are the process's credentials.
func (c *Context) volumeCredentials() security.Credentials {
	if c.ContainerSession != nil {
		return c.ContainerSession.Identity()
	}

	return security.SystemCredentials()
}

// setOneVolume makes ch's changes to the volume on the device text
// names, reports them, and returns the device's status.
func (c *Context) setOneVolume(ch *volumeChange, text string) uint32 {
	physical, err := rms.PhysicalDevice(c.Logicals, text)

	// No such device: a warning, then NOTMOD as for a device with
	// nothing mounted (C01's DUA9:).
	if err != nil || !c.driveExists(physical) {
		c.Printf("%%%s\n", ConditionLine(ssNoSuchDev)[1:])

		return c.volumeNotModified(text)
	}

	// Nothing mounted, or not a disk (NL:, a terminal): NOTMOD, the
	// device as typed (C01).
	if _, mounted := c.Mounts.Home(physical); !mounted {
		return c.volumeNotModified(text)
	}

	shown := "_" + physical + ":"

	if ch.anything() {
		may, err := c.Mounts.MaySetVolume(c.volumeCredentials(), physical)
		if err != nil || !may {
			return c.volumeNotSet(shown, rmsPRV)
		}
	}

	if ch.homeBlock() {
		if err := c.Mounts.SetVolume(physical, ch.changeHome(physical, c)); err != nil {
			return c.volumeFailure(shown, err)
		}
	}

	if ch.o.HasOwner || ch.o.HasProtection {
		home, _ := c.Mounts.VolumeHomeBlock(physical)

		err := c.Mounts.SetVolumeProfile(physical, func(p *ondisk.VolumeProfile) {
			p.SetOwner(home.VolumeOwner)
			p.SetProtection(home.Protection)
		})
		if err != nil {
			return c.volumeFailure(shown, err)
		}
	}

	if ch.mountState() {
		_ = c.Mounts.SetMountState(physical, ch.changeState)
	}

	if ch.o.Log {
		c.Printf("%%SET-I-MODIFIED, %s modified\n", shown)

		return setDirModified
	}

	return ssNormal
}

// volumeNotModified reports NOTMOD for the device as typed.
func (c *Context) volumeNotModified(text string) uint32 {
	c.Printf("%%SET-E-NOTMOD, %s not modified\n%s\n", text, ConditionLine(ssDevNotMount))

	return setVolNotMod
}

// volumeNotSet reports NOTSET for shown, the reason on the line under it.
func (c *Context) volumeNotSet(shown string, reason uint32) uint32 {
	c.Printf("%%SET-E-NOTSET, error modifying %s\n%s\n", shown, ConditionLine(reason))

	return setVolNotSet
}

// volumeFailure reports a change rms refused: a volume mounted /NOWRITE
// is RMS's WLK (C02), anything else the volume's write failing.
func (c *Context) volumeFailure(shown string, err error) uint32 {
	var locked *rms.VolumeWriteLockedError
	if errors.As(err, &locked) {
		return c.volumeNotSet(shown, rmsWLK)
	}

	var notMounted *rms.NotMountedError
	if errors.As(err, &notMounted) {
		return c.volumeNotModified(shown)
	}

	return c.volumeNotSet(shown, vmsdef.Symbols["SS$_WRITERR"])
}

// anything reports whether ch changes anything at all.
func (ch *volumeChange) anything() bool {
	return ch.homeBlock() || ch.mountState() || ch.o.HasRebuild
}

// homeBlock reports whether ch changes the home block.
func (ch *volumeChange) homeBlock() bool {
	o := ch.o

	return o.HasAccessed || o.HasDataCheck || o.NoDataCheck || o.HasExtension || o.HasFileProtection ||
		o.HasLabel || o.HasOwner || o.HasProtection || o.HasRetention || o.HasUserName || o.HasWindows ||
		o.EraseOnDelete != nil || o.HighwaterMarking != nil
}

// mountState reports whether ch changes the mount's state.
func (ch *volumeChange) mountState() bool {
	o := ch.o

	return o.MountVerification != nil || o.Subsystem != nil || o.Unload != nil || o.Writethrough != nil
}

// changeHome is the home block change for the volume on physical.
func (ch *volumeChange) changeHome(physical string, c *Context) func(h *ondisk.HomeBlock) {
	o := ch.o

	return func(h *ondisk.HomeBlock) {
		if o.HasLabel {
			h.VolumeName = ch.label
		}

		if o.HasOwner {
			h.VolumeOwner = ondisk.Uic{Group: uint16(ch.owner.Group()), Member: uint16(ch.owner.Member())}
		}

		if o.HasProtection {
			h.Protection = ch.protection.apply(h.Protection)
		}

		if o.HasFileProtection {
			h.FileProtection = ch.fileProt.apply(h.FileProtection)
		}

		if o.HasExtension {
			h.DefaultExtendSize = ch.extension
		}

		if o.HasAccessed {
			h.DirectoryPreAccessLimit = ch.accessed
		}

		if o.HasWindows {
			h.WindowSize = ch.windows
		}

		if o.HasUserName {
			h.OwnerName = ch.userName
		}

		if o.HasRetention {
			h.RetentionMin = vmsTime(ch.retainMin)
			h.RetentionMax = vmsTime(ch.retainMax)
		}

		h.VolumeCharacteristics = h.VolumeCharacteristics&^ch.dataClear | ch.dataSet

		if o.EraseOnDelete != nil {
			h.VolumeCharacteristics = setBit(h.VolumeCharacteristics, ondisk.VchErase, *o.EraseOnDelete)
		}

		if o.HighwaterMarking != nil {
			h.VolumeCharacteristics = setBit(h.VolumeCharacteristics, ondisk.VchNoHighWater, !*o.HighwaterMarking)
		}
	}
}

// changeState is the mount's state change.
func (ch *volumeChange) changeState(s *rms.VolumeState) {
	o := ch.o

	if o.MountVerification != nil {
		s.MountVerification = *o.MountVerification
	}

	if o.Unload != nil {
		s.NoUnload = !*o.Unload
	}

	if o.Subsystem != nil {
		s.Subsystem = *o.Subsystem
	}

	if o.Writethrough != nil {
		s.Writethrough = *o.Writethrough
	}
}

// setBit is v with bit set or cleared.
func setBit(v, bit uint16, on bool) uint16 {
	if on {
		return v | bit
	}

	return v &^ bit
}

// readVolumeChange reads and checks SET VOLUME's values, every one
// before any device is looked at (C01: a bad value among good ones
// changed nothing).
func (c *Context) readVolumeChange(o SetVolumeOptions) (*volumeChange, error) {
	ch := &volumeChange{o: o}

	if o.HasLabel {
		label := strings.ToUpper(strings.TrimSpace(o.Label))
		if label == "" || len(label) > maxLabel {
			return nil, volumeSyntax(o.Label)
		}

		ch.label = label
	}

	if o.HasUserName {
		name := strings.TrimSpace(o.UserName)
		if name == "" && c.RTL != nil {
			name = c.RTL.Process.Username
		}

		if len(name) > maxLabel {
			return nil, volumeSyntax(o.UserName)
		}

		ch.userName = strings.ToUpper(name)
	}

	if o.HasOwner {
		ch.owner = c.volumeCredentials().UIC

		if strings.TrimSpace(o.Owner) != "" {
			uic, err := security.ParseUIC(o.Owner, c.identifierLookup())
			if err != nil {
				return nil, volumeSyntax(o.Owner)
			}

			ch.owner = uic
		}
	}

	var err error

	if o.HasProtection {
		if ch.protection, err = readProtectionChange(o.Protection, "RWCD"); err != nil {
			return nil, volumeSyntax(o.Protection)
		}
	}

	if o.HasFileProtection {
		if ch.fileProt, err = readProtectionChange(o.FileProtection, "RWED"); err != nil {
			return nil, volumeSyntax(o.FileProtection)
		}
	}

	if o.HasExtension {
		n, err := volumeNumber(o.Extension, 0, 0xFFFF, defaultExtension)
		if err != nil {
			return nil, err
		}

		ch.extension = uint16(n)
	}

	if o.HasAccessed {
		n, err := volumeNumber(o.Accessed, 0, 0xFF, defaultAccessed)
		if err != nil {
			return nil, err
		}

		ch.accessed = uint8(n)
	}

	if o.HasWindows {
		n, err := volumeNumber(o.Windows, minWindows, maxWindows, defaultWindows)
		if err != nil {
			return nil, err
		}

		ch.windows = uint8(n)
	}

	if o.HasRetention {
		if ch.retainMin, ch.retainMax, err = readRetention(o.Retention); err != nil {
			return nil, err
		}
	}

	if o.HasDataCheck || o.NoDataCheck {
		if ch.dataSet, ch.dataClear, err = readDataCheck(o); err != nil {
			return nil, err
		}
	}

	if o.HasRebuild {
		if r := strings.ToUpper(strings.TrimSpace(o.Rebuild)); r != "" && !strings.HasPrefix("FORCE", r) {
			return nil, volumeSyntax(o.Rebuild)
		}
	}

	return ch, nil
}

// volumeSyntax is SET's "%SET-E-SYNTAX, error parsing 'text'", with the
// secondary statuses' lines, as SET VOLUME's error (B01, B05).
func volumeSyntax(text string, secondary ...uint32) error {
	lines := []string{"SET-E-SYNTAX, error parsing '" + strings.TrimSpace(text) + "'"}
	for _, s := range secondary {
		lines = append(lines, ConditionLine(s))
	}

	return vmserrors.ConditionError{Status: setVolSyntax, Text: strings.Join(lines, "\n")}
}

// volumeNumber reads a qualifier's decimal value, def for none, lo to
// hi; out of range is SYNTAX over VALERR (B05 to B07).
func volumeNumber(text string, lo, hi, def int) (int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return def, nil
	}

	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, volumeSyntax(text)
	}

	if n < lo || n > hi {
		return 0, volumeSyntax(text, setVolValErr)
	}

	return n, nil
}

// readProtectionChange reads a protection code in letters (a volume's
// RWCD, a file's RWED), noting which categories it gives.
func readProtectionChange(text, letters string) (protectionChange, error) {
	// Parsed over no restriction and over every restriction, a category
	// not given keeps the base's field, so the fields equal in both are
	// the ones given.
	open, err := security.ParseProtectionLetters(text, 0, letters)
	if err != nil {
		return protectionChange{}, err
	}

	closed, err := security.ParseProtectionLetters(text, 0xFFFF, letters)
	if err != nil {
		return protectionChange{}, err
	}

	var mask uint16

	for i := range 4 {
		field := uint16(0xF) << (4 * i)
		if uint16(open)&field == uint16(closed)&field {
			mask |= field
		}
	}

	return protectionChange{mask: mask, value: uint16(open)}, nil
}

// readRetention reads /RETENTION=(min[,max]), VMS delta times, as ticks:
// with no maximum, the smaller of twice the minimum and the minimum and
// a week (the DCL Dictionary; B08's 3- is 6-); 0 clears both.
func readRetention(values []string) (minimum, maximum int64, err error) {
	if len(values) == 0 || len(values) > 2 {
		return 0, 0, volumeSyntax(strings.Join(values, ","))
	}

	if strings.TrimSpace(values[0]) == "0" && len(values) == 1 {
		return 0, 0, nil
	}

	minimum, ok := parseVolumeDelta(values[0])
	if !ok {
		return 0, 0, volumeSyntax(values[0])
	}

	maximum = min(2*minimum, minimum+retentionWeekTicks)

	if len(values) == 2 {
		if maximum, ok = parseVolumeDelta(values[1]); !ok {
			return 0, 0, volumeSyntax(values[1])
		}
	}

	return minimum, maximum, nil
}

// parseVolumeDelta reads a VMS delta time, [dddd-][hh[:mm[:ss[.cc]]]],
// as ticks.
func parseVolumeDelta(text string) (int64, bool) {
	text = strings.TrimSpace(text)

	days, clock := "", text
	if d, rest, ok := strings.Cut(text, "-"); ok {
		days, clock = d, rest
	}

	var ticks int64

	if days != "" {
		n, err := strconv.Atoi(days)
		if err != nil || n < 0 || n > 9999 {
			return 0, false
		}

		ticks = int64(n) * 86400 * vmsdef.TicksPerSecond
	}

	if clock == "" {
		return ticks, true
	}

	whole, hundredths, _ := strings.Cut(clock, ".")
	units := []int64{3600, 60, 1}

	for i, part := range strings.Split(whole, ":") {
		if i >= len(units) {
			return 0, false
		}

		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return 0, false
		}

		ticks += int64(n) * units[i] * vmsdef.TicksPerSecond
	}

	if hundredths != "" {
		n, err := strconv.Atoi(hundredths)
		if err != nil || n < 0 || n > 99 {
			return 0, false
		}

		ticks += int64(n) * vmsdef.TicksPerSecond / 100
	}

	return ticks, true
}

// vmsTime is a delta time of ticks as the home block keeps it: negative.
func vmsTime(ticks int64) vmstime.VMSTime {
	return vmstime.VMSTime(-ticks)
}

// readDataCheck reads /DATA_CHECK's keywords: the characteristics bits
// they set and clear. None is WRITE alone, leaving READ (B09: /DATA_CHECK
// after nothing gave %X0002, =READ after it %X0003); /NODATA_CHECK
// clears both (unconfirmed).
func readDataCheck(o SetVolumeOptions) (set, clear uint16, err error) {
	if o.NoDataCheck {
		return 0, ondisk.VchReadCheck | ondisk.VchWriteCheck, nil
	}

	if len(o.DataCheck) == 0 {
		return ondisk.VchWriteCheck, 0, nil
	}

	for _, k := range o.DataCheck {
		word := strings.ToUpper(strings.TrimSpace(k))
		neg := strings.HasPrefix(word, "NO")
		word = strings.TrimPrefix(word, "NO")

		var bit uint16

		switch {
		case word != "" && strings.HasPrefix("READ", word):
			bit = ondisk.VchReadCheck
		case word != "" && strings.HasPrefix("WRITE", word):
			bit = ondisk.VchWriteCheck
		default:
			return 0, 0, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, strings.ToUpper(k))
		}

		if neg {
			clear |= bit
		} else {
			set |= bit
		}
	}

	return set, clear, nil
}

// volumeDeltaText is a retention period, ticks of a delta time, as SHOW
// DEVICE/FULL writes it: "3-00:00:00.00".
func volumeDeltaText(ticks int64) string {
	if ticks < 0 {
		ticks = -ticks
	}

	hundredths := ticks / (vmsdef.TicksPerSecond / 100)
	secs := hundredths / 100

	return fmt.Sprintf("%d-%02d:%02d:%02d.%02d", secs/86400, secs/3600%24, secs/60%60, secs%60, hundredths%100)
}
