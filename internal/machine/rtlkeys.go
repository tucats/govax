package machine

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/librtl"
)

// bindRTLKeys makes the routines in t reachable by key as well as by
// code (corevms/rtlkey.go): each ShimTable routine of a run-time library
// image that has a shim code is bound to its key, the image's number and
// the routine's vector offset, which is what a run-time library image's
// stub passes XFC$RTLSHIM or XFC$RTLJSB (docs/planning/PHASE-175 - RTL
// images.md, B.4). A key with no routine, such as a spare vector slot's,
// runs one that signals NOTIMPL, naming the routine the image's symbol
// table names at that offset or else the image and offset.
func bindRTLKeys(t *corevms.ShimTable) {
	for _, e := range ShimTable {
		if e.Code == 0 || e.Data != nil {
			continue // a routine in VAX code, or a table: nothing to run
		}

		if key, ok := corevms.RTLKey(e.Library, e.Offset); ok {
			t.BindKey(key, e.Code)
		}
	}

	t.SetMissing(
		func(key uint32) corevms.ShimFunc { return librtl.NotImplemented(rtlKeyRoutine(key)) },
		func(key uint32) corevms.JSBShimFunc { return librtl.NotImplementedJSB(rtlKeyRoutine(key)) },
	)
}

// rtlKeyRoutine names key's routine for a NOTIMPL message: the symbol
// the image defines at its offset (sharedName), or else "at
// LIBRTL+^X478", as an unresolved routine's message names it
// (unresolved.go).
func rtlKeyRoutine(key uint32) string {
	if library, offset, ok := corevms.SplitRTLKey(key); ok {
		if name, ok := sharedName(library, offset); ok {
			return name
		}
	}

	return "at " + corevms.RTLKeyName(key)
}
