package anldisk

import (
	"github.com/tucats/ods2/ondisk"
)

// bitmap is stage 4: BITMAP.SYS's bits against the clusters the headers
// claim (stage 3's claim). A run of clusters marked allocated that no file
// claims is ALLOCCLR; a run of claimed clusters marked free is ALLOCSET,
// the dangerous one, since the blocks could be handed out again. Then each
// file's blocks another file claims too (MULTALLOC). VMS 7.1 reported no
// ALLOCEXT, a lost extension header's clusters counting as claimed (the
// Phase 163 probe), so neither does this.
func (s *scan) bitmap() error {
	bm, ok := s.headers[ondisk.BitmapFileFid.Number()]
	if !ok || bm.badMap {
		return &FatalError{Ident: "OPENBITMAP", Args: []any{1}}
	}

	total := s.totalClusters()

	// The blocks before the first file, up to and including the home
	// block, belong to no file but are always allocated.
	reserved := func(c uint32) bool { return c*s.cluster <= s.home.HomeLBN }

	var bits []byte

	for vbn := uint32(2); uint32(len(bits))*8 < total; vbn++ {
		lbn, ok := mapLBN(bm.chain, vbn)
		if !ok {
			break // BADBITMAP, stage 1: the clusters past its end are judged allocated
		}

		raw, err := s.block(lbn)
		if err != nil {
			return err
		}

		bits = append(bits, raw...)
	}

	// kind is a cluster's finding: "" when the bitmap is right.
	kind := func(c uint32) string {
		allocated := uint32(len(bits))*8 <= c || !ondisk.BitmapTest(bits, c) // a set bit is a free cluster
		claimed := s.claims[c] > 0 || reserved(c)

		switch {
		case claimed && !allocated:
			return "ALLOCSET"
		case !claimed && allocated && uint32(len(bits))*8 > c:
			return "ALLOCCLR"
		}

		return ""
	}

	// The free blocks now and as they should be: VMS 7.1's FREESPADRIFT
	// gave the volume's free count, then the count with its ALLOCCLR runs
	// freed and its ALLOCSET runs taken (the probe's ANA1: 1951 and 1954,
	// three blocks ALLOCCLR; ANA2: 1942 and 1953, twelve ALLOCCLR and one
	// ALLOCSET). The free count is the bitmap's here: govax keeps no other
	// (VMS's is in memory, and can drift from its bitmap; Phase 88's run
	// found it so).
	for c := uint32(0); c < total; c++ {
		blocks := min((c+1)*s.cluster, s.disk.Blocks()) - c*s.cluster

		free := uint32(len(bits))*8 > c && ondisk.BitmapTest(bits, c)
		if free {
			s.freeNow += blocks
		}

		if k := kind(c); k == "ALLOCCLR" || (k == "" && free) {
			s.freeRight += blocks
		}
	}

	for c := uint32(0); c < total; {
		k := kind(c)
		if k == "" {
			c++

			continue
		}

		end := c
		for end+1 < total && kind(end+1) == k {
			end++
		}

		first, last := c*s.cluster, min((end+1)*s.cluster, s.disk.Blocks())-1
		repair := Repair{Kind: MarkFree, LBN: first, Count: last - first + 1}

		if k == "ALLOCSET" {
			repair.Kind = MarkAllocated
		}

		s.report.add(Finding{Stage: 4, Ident: k, Args: []any{first, last, 1}, Repair: repair})
		c = end + 1
	}

	s.multiplyAllocated()

	return nil
}

// multiplyAllocated reports, for each file, each run of its virtual blocks
// on clusters another file claims too.
func (s *scan) multiplyAllocated() {
	for _, n := range s.order {
		hd := s.headers[n]
		if hd.isExtension() || hd.badMap {
			continue
		}

		vbn := uint32(1)

		for _, x := range hd.chain {
			for i := uint32(0); i < x.Count; {
				if s.claims[(x.StartLBN+i)/s.cluster] < 2 {
					i++

					continue
				}

				j := i
				for j+1 < x.Count && s.claims[(x.StartLBN+j+1)/s.cluster] >= 2 {
					j++
				}

				s.report.add(Finding{Stage: 4, Ident: "MULTALLOC", File: n, Args: []any{
					fidText(n, hd.h.Fid.Seq), s.spec(hd.name, hd.h.Backlink),
					vbn + i, vbn + j, x.StartLBN + i, x.StartLBN + j, 1,
				}})

				i = j + 1
			}

			vbn += x.Count
		}
	}
}
