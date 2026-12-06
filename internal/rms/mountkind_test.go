package rms

import (
	"errors"
	"reflect"
	"testing"
)

// TestMountKindDefaultsToSystem checks that Mount and MountMemory, which
// govax's own mounts use, make system volumes with a mount count of 1.
func TestMountKindDefaultsToSystem(t *testing.T) {
	mt := NewMountTable()
	if err := mt.Mount("DUA0:", newTestVolumeFile(t, "SYSVOL"), true); err != nil {
		t.Fatal(err)
	}

	defineRAM(t, mt, "MDA0", 200)
	mountRAM(t, mt, "MDA0", MemoryVolume{Label: "RAM"})

	for _, device := range []string{"DUA0", "MDA0"} {
		o, ok := mt.Ownership(device)
		if !ok || o.Kind != MountSystem || o.MountCount() != 1 || o.Jobs != nil || o.Owner != 0 {
			t.Errorf("%s: Ownership = %+v, %v; want a system volume", device, o, ok)
		}
	}

	if _, ok := mt.Ownership("DUA1"); ok {
		t.Error("Ownership of an unmounted device reported a volume")
	}
}

// TestMountAsKinds checks what MountAs records for each kind: a group's
// number, a shared volume's job, and a private volume's owner, which is
// the job's master unless another PID is named.
func TestMountAsKinds(t *testing.T) {
	cases := []struct {
		name string
		give Ownership
		want Ownership
	}{
		{"system", Ownership{Kind: MountSystem, Group: 7, Job: 9}, Ownership{Kind: MountSystem}},
		{"group", Ownership{Kind: MountGroup, Group: 0o200, Job: 9}, Ownership{Kind: MountGroup, Group: 0o200}},
		{"shared", Ownership{Kind: MountShared, Job: 0x84}, Ownership{Kind: MountShared, Job: 0x84, Jobs: []uint32{0x84}}},
		{"private, master", Ownership{Kind: MountPrivate, Job: 0x84}, Ownership{Kind: MountPrivate, Owner: 0x84, Job: 0x84, Jobs: []uint32{0x84}}},
		{"private, allocator", Ownership{Kind: MountPrivate, Owner: 0x85, Job: 0x84}, Ownership{Kind: MountPrivate, Owner: 0x85, Job: 0x84, Jobs: []uint32{0x84}}},
	}

	for _, c := range cases {
		mt := NewMountTable()
		if err := mt.MountAs("DUA0", newTestVolumeFile(t, "KIND"), true, c.give); err != nil {
			t.Fatalf("%s: MountAs: %v", c.name, err)
		}

		got, _ := mt.Ownership("DUA0")
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Ownership = %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestMountAsRefusals checks that a shared or private mount without a
// job, or an unknown kind, mounts nothing.
func TestMountAsRefusals(t *testing.T) {
	path := newTestVolumeFile(t, "NOJOB")

	for _, o := range []Ownership{{Kind: MountShared}, {Kind: MountPrivate, Owner: 5}, {Kind: MountKind(9), Job: 1}} {
		mt := NewMountTable()

		err := mt.MountAs("DUA0", path, true, o)
		if err == nil {
			t.Errorf("MountAs(%+v) succeeded", o)
		}

		if _, mounted := mt.Lookup("DUA0"); mounted {
			t.Errorf("MountAs(%+v) left a volume mounted", o)
		}
	}

	mt := NewMountTable()
	if err := mt.MountAs("DUA0", path, true, Ownership{Kind: MountShared}); !errors.Is(err, ErrNoJob) {
		t.Errorf("shared without a job: %v, want ErrNoJob", err)
	}
}

// TestMountMemoryAs checks that a RAM disk can be mounted privately.
func TestMountMemoryAs(t *testing.T) {
	mt := NewMountTable()
	defineRAM(t, mt, "MDA0", 200)

	if err := mt.MountMemoryAs("MDA0", true, MemoryVolume{Label: "MINE"}, Ownership{Kind: MountPrivate, Job: 0x90}); err != nil {
		t.Fatal(err)
	}

	if o, _ := mt.Ownership("MDA0"); o.Kind != MountPrivate || o.Owner != 0x90 {
		t.Errorf("Ownership = %+v, want private to 0x90", o)
	}

	if got := mt.MountsOf(0x90); !reflect.DeepEqual(got, []string{"MDA0"}) {
		t.Errorf("MountsOf = %v", got)
	}
}

// TestSharedJoinAndLeave walks a shared volume through two jobs: the
// count rises with each Join, Leave by one keeps it mounted for the
// other, and the last Leave dismounts it.
func TestSharedJoinAndLeave(t *testing.T) {
	mt := NewMountTable()
	if err := mt.MountAs("DUA0", newTestVolumeFile(t, "SHARED"), true, Ownership{Kind: MountShared, Job: 0x84}); err != nil {
		t.Fatal(err)
	}

	if err := mt.Join("DUA0:", 0x90); err != nil {
		t.Fatalf("Join: %v", err)
	}

	if err := mt.Join("DUA0", 0); !errors.Is(err, ErrNoJob) {
		t.Errorf("Join with no job: %v, want ErrNoJob", err)
	}

	o, _ := mt.Ownership("DUA0")
	if o.MountCount() != 2 || !reflect.DeepEqual(o.Jobs, []uint32{0x84, 0x90}) {
		t.Fatalf("after Join: %+v", o)
	}

	if got := mt.MountsOf(0x90); !reflect.DeepEqual(got, []string{"DUA0"}) {
		t.Errorf("MountsOf(0x90) = %v", got)
	}

	if _, err := mt.Leave("DUA0", 0x99, false); !errors.Is(err, ErrNotJoined) {
		t.Errorf("Leave by a stranger: %v, want ErrNotJoined", err)
	}

	gone, err := mt.Leave("DUA0", 0x84, false)
	if err != nil || gone {
		t.Fatalf("first Leave = %v, %v; want kept mounted", gone, err)
	}

	if o, _ := mt.Ownership("DUA0"); o.MountCount() != 1 || o.Job != 0x90 {
		t.Errorf("after first Leave: %+v", o)
	}

	if got := mt.MountsOf(0x84); got != nil {
		t.Errorf("MountsOf(0x84) after its Leave = %v", got)
	}

	gone, err = mt.Leave("DUA0", 0x90, false)
	if err != nil || !gone {
		t.Fatalf("last Leave = %v, %v; want dismounted", gone, err)
	}

	if _, mounted := mt.Lookup("DUA0"); mounted {
		t.Error("volume still mounted after the last Leave")
	}
}

// TestJoinCountsEachMount checks that a job's second MOUNT/SHARE is a
// mount of its own (VMS 7.1: testdata/vol148's M03), that Leave takes
// one away, and that LeaveAll, the end of the job, takes them all.
func TestJoinCountsEachMount(t *testing.T) {
	mt := NewMountTable()
	if err := mt.MountAs("DUA0", newTestVolumeFile(t, "TWICE"), true, Ownership{Kind: MountShared, Job: 0x84}); err != nil {
		t.Fatal(err)
	}

	for _, job := range []uint32{0x84, 0x90, 0x84} {
		if err := mt.Join("DUA0", job); err != nil {
			t.Fatalf("Join(%#x): %v", job, err)
		}
	}

	o, _ := mt.Ownership("DUA0")
	if o.MountCount() != 4 || o.MountsBy(0x84) != 3 || o.MountsBy(0x90) != 1 {
		t.Fatalf("after the joins: %+v", o)
	}

	if gone, err := mt.Leave("DUA0", 0x84, false); err != nil || gone {
		t.Fatalf("Leave = %v, %v", gone, err)
	}

	if o, _ := mt.Ownership("DUA0"); o.MountsBy(0x84) != 2 {
		t.Errorf("after one Leave: %+v", o)
	}

	if gone, err := mt.LeaveAll("DUA0", 0x84, false); err != nil || gone {
		t.Fatalf("LeaveAll = %v, %v", gone, err)
	}

	if o, _ := mt.Ownership("DUA0"); !reflect.DeepEqual(o.Jobs, []uint32{0x90}) {
		t.Errorf("after LeaveAll: %+v", o)
	}
}

// TestJoinSystemAndGroup checks a system or group volume's mounts: its
// own /SYSTEM or /GROUP mount counts one, any job's MOUNT/SHARE joins it,
// and the volume stays mounted until DropBase and every job's Leave have
// taken all of them away, in either order (testdata/vol148's D11, A13).
func TestJoinSystemAndGroup(t *testing.T) {
	for _, o := range []Ownership{{Kind: MountSystem}, {Kind: MountGroup, Group: 1}} {
		mt := NewMountTable()
		if err := mt.MountAs("DUA0", newTestVolumeFile(t, "OTHER"), true, o); err != nil {
			t.Fatal(err)
		}

		if got, _ := mt.Ownership("DUA0"); got.MountCount() != 1 {
			t.Errorf("%v: count %d, want 1", o.Kind, got.MountCount())
		}

		if _, err := mt.Leave("DUA0", 0x84, false); !errors.Is(err, ErrNotJoined) {
			t.Errorf("%v: Leave before a Join = %v, want ErrNotJoined", o.Kind, err)
		}

		if err := mt.Join("DUA0", 0x90); err != nil {
			t.Fatalf("%v: Join = %v", o.Kind, err)
		}

		if gone, err := mt.DropBase("DUA0", false); err != nil || gone {
			t.Fatalf("%v: DropBase = %v, %v; want kept mounted", o.Kind, gone, err)
		}

		if _, err := mt.DropBase("DUA0", false); !errors.Is(err, ErrNoBase) {
			t.Errorf("%v: second DropBase = %v, want ErrNoBase", o.Kind, err)
		}

		if got, _ := mt.Ownership("DUA0"); got.MountCount() != 1 || got.Kind != o.Kind {
			t.Errorf("%v: after DropBase: %+v", o.Kind, got)
		}

		if gone, err := mt.Leave("DUA0", 0x90, false); err != nil || !gone {
			t.Fatalf("%v: last Leave = %v, %v; want dismounted", o.Kind, gone, err)
		}
	}
}

// TestJoinRefusals checks that a private volume can't be joined, and that
// nothing is joined or left where nothing is mounted.
func TestJoinRefusals(t *testing.T) {
	mt := NewMountTable()
	if err := mt.MountAs("DUA0", newTestVolumeFile(t, "OTHER"), true, Ownership{Kind: MountPrivate, Job: 0x84}); err != nil {
		t.Fatal(err)
	}

	if err := mt.Join("DUA0", 0x84); !errors.Is(err, ErrNotShared) {
		t.Errorf("Join of a private volume = %v, want ErrNotShared", err)
	}

	if _, err := mt.DropBase("DUA0", false); !errors.Is(err, ErrNoBase) {
		t.Errorf("DropBase of a private volume = %v, want ErrNoBase", err)
	}

	mt = NewMountTable()
	if err := mt.Join("DUA0", 1); err == nil {
		t.Error("Join of an unmounted device succeeded")
	}

	if _, err := mt.Leave("DUA0", 1, false); err == nil {
		t.Error("Leave of an unmounted device succeeded")
	}
}

// TestLeaveWithFilesOpen checks Decision 6's rule: the last Leave of a
// volume with a file open is refused, and changes nothing, unless forced;
// a Leave that keeps the volume mounted for another job isn't refused.
func TestLeaveWithFilesOpen(t *testing.T) {
	mt := NewMountTable()
	if err := mt.MountAs("DUA0", newTestVolumeFile(t, "OPEN"), true, Ownership{Kind: MountShared, Job: 0x84}); err != nil {
		t.Fatal(err)
	}

	if err := mt.Join("DUA0", 0x90); err != nil {
		t.Fatal(err)
	}

	// The master file directory, accessed: a file open on the volume.
	if _, err := mt.ACPAccess("DUA0", mfd, false); err != nil {
		t.Fatal(err)
	}

	if gone, err := mt.Leave("DUA0", 0x84, false); err != nil || gone {
		t.Fatalf("Leave with another job left = %v, %v", gone, err)
	}

	var open *FilesOpenError
	if gone, err := mt.Leave("DUA0", 0x90, false); !errors.As(err, &open) || gone {
		t.Fatalf("last Leave with a file open = %v, %v; want *FilesOpenError", gone, err)
	}

	if o, _ := mt.Ownership("DUA0"); !reflect.DeepEqual(o.Jobs, []uint32{0x90}) {
		t.Errorf("refused Leave changed the jobs: %+v", o)
	}

	if gone, err := mt.Leave("DUA0", 0x90, true); err != nil || !gone {
		t.Fatalf("forced Leave = %v, %v", gone, err)
	}

	if _, mounted := mt.Lookup("DUA0"); mounted {
		t.Error("volume still mounted after a forced Leave")
	}
}

// TestPrivateLeave checks that the owning job's Leave dismounts a private
// volume, that another job's is refused, and SetOwner.
func TestPrivateLeave(t *testing.T) {
	mt := NewMountTable()
	if err := mt.MountAs("DUA0", newTestVolumeFile(t, "PRIV"), true, Ownership{Kind: MountPrivate, Job: 0x84}); err != nil {
		t.Fatal(err)
	}

	if _, err := mt.Leave("DUA0", 0x90, false); !errors.Is(err, ErrNotJoined) {
		t.Errorf("another job's Leave: %v, want ErrNotJoined", err)
	}

	mt.SetOwner("DUA0", 0x86)

	if o, _ := mt.Ownership("DUA0"); o.Owner != 0x86 || o.Job != 0x84 {
		t.Errorf("after SetOwner: %+v", o)
	}

	if gone, err := mt.Leave("DUA0", 0x84, false); err != nil || !gone {
		t.Fatalf("owner's Leave = %v, %v", gone, err)
	}
}

// TestMountsOfOrder checks MountsOf's order and that it omits system and
// group volumes.
func TestMountsOfOrder(t *testing.T) {
	mt := NewMountTable()

	for _, m := range []struct {
		device string
		o      Ownership
	}{
		{"DUA2", Ownership{Kind: MountPrivate, Job: 0x84}},
		{"DUA0", Ownership{Kind: MountShared, Job: 0x84}},
		{"DUA1", Ownership{Kind: MountSystem}},
		{"DUA3", Ownership{Kind: MountGroup, Group: 1}},
		{"DUA4", Ownership{Kind: MountPrivate, Job: 0x90}},
	} {
		if err := mt.MountAs(m.device, newTestVolumeFile(t, m.device), true, m.o); err != nil {
			t.Fatal(err)
		}
	}

	if got := mt.MountsOf(0x84); !reflect.DeepEqual(got, []string{"DUA0", "DUA2"}) {
		t.Errorf("MountsOf(0x84) = %v", got)
	}

	if got := mt.MountsOf(0); got != nil {
		t.Errorf("MountsOf(0) = %v", got)
	}
}

// TestMountKindString checks the kinds' names.
func TestMountKindString(t *testing.T) {
	for k, want := range map[MountKind]string{
		MountSystem: "SYSTEM", MountGroup: "GROUP", MountShared: "SHARE", MountPrivate: "PRIVATE", MountKind(7): "MountKind(7)",
	} {
		if got := k.String(); got != want {
			t.Errorf("%d: %q, want %q", int(k), got, want)
		}
	}
}
