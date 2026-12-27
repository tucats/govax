// Package anldisk implements the checks and repairs of ANALYZE/DISK_STRUCTURE,
// the VMS command that verifies the structure of a disk volume. It is similar
// in purpose to fsck on a UNIX system.
//
// # Interface
//
// The caller supplies a [Disk], from which the package reads the raw blocks of
// the volume. [Analyze] returns a [Report]. The report lists each problem as a
// [Finding] with the message that VMS writes, in the order in which VMS writes
// it. It also holds the data for the /LIST and /USAGE outputs.
//
// With Options.Repair, each Finding also has the repair that it calls for.
// Analyze itself never writes. [Report.Apply] performs the repairs through a
// [Writer] that the caller supplies.
//
// The package knows nothing about RMS, DCL, or the machine. It decodes the
// blocks with the ondisk package of the ods2 module. Its callers are:
//
//   - internal/rms: diskstructure.go supplies the Disk, for a mounted volume or
//     for a container that is not mounted, and diskrepair.go supplies the
//     Writer;
//   - internal/dclcmd/analyzedisk.go, the DCL command;
//   - cmd/govax/analyze.go, the host command "govax analyze --disk-structure".
//
// # The ODS-2 disk format
//
// VMS disks use a format called Files-11 On-Disk Structure Level 2, or ODS-2. A
// volume is an array of 512-byte blocks. A logical block number (LBN) is an
// index in that array. These structures describe the volume:
//
//   - The home block, usually block 1, identifies the volume and gives the
//     location of the index file.
//   - The index file, INDEXF.SYS, holds a bitmap with a bit for each file
//     number, which is set while the number is in use. It then holds one
//     512-byte file header for each file number.
//   - A file header describes one file. It holds the file identification (FID:
//     a file number, a sequence number, and a relative volume number), the
//     name, owner, dates, and RMS record attributes, and a map of the blocks
//     of the file. The map is a list of retrieval pointers, each a count of
//     blocks and a starting LBN. If the map does not fit, it continues in
//     extension headers that are linked from the first one.
//   - The storage bitmap, BITMAP.SYS, has a bit for each cluster of blocks,
//     which is set while the cluster is free.
//   - A directory is a file whose records each hold a name and the FIDs of its
//     versions. The header of each file holds a back link, the FID of the
//     directory that names the file. The top directory is the master file
//     directory (MFD), 000000.DIR.
//   - The quota file, QUOTA.SYS, is optional. It holds the disk usage and the
//     limit of each owner.
//
// The same fact is recorded in several places, and a crash can leave them in
// disagreement. The analysis compares them.
//
// # Stages
//
// VMS works in the eight stages that appendix D of the System Management
// Utilities Reference Manual describes, and so does this package:
//
//  1. Volume: the home blocks, the storage control block, and the headers of
//     the index file (stage1.go).
//  2. Quota file: its records are read, or its absence is reported (quota.go).
//  3. File headers: every header is checked for validity, map, dates,
//     characteristics, extension headers, and end of file (stage3.go).
//  4. Storage bitmap: it is compared with the blocks that the headers claim
//     (stage4.go).
//  5. Directories: the tree is followed from the MFD, with a check of each
//     record, each file that an entry names, and each back link (stage5.go).
//  6. Lost files: the files that no directory names (stage5.go).
//  7. Quotas: the usage in the quota file is compared with the blocks that the
//     files of each owner occupy (quota.go).
//  8. Deferred repairs, which Report.Apply performs with the others.
//
// The rest of the code is in these files:
//
//   - analyze.go: the types above, and Analyze.
//   - repair.go: Writer, Apply, and the rule for each repair.
//   - qualifiers.go: /HOMEBLOCKS, /READ_CHECK, and /RECORD_ATTRIBUTES.
//   - usage.go: the file that /USAGE writes.
//   - listing.go: the output of /LIST.
//   - message.go: the text of the messages.
//
// Volume sets, in which one volume spans several disks, are not supported.
//
// # Repairs
//
// In VMS a repair in one stage changes what a later stage finds. When stage 3
// deletes a file, for example, stage 5 reports its directory entry as invalid.
// Analyze reproduces this with its own picture of the volume in memory. It
// decides each repair when it reports the problem, and changes the picture at
// once.
//
// The Writer in internal/rms goes through ods2 wherever ods2 holds a structure
// in memory, so that the memory and the disk still agree. A new kind of repair
// must do the same.
//
// # Addition of a check
//
//  1. Make sure that the message exists in the ANALDISK table of
//     internal/vmsdef.
//  2. Report the Finding in the stage where VMS does.
//  3. If it can be repaired, add a [RepairKind] and its case in Apply.
//  4. Add a function that causes the problem to internal/anldisk/damage, and a
//     test that uses it.
//
// # Testing and further reading
//
// TestProbeOracle and TestProbeRepairOracle compare the messages and the
// repairs with those of VMS 7.1 on five damaged volumes (testdata/ana163).
// TestQuotaStages and TestQuotaRepair cover the quota file.
//
// For more, see docs/planning/PHASE-163 - ANALYZE DISK_STRUCTURE.md,
// docs/planning/PHASE-164 - disk quotas.md, and section 9 of
// docs/VAX-VMS-INTERNALS.md. tools/odscheck is a separate and simpler checker
// that does not share code with this package.
package anldisk
