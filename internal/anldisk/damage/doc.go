// Package damage creates defects in the structure of a VMS disk volume, so that
// tests can check that ANALYZE/DISK_STRUCTURE finds and repairs them.
//
// Examples of the defects are a file header with a wrong checksum, a storage
// bitmap that disagrees with the files, a directory entry for a file that does
// not exist, and a file that no directory names. The package is for tests and
// probes only. The tests of internal/anldisk and of several other packages use
// it. So does the generator testdata/ana163/gen, which made the volumes that a
// real VMS system then analyzed.
//
// # Method
//
// [Open] opens a container, the host file that holds the blocks of a volume.
// The methods of [Volume] then change the blocks directly, as a crash or a
// failing disk would. They do not use RMS or the volume package of ods2,
// because the purpose is to create states that a file system never leaves.
//
// The volume must not be mounted while it is edited. The mounted volume keeps
// copies of these structures in memory and would overwrite the changes.
//
//	v, err := damage.Open(path)
//	n, err := v.Number(damage.SampleNotes) // the file number
//	err = v.BadChecksum(n)                 // the header is now invalid
//	err = v.Close()
//
// The package documentation of internal/anldisk describes the structures that
// are edited: the home block, the index file and its headers, the storage
// bitmap, and the directories.
//
// # Code organization
//
//   - damage.go: Volume, and the access to blocks, headers, bitmaps, and
//     directory entries.
//   - problems.go: one method for each defect.
//   - quota.go: defects of the quota file.
//   - sample.go: [BuildSample], which creates a small valid volume to damage.
//     It uses RMS, because the volume must start in a correct state.
//   - probe.go and quotaprobe.go: the damaged volumes that were given to VMS.
//     testdata/ana163 and testdata/dq164 hold the results. Do not change what
//     these functions build, or the recorded results no longer apply.
//
// To add a defect, write a method in problems.go that makes the smallest
// possible change. Then use it in a test of internal/anldisk.
//
// For more, see docs/planning/PHASE-163 - ANALYZE DISK_STRUCTURE.md and
// docs/planning/PHASE-164 - disk quotas.md.
package damage
