package dclcmd

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/rms"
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
	b.Yield = func() bool { return turns.yield(1) }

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

	want := "LIBRAR-F-OPENIN, error opening DUA0:[000000]T.TLB; as input\n-RMS-E-FLK, file currently locked by another user"
	if errB == nil || !strings.Contains(errB.Error(), want) {
		t.Fatalf("B: %v %s; want %q", errB, outB, want)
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
// LBR$OPEN to update holds it (rms.Session.HoldFile): without a yield point
// it fails with OPENIN over RMS$_FLK; with one, it waits for the program to
// let the library go, and changes it.
func TestLibraryWaitsForProgram(t *testing.T) {
	t.Parallel()

	a, b, _, outB := libraryPair(t)

	lib := rms.FileLocation{Name: "DUA0:[000000]T.TLB;1"}

	held, err := a.ContainerSession.HoldFile(lib, true)
	if err != nil {
		t.Fatal(err)
	}

	err = b.Library(insertTwo)
	if err == nil || !strings.Contains(err.Error(), "-RMS-E-FLK") {
		t.Fatalf("got %v %s, want RMS$_FLK", err, outB)
	}

	yields := 0
	b.Yield = func() bool {
		yields++
		if yields == 3 {
			_ = held.Deaccess()
		}

		return true
	}

	if err := b.Library(insertTwo); err != nil {
		t.Fatalf("B: %v %s", err, outB)
	}

	if yields < 3 {
		t.Fatalf("B didn't wait (%d yields)", yields)
	}

	b.Yield = nil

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
