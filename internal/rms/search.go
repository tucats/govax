package rms

import (
	"sort"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// This file is $SEARCH (docs/planning/PHASE-33.md, subtask 3), written from the RMS
// Reference Manual and checked against VMS 7.3 (testdata/mar/rms3, the
// SEARCH probe). VMS searches in one of two ways:
//
//   - A specification whose directory has no wildcard, and isn't a search
//     list, keeps no context. NAM$L_WCC holds the position, counting from
//     1, of the directory entry last returned; each $SEARCH starts again
//     from the expanded string and the directory NAM$W_DID names, and
//     returns the next entry past that position that matches.
//   - A wildcard directory ("[*]", "[TEST...]") or a search list keeps a
//     context, which $PARSE makes. WCC is ^X10000 plus its number, the
//     lowest from 2 not in use; it's freed when the search runs out.
//
// When nothing matched at all, the status is RMS$_FNF; after the last
// match, RMS$_NMF. Either way WCC becomes ^X40000000, and the resultant
// string is the expanded string.

// wccDone is NAM$L_WCC once a search has run out.
const wccDone = 0x40000000

// wccContext marks a WCC that names a context.
const wccContext = 0x00010000

// fnbDirLvlsMask is NAM$V_DIR_LVLS's three bits.
var fnbDirLvlsMask = uint32(7) << fnbDirLvls

// searchState is one wildcard context: the parse's expanded names, and
// how far $SEARCH has got through them.
type searchState struct {
	// ID is the context's number.
	ID uint32

	// Names is the parse's expanded names, one per search list element,
	// and Elem the one being searched.
	Names []parsedName
	Elem  int

	// Dirs is the current element's directories, nil before it's been
	// started, and Dir the next one to look in. Last is the entry the
	// search last returned from it (HaveLast false: none yet); the search
	// goes on with the entry after it in directory order, not by its
	// place in the list, since the directory may have changed between
	// calls (Phase 47: another process creating or deleting files in it).
	Dirs     []searchDir
	Dir      int
	Last     ondisk.DirEntry
	HaveLast bool

	// Visited is the directories (by path) the current element's search
	// has finished. The walk is made again as each directory is
	// finished (nextDir), so that a subdirectory made meanwhile, ahead
	// of the search's place, is searched too, as VMS's walk, which
	// reads each directory as it reaches it, would find it.
	Visited map[string]bool

	// Found is whether any file has been returned, and Below whether the
	// search has looked in a directory below the first wildcard's level.
	Found, Below bool

	// AtLimit is the wildcard bits of a directory the walk found at
	// maxDirDepth levels, 0 if it found none.
	AtLimit uint32
}

// saveSearch makes a context for names, numbering it in NAM$L_WCC.
func (ctx *Context) saveSearch(nam uint32, names []parsedName) error {
	t := ctx.Files
	if t == nil {
		return nil
	}

	if t.searches == nil {
		t.searches = map[uint32]*searchState{}
	}

	id := uint32(2)
	for t.searches[id] != nil {
		id++
	}

	t.searches[id] = &searchState{ID: id, Names: names}

	return ctx.storeLongword(nam+namWCC, wccContext|id)
}

// releaseSearch frees the context NAM$L_WCC names, if it names one: a
// new $PARSE on the NAM starts afresh, so the context of the search
// before it (one that hadn't run out) would otherwise never be freed.
// A $PARSE of the null string is how a program lets one go (LIB$FIND_FILE_END,
// LIB$FILE_SCAN_END).
func (ctx *Context) releaseSearch(nam uint32) error {
	wcc, err := ctx.loadLongword(nam + namWCC)
	if err != nil || wcc&0xffff0000 != wccContext || ctx.Files == nil {
		return err
	}

	delete(ctx.Files.searches, wcc&0xffff)

	return nil
}

// searchDir is one directory a search looks in: its path, the directory,
// and which of the path's levels came from a wildcard or an ellipsis;
// Vol is the volume it's on.
type searchDir struct {
	Vol  *volume.Volume
	Path []string
	Dir  *volume.Directory
	Wild []bool
}

// current lists d's entries as the directory has them now: it opens the
// directory again by its file ID, since a wildcard context keeps d across
// calls, and Dir's header and map are those of when the search began.
func (d *searchDir) current() ([]ondisk.DirEntry, error) {
	if d.Vol == nil {
		return d.Dir.List()
	}

	dir, err := d.Vol.OpenDirectory(d.Dir.Header.Fid)
	if err != nil {
		return nil, err
	}

	d.Dir = dir

	return dir.List()
}

// entriesAfter is the index of the first of entries (in directory order:
// names ascending, each name's versions descending) that comes after
// last.
func entriesAfter(entries []ondisk.DirEntry, last ondisk.DirEntry) int {
	return sort.Search(len(entries), func(i int) bool {
		e := entries[i]
		if c := strings.Compare(e.Name, last.Name); c != 0 {
			return c > 0
		}

		return e.Version < last.Version
	})
}

// resumeAfter is where a search of p goes on after returning last, in a
// directory that may have changed since: the entry after it (entriesAfter),
// and, unless p asks for every version (";*"), past the other versions of
// its name too. Such a search returns at most one version of each name, so
// once the version returned has been deleted, another of the same name,
// the highest one now, isn't the next file (unconfirmed: VMS's ACP goes on
// from the name it returned).
func resumeAfter(entries []ondisk.DirEntry, last ondisk.DirEntry, p parsedName) int {
	i := entriesAfter(entries, last)
	if strings.TrimPrefix(p.Ver, ";") != "*" {
		for i < len(entries) && entries[i].Name == last.Name {
			i++
		}
	}

	return i
}

// openRoot opens the directory p's directory is relative to: its root, or
// the volume's MFD. A root that names no directory (scanRoot) has none.
func openRoot(creds security.Credentials, vol *volume.Volume, p parsedName) (*volume.Directory, bool) {
	if p.RootSpec.Relative {
		return nil, false
	}

	dir, err := resolveChecked(creds, vol, p.RootSpec.names())

	return dir, err == nil
}

// searchDirs returns the directories a search of p looks in, in the
// order VMS looks in them: depth first, each directory's subdirectories
// in directory order. The walk starts at p's root, so that each one's
// Path is relative to it. Under a root, a directory written from "000000"
// keeps that as its first level, as VMS shows it ([000000.SUB], VMS 7.1:
// testdata/lnm91); the probe has no such search on a plain device, where
// govax goes on showing [SUB] (unconfirmed).
//
// The walk follows only the levels creds may: a level written out needs
// a lookup in the directory above (R or E), a wildcard or an ellipsis a
// listing (R); a directory that gives neither leads nowhere, and no
// message is given for it (unconfirmed). The directories reached are the
// caller's to check, by what the search does there (searchAccess).
func searchDirs(creds security.Credentials, vol *volume.Volume, p parsedName) []searchDir {
	top, ok := openRoot(creds, vol, p)
	if !ok {
		return nil
	}

	node := searchDir{Vol: vol, Dir: top}

	elems := p.DirSpec.Elems
	if len(elems) > 0 && elems[0] == "000000" {
		elems = elems[1:]

		if p.Root != "" {
			node.Path, node.Wild = []string{"000000"}, []bool{false}
		}
	}

	return walkSearch(creds, vol, node, elems)
}

// depth is how many levels below the MFD or root d is.
func (d *searchDir) depth() int {
	return len(dirSpec{Elems: d.Path}.names())
}

// walkSearch returns the directories below node that elems lead to.
func walkSearch(creds security.Credentials, vol *volume.Volume, node searchDir, elems []string) []searchDir {
	if len(elems) == 0 {
		return []searchDir{node}
	}

	e, rest := elems[0], elems[1:]

	var out []searchDir

	switch {
	case e == ellipsis:
		for _, below := range descendants(creds, vol, node) {
			out = append(out, walkSearch(creds, vol, below, rest)...)
		}

	default:
		wild := strings.ContainsAny(e, "*%")

		need := needLookup
		if wild {
			need = needList
		}

		if !need.allows(creds, vol, node.Dir) {
			return nil
		}

		for _, child := range subdirectories(vol, node) {
			if wildMatch(e, child.Path[len(child.Path)-1]) {
				child.Wild[len(child.Wild)-1] = wild
				out = append(out, walkSearch(creds, vol, child, rest)...)
			}
		}
	}

	return out
}

// descendants returns node and every directory below it, depth first,
// the levels below node marked as wild. An ellipsis goes no further than
// maxDirDepth levels from the MFD or root, whatever the volume holds (VMS
// 7.1: testdata/lnm91's round 2).
func descendants(creds security.Credentials, vol *volume.Volume, node searchDir) []searchDir {
	out := []searchDir{node}

	if node.depth() >= maxDirDepth || !needList.allows(creds, vol, node.Dir) {
		return out
	}

	for _, child := range subdirectories(vol, node) {
		child.Wild[len(child.Wild)-1] = true
		out = append(out, descendants(creds, vol, child)...)
	}

	return out
}

// subdirectories returns node's subdirectories in directory order: the
// highest version of each .DIR entry, but not the MFD's entry for itself.
func subdirectories(vol *volume.Volume, node searchDir) []searchDir {
	entries, err := node.Dir.List()
	if err != nil {
		return nil
	}

	out := make([]searchDir, 0)

	last := ""

	for _, e := range entries {
		name, typ := splitEntryName(e.Name)
		if typ != "DIR" || name == last || e.Fid.Equal(node.Dir.Header.Fid) {
			continue
		}

		last = name

		dir, err := vol.OpenDirectory(e.Fid)
		if err != nil {
			continue
		}

		out = append(out, searchDir{
			Vol:  vol,
			Path: append(append([]string{}, node.Path...), name),
			Dir:  dir,
			Wild: append(append([]bool{}, node.Wild...), false),
		})
	}

	return out
}

// searchAccess is what a search of p needs of each directory it looks
// in: a listing (R) when the name or type has a wildcard, else a lookup
// (R or E). VMS 7.1 refused a wildcard search of a directory giving E
// alone, and allowed a search of a name in it (the probe's A.4,
// "Directories"); a version wildcard alone is a lookup, as its DIRECTORY
// of A.DAT, a search of A.DAT;*, in such a directory showed (Part B).
func searchAccess(p parsedName) dirNeed {
	if p.FNB&(fnbWildName|fnbWildType) != 0 {
		return needList
	}

	return needLookup
}

// wildMatch reports whether s matches pattern, where "*" matches any run
// of characters and "%" any one.
func wildMatch(pattern, s string) bool {
	for pattern != "" {
		switch pattern[0] {
		case '*':
			for i := len(s); i >= 0; i-- {
				if wildMatch(pattern[1:], s[i:]) {
					return true
				}
			}

			return false

		case '%':
			if s == "" {
				return false
			}

		default:
			if s == "" || s[0] != pattern[0] {
				return false
			}
		}

		pattern, s = pattern[1:], s[1:]
	}

	return s == ""
}

// selected reports which of a directory's entries p matches, by name,
// type, and version: none or 0 is a name's highest version, n that
// version, -n the one n below the highest, -0 the lowest, and * all.
func selected(entries []ondisk.DirEntry, p parsedName) []bool {
	out := make([]bool, len(entries))
	name, typ := p.Name, strings.TrimPrefix(p.Type, ".")
	ver := strings.TrimPrefix(p.Ver, ";")
	n, _ := strconv.Atoi(ver)

	for i := 0; i < len(entries); {
		j := i
		for j < len(entries) && entries[j].Name == entries[i].Name {
			j++
		}

		en, et := splitEntryName(entries[i].Name)

		if wildMatch(name, en) && wildMatch(typ, et) {
			switch {
			case ver == "*":
				for k := i; k < j; k++ {
					out[k] = true
				}

			case ver == "-0":
				out[j-1] = true

			case n > 0:
				for k := i; k < j; k++ {
					out[k] = int(entries[k].Version) == n
				}

			case i-n < j:
				out[i-n] = true
			}
		}

		i = j
	}

	return out
}

// SysSearch implements SYS$SEARCH: it returns the next file the NAM's
// parsed specification matches, as described at the top of this file.
// Each file found is reported in the NAM: the resultant string in RSA
// (RMS$_RSS if it doesn't fit) and its length in RSL, the component
// pointers into it, and FID and DID.
func SysSearch(ctx *Context, argv []uint32) (uint32, error) {
	if len(argv) < 1 {
		return ssInsufficientArgs, nil
	}

	fab := argv[0]

	if sts, err := checkFAB(ctx, fab); err != nil || sts != 0 {
		return sts, err
	}

	ifi, err := ctx.loadWord(fab + fabIFI)
	if err != nil {
		return 0, err
	}

	if ifi != 0 {
		return fabStatus(ctx, fab, rmsInvalidIFI, 0)
	}

	nam, sts, err := fabNAMBlock(ctx, fab)
	if err != nil {
		return 0, err
	}

	if sts == 0 && nam == 0 {
		sts = rmsInvalidNAM
	}

	if sts != 0 {
		return fabStatus(ctx, fab, sts, 0)
	}

	wcc, err := ctx.loadLongword(nam + namWCC)
	if err != nil {
		return 0, err
	}

	var stv uint32

	if wcc&0xffff0000 == wccContext {
		st := ctx.Files.searches[wcc&0xffff]
		if st == nil {
			return fabStatus(ctx, fab, rmsInvalidWCC, 0)
		}

		sts, stv, err = ctx.searchContext(nam, st)
	} else {
		sts, stv, err = ctx.searchPlain(nam, wcc)
	}

	if err != nil {
		return 0, err
	}

	return fabStatus(ctx, fab, sts, stv)
}

// searchPlain is a search with no context: the next entry past position
// wcc of the directory the NAM's DID names that matches the expanded
// string.
func (ctx *Context) searchPlain(nam, wcc uint32) (sts, stv uint32, err error) {
	esl, err := ctx.loadByte(nam + namESL)
	if err != nil {
		return 0, 0, err
	}

	esa, err := ctx.loadLongword(nam + namESA)
	if err != nil {
		return 0, 0, err
	}

	if esl == 0 || esa == 0 {
		return rmsInvalidESL, 0, nil
	}

	text, err := ctx.loadFixedString(esa, int(esl))
	if err != nil {
		return 0, 0, err
	}

	names, sts := ctx.expandName(nameInputs{Primary: text})
	if sts != 0 {
		return sts, 0, nil
	}

	p := names[0]

	vol, ok := ctx.lookupVolume(p.Lookup)
	if _, noFiles := ctx.notFileDevice(p.Lookup); noFiles {
		return ctx.searchNoFiles(nam, wcc, p)
	}

	if !ok {
		return ctx.refusedStatus(rmsDeviceError), ctx.refusedSTV(ssNoSuchDevice), nil
	}

	did, err := ctx.loadFid(nam + namDID)
	if err != nil {
		return 0, 0, err
	}

	var dir *volume.Directory

	if did.IsZero() {
		dirs := searchDirs(ctx.Identity(), vol, p)
		if len(dirs) > 0 {
			dir = dirs[0].Dir
		}
	} else if dir, err = vol.OpenDirectory(did); err != nil {
		dir = nil
	}

	if dir == nil {
		// The resultant string is the expanded name (VMS 7.1:
		// testdata/lib58's FS missing directory).
		if err := ctx.storeResultant(nam, p.fileName); err != nil {
			return 0, 0, err
		}

		return rmsDirNotFound, ssNoSuchFile, nil
	}

	if !searchAccess(p).allows(ctx.Identity(), vol, dir) {
		if err := ctx.storeResultant(nam, p.fileName); err != nil {
			return 0, 0, err
		}

		return rmsPrivilegeViolation, ssNoPriv, nil
	}

	if wcc != wccDone {
		entries, err := dir.List()
		if err != nil {
			return rmsDeviceError, 0, nil
		}

		sel := selected(entries, p)

		start, err := ctx.plainResume(nam, entries, wcc, p)
		if err != nil {
			return 0, 0, err
		}

		for i := start; i < len(entries); i++ {
			if !sel[i] {
				continue
			}

			if err := ctx.storeLongword(nam+namWCC, uint32(i+1)); err != nil {
				return 0, 0, err
			}

			return ctx.reportMatch(nam, p.Dev, p.Dir, entries[i], dir.Header.Fid)
		}
	}

	if err := ctx.endSearch(nam, p); err != nil {
		return 0, 0, err
	}

	if wcc == 0 {
		return rmsFileNotFound, ssNoSuchFile, nil
	}

	return rmsNoMoreFiles, ssNoMoreFiles, nil
}

// searchNoFiles is $SEARCH on a device that holds no files: the null
// device, a mailbox, a terminal (notFileDevice). A name without a
// wildcard is found once, its resultant string the expanded string, so
// that the caller opens the device: VMS 7.1's TYPE NL: typed nothing,
// with $STATUS %X10000001. The next $SEARCH is RMS$_NMF. A wildcard name
// is SS$_NOTFILEDEV: VMS 7.1's DIRECTORY NLA0: and MBA1: said it
// (unconfirmed: that it is $SEARCH's status rather than $PARSE's, and
// its STV).
func (ctx *Context) searchNoFiles(nam, wcc uint32, p parsedName) (sts, stv uint32, err error) {
	if err := ctx.endSearch(nam, p); err != nil {
		return 0, 0, err
	}

	switch {
	case p.FNB&fnbWildcard != 0:
		return ssNotFileDev, 0, nil
	case wcc == wccDone:
		return rmsNoMoreFiles, ssNoMoreFiles, nil
	}

	return rmsNormal, 0, nil
}

// plainResume is where a search with no context goes on: the entry after
// position wcc, when the entry there is still the one the search last
// returned (the file the NAM's resultant string names). When it isn't,
// the directory has changed since (the file deleted, as LIB$DELETE_FILE
// and DCL's DELETE do between searches, or others created before it),
// and the search goes on with the entry after that file in directory
// order, as a context's search does (resumeAfter). A resultant string
// that names no entry leaves the position as it is. (Unconfirmed: VMS's
// ACP keeps its own place; that a deletion between searches skips no
// file is what DELETE shows.)
func (ctx *Context) plainResume(nam uint32, entries []ondisk.DirEntry, wcc uint32, p parsedName) (int, error) {
	if wcc == 0 {
		return 0, nil
	}

	rsl, err := ctx.loadByte(nam + namRSL)
	if err != nil || rsl == 0 {
		return int(wcc), err
	}

	rsa, err := ctx.loadLongword(nam + namRSA)
	if err != nil || rsa == 0 {
		return int(wcc), err
	}

	text, err := ctx.loadFixedString(rsa, int(rsl))
	if err != nil {
		return 0, err
	}

	last, ok := resultantEntry(text)
	if !ok {
		return int(wcc), nil
	}

	if i := int(wcc) - 1; i < len(entries) && entries[i].Name == last.Name && entries[i].Version == last.Version {
		return int(wcc), nil
	}

	return resumeAfter(entries, last, p), nil
}

// resultantEntry is the directory entry a resultant string names (its
// name and type, and its version), ok false when it has none.
func resultantEntry(text string) (ondisk.DirEntry, bool) {
	if i := strings.LastIndexAny(text, "]>"); i >= 0 {
		text = text[i+1:]
	}

	name, ver, found := strings.Cut(text, ";")
	if !found || name == "" {
		return ondisk.DirEntry{}, false
	}

	v, err := strconv.Atoi(ver)
	if err != nil || v <= 0 || v > 32767 {
		return ondisk.DirEntry{}, false
	}

	return ondisk.DirEntry{Name: name, Version: uint16(v)}, true
}

// searchContext continues a context's search.
func (ctx *Context) searchContext(nam uint32, st *searchState) (sts, stv uint32, err error) {
	for st.Elem < len(st.Names) {
		p := st.Names[st.Elem]

		if st.Dirs == nil {
			vol, ok := ctx.lookupVolume(p.Lookup)
			if ok {
				st.Dirs = searchDirs(ctx.Identity(), vol, p)

				// The directory above the wildcard isn't there: RMS$_DNF
				// at once ("[NODIR...]", VMS 7.1: testdata/lib58).
				if len(st.Dirs) == 0 && !directoryExists(vol, fixedPrefix(p.volumeDir())) {
					return ctx.wildDirNotFound(nam, st, p)
				}
			}

			if st.Dirs == nil {
				st.Dirs = []searchDir{}
			}

			st.Dir, st.HaveLast, st.Visited = 0, false, map[string]bool{}

			// A later search list element's expanded string replaces
			// the first's (the oracle's SEARCH case 6).
			if st.Elem > 0 {
				if err := ctx.storeExpanded(nam, p); err != nil {
					return 0, 0, err
				}
			}
		}

		for st.Dir < len(st.Dirs) {
			d := &st.Dirs[st.Dir]

			if top, ok := wildTop(p.DirSpec); ok && d.depth() > len(dirSpec{Elems: top}.names()) {
				st.Below = true
			}

			if d.depth() >= maxDirDepth {
				st.AtLimit = matchFNB(0, *d) &^ fnbDirLvlsMask
			}

			// A directory the search may not look in is RMS$_PRV, and the
			// next call goes on with the next directory (unconfirmed: the
			// probe searched no such tree).
			if d.Vol != nil && !searchAccess(p).allows(ctx.Identity(), d.Vol, d.Dir) {
				f := fileName{Dev: p.Dev, Dir: p.shownDir(d.Path), Name: p.Name, Type: p.Type, Ver: p.Ver}
				st.HaveLast = false
				ctx.nextDir(st, p)

				if err := ctx.storeResultant(nam, f); err != nil {
					return 0, 0, err
				}

				return rmsPrivilegeViolation, ssNoPriv, nil
			}

			// The directory as it is now: its header and map read
			// again, in case it has grown or moved since the last call.
			entries, err := d.current()
			if err != nil {
				entries = nil
			}

			sel := selected(entries, p)

			start := 0
			if st.HaveLast {
				start = resumeAfter(entries, st.Last, p)
			}

			for i := start; i < len(entries); i++ {
				if !sel[i] {
					continue
				}

				st.Last, st.HaveLast = entries[i], true
				st.Found = true

				if err := ctx.storeLongword(nam+namFNB, matchFNB(p.FNB, *d)); err != nil {
					return 0, 0, err
				}

				return ctx.reportMatch(nam, p.Dev, p.shownDir(d.Path), entries[i], d.Dir.Header.Fid)
			}

			st.HaveLast = false
			ctx.nextDir(st, p)
		}

		st.Elem++
		st.Dirs = nil
	}

	delete(ctx.Files.searches, st.ID)

	last := st.Names[len(st.Names)-1]

	if last.FailsNext != 0 {
		return ctx.listElementFails(nam, last)
	}

	// A search with a wildcard directory that runs out leaves, as VMS's
	// does, the search for subdirectories it made last: above the first
	// wildcard, the resultant string "[DIR]*.DIR;1", DID [DIR]'s, and FNB as
	// for [DIR]'s subdirectories (VMS 7.1 and 7.3: testdata/lib58,
	// testdata/mar/rms3's SEARCH case 3, testdata/lnm91). With no directory
	// below that level, the search for them found nothing to go into, and
	// FNB and FID stay as the last file left them (testdata/lnm91's round
	// 2, <LNM91.SUB...>).
	top, wild := wildTop(last.DirSpec)
	if wild && st.Found {
		if err := ctx.endAtTop(nam, last, top, st); err != nil {
			return 0, 0, err
		}
	} else if err := ctx.endSearch(nam, last); err != nil {
		return 0, 0, err
	}

	if !wild || !st.Found || st.Below {
		if err := ctx.storeFid(nam+namFID, ondisk.Fid{}); err != nil {
			return 0, 0, err
		}
	}

	stv = 0

	if last.FNB&fnbSearchList != 0 {
		// A search list's search clears the device and directory too.
		stv = ssNoMoreFiles

		// Only the count: the name's characters stay (the oracle's
		// SEARCH case 6).
		if err := ctx.storeByte(nam+namDVI, 0); err != nil {
			return 0, 0, err
		}

		if err := ctx.storeFid(nam+namDID, ondisk.Fid{}); err != nil {
			return 0, 0, err
		}
	}

	if !st.Found {
		// A wildcard directory's search that finds nothing says so with
		// no STV (VMS 7.1: testdata/lib58's FS error fails).
		if last.FNB&fnbWildDir != 0 {
			return rmsFileNotFound, 0, nil
		}

		return rmsFileNotFound, ssNoSuchFile, nil
	}

	return rmsNoMoreFiles, stv, nil
}

// wildDirNotFound ends st's search, whose directory above the wildcard
// doesn't exist: RMS$_DNF, the resultant string the expanded name, and
// no wildcard context left (VMS 7.1: testdata/lib58).
func (ctx *Context) wildDirNotFound(nam uint32, st *searchState, p parsedName) (sts, stv uint32, err error) {
	delete(ctx.Files.searches, st.ID)

	if err := ctx.storeResultant(nam, p.fileName); err != nil {
		return 0, 0, err
	}

	if err := ctx.storeLongword(nam+namWCC, 0); err != nil {
		return 0, 0, err
	}

	return rmsDirNotFound, ssNoSuchFile, nil
}

// storeResultant writes f as the NAM's resultant string, as far as RSS
// allows.
func (ctx *Context) storeResultant(nam uint32, f fileName) error {
	rss, err := ctx.loadByte(nam + namRSS)
	if err != nil {
		return err
	}

	rsa, err := ctx.loadLongword(nam + namRSA)
	if err != nil {
		return err
	}

	_, err = ctx.storeNameString(nam, rsa, rss, namRSL, f)

	return err
}

// endAtTop ends a search whose directory has top above its first wildcard
// (see searchContext). With nothing above it, VMS's string has eight empty
// levels, "[.......]", and its FNB counts them (VMS 7.1: testdata/lnm91).
func (ctx *Context) endAtTop(nam uint32, p parsedName, top []string, st *searchState) error {
	dir := p.shownDir(top)
	if len(top) == 0 {
		dir = p.ShownRoot + likeBrackets("[.......]", p.Dir[len(p.ShownRoot):])
	}

	f := fileName{Dev: p.Dev, Dir: dir, Name: "*", Type: ".DIR", Ver: ";1"}
	if err := ctx.storeResultant(nam, f); err != nil {
		return err
	}

	if vol, ok := ctx.lookupVolume(p.Lookup); ok {
		path := append(p.RootSpec.names(), dirSpec{Elems: top}.names()...)
		if d, err := filespec.ResolveDirectory(vol, path); err == nil {
			if err := ctx.storeFid(nam+namDID, d.Header.Fid); err != nil {
				return err
			}
		}

		// The level below top is the wildcard one, as in the search for
		// its subdirectories.
		fnb := matchFNB(p.FNB, searchDir{Path: top})

		switch lvl := len(top); {
		case !st.Below:
		case lvl == 0:
			fnb |= fnbWildUFD | uint32(7)<<fnbDirLvls
		case lvl <= 7:
			fnb |= fnbWildSFD1 << (lvl - 1)
		}

		// A walk that got to the deepest level an ellipsis goes to leaves
		// that level's wildcard bits behind (testdata/lnm91's round 2).
		fnb |= st.AtLimit

		if err := ctx.storeLongword(nam+namFNB, fnb); err != nil {
			return err
		}
	}

	return ctx.storeLongword(nam+namWCC, wccDone)
}

// listElementFails ends a search on reaching a search list's element that
// can't be used (FailsNext): its status, with the NAM's strings, FNB, and
// identifiers cleared (VMS 7.1: testdata/lnm91's LIST3). The component
// lengths are those of the expanded string.
func (ctx *Context) listElementFails(nam uint32, p parsedName) (uint32, uint32, error) {
	if err := ctx.storeExpanded(nam, p); err != nil {
		return 0, 0, err
	}

	for _, field := range []uint32{namESL, namRSL, namDVI} {
		if err := ctx.storeByte(nam+field, 0); err != nil {
			return 0, 0, err
		}
	}

	if err := ctx.storeLongword(nam+namFNB, 0); err != nil {
		return 0, 0, err
	}

	for _, field := range []uint32{namDID, namFID} {
		if err := ctx.storeFid(nam+field, ondisk.Fid{}); err != nil {
			return 0, 0, err
		}
	}

	return p.FailsNext, 0, ctx.storeLongword(nam+namWCC, 0)
}

// fixedPrefix is d's elements before the first wildcard or ellipsis, as
// names to look up.
func fixedPrefix(d dirSpec) []string {
	var out []string

	for _, e := range d.Elems {
		if e == ellipsis || strings.ContainsAny(e, "*%") {
			break
		}

		out = append(out, e)
	}

	return dirSpec{Elems: out}.names()
}

// directoryExists reports whether the directory path names one on vol.
func directoryExists(vol *volume.Volume, path []string) bool {
	_, err := filespec.ResolveDirectory(vol, path)

	return err == nil
}

// wildTop is d's elements above its first wildcard or ellipsis, and false
// when it has none.
func wildTop(d dirSpec) ([]string, bool) {
	for i, e := range d.Elems {
		if e == ellipsis || strings.ContainsAny(e, "*%") {
			return append([]string{}, d.Elems[:i]...), true
		}
	}

	return nil, false
}

// nextDir moves st's search to its next directory once the current one
// is finished: the first not yet searched after the current one in the
// walk as the tree is now (searchDirs again), so a directory made since
// the search began is searched if it comes later in the walk, and one
// made behind the search's place isn't. If the current directory has
// gone from the tree, the search goes on through the walk it had.
func (ctx *Context) nextDir(st *searchState, p parsedName) {
	cur := st.Dirs[st.Dir].key()
	st.Visited[cur] = true
	st.Dir++

	if vol, ok := ctx.lookupVolume(p.Lookup); ok {
		fresh := searchDirs(ctx.Identity(), vol, p)

		for i, d := range fresh {
			if d.key() == cur {
				st.Dirs, st.Dir = fresh, i+1

				break
			}
		}
	}

	for st.Dir < len(st.Dirs) && st.Visited[st.Dirs[st.Dir].key()] {
		st.Dir++
	}
}

// key names d for a search's list of directories visited: its path.
func (d *searchDir) key() string { return strings.Join(d.Path, ".") }

// matchFNB is FNB for a file found in d: the parse's bits with the
// directory's level count, and the wildcard bit of each level a
// wildcard or an ellipsis gave.
func matchFNB(fnb uint32, d searchDir) uint32 {
	fnb &^= fnbDirLvlsMask

	if len(d.Path) > 1 {
		fnb |= uint32(min(len(d.Path)-1, 7)) << fnbDirLvls
	}

	for level, wild := range d.Wild {
		switch {
		case !wild:
		case level == 0:
			fnb |= fnbWildUFD
		case level <= 7:
			fnb |= fnbWildSFD1 << (level - 1)
		}
	}

	return fnb
}

// storeExpanded writes p as the NAM's expanded string, its components,
// and FNB.
func (ctx *Context) storeExpanded(nam uint32, p parsedName) error {
	ess, err := ctx.loadByte(nam + namESS)
	if err != nil {
		return err
	}

	esa, err := ctx.loadLongword(nam + namESA)
	if err != nil {
		return err
	}

	if _, err := ctx.storeNameString(nam, esa, ess, namESL, p.fileName); err != nil {
		return err
	}

	return ctx.storeLongword(nam+namFNB, p.FNB)
}

// expandedOrESS writes p as the NAM's expanded string and FNB, returning
// RMS$_ESS when it doesn't fit (FNB then left clear, as $PARSE leaves
// it).
func (ctx *Context) expandedOrESS(nam uint32, p parsedName) (uint32, error) {
	ess, err := ctx.loadByte(nam + namESS)
	if err != nil {
		return 0, err
	}

	esa, err := ctx.loadLongword(nam + namESA)
	if err != nil {
		return 0, err
	}

	overflow, err := ctx.storeNameString(nam, esa, ess, namESL, p.fileName)
	if err != nil || overflow {
		return rmsESSError, err
	}

	return 0, ctx.storeLongword(nam+namFNB, p.FNB)
}

// endSearch writes what a search that has run out leaves in the NAM: the
// expanded string p as the resultant string, and WCC's "done" value.
func (ctx *Context) endSearch(nam uint32, p parsedName) error {
	rss, err := ctx.loadByte(nam + namRSS)
	if err != nil {
		return err
	}

	rsa, err := ctx.loadLongword(nam + namRSA)
	if err != nil {
		return err
	}

	if _, err := ctx.storeNameString(nam, rsa, rss, namRSL, p.fileName); err != nil {
		return err
	}

	return ctx.storeLongword(nam+namWCC, wccDone)
}

// reportMatch writes a file $SEARCH found into nam: the resultant string
// (from the device and directory given) and its components, FID, and DID.
func (ctx *Context) reportMatch(nam uint32, dev, dir string, e ondisk.DirEntry, did ondisk.Fid) (sts, stv uint32, err error) {
	name, typ := splitEntryName(e.Name)

	f := fileName{
		Dev:  dev,
		Dir:  dir,
		Name: name,
		Type: "." + typ,
		Ver:  ";" + strconv.Itoa(int(e.Version)),
	}

	rss, err := ctx.loadByte(nam + namRSS)
	if err != nil {
		return 0, 0, err
	}

	rsa, err := ctx.loadLongword(nam + namRSA)
	if err != nil {
		return 0, 0, err
	}

	overflow, err := ctx.storeNameString(nam, rsa, rss, namRSL, f)
	if err != nil {
		return 0, 0, err
	}

	if overflow {
		return rmsRSSError, 0, nil
	}

	if err := ctx.storeFid(nam+namFID, e.Fid); err != nil {
		return 0, 0, err
	}

	if err := ctx.storeFid(nam+namDID, did); err != nil {
		return 0, 0, err
	}

	return rmsNormal, 0, nil
}

// WildMatch reports whether s matches pattern, "*" matching any run of
// characters and "%" any one: a utility's /EXCLUDE of a file's name.
func WildMatch(pattern, s string) bool { return wildMatch(pattern, s) }
