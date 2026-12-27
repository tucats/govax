// Package anl writes the reports of three forms of the VMS ANALYZE command:
//
//   - ANALYZE/OBJECT describes an object module, the output of a compiler.
//   - ANALYZE/IMAGE describes an executable or shareable image, the output of
//     the linker.
//   - ANALYZE/RMS_FILE describes the structure of a data file.
//
// The fourth form, ANALYZE/DISK_STRUCTURE, is in internal/anldisk.
//
// # Subject background
//
// An object module is a file of records in the VAX object language. Each record
// has a type: a module header (HDR), definitions of symbols and program
// sections (GSD), text and relocation commands (TIR), debugger and traceback
// data (DBG and TBT), and the end of the module (EOM). internal/obj documents
// them. An image begins with a header that lists image sections, which are the
// parts to map into memory. It may end with a fixup section, a list of the
// addresses that the image activator must adjust. internal/vmsimage documents
// that format. internal/isam documents indexed files.
//
// # Structure of the package
//
// An analyzer converts the content of a file to a list of [Line] values. A Line
// is a line of the report with hints for the page layout, such as "keep this
// line with the next one". A [Pager] then divides the lines into pages with
// headers, as VMS does. The two steps are separate so that a test can check the
// content alone, and so that the analyzers share one page layout.
//
//	object.go, gsd.go, tir.go   ANALYZE/OBJECT: AnalyzeObject, and the GSD and
//	                            TIR records
//	check.go                    the checks that ANALYZE/OBJECT makes
//	dump.go                     hexadecimal dumps
//	imagehdr.go, imagefix.go    ANALYZE/IMAGE: AnalyzeImage, for the header and
//	                            the fixup section
//	rmsfile.go                  ANALYZE/RMS_FILE: AnalyzeRMSFile
//	line.go, page.go            Line, WriteText, and Pager
//	defs.go                     shared definitions
//
// ANALYZE/RMS_FILE has a different page layout in VMS, so rmsfile.go has a
// writer of its own and does not use Pager. The Inspector in internal/isam
// finds the defects of an indexed file, and rmsfile.go formats them. The same
// file writes the /STATISTICS, /SUMMARY, and /FDL reports.
//
// The package does not find or open files. internal/dclcmd (analyze.go and
// analyzerms.go) implements the command and passes in the records of an object
// file, a parsed image, or an opened RMS file.
//
// # Fidelity to VMS
//
// The project is clean room, so real output is the only source for the text of
// a report. The object and image reports follow VMS 7.3 (ANALYZ V07-04), and
// the reports about RMS files follow VMS 7.1.
//
// No fixture shows most of the error messages of ANALYZE/OBJECT and
// ANALYZE/IMAGE. Those messages, which begin with "***", are written in the
// style of VMS and are unconfirmed. Do not treat their wording as evidence of
// what VMS does.
//
// A report is 8-bit text. A dump shows the characters of the DEC Multinational
// Character Set as they are, so a string in a report holds ISO Latin-1 bytes
// and not UTF-8.
//
// # Testing
//
// The repository has 54 object modules with the VMS analysis of each, under
// testdata/mar, and images with their analyses under testdata/mar,
// testdata/link, and testdata/link68. TestObjectContent and TestImageContent
// compare the content, and TestObjectPages and TestImagePages compare the page
// layout. The files kinds.txt and imagekinds.txt in anl/testdata hold the
// layouts that no VMS output settles. They are output of govax, so they detect
// a change but do not prove that a layout is right. Run the tests with -update
// to rewrite them. TestIdx88ReportsOracle, in internal/console, compares the
// reports about RMS files with those of testdata/idx88.
//
// For more, see these documents in docs/planning:
//
//   - PHASE-38 - ANALYZE OBJ.md
//   - PHASE-40 - ANALYZE IMAGE.md
//   - PHASE-88 - keyed index files.md
package anl
