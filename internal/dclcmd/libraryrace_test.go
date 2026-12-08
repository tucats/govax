package dclcmd

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// Two users changing one library at once (docs/planning/PHASE-155 -
// library updates.md): the second user's LIBRARY runs while the first's
// gives the machine up, as the multiuser scheduler may run it.

// libraryPair is a text library T.TLB, made empty, and two users' Contexts
// on its volume, each a process with its own RMS session: a and b. The
// volume holds ONE.TXT and TWO.TXT.
func libraryPair(t *testing.T) (a, b *Context, outA, outB *bytes.Buffer) {
	t.Helper()

	a, outA = newFortranContext(t, map[string][]string{
		"ONE.TXT": {"one"},
		"TWO.TXT": {"two"},
	})

	if err := a.Library(LibraryOptions{Library: "T.TLB", Create: true, Text: true}); err != nil {
		t.Fatal(err, outA.String())
	}

	sb := rms.NewSession(a.ContainerSession.Mounts)
	if err := sb.SetDefault("DUA0:[000000]"); err != nil {
		t.Fatal(err)
	}

	outB = &bytes.Buffer{}

	return a, &Context{ContainerSession: sb, Out: outB}, outA, outB
}

// libraryModules is T.TLB's listing.
func libraryModules(t *testing.T, c *Context, out *bytes.Buffer) string {
	t.Helper()

	out.Reset()

	if err := c.Library(LibraryOptions{Library: "T.TLB", Text: true, List: true}); err != nil {
		t.Fatal(err)
	}

	return out.String()
}

// insertOne and insertTwo are each user's LIBRARY/INSERT.
var (
	insertOne = LibraryOptions{Library: "T.TLB", Text: true, Inputs: []string{"ONE.TXT"}}
	insertTwo = LibraryOptions{Library: "T.TLB", Text: true, Inputs: []string{"TWO.TXT"}}
)

// TestLibraryConcurrentInsertWaits has B's LIBRARY start while A's holds the
// library, each giving the machine to the other at its yield points: B
// waits for A's to finish, then makes its own change to the library A
// wrote, so that both modules are in it.
func TestLibraryConcurrentInsertWaits(t *testing.T) {
	t.Parallel()

	a, b, outA, outB := libraryPair(t)

	var turns batonPair

	a.Yield = func() bool { return turns.yield(0) }

	// B's wait gives the machine to A until the library is free.
	b.Wait = func(ready func() bool, _ time.Duration) (bool, bool) {
		for !ready() {
			if !turns.yield(1) {
				break
			}
		}

		return true, false
	}

	turns.start()

	var (
		errB error
		wg   sync.WaitGroup
	)

	wg.Go(func() {
		turns.wait(1)

		defer turns.finish(1)

		errB = b.Library(insertTwo)
	})

	errA := a.Library(insertOne)
	turns.finish(0)
	wg.Wait()

	a.Yield = nil

	if errA != nil || errB != nil {
		t.Fatalf("A: %v %s; B: %v %s", errA, outA, errB, outB)
	}

	if turns.switches < 2 {
		t.Fatalf("the two commands didn't run at once (%d switches)", turns.switches)
	}

	listing := libraryModules(t, a, outA)
	for _, module := range []string{"ONE", "TWO"} {
		if !strings.Contains(listing, module) {
			t.Errorf("module %s is missing:\n%s", module, listing)
		}
	}
}

