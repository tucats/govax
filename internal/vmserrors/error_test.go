package vmserrors

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorAccvioWithArgument(t *testing.T) {
	err := New(SS_ACCVIO, uint32(0xDEADBEEF))

	const want = "SYSTEM-F-ACCVIO, access violation at deadbeef"

	if got := err.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}

	err = New(0x42, "Custard")
	got := err.Error()

	const want2 = `SYSTEM-F-UNKNOWNERR, Unknown error 00000042 ["Custard"]`
	if got != want2 {
		t.Errorf("Error() = %q, want %q", got, want2)
	}
}

// TestSSMountCodesMatchRealSSDEF confirms SS_DEVMOUNT/SS_DEVNOTMOUNT/
// SS_NOMOUNT/SS_NOSUCHFILE's numeric values are exactly the real, literal
// SS$_DEVMOUNT/SS$_DEVNOTMOUNT/SS$_NOMOUNT/SS$_NOSUCHFILE values from
// reference/eVAX/eVAX/Headers/ss_def.h (108/124/10380/2320) — unlike this
// package's other facilities (RMS/CLI/LIB/VAX), the SYS facility's whole
// point is reproducing VMS's own real numbers (see codes_sys.go's own doc
// comment), so a mismatch here would be a real fidelity bug, not just an
// internal renumbering.
func TestSSMountCodesMatchRealSSDEF(t *testing.T) {
	cases := []struct {
		name string
		got  uint32
		want uint32
	}{
		{"SS_DEVMOUNT", SS_DEVMOUNT, 108},
		{"SS_DEVNOTMOUNT", SS_DEVNOTMOUNT, 124},
		{"SS_NOMOUNT", SS_NOMOUNT, 10380},
		{"SS_NOSUCHFILE", SS_NOSUCHFILE, 2320},
	}

	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s = %d, want %d (real ss_def.h value)", tc.name, tc.got, tc.want)
		}
	}
}

// TestErrorMountCodesFormatDeviceName confirms the three MOUNT/DISMOUNT
// status codes render their device-name argument into readable message
// text, including SS_NOMOUNT's wrapped-cause case (vmserrors.Wrap, used
// by internal/dclcmd/mount.go when the underlying internal/rms.MountTable
// call itself fails).
func TestErrorMountCodesFormatDeviceName(t *testing.T) {
	if got, want := New(SS_DEVMOUNT, "DUA0").Error(), "SYSTEM-F-DEVMOUNT, device is already mounted"; got != want {
		t.Errorf("SS_DEVMOUNT.Error() = %q, want %q", got, want)
	}

	if got, want := New(SS_DEVNOTMOUNT, "DUA0").Error(), "SYSTEM-F-DEVNOTMOUNT, device is not mounted"; got != want {
		t.Errorf("SS_DEVNOTMOUNT.Error() = %q, want %q", got, want)
	}

	// A wrapped Go error isn't part of the message (D.4 of
	// docs/planning/PHASE-157 - normalized messages.md).
	cause := errors.New("ods2: the volume is too small") // any Go error
	got := Wrap(SS_NOMOUNT, cause, "DUA0").Error()
	want := "SYSTEM-F-NOMOUNT, unable to complete MOUNT/DISMOUNT operation on device DUA0"

	if got != want {
		t.Errorf("SS_NOMOUNT.Error() = %q, want %q", got, want)
	}

	// Another message wrapped is a second condition, as VMS shows one.
	got = Wrap(SS_NOMOUNT, New(SS_DEVMOUNT), "DUA0").Error()
	if want := want + "\n-SYSTEM-F-DEVMOUNT, device is already mounted"; got != want {
		t.Errorf("a message wrapped: %q, want %q", got, want)
	}
}

// TestShowCause holds a message's Go cause to ShowCause: a line of its
// own when on, nothing when off; and a Reason to a line of its own
// either way.
func TestShowCause(t *testing.T) {
	cause := errors.New("open x: no such file or directory")
	msg := "SYSTEM-F-NOMOUNT, unable to complete MOUNT/DISMOUNT operation on device DUA0"

	if got := Wrap(SS_NOMOUNT, cause, "DUA0").Error(); got != msg {
		t.Errorf("off: %q", got)
	}

	ShowCause(true)
	defer ShowCause(false)

	if got, want := Wrap(SS_NOMOUNT, cause, "DUA0").Error(), msg+"\n-GOVAX-I-CAUSE, "+cause.Error(); got != want {
		t.Errorf("on: %q, want %q", got, want)
	}

	if got, want := Wrap(SS_NOMOUNT, Reason("it has no EXIT"), "DUA0").Error(), msg+"\n-GOVAX-I-REASON, it has no EXIT"; got != want {
		t.Errorf("a reason: %q, want %q", got, want)
	}

	wrapped := fmt.Errorf("lbr: %w", Reason("no such module"))
	if got, want := Wrap(SS_NOMOUNT, wrapped, "DUA0").Error(), msg+"\n-GOVAX-I-REASON, no such module\n-GOVAX-I-CAUSE, lbr: no such module"; got != want {
		t.Errorf("a wrapped reason: %q, want %q", got, want)
	}

	detail := Detail{Lines: "-RMS-E-FNF, file not found", Err: cause}
	if got, want := Wrap(SS_NOMOUNT, detail, "DUA0").Error(), msg+"\n"+detail.Lines; got != want {
		t.Errorf("a detail: %q, want %q", got, want)
	}

	if !errors.Is(Wrap(SS_NOMOUNT, detail, "DUA0"), cause) {
		t.Error("a detail's error isn't reached by errors.Is")
	}
}
