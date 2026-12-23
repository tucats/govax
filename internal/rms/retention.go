package rms

import (
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
)

// A volume's retention times (SET VOLUME/RETENTION=(min,max)) give each
// file on it an expiration date, which DIRECTORY/FULL shows and the
// file selection qualifier /EXPIRED tests. VMS 7.1 kept the dates this
// way (testdata/vol194's I01, retention of 2 and 5 minutes):
//
//   - A file made gets its creation time plus the maximum.
//   - A file written (revised at its close) gets the revision time plus
//     the maximum, whatever date it had.
//   - A file read keeps its date unless the date is nearer than the
//     minimum: then it gets the time of the read plus the maximum (I01's
//     read, 2½ minutes in, left the 5-minute date alone; the rule for a
//     date due within the minimum is the Guide to OpenVMS System
//     Security's, unconfirmed by the probe).
//   - With no retention (the times 0), nothing is set: a new file's
//     expiration is "<None specified>" (I01's RET2.TXT).
//
// The home block holds the two times as VMS delta times, negative tick
// counts (100-nanosecond units).

// retentionOf gives vol's retention times as tick counts, and whether
// the volume has retention at all (a maximum set).
func retentionOf(vol *volume.Volume) (minimum, maximum int64, on bool) {
	home := vol.Devices[0].Home

	minimum = -int64(home.RetentionMin)
	maximum = -int64(home.RetentionMax)

	return minimum, maximum, maximum > 0
}

// retainNewFile gives f, a file just made on vol, its expiration date:
// its creation time plus the volume's maximum retention, when the volume
// has retention. A date already set (a $CREATE's XABDAT gives one after
// this) is left alone.
func retainNewFile(vol *volume.Volume, f *volume.File) error {
	_, maximum, on := retentionOf(vol)
	if !on {
		return nil
	}

	return volume.UpdateHeader(f, func(_ *ondisk.FileHeader, id *ondisk.Ident) {
		if id.ExpirationDate == 0 {
			id.ExpirationDate = id.CreationDate + vmstime.VMSTime(maximum)
		}
	})
}

// retainRevised sets id's expiration date, in a header being revised at
// now as a written file is closed, to now plus the maximum retention of
// the volume f is on, when it has retention.
func retainRevised(f *volume.File, id *ondisk.Ident, now vmstime.VMSTime) {
	if f.Device == nil {
		return
	}

	maximum := -int64(f.Device.Home.RetentionMax)
	if maximum > 0 {
		id.ExpirationDate = now + vmstime.VMSTime(maximum)
	}
}

// retainRead moves the expiration date of f, just accessed for reading
// on a volume mounted for writing, to now (the system's time, the
// volume's clock) plus the maximum retention when its date falls within
// the minimum of now. A volume without retention, or a file whose date
// is far enough off, is left untouched, so an ordinary read writes
// nothing.
func retainRead(f *volume.File) error {
	if f.Device == nil {
		return nil
	}

	home := f.Device.Home
	minimum, maximum := -int64(home.RetentionMin), -int64(home.RetentionMax)

	if maximum <= 0 {
		return nil
	}

	at := f.Device.Now()

	ident, err := f.Header.Ident()
	if err != nil || ident.ExpirationDate >= at+vmstime.VMSTime(minimum) {
		return nil //nolint:nilerr // a header without an ident has no date to move
	}

	return volume.UpdateHeader(f, func(_ *ondisk.FileHeader, id *ondisk.Ident) {
		id.ExpirationDate = at + vmstime.VMSTime(maximum)
	})
}
