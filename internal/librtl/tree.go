package librtl

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
)

// LIB$INSERT_TREE, LIB$LOOKUP_TREE, and LIB$TRAVERSE_TREE
// (docs/planning/PHASE-158, subtask 2; the survey's S.2 and decision D.7),
// written from the 5.0 LIB$ manual (LIB-237, LIB-265, LIB-459, and
// section 2.7.5, "Binary Trees") and the VSI LIB$ manual:
//
//	LIB$INSERT_TREE treehead ,symbol ,flags ,user-compare-routine
//	                ,user-allocation-procedure ,new-node [,user-data]
//	LIB$LOOKUP_TREE treehead ,symbol ,user-compare-routine ,new-node
//	LIB$TRAVERSE_TREE treehead ,user-action-procedure [,user-data-address]
//
// The tree is a balanced binary tree (an AVL tree): for every node, the
// heights of its two subtrees differ by at most one. The nodes are the
// program's own memory, which its allocation routine gives out, and the
// program may read them, so their layout is the manual's: the first 10
// bytes of a node are a header the routines own, and the program's data
// follows it.
//
//	offset 0  left link   (longword: the left child's address, or 0)
//	offset 4  right link  (longword: the right child's address, or 0)
//	offset 8  balance     (word: the right subtree's height less the
//	                       left's, so -1, 0, or +1)
//
// The tree head is a longword holding the root node's address, 0 for an
// empty tree. An insertion that rebalances the tree may change it.
//
// The routines know nothing of the keys. They call the program's compare
// routine, which says whether the symbol is less than, equal to, or
// greater than a node's key (a negative, zero, or positive R0). Calling a
// routine of the program's means running VAX code, so these routines run
// on a goroutine of their own (routines.go's callsBack;
// corevms.Environment.Callback).
//
// What the manuals leave open is as VMS 7.1 does it (testdata/lib158's
// round 2, the phase doc's V.12; TestLib158TreesOracle):
//
//   - The balancing is textbook AVL insertion, with single and double
//     rotations.
//   - The compare routine gets three arguments from LIB$INSERT_TREE
//     (symbol, node, user-data) and two from LIB$LOOKUP_TREE (symbol,
//     node). The allocation routine gets three (symbol, new-node,
//     user-data): new-node is LIB$INSERT_TREE's own argument, the cell
//     the routine stores the new node's address in. The action routine
//     gets two (node, user-data). Each argument is passed as the program
//     passed it, and user data left off is passed as 0.
//   - A key already in the tree, without flags bit 0, returns
//     LIB$_KEYALRINS with the existing node in new-node, and the
//     allocation routine isn't called. With the bit, the new node goes to
//     the left of the node it equals: the search goes left on equal.
//   - An allocation routine that fails makes LIB$INSERT_TREE return
//     LIB$_INSVIRMEM, whatever the routine returned, the tree unchanged.
//   - LIB$LOOKUP_TREE of a key not there returns LIB$_KEYNOTFOU and
//     leaves new-node alone.
//   - The traversal is in order, a duplicate before the node it equals,
//     and stops at the first action that fails, returning its status.
//   - Success is LIB$_NORMAL, and nothing is signaled.
//
// LIB$INSERT_TREE writes the new node's header (both links 0, balance 0)
// before linking it in. VMS's program cleared it itself, so whether VMS
// writes it too is unconfirmed; a routine that relies on it can't tell.

// The node header's fields.
const (
	nodeLeft    = 0
	nodeRight   = 4
	nodeBalance = 8
)

// The routines' statuses.
var (
	libKeyAlrIns = vmsdef.LibrarySymbols["LIB$_KEYALRINS"]
	libKeyNotFou = vmsdef.LibrarySymbols["LIB$_KEYNOTFOU"]
)

// treeFlagDuplicates is LIB$INSERT_TREE's flags bit 0: insert a key
// that is already in the tree.
const treeFlagDuplicates = 1

// A direction in the tree: the side of a node a search goes to, or the
// side a node's balance leans to. The values are chosen so that a
// balance plus a direction is the balance after that side grows.
const (
	goLeft  = -1
	goRight = 1
)

// tree reads and writes a tree's nodes in the program's memory. Each
// method returns a memory error as the load or store gave it; the routine
// that called it turns that into an access violation (memoryFault).
type tree struct {
	env *corevms.Environment
}

