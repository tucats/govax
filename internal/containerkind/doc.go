// Package containerkind identifies what a container file holds: a disk or a
// tape reel. It reads the first bytes of the file to decide.
//
// # The risk of a wrong drive
//
// A container is a host file that govax puts in an emulated drive. There are
// two kinds, and they have nothing in common:
//
//   - A disk container holds the 512-byte blocks of a Files-11 volume, the
//     VMS disk format. Its second block (block 1) is usually the home block,
//     which identifies the volume.
//   - A tape reel is a file in the SIMH tape image format
//     (internal/tapeimage). It holds a series of records and tape marks, each
//     framed by length words.
//
// If a container were put in the other kind of drive, the first write would
// ruin it. INITIALIZE of a tape would write a label over the boot block and
// home block of a disk. INITIALIZE of a disk would write a volume over the
// records of a tape. The Attach method of the mount table in internal/rms
// therefore calls [Identify] and refuses a container of the wrong kind.
//
// # Identification rules
//
// Identify returns a [Kind] only when the bytes leave no doubt:
//
//   - [Disk]: block 1 has the text "DECFILE11A" or "DECFILE11B" in the format
//     field of a home block, or the file is a raw copy of the sectors of a
//     CD-ROM ([IsRawCD]). The checksums of the home block are not verified. A
//     disk whose home block is damaged is still a disk that is worth
//     protecting.
//   - [Tape]: the file starts with a record, and the objects that follow, up
//     to a small limit, are well formed. The two length words that frame a
//     record must agree, so the start of a disk does not pass this test by
//     chance.
//   - [Unknown]: anything else. Examples are an empty file (a blank reel), a
//     file of zeros, and raw data with no recognized structure.
//
// A caller does not refuse an Unknown container on this evidence. A blank
// container has to go into some drive before it can be initialized. An
// administrator who wants a stricter rule gives the container a class in
// containers.json (internal/containerlist), and [ParseClass] reads that class.
// ParseClass reports an unrecognized word as an error, so that a spelling
// mistake cannot remove the protection.
//
// [HasSimhFooter] answers a separate question. The simh simulator can append a
// 512-byte block of its own data to a disk image, and that block is not part
// of the VMS volume.
//
// # Testing and further reading
//
// The tests identify reels that VMS wrote (testdata/tp197, testdata/ans199,
// and others) and disks that they build. The package imports only
// internal/tapeimage and must stay independent of internal/rms, which imports
// it.
//
// The tape format is described in docs/planning/TAPE-FORMAT.md, and the drives
// in docs/DISK-DEVICES.md and docs/USING-TAPES.md.
package containerkind
