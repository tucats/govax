// Package diff implements the comparison and the listings of the VMS
// DIFFERENCES command.
//
// DIFFERENCES compares two text files, as diff does on Unix. This package
// compares two lists of records, gathers the records that do not match into
// sections, and formats the result. It is plain Go and knows nothing of RMS or
// DCL. The command is in internal/dclcmd/differences.go, which finds and reads
// the files and writes the listing.
//
// VMS calls the first file the master and the second file the revision.
//
// # Flow
//
//	records -> Ignore.Prepare -> Compare -> List -> lines of the listing
//	           (ignore.go)       (compare.go)       (listing.go, forms.go)
//	                                     -> SLP  -> an edit script (slp.go)
//
// [Compare] returns a [Result] with the sections. [List] writes them to a
// [Listing] in the forms that the command asked for.
//
// # The comparison
//
// DIFFERENCES walks through both files a record at a time. While the records
// agree, they are matched. At the first records that do not agree, a section
// begins. DIFFERENCES then looks for the nearest place where the files agree
// again. That is a place where several records in a row are equal (3, or the
// value of /MATCH), or where both files end. Everything before that place is
// the section, even records in it that happen to agree. For example, these
// files
//
//	master      revision
//	line 1      line 1
//	line 2      line 2
//	            extra cat
//	            extra dog
//	line 3      line 3
//	line 4      line 4
//
// have one section. It has no master records, and the revision records "extra
// cat" and "extra dog".
//
// # The search
//
// If records repeat, several places can qualify, and the manual does not state
// which one is nearest. The rule here was derived from the listings that VMS
// 7.1 produced for 570 pairs of generated files. It agrees with all of them.
// It is not the algorithm of Unix diff, and it does not find the smallest set
// of changes. Do not replace it with a better one, because the listings would
// no longer match VMS.
//
// Suppose that the records a[i] and b[j] are the first that differ. The search
// examines the places (p, q) on the edge of a square that grows by one record
// at a time. At depth d it tries (i+d, j) and (i, j+d), then (i+d, j+1) and
// (i+1, j+d), and so on to (i+d, j+d). The first place that qualifies ends the
// section. The search therefore minimizes the larger of the two sides, and not
// their sum. For example, with /MATCH=1:
//
//	master    revision
//	delta     alpha        <- the section starts here
//	bravo     charlie
//	delta     bravo
//	alpha     delta
//
// The section ends at bravo, at depth 2, with one master record and two
// revision records. It does not end at alpha, at depth 3, with three master
// records and no revision records, although both choices have three records.
//
// Two qualifiers limit the search:
//
//   - /WINDOW=w stops the square at depth w. If no place was found, the search
//     starts again from (i+1, j+1) at depth 0. A changed block that is longer
//     than the window still ends at the right place. A block that has moved
//     farther than the window becomes part of a larger section.
//   - /MAXIMUM_DIFFERENCES=n stops the comparison at the section that brings
//     the count to n. That section lists only the records that the count still
//     allowed, and no matched records follow it. For /SLP the count includes
//     the records of both files (Options.BothSides).
//
// # Ignored text
//
// /IGNORE and /COMMENT_DELIMITER take effect before the comparison
// (ignore.go). [Ignore.Prepare] edits each record in the order that the DCL
// Dictionary defines: comments, form feeds, page headers, spacing, trailing
// blanks, and then empty records. It returns two results. The keys are what
// [Compare] compares. The shown records are what the listing displays, each
// with its original number in the file (Input.Numbers).
//
// # The listing
//
// The default form is the merged form ([Merged] in listing.go). Each section
// has a line of 12 asterisks, the name of the master, and its records, and
// then 6 asterisks, the name of the revision, and its records. Some matched
// records follow each side (1, or the value of /MERGED). A line has the record
// number in five columns, three blanks, and the text, cut at the width of the
// listing. At the end come the counts and the command with its qualifiers
// ([Echo]).
//
// The other forms are in forms.go:
//
//   - [Separated] lists the records of every section for each file in turn.
//   - [Parallel] lists the two files side by side.
//   - [ChangeBars] lists a whole file and marks the records that changed.
//
// Records can also be shown in hexadecimal or octal (/MODE, radix.go). [List]
// writes the forms in the order of VMS: parallel first, then merged,
// separated, and change bars for each radix.
//
// /SLP writes no listing. It produces a script of edit commands that converts
// the master into the revision ([SLP]). internal/sumslp applies such scripts.
//
// # Testing
//
// The probe in testdata/dif116 has the input files and the listings from VMS.
// TestProbeListings compares every listing, and it is the test to run after
// any change. TestSum117Scripts does the same for edit scripts. Names such as
// G017 in comments are cases of the probe. The tests of the whole command are
// in internal/console, for example TestDif116FormsOracle.
//
// The design is in docs/planning/PHASE-116 - DIFFERENCES.md.
package diff