// link returns node's link on side dir.
func (t tree) link(node uint32, dir int) (uint32, error) {
	offset := uint32(nodeLeft)
	if dir == goRight {
		offset = nodeRight
	}

	return t.env.Memory().LoadLongword(t.env.CPU(), node+offset)
}

// setLink stores child as node's link on side dir.
func (t tree) setLink(node uint32, dir int, child uint32) error {
	offset := uint32(nodeLeft)
	if dir == goRight {
		offset = nodeRight
	}

	return writing(t.env.Memory().StoreLongword(t.env.CPU(), node+offset, child))
}

// balance returns node's balance word, as a signed number.
func (t tree) balance(node uint32) (int, error) {
	w, err := t.env.Memory().LoadWord(t.env.CPU(), node+nodeBalance)

	return int(int16(w)), err
}

// setBalance stores node's balance word.
func (t tree) setBalance(node uint32, b int) error {
	return writing(t.env.Memory().StoreWord(t.env.CPU(), node+nodeBalance, uint16(int16(b))))
}

// rotate rebalances the subtree rooted at a, whose side dir has grown two
// levels taller than its other side, and returns the subtree's new root.
// It is the textbook AVL rotation:
//
//   - When a's child on side dir, b, leans the same way, a single
//     rotation makes b the root, a its child on the other side, and b's
//     inner subtree a's.
//   - When b leans the other way, its inner child c becomes the root, with
//     a and b as its children (a double rotation), and the balances of a
//     and b come from the way c leaned.
//
// The subtree's height is then what it was before the insertion, so no
// node above it needs a new balance.
func (t tree) rotate(a uint32, dir int) (uint32, error) {
	b, err := t.link(a, dir)
	if err != nil {
		return 0, err
	}

	bb, err := t.balance(b)
	if err != nil {
		return 0, err
	}

	if bb == dir {
		inner, err := t.link(b, -dir)
		if err != nil {
			return 0, err
		}

		return b, firstError(
			t.setLink(a, dir, inner),
			t.setLink(b, -dir, a),
			t.setBalance(a, 0),
			t.setBalance(b, 0),
		)
	}

	c, err := t.link(b, -dir)
	if err != nil {
		return 0, err
	}

	cOuter, err := t.link(c, dir)
	if err != nil {
		return 0, err
	}

	cInner, err := t.link(c, -dir)
	if err != nil {
		return 0, err
	}

	cb, err := t.balance(c)
	if err != nil {
		return 0, err
	}

	// a keeps what was on its own side; b what was on its own. Where c
	// leaned says which of them got the shorter of c's subtrees.
	aBalance, bBalance := 0, 0

	switch cb {
	case dir:
		aBalance = -dir
	case -dir:
		bBalance = dir
	}

	return c, firstError(
		t.setLink(b, -dir, cOuter),
		t.setLink(c, dir, b),
		t.setLink(a, dir, cInner),
		t.setLink(c, -dir, a),
		t.setBalance(a, aBalance),
		t.setBalance(b, bBalance),
		t.setBalance(c, 0),
	)
}

// firstError returns the first of errs that isn't nil.
func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}

	return nil
}

// treeStep is one node on the path from the root to where a new node
// goes: the node, and the side the search left it by.
type treeStep struct {
	node uint32
	dir  int
}

// libInsertTree is LIB$INSERT_TREE.
func libInsertTree(env *corevms.Environment, argv []uint32) (uint32, error) {
	head, symbol, flagsAddr := arg(argv, 0), arg(argv, 1), arg(argv, 2)
	compare, allocate, newNode, user := arg(argv, 3), arg(argv, 4), arg(argv, 5), arg(argv, 6)
	mem, cpu := env.Memory(), env.CPU()
	t := tree{env}

	flags, err := mem.LoadLongword(cpu, flagsAddr)
	if err != nil {
		return memoryFault(env, err)
	}

	root, err := mem.LoadLongword(cpu, head)
	if err != nil {
		return memoryFault(env, err)
	}

	// Search down from the root, as a lookup does, keeping the path.
	var path []treeStep

	for node := root; node != 0; {
		r0, err := env.Callback(compare, symbol, node, user)
		if err != nil {
			return r0, err
		}

		order := int32(r0)
		if order == 0 && flags&treeFlagDuplicates == 0 {
			if err := mem.StoreLongword(cpu, newNode, node); err != nil {
				return memoryFault(env, writing(err))
			}

			return libKeyAlrIns, nil
		}

		dir := goLeft
		if order > 0 {
			dir = goRight
		}

		path = append(path, treeStep{node, dir})

		if node, err = t.link(node, dir); err != nil {
			return memoryFault(env, err)
		}
	}

	status, err := env.Callback(allocate, symbol, newNode, user)
	if err != nil {
		return status, err
	}

	if status&1 == 0 {
		return libInsVirMem, nil
	}

	node, err := mem.LoadLongword(cpu, newNode)
	if err != nil {
		return memoryFault(env, err)
	}

	if err := firstError(t.setLink(node, goLeft, 0), t.setLink(node, goRight, 0), t.setBalance(node, 0)); err != nil {
		return memoryFault(env, err)
	}

	if err := insertNode(t, head, path, node); err != nil {
		return memoryFault(env, err)
	}

	return libNormal, nil
}

