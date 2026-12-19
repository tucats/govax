// Package mountrtl is the routines of MOUNTSHR.EXE and DISMNTSHR.EXE, the
// two shareable images VMS keeps the volume services in rather than in
// the system service vector: $MOUNT in MOUNTSHR, $DISMOU in DISMNTSHR
// (docs/planning/PHASE-193 - mount services.md, A.1 and Decision 1).
//
// A program calls SYS$MOUNT or SYS$DISMOU as it calls any system
// service, with CALLS or CALLG, but LINK finds them in the images
// (through IMAGELIB on VMS, through govax's own tables here), so the
// program's image names MOUNTSHR or DISMNTSHR and an offset in its
// transfer vector. govax's images, in SYS$SHARE, have VMS 7.1's vectors,
// built from MACRO sources (internal/rtlimage's mnt_*.mar and
// dmt_*.mar): behind each entry is a stub whose XFC runs a routine here
// (docs/planning/PHASE-175 - RTL images.md).
//
// MOUNTSHR has a second entry, SYS$VMOUNT, which no manual documents:
// VMS's own MOUNT command calls it. govax's MOUNT command calls SYS$MOUNT
// instead, so SYS$VMOUNT signals NOTIMPL.
package mountrtl
