package dclcmd

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/tucats/govax/internal/ansilabel"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// INITIALIZE of a tape (docs/planning/PHASE-199 - ANSI tape volumes.md,
// subtask 2).
//
// INITIALIZE device label writes a new ANSI volume over the reel in a
// tape drive: VOL1 with the label, VMS's VOL2 when /PROTECTION gives the
// volume a protection, and the empty file VMS puts on every volume it
// initializes (rms.InitializeTape), as VMS 7.1 wrote them
// (testdata/tp197's I01 and first.tap). VMS said nothing.
//
// INITIALIZE reads the reel first, to see whether its volume may be
// overwritten, unless /OVERRIDE=(ACCESSIBILITY,EXPIRATION) says not to
// look (the DCL Dictionary's INITIALIZE: "this qualifier ensures that
// the INITIALIZE command does not attempt to verify any labels"). A
// blank reel, or one that isn't labeled, may always be written. On a
// labeled one, in order:
//
//   - a VOL1 accessibility character other than a space and VMS's
//     protected volume's 1 needs /OVERRIDE=ACCESSIBILITY, else
//     %INIT-F-FILACCERR, as VMS 7.1 said even to SYSTEM
//     (testdata/ans199's C01);
//   - a protected volume (one with a VOL2) needs the caller to be its
//     owner, or to have write access by its protection, or VOLPRO or
//     BYPASS, else %INIT-F-NOBYPASS, as VMS 7.1 said to a stranger
//     without privileges (ans199's P02; which privileges pass is
//     unconfirmed);
//   - a first file that hasn't expired (its expiration date, the
//     volume's, after today) needs /OVERRIDE=EXPIRATION, else
//     %INIT-F-FILNOTEXP.
//
// /OVERRIDE=ACCESSIBILITY and EXPIRATION need VOLPRO or the volume's
// ownership, as the Dictionary says (INIT-F-NOVOLPRO, unconfirmed). The
// order is unconfirmed.

// InitializeOptions are INITIALIZE device label's qualifiers.
type InitializeOptions struct {
	// Density is /DENSITY in bits per inch, 0 for DEFAULT, when
	// HasDensity.
	Density    uint32
	HasDensity bool

	// Erase is /ERASE: the reel erased before the labels are written.
	// Interchange is /INTERCHANGE: no VOL2.
	Erase, Interchange bool

	// Label is /LABEL's options: OWNER_IDENTIFIER and
	// VOLUME_ACCESSIBILITY, each "KEYWORD:value" (or "KEYWORD=value").
	Label []string

	// Override is /OVERRIDE's keywords by their full names
	// (ACCESSIBILITY, EXPIRATION, OWNER_IDENTIFIER).
	Override []string

	// Owner is /OWNER_UIC when HasOwner; Protection /PROTECTION's code
	// ("S:RW,O:RW,G:R,W"), the categories it leaves out taken from the
	// process's default protection, by the DCL Dictionary, when
	// HasProtection.
	Owner         uint32
	HasOwner      bool
	Protection    string
	HasProtection bool

	// Disk is the qualifiers only a disk takes (initdisk.go); a tape's
	// INITIALIZE ignores them, as it ignores a diskette's density.
	Disk DiskInitializeOptions
}

// initializeOperations are the operations VMS 7.1's INITIALIZE counted
// on a TU81 (testdata/tp197: OPCNT from 26, after D03's DISMOUNT/NOUNLOAD
// of a foreign mount, to 44 after I01).
const initializeOperations = 18

// maxTapeLabel is a tape volume's label's longest, 6 characters.
const maxTapeLabel = 6

// overrides reports whether o's /OVERRIDE has keyword.
func (o InitializeOptions) overrides(keyword string) bool {
	return slices.Contains(o.Override, keyword)
}

