package rms

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNoUncheckedAccess holds RMS to Decision 6 of docs/planning/PHASE-93 -
// file protection.md: every place that reaches a file or directory through
// ods2 (opening a file by ID, opening or resolving a directory, changing
// a directory's entries or a file's header, or searching with
// filespec.Glob) is in the checked layer, or decides the access itself,
// or has a reason not to. It scans this package's source, as
// internal/cpu's TestEveryInstructionImplemented scans the instruction
// table, and fails on a call in a function the list below doesn't name,
// and on a name in the list that no longer makes one, so that the list
// stays the truth.
func TestNoUncheckedAccess(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	sort.Strings(files)

	found := map[string]bool{}

	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		for _, fn := range uncheckedCallers(t, name) {
			key := name + ":" + fn
			found[key] = true

			if _, ok := checkedAccess[key]; !ok {
				t.Errorf("%s reaches files through ods2 unchecked: move it onto the checked layer (access.go, utilaccess.go), or name it in checkedAccess with the reason", key)
			}
		}
	}

	for key := range checkedAccess {
		if !found[key] {
			t.Errorf("%s is in checkedAccess but makes none of the calls: remove it", key)
		}
	}
}

// uncheckedAccessCalls are the ods2 calls that reach a file or directory
// without a check: a method or function of these names (os.Remove and the
// like aside).
var uncheckedAccessCalls = map[string]bool{
	"OpenFID": true, "OpenDirectory": true, "ResolveDirectory": true, "Glob": true,
	"Insert": true, "Remove": true, "Rename": true, "UpdateHeader": true, "SetACL": true,
}

// uncheckedCallers are the functions in the Go file name that make one of
// uncheckedAccessCalls.
func uncheckedCallers(t *testing.T, name string) []string {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	var callers []string

	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}

		calls := false

		ast.Inspect(fd, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !uncheckedAccessCalls[sel.Sel.Name] {
				return true
			}

			if pkg, ok := sel.X.(*ast.Ident); ok && (pkg.Name == "os" || pkg.Name == "strings" || pkg.Name == "slices") {
				return true
			}

			calls = true

			return true
		})

		if calls {
			callers = append(callers, fd.Name.Name)
		}
	}

	return callers
}