// TestLibraryConcurrentInsertLocked has B's LIBRARY, which can't give the
// machine up, find the library A's holds: it fails with OPENIN over
// RMS$_FLK and changes nothing, and A's change is made.
func TestLibraryConcurrentInsertLocked(t *testing.T) {
	t.Parallel()

	a, b, outA, outB := libraryPair(t)

	var errB error

	ran := false
	a.Yield = func() bool {
		if !ran {
			ran = true
			errB = b.Library(insertTwo)
		}

		return true
	}

	errA := a.Library(insertOne)
	a.Yield = nil

	if errA != nil || !ran {
		t.Fatalf("A: %v %s (B ran: %v)", errA, outA, ran)
	}

	// VMS 7.1's message and $STATUS, OPENIN with its message shown
	// (testdata/lbr155's H02).
	want := "LIBRAR-F-OPENIN, error opening DUA0:[000000]T.TLB; as input\n-RMS-E-FLK, file currently locked by another user"

	var cond vmserrors.ConditionError
	if !errors.As(errB, &cond) || !strings.Contains(cond.Text, want) || cond.Status != 0x1086109C {
		t.Fatalf("B: %#v %s; want %q, %%X1086109C", errB, outB, want)
	}

	listing := libraryModules(t, a, outA)
	if !strings.Contains(listing, "ONE") || strings.Contains(listing, "TWO") {
		t.Errorf("want ONE alone:\n%s", listing)
	}

	// The hold went with A's command: B's LIBRARY now works.
	if err := b.Library(insertTwo); err != nil {
		t.Fatalf("B again: %v %s", err, outB)
	}
}

// batonPair runs two goroutines one at a time, as the machine runs
// processes: each runs until it yields or finishes, and the other goes on.
// Goroutine 0 runs first.
type batonPair struct {
	mu       sync.Mutex
	turn     [2]chan struct{}
	done     [2]bool
	switches int
}

func (p *batonPair) start() {
	p.turn = [2]chan struct{}{make(chan struct{}), make(chan struct{})}
}

// wait is where goroutine me starts: when the other first hands it the
// machine.
func (p *batonPair) wait(me int) { <-p.turn[me] }

// yield hands the machine to the other goroutine, if it hasn't finished,
// and waits for it back, reporting whether it was given up.
func (p *batonPair) yield(me int) bool {
	p.mu.Lock()
	other := 1 - me
	gone := p.done[other]

	if !gone {
		p.switches++
	}
	p.mu.Unlock()

	if gone {
		return false
	}

	p.turn[other] <- struct{}{}
	<-p.turn[me]

	return true
}

// finish ends goroutine me's turns, handing the machine to the other if it
// still runs.
func (p *batonPair) finish(me int) {
	p.mu.Lock()
	p.done[me] = true
	gone := p.done[1-me]
	p.mu.Unlock()

	if !gone {
		p.turn[1-me] <- struct{}{}
	}
}

// TestLibraryWaitsForProgram has B's LIBRARY find T.TLB held as a program's
// LBR$OPEN to update holds it (rms.Session.HoldFile): where it can't wait,
// it fails with OPENIN over RMS$_FLK; where it can, it waits until the
// program lets the library go, and changes it.
func TestLibraryWaitsForProgram(t *testing.T) {
	t.Parallel()

	a, b, _, outB := libraryPair(t)

	lib := rms.FileLocation{Name: "DUA0:[000000]T.TLB;1"}

	held, err := a.ContainerSession.HoldFile(lib, true)
	if err != nil {
		t.Fatal(err)
	}

	// No Wait, and a Wait that can't wait.
	for _, wait := range []func(func() bool, time.Duration) (bool, bool){
		nil,
		func(func() bool, time.Duration) (bool, bool) { return false, false },
	} {
		b.Wait = wait

		err = b.Library(insertTwo)
		if err == nil || !strings.Contains(err.Error(), "-RMS-E-FLK") {
			t.Fatalf("got %v %s, want RMS$_FLK", err, outB)
		}
	}

	waits := 0
	b.Wait = func(ready func() bool, limit time.Duration) (bool, bool) {
		waits++

		if ready() {
			t.Error("the library is free while the program holds it")
		}

		if limit <= 0 || limit > libraryWait {
			t.Errorf("waited for %v", limit)
		}

		// The program lets the library go while B waits.
		_ = held.Deaccess()

		if !ready() {
			t.Error("the library isn't free once the program let it go")
		}

		return true, false
	}

	if err := b.Library(insertTwo); err != nil {
		t.Fatalf("B: %v %s", err, outB)
	}

	if waits != 1 {
		t.Fatalf("B waited %d times", waits)
	}

	b.Wait = nil

	if listing := libraryModules(t, b, outB); !strings.Contains(listing, "TWO") {
		t.Errorf("TWO is missing:\n%s", listing)
	}

	// LIBRARY's hold went with its command: the program's hold may be
	// taken again.
	again, err := a.ContainerSession.HoldFile(lib, true)
	if err != nil {
		t.Fatal(err)
	}

	_ = again.Deaccess()
}