// insertNode links node, a new leaf, in at the end of path (or as the
// root, when the tree is empty), then walks back up the path fixing the
// balances: each node's grows by one toward the side the new node is on,
// until one comes back to 0 (that subtree is no taller than before) or
// would reach ±2, where a rotation restores it (and the subtree's height
// too). A rotation's new subtree root is linked where the old one was:
// in its parent, or in the tree head.
func insertNode(t tree, head uint32, path []treeStep, node uint32) error {
	if len(path) == 0 {
		return writing(t.env.Memory().StoreLongword(t.env.CPU(), head, node))
	}

	last := path[len(path)-1]
	if err := t.setLink(last.node, last.dir, node); err != nil {
		return err
	}

	for i := len(path) - 1; i >= 0; i-- {
		step := path[i]

		b, err := t.balance(step.node)
		if err != nil {
			return err
		}

		switch grown := b + step.dir; {
		case b == 0:
			// Balanced before, leaning now: this subtree grew, so the
			// node above it may need a new balance too.
			if err := t.setBalance(step.node, grown); err != nil {
				return err
			}

			continue
		case grown == 0:
			// The shorter side caught up: no taller than before.
			return t.setBalance(step.node, 0)
		}

		top, err := t.rotate(step.node, step.dir)
		if err != nil {
			return err
		}

		if i == 0 {
			return writing(t.env.Memory().StoreLongword(t.env.CPU(), head, top))
		}

		parent := path[i-1]

		return t.setLink(parent.node, parent.dir, top)
	}

	return nil
}

// libLookupTree is LIB$LOOKUP_TREE.
func libLookupTree(env *corevms.Environment, argv []uint32) (uint32, error) {
	head, symbol, compare, newNode := arg(argv, 0), arg(argv, 1), arg(argv, 2), arg(argv, 3)
	mem, cpu := env.Memory(), env.CPU()
	t := tree{env}

	node, err := mem.LoadLongword(cpu, head)
	if err != nil {
		return memoryFault(env, err)
	}

	for node != 0 {
		r0, err := env.Callback(compare, symbol, node)
		if err != nil {
			return r0, err
		}

		order := int32(r0)
		if order == 0 {
			if err := mem.StoreLongword(cpu, newNode, node); err != nil {
				return memoryFault(env, writing(err))
			}

			return libNormal, nil
		}

		dir := goLeft
		if order > 0 {
			dir = goRight
		}

		if node, err = t.link(node, dir); err != nil {
			return memoryFault(env, err)
		}
	}

	return libKeyNotFou, nil
}

// libTraverseTree is LIB$TRAVERSE_TREE: an in-order walk, the left
// subtree, the node, then the right subtree. The nodes still to visit
// are kept on a stack in Go, and each link is read from memory when the
// walk reaches it, so an action routine sees the tree as it is.
func libTraverseTree(env *corevms.Environment, argv []uint32) (uint32, error) {
	head, action, user := arg(argv, 0), arg(argv, 1), arg(argv, 2)
	t := tree{env}

	node, err := env.Memory().LoadLongword(env.CPU(), head)
	if err != nil {
		return memoryFault(env, err)
	}

	var pending []uint32

	for node != 0 || len(pending) > 0 {
		// Go as far left as the tree goes, remembering the way back.
		for node != 0 {
			pending = append(pending, node)

			if node, err = t.link(node, goLeft); err != nil {
				return memoryFault(env, err)
			}
		}

		node = pending[len(pending)-1]
		pending = pending[:len(pending)-1]

		status, err := env.Callback(action, node, user)
		if err != nil {
			return status, err
		}

		if status&1 == 0 {
			return status, nil
		}

		if node, err = t.link(node, goRight); err != nil {
			return memoryFault(env, err)
		}
	}

	return libNormal, nil
}
