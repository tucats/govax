package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET SECURITY/CLASS=VOLUME (docs/planning/PHASE-194 - SET VOLUME.md,
// Decision 8): a mounted volume's owner, protection, and ACL, written to
// its home block and to SECURITY.SYS. VMS 7.1 said nothing on success
// and left $STATUS %X00000001, and refused a process without control of
// the volume with a bare %SYSTEM-F-NOPRIV (testdata/vol194's E and G
// cases).

// isVolumeClass reports whether class (/CLASS's value) names the VOLUME
// class, whole or abbreviated.
func isVolumeClass(class string) bool {
	class = strings.ToUpper(strings.TrimSpace(class))

	return class != "" && strings.HasPrefix("VOLUME", class)
}

// setVolumeSecurity is SET SECURITY/CLASS=VOLUME device[,...]: each
// device's volume changed as the options say, through corevms's
// ChangeVolumeSecurity (control of the volume, and the alarm). The file
// selection qualifiers and /LIKE have no volume to select or copy, and
// /PROFILE=DEFAULT no template: CLI-W-CONFLICT (unconfirmed).
func (c *Context) setVolumeSecurity(opts SecurityOptions) error {
	if opts.Like != "" || opts.Default || len(opts.Selection.Exclude) > 0 || opts.Selection.ByOwner != nil {
		return vmserrors.New(vmserrors.CLI_CONFLICT)
	}

	ch := &securityChange{opts: opts, names: rightsNames{c}, access: security.VolumeAccessNames, letters: security.VolumeLetters}
	if c.RTL != nil {
		ch.creds = c.RTL.Credentials()
	}

	if err := ch.read(c); err != nil {
		return err
	}

	if c.RTL == nil {
		return vmserrors.New(vmserrors.SS_NOSUCHDEV)
	}

	report := &securityReport{c: c}

	for _, spec := range opts.Files {
		var missing []byte

		label, err := c.RTL.ChangeVolumeSecurity(spec, func(s *corevms.DeviceSecurity) error {
			var ok bool

			missing, ok = ch.changeDevice(s)
			if !ok {
				return errACEMissing
			}

			return nil
		})

		shown := strings.ToUpper(strings.TrimSpace(spec))

		var locked *rms.VolumeWriteLockedError

		switch {
		case errors.Is(err, errACEMissing):
			report.message(setNoSuchACE, "SET-W-NOSUCHACE, ACE for object "+shown+", does not exist")
			c.Printf("    %s\n", security.FormatACE(missing, ch.names, ch.access))
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+shown)
		case errors.As(err, &locked):
			// A volume mounted /NOWRITE (unconfirmed: not probed).
			return queueCondition(vmsdef.Symbols["SS$_WRITLCK"])
		case err != nil:
			return queueFailure(err)
		case opts.Log:
			report.message(setModified, "SET-I-MODIFIED, "+label+" modified")
		}
	}

	if err := report.result(); err != nil {
		return err
	}

	c.SetStatus(ssNormal)

	return nil
}
