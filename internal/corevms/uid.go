package corevms

import "crypto/rand"

// $CREATE_UID: a universally unique identifier (docs/planning/PHASE-158,
// D.13). A UID is 16 bytes, the octaword DCE and the distributed
// transaction services name things by. LIBRTL's LIB$UID_TO_ASCII,
// LIB$ASCII_TO_UID, and LIB$COMPARE_UID work with them.

// uidLength is the bytes in a UID.
const uidLength = 16

// serviceSysCreateUID is SYS$CREATE_UID:
//
//	SYS$CREATE_UID uid
//
// It writes a new UID into the octaword at uid: SS$_NORMAL, or
// SS$_ACCVIO when the octaword can't be written (the VSI system services
// manual). How VMS makes one isn't in the manual. govax's are random
// (version 4 in RFC 4122's terms: the version is the top 4 bits of the
// seventh byte, the variant the top 2 of the ninth), which no two calls
// are expected to share, as the manual promises. That they aren't
// VMS's time-based ones is unconfirmed; a program can't depend on how a
// UID is made, only that it differs from every other.
func serviceSysCreateUID(env *Environment, argv []uint32) (uint32, error) {
	addr := optArg(argv, 0)
	if addr == 0 { // page 0 is never accessible on VMS
		return ssAccVio, nil
	}

	var uid [uidLength]byte

	_, _ = rand.Read(uid[:]) // crypto/rand's Read never fails

	uid[6] = uid[6]&0x0F | 0x40 // version 4: random
	uid[8] = uid[8]&0x3F | 0x80 // RFC 4122's variant

	if err := env.mem.Store(env.cpu, addr, uid[:]); err != nil {
		return ssAccVio, nil
	}

	return ssNormal, nil
}

func registerUIDServices(t *ServiceTable) {
	t.Register("SYS$CREATE_UID", serviceSysCreateUID)
}