// TestLibraryWaitInterrupted has a Ctrl/Y end B's wait for a library a
// program holds: the command ends with no message, $STATUS SS$_CONTROLY,
// and nothing changed or held.
func TestLibraryWaitInterrupted(t *testing.T) {
	t.Parallel()

	a, b, outA, outB := libraryPair(t)

	lib := rms.FileLocation{Name: "DUA0:[000000]T.TLB;1"}

	held, err := a.ContainerSession.HoldFile(lib, true)
	if err != nil {
		t.Fatal(err)
	}

	b.Wait = func(func() bool, time.Duration) (bool, bool) { return true, true }

	err = b.Library(insertTwo)

	var cond vmserrors.ConditionError
	if !errors.As(err, &cond) || cond.Status != ssControlY || !vmserrors.MessageInhibited(err) {
		t.Fatalf("got %#v, want SS$_CONTROLY with no message", err)
	}

	if outB.Len() != 0 {
		t.Errorf("B wrote %q", outB)
	}

	_ = held.Deaccess()

	if listing := libraryModules(t, a, outA); strings.Contains(listing, "TWO") {
		t.Errorf("TWO was inserted:\n%s", listing)
	}

	// B held nothing afterwards.
	again, err := a.ContainerSession.HoldFile(lib, true)
	if err != nil {
		t.Fatal(err)
	}

	_ = again.Deaccess()
}

// TestLibraryReadersWait holds LIBRARY's readers and its updaters to what
// VMS 7.1's did with a library a program held (testdata/lbr155): a reader
// (/LIST) waits for a hold to update, and fails with OPENIN over RMS$_FLK
// where it can't wait, the library named with its version (H05's LINK);
// a hold to read is shared with a reader at once (H06), and an updater
// waits for it, its failure naming the library with its version too.
func TestLibraryReadersWait(t *testing.T) {
	t.Parallel()

	a, b, _, outB := libraryPair(t)

	lib := rms.FileLocation{Name: "DUA0:[000000]T.TLB;1"}
	list := LibraryOptions{Library: "T.TLB", Text: true, List: true}

	held, err := a.ContainerSession.HoldFile(lib, true)
	if err != nil {
		t.Fatal(err)
	}

	err = b.Library(list)
	if want := "LIBRAR-F-OPENIN, error opening DUA0:[000000]T.TLB;1 as input\n-RMS-E-FLK"; err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("/LIST under a hold to update: %v %s; want %q", err, outB, want)
	}

	// Where it can wait, it waits until the program lets the library go.
	b.Wait = func(ready func() bool, _ time.Duration) (bool, bool) {
		if ready() {
			t.Error("the library is free to read while the program holds it to update")
		}

		_ = held.Deaccess()

		return true, false
	}

	outB.Reset()

	if err := b.Library(list); err != nil || !strings.Contains(outB.String(), "Directory of TEXT library") {
		t.Fatalf("/LIST after the wait: %v %s", err, outB)
	}

	// A hold to read: /LIST goes at once, an insert waits.
	b.Wait = nil

	reading, err := a.ContainerSession.HoldFile(lib, false)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = reading.Deaccess() }()

	if err := b.Library(list); err != nil {
		t.Fatalf("/LIST under a hold to read: %v %s", err, outB)
	}

	err = b.Library(insertTwo)
	if want := "LIBRAR-F-OPENIN, error opening DUA0:[000000]T.TLB;1 as input\n-RMS-E-FLK"; err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("an insert under a hold to read: %v %s; want %q", err, outB, want)
	}
}