// checkedAccess are the functions allowed the calls, by file and name,
// each with why.
var checkedAccess = map[string]string{
	// The checked layer itself.
	"access.go:resolveChecked":              "the layer: a lookup check before each level",
	"access.go:mayOpenFID":                  "the layer: reads the header it checks",
	"access.go:newVersionAllowed":           "the layer: reads the versions it checks",
	"utilaccess.go:globChecked":             "the layer: the directories checked first",
	"utilaccess.go:openChecked":             "the layer: reads the header it checks",
	"diskstructure.go:AnalyzeDiskStructure": "reads BITMAP.SYS's and each directory's header to check them (Phase 163, Decision 6)",
	"diskrepair.go:WriteHeader":             "/REPAIR's writer: its access is MayRepair's, a system UIC, SYSPRV, or the volume's owner, as VMS's utility takes for locking the volume (Phase 163, subtask 6)",
	"diskrepair.go:RemoveEntry":             "/REPAIR's writer: its access is MayRepair's, a system UIC, SYSPRV, or the volume's owner, as VMS's utility takes for locking the volume (Phase 163, subtask 6)",
	"diskrepair.go:InsertEntry":             "/REPAIR's writer: its access is MayRepair's, a system UIC, SYSPRV, or the volume's owner, as VMS's utility takes for locking the volume (Phase 163, subtask 6)",
	"diskrepair.go:LostDirectory":           "/REPAIR's writer: its access is MayRepair's, a system UIC, SYSPRV, or the volume's owner, as VMS's utility takes for locking the volume (Phase 163, subtask 6)",
	"quotaentry.go:RemoveQuota":             "QuotaFile.Remove frees a quota entry, not a directory entry; its access, write to QUOTA.SYS, is checked first (Phase 164, subtask 7)",
	"directory.go:readable":                 "the layer's question for DIRECTORY: reads the header it checks",
	"selection.go:selectMatches":            "the file selection's owner and dates, of a file globChecked found; the command checks its own access after",
	"save.go:RecordBackup":                  "BACKUP/RECORD's pass: checks the write access it needs (may) on the header it opens",
	"secobject.go:Revise":                   "the revision a SET command's change makes, of a header SecurityObjects opened and MayChange checked",
	"secobject.go:SetExpiration":            "SET FILE/EXPIRATION_DATE: checks the write access it needs (may) on the header SecurityObjects opened",
	"secobject.go:setCharacteristic":        "SET FILE/[NO]ERASE_ON_DELETE and /[NO]BACKUP: checks the write access it needs (may) on the header SecurityObjects opened",
	"appendbytes.go:AppendBytes":            "BACKUP/JOURNAL's append: opens the file through openChecked, asking R and W",
	"recattr.go:SetRecordAttributes":        "SET FILE/ATTRIBUTES: checks the write access it needs (may) on the header SecurityObjects opened",
	"erase.go:eraseBeforeDelete":            "DELETE/ERASE and PURGE/ERASE: the file's delete access checked (may) just before it",
	"yield.go:reopenDirectory":              "a directory its loop reached through the checked layer, opened again by its file ID after a yield point",
	"renamecmd.go:nextVersion":              "/CONFIRM's question: the version a RENAME's output will get, from the directory's names; renameText checks the rename itself",
	"recordfile.go:readRaw":                 "an image's read (paging off): imageAllowed checks it; any other read is openChecked's",
	"profile.go:newFileProfile":             "reads the previous version's profile for the creator, not the creator's access",
	"createdir.go:deepestExisting":          "finds the level CreateDirectory then checks (pathAllowed, needChange)",
	"copy.go:resolveVolumeDest":             "pathAllowed checks the levels first; createVersion the directory",
	"recordfile.go:CreateAllowedAs":         "pathAllowed checks the levels first; createAllowed the directory",
	"recordfile.go:OutputPossible":          "pathAllowed checks the levels first; CreateAllowed the directory",
	"recordfile.go:createVolumeRecordsWith": "createAllowed checks the directory first; the header it changes is the file it made",

	// RMS's services and the ACP check in the service (subtask 8).
	"acp.go:ACPLookupAs":                  "the ACP: needLookup on the directory",
	"acp.go:ACPAccessWith":                "the ACP: the access mode's credentials checked against the header",
	"acpattr.go:writeAttributes":          "the ACP: attributeChangeAllowed before it (updateAttributes, updateAttributesAs)",
	"acpattr.go:ACPReadAttributesAs":      "the ACP: R or C checked",
	"printfile.go:ReadPrintFile":          "the print symbiont: the job owner's R checked (Phase 161)",
	"acpattr.go:ACPWriteAttributesAs":     "the ACP: attributeChangeAllowed",
	"acpcreate.go:createInDirectory":      "the ACP: the directory's R and W, a supersede's W and D",
	"acpcreate.go:ACPEnterAs":             "the ACP: the directory's R and W",
	"acpdelete.go:ACPDelete":              "the ACP: the directory's R and W, the file's D",
	"acpdelete.go:checkDeletable":         "the ACP: reads the header ACPDelete checks",
	"acpdelete.go:deleteNow":              "the ACP: a file deleted at its last close, checked when marked",
	"acpfilespec.go:ACPFileSpec":          "the back-link walk for a file already opened by ID (LIB$FID_TO_NAME)",
	"acpfilespec.go:entryIn":              "the back-link walk",
	"namfid.go:openByNAM":                 "$OPEN by DID: needLookup on the directory, openFID's check on the file",
	"secobject.go:FindSecurityObject":     "a security service's file: globChecked's directories; MayRead or MayChange before the profile is read or changed",
	"secobject.go:SetACL":                 "a security service's change: MayChange asked first",
	"retention.go:retainNewFile":          "the expiration date of a file its caller just made, the create checked before it",
	"retention.go:retainRead":             "the expiration date of a file its caller just accessed, the access checked before it",
	"volsecurity.go:ChangeVolumeSecurity": "the volume's profile (home block and SECURITY.SYS), not a file's: its callers ask MayControlVolume first (corevms's volumeObject)",
	"secobject.go:SecurityObjects":        "SET SECURITY's files: globChecked's directories; MayRead or MayChange before the profile is read or changed",
	"rename.go:renameSpecs":               "$RENAME: RMV and ENT checked before it",
	"search.go:current":                   "$SEARCH's walk: searchAccess on each directory",
	"search.go:subdirectories":            "$SEARCH's walk: searchAccess on each directory",
	"search.go:searchPlain":               "$SEARCH's walk: searchAccess on each directory",
	"search.go:endAtTop":                  "$SEARCH's walk, the existence of the level above a wildcard",
	"search.go:directoryExists":           "$SEARCH's existence test for RMS$_DNF; the walk checks access",
	"fop.go:makeTemporary":                "FOP TMP: the opener's own new file",
	"fop.go:deleteAtClose":                "FOP DLT: the opener's own file at its close",
	"create.go:markContiguity":            "$CREATE's new file",
	"xab.go:applyCreateXABs":              "$CREATE's new file",
	"xab.go:applyCloseXABs":               "a file the process opened for writing, at its close",
	"indexed.go:Extend":                   "an indexed file the process opened for writing",
	"indexed.go:initIndexed":              "$CREATE's new indexed file",
	"convert.go:Close":                    "CONVERT's output, opened by $CREATE",
	"convert.go:writeRaw":                 "CONVERT's output, opened by $CREATE",

	// The DCL utilities, checking inline or on what they made themselves.
	"delete.go:deleteOnVolume":            "DELETE: the directory's R and W and the file's D checked inline",
	"purge.go:purgeOnVolume":              "PURGE: the directory's R and W and each version's D checked inline",
	"directory.go:matchAttributes":        "DIRECTORY: after readable",
	"directory.go:directoryMissing":       "DIRECTORY: whether a directory is there, for the message of a name or a list element that found nothing",
	"copy.go:createBinaryFile":            "COPY's new output file",
	"recordfile.go:RevisionDate":          "a file the utility found with globChecked and read: its header's date",
	"recordfile.go:SourceAttributesOf":    "a file the utility found with globChecked and read: its header's facts",
	"recordfile.go:allocatedBlocks":       "RewriteRecordFile's file, checked for R and W first",
	"recordfile.go:versionLimit":          "RewriteRecordFile's file, checked for R and W first, and its new version",
	"renamecmd.go:searchRenameElement":    "RENAME: whether the directory is there, then globChecked",
	"renamecmd.go:RenameTarget":           "RENAME: whether the target directory is there; $RENAME checks the access",
	"renamecmd.go:renameTargetMissing":    "RENAME: whether the new name's directory is there; $RENAME checks the access",
	"restore.go:restore":                  "BACKUP's restore: pathAllowed first, the file made by createVersion",
	"restore.go:existing":                 "BACKUP's restore: an overlaid file's W or a replaced one's D checked inline",
	"restore.go:fill":                     "BACKUP's restore: the file it made or may overlay",
	"restore.go:markBackupDirectory":      "BACKUP's restore: a directory it made",
	"save.go:Read":                        "BACKUP's save: R checked inline",
	"save.go:saveTops":                    "BACKUP's save: directories globChecked found",
	"save.go:directory":                   "BACKUP's save: the walk, needList on each subdirectory",
	"fileentry.go:RemoveEntry":            "SET FILE/REMOVE: the directory's R and W checked (needChange)",
	"fileentry.go:clearBacklink":          "the ACP's entry removal: the file whose entry its caller checked and removed",
	"fileentry.go:setMissingBacklink":     "the ACP's enter: the file its caller checked and entered",
	"fileentry.go:EnterAlias":             "SET FILE/ENTER: the alias's directory, ACPEnterAs checking it gives R and W",
	"image.go:ImageSearch":                "BACKUP/IMAGE: the master file directory, the walk's start; ImageVolume checked INDEXF.SYS's W first",
	"image.go:lostFiles":                  "BACKUP/IMAGE: the headers of the files no directory holds; each file's R checked when it's read (save.go:Read)",
	"image.go:volumeSize":                 "BACKUP/IMAGE: BITMAP.SYS's storage control block, the volume's size",
	"image.go:mayImage":                   "BACKUP/IMAGE: INDEXF.SYS's header, its W checked (may)",
	"imagerestore.go:Restore":             "BACKUP/IMAGE's restore: the files of a volume it has just initialized on a disk the caller's job mounted foreign (dclcmd's imageRestore); none is anyone's until restored",
	"imagerestore.go:holdHeaders":         "BACKUP/IMAGE's restore: INDEXF.SYS of the volume it has just initialized, on the caller's foreign disk",
	"imagerestore.go:keepDirectory":       "BACKUP/IMAGE's restore: a directory file it has just made, on the caller's foreign disk",
	"imagerestore.go:restoreHeaderOnly":   "BACKUP/IMAGE's restore: a reserved file of the volume it has just initialized, on the caller's foreign disk",
	"imagerestore.go:releaseSecurityFile": "BACKUP/IMAGE's restore: SECURITY.SYS of the volume it has just initialized, on the caller's foreign disk",
	"increstore.go:directory":             "BACKUP/INCREMENTAL's restore: the volume's directories, the restore allowed by INDEXF.SYS's write access (mayImage, in BeginIncrementalRestore)",
	"increstore.go:deleteOne":             "BACKUP/INCREMENTAL's restore: a file it deletes, D and the directory's change access checked first",
	"increstore.go:restoreFile":           "BACKUP/INCREMENTAL's restore: a file it makes (createVersion checks) or replaces, D and the directory's change access checked first",
	"increstore.go:stampDirectory":        "BACKUP/INCREMENTAL's restore: a directory's backup date, the restore allowed by INDEXF.SYS's write access (mayImage)",
	"save.go:writeSaveSet":                "BACKUP's save: the save set it made",
	"shareable.go:findVersion":            "LINK and RUN finding a shareable image: its read is checked (readRaw, AccessImage)",

	// Outside any process's protection (Decision 6's exceptions).
	"mount.go:DirectoryExists":       "MOUNT's and SET DEFAULT's existence test: VMS checks no access there",
	"mount.go:VolumeSpace":           "the volume's size and free space from BITMAP.SYS, as $GETDVI and SHOW DEVICE give them to anyone",
	"pagefile.go:openVolumePageFile": "the page file: the system's, through the ACP as SYSTEM",
	"verify.go:VerifyVolume":         "volume verification, the system's",
}
