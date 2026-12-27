// Package isam implements the on-disk format of RMS indexed files. It creates,
// searches, changes, and checks such a file, given access to the file's blocks.
//
// The package is plain Go. It knows nothing about VAX memory or about the
// control blocks that a VAX program passes to RMS. internal/rms converts
// between those and this package. internal/anl uses the package to write the
// reports of ANALYZE/RMS_FILE.
//
// # Indexed files
//
// An indexed file keeps its records in the order of one or more keys, so that a
// program can ask for "the record whose part number is 1234" and not only for
// "the 57th record". Its structure is similar to a B-tree:
//
//	            [ root: highest key of each bucket below ]      level 1
//	              /              |               \
//	[ records A..F ] -> [ records G..M ] -> [ records N..Z ]    level 0
//
// The parts of the structure are as follows:
//
//   - Buckets. The file is divided into buckets. A bucket is the unit that RMS
//     reads and writes. It has 1 to 63 blocks of 512 bytes, and its size is
//     chosen when the file is created. A bucket is named by the virtual block
//     number (VBN) of its first block, counted from 1 at the start of the
//     file.
//   - Prolog. The first few blocks describe the file. A key descriptor for
//     each key records the position of the key in a record, its type, and the
//     VBN of its root bucket. An area descriptor describes each area, which is
//     a set of buckets of one size.
//   - Trees. Each key has a tree of buckets. Level 0 is the data level. Each
//     level above it is an index, and an index entry holds the highest key in
//     one bucket of the level below. The top level is a single bucket, the
//     root. The buckets of a level are also chained in key order, so that a
//     sequential read never returns to the index.
//   - Primary and alternate keys. Level 0 of key 0, the primary key, holds the
//     records themselves. Level 0 of an alternate key holds secondary index
//     data records (SIDRs). A SIDR is a key value followed by pointers to the
//     records that have that value.
//
// # Record file addresses
//
// The address of a record is its record file address ([RFA]): the VBN of the
// bucket in which it was first written, and an ID that is unique in that
// bucket. The address never changes, so that a SIDR or a program can keep it.
//
// A record that does not fit in its bucket causes a split, which moves some of
// the records to a new bucket. The old bucket then keeps a small record
// reference vector (RRV) for each moved record, which holds its new location.
// [File.Record] follows the RRV.
//
// # Code organization
//
// The files that read:
//
//   - prolog.go: [Open], the descriptors, and the errors.
//   - key.go: the key types and their order.
//   - bucket.go: the layout of a bucket and its records.
//   - compress.go: the compression of keys and records. RMS omits the leading
//     bytes that a key shares with the previous key, and runs of a repeated
//     byte.
//   - search.go: [File.Find], [File.First], [File.Following], [File.Walk], and
//     File.Record.
//
// The files that write:
//
//   - write.go: [Create], [File.Put], and [File.ExtendArea].
//   - split.go: the bucket split.
//   - change.go: [File.Update] and [File.Delete].
//   - load.go: [File.StartLoad], the fast load that CONVERT uses. It builds the
//     trees from sorted records.
//
// The files that examine a structure:
//
//   - check.go: [File.Check], which verifies a whole file and stops at the
//     first defect. The tests run it after every operation.
//   - inspect.go: [Inspector], which reports every defect and continues, for
//     ANALYZE/RMS_FILE.
//   - dump.go: [File.Dump], which writes the structure as text.
//
// # Rules for maintainers
//
//   - The caller supplies the file as a [Blocks] interface, or as
//     [WritableBlocks] if the file may change. The tests use slices of bytes.
//   - A [File] keeps only the prolog in memory. Everything else is read when it
//     is needed. The caller must prevent other access during a call. The
//     package has no locks.
//   - An [Entry], which holds a position in the order of a key, contains the
//     key value and the RFA and no bucket. A split between two reads therefore
//     cannot invalidate it. Keep it that way.
//   - A file is untrusted input. Its bucket pointers may form a loop, so every
//     walk along a chain counts or records the buckets that it visited. The
//     tests in loop_test.go and FuzzBucketLinks check this. A structure that
//     cannot be parsed is a [*CorruptError].
//   - internal/rms converts each error of this package to an RMS status. A new
//     error needs an entry there.
//   - Only Prolog 3 files are supported, which is the format that VMS creates
//     by default. Open reports any other as an [*ErrPrologLevel]. Collated
//     keys, which need the National Character Set utility, are not supported.
//
// # Testing
//
// The rules of this format come from files that VMS made and from reports that
// VMS wrote about them (testdata/idx88). The tests hold the package to those
// files byte for byte where VMS is predictable. TestShapesAsVMS,
// TestChangesAsVMS, and TestFastLoadAsVMS repeat the operations of the probe
// and compare the result. TestGrowthAgainstAModel and
// TestChangesAgainstAModel perform random operations and compare the file with
// a simple model in memory. TestDumpEveryFile compares dumps with the files in
// isam/testdata, and its -update flag rewrites them.
//
// # Names and further reading
//
// Names such as KEY$B_ROOTLEV in the comments are the VMS names of fields.
// testdata/idx88/defined.txt lists them with their values.
//
// For the layout in detail, see Part A of docs/planning/PHASE-88 - keyed index
// files.md. For the use of indexed files, see the Guide to OpenVMS File
// Applications.
package isam