// initializeTape is INITIALIZE of the tape drive d, named physical, as
// this file's comment describes, its reel known to be there.
func (c *Context) initializeTape(d *iodev.Device, physical, label string, o InitializeOptions) error {
	if len(label) > maxTapeLabel {
		return mountFailure(vmserrors.INIT_MTLBLLONG)
	}

	if err := c.mayUseDevice(physical, vmserrors.INIT_NOPRIV); err != nil {
		return err
	}

	if tape, ok := c.Mounts.Tape(physical); ok && tape.WriteLocked() {
		return mountFailure(vmserrors.INIT_WRITLCK)
	}

	if _, known := tapeDensityCodes[o.Density]; o.HasDensity && !known {
		return vmserrors.New(vmserrors.SS_BADPARAM)
	}

	opts := rms.TapeInitOptions{Label: label, Interchange: o.Interchange, Erase: o.Erase, Today: c.today()}

	for _, item := range o.Label {
		keyword, value := item, ""
		if i := strings.IndexAny(item, ":="); i >= 0 {
			keyword, value = item[:i], item[i+1:]
		}

		keyword = strings.ToUpper(strings.TrimSpace(keyword))
		value = strings.ToUpper(strings.Trim(strings.TrimSpace(value), `"`))

		switch {
		case keyword != "" && strings.HasPrefix("OWNER_IDENTIFIER", keyword):
			opts.Owner = value
		case keyword != "" && strings.HasPrefix("VOLUME_ACCESSIBILITY", keyword):
			if value != "" {
				opts.Accessibility = value[0]
			}
		default:
			return vmserrors.New(vmserrors.SS_BADPARAM)
		}
	}

	if o.HasProtection {
		opts.Protected = true
		opts.OwnerUIC = c.processUIC()

		if o.HasOwner {
			opts.OwnerUIC = o.Owner
		}

		base := security.Protection(security.NoAccess)
		if c.RTL != nil && c.RTL.Process != nil {
			base = security.Protection(c.RTL.Process.DefaultProtection)
		}

		p, err := security.ParseProtection(o.Protection, base)
		if err != nil {
			return vmserrors.New(vmserrors.SS_BADPARAM)
		}

		// The system and the owner always have read and write access to a
		// tape (the Dictionary's /PROTECTION).
		for _, cat := range []security.Category{security.System, security.Owner} {
			p = p.With(cat, p.Allows(cat)|security.Read|security.Write)
		}

		opts.Protection = uint16(p)
	}

	d.OpCnt += initializeOperations

	if !o.overrides("ACCESSIBILITY") || !o.overrides("EXPIRATION") {
		if err := c.mayOverwriteTape(physical, o); err != nil {
			return err
		}
	} else if err := c.tapeOverridePrivilege(nil); err != nil {
		return err
	}

	err := c.Mounts.InitializeTape(physical, opts)

	if c.RTL != nil {
		c.RTL.UpdateTapeDevice(physical)
	}

	switch {
	case err == nil:
		// The drive's default buffer size is a labeled volume's again,
		// 2048, as VMS 7.1's was after INITIALIZE, its characteristics
		// left as the last mount left them (testdata/tp197's I01: a
		// record-oriented device still, after D03's foreign mount).
		d.DevBufSize = labeledBlockSize

		if c.RTL != nil {
			c.RTL.UpdateTapeDevice(physical)
		}

		return c.normalStatus(nil)
	case errors.Is(err, rms.ErrTapeWriteLocked):
		return mountFailure(vmserrors.INIT_WRITLCK)
	case errors.Is(err, rms.ErrTapeNotLoaded):
		return statusFailure(ssMedOfl)
	case errors.Is(err, rms.ErrMounted):
		return statusFailure(ssDevMount)
	}

	return vmserrors.Wrap(vmserrors.CLI_INITFAIL, err, physical)
}

// mayOverwriteTape reads the labels of the reel in physical's drive and
// decides whether INITIALIZE, with o's overrides, may write over its
// volume, as this file's comment says.
func (c *Context) mayOverwriteTape(physical string, o InitializeOptions) error {
	labels, err := c.Mounts.ReadTapeLabels(physical)
	if err != nil {
		return vmserrors.Wrap(vmserrors.CLI_INITFAIL, err, physical)
	}

	if !labels.Labeled() {
		return nil
	}

	if o.overrides("ACCESSIBILITY") || o.overrides("EXPIRATION") {
		if err := c.tapeOverridePrivilege(labels.Protection); err != nil {
			return err
		}
	}

	if lockedTapeVolume(*labels.Volume) && !o.overrides("ACCESSIBILITY") {
		return mountFailure(vmserrors.INIT_FILACCERR)
	}

	if !c.mayWriteTapeVolume(labels.Protection) {
		return mountFailure(vmserrors.INIT_NOBYPASS)
	}

	if first := labels.First; first != nil && c.today().Before(first.Expires) && !o.overrides("EXPIRATION") {
		return mountFailure(vmserrors.INIT_FILNOTEXP)
	}

	return nil
}

// mayWriteTapeVolume reports whether the caller may write over a tape
// volume whose VOL2 is vol2 (nil for none): any volume without one, a
// protected one the caller owns or may write by its protection, or any
// with VOLPRO.
func (c *Context) mayWriteTapeVolume(vol2 *ansilabel.Volume2) bool {
	if vol2 == nil || vol2.OwnerFor(c.processUIC()) == c.processUIC() {
		return true
	}

	p := security.Profile{Owner: security.UIC(vol2.OwnerFor(c.processUIC())), Protection: security.Protection(vol2.Protection)}
	if c.RTL != nil && security.Check(c.credentials(), p, security.Write).Granted {
		return true
	}

	return c.RTL == nil || c.RTL.CommandPrivilege("INITIALIZE") == 0
}

// tapeOverridePrivilege is the check /OVERRIDE=ACCESSIBILITY and
// EXPIRATION make: VOLPRO, or the ownership of the volume whose VOL2 is
// vol2 (nil for none, which no one owns).
func (c *Context) tapeOverridePrivilege(vol2 *ansilabel.Volume2) error {
	if c.RTL == nil || c.ownsTapeVolume(vol2) || c.RTL.CommandPrivilege("INITIALIZE") == 0 {
		return nil
	}

	return mountFailure(vmserrors.INIT_NOVOLPRO)
}

// today is the system's date, as a tape label keeps it.
func (c *Context) today() ansilabel.Date {
	if now := c.now(); now != 0 {
		return ansilabel.DateOf(vmsdef.GoTime(now))
	}

	return ansilabel.DateOf(time.Now())
}
