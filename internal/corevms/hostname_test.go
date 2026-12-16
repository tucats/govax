package corevms

import "testing"

// TestParseNodeName: vax.node.name takes 1 to 15 letters, digits, and
// underscores, at least one a letter, and gives the name in upper case.
func TestParseNodeName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		value, want string
		ok          bool
	}{
		{"Dev1", "DEV1", true},
		{"  zeus  ", "ZEUS", true},
		{"BUILD_01", "BUILD_01", true},
		{"ABCDEFGHIJKLMNO", "ABCDEFGHIJKLMNO", true}, // 15
		{"ABCDEFGHIJKLMNOP", "", false},              // 16
		{"", "", false},
		{"   ", "", false},
		{"123", "", false}, // no letter
		{"MY-NODE", "", false},
		{"NODE$1", "", false},
		{"node.example", "", false},
		{"NÖDE", "", false},
	}

	for _, tc := range cases {
		got, ok := ParseNodeName(tc.value)
		if got != tc.want || ok != tc.ok {
			t.Errorf("ParseNodeName(%q) = %q, %v; want %q, %v", tc.value, got, ok, tc.want, tc.ok)
		}
	}
}

// TestNodeNameFromHost: the host's short name made a node name, GOVAX
// when it leaves none.
func TestNodeNameFromHost(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"mymac":                    "MYMAC",
		"BabyGrand":                "BABYGRAND",
		"build-01":                 "BUILD_01",
		"a-very-long-host-name-01": "A_VERY_LONG_HOS",
		"host+name":                "HOSTNAME",
		"":                         "GOVAX",
		"1234":                     "GOVAX",
		"---":                      "GOVAX",
	}

	for host, want := range cases {
		if got := nodeNameFromHost(host); got != want {
			t.Errorf("nodeNameFromHost(%q) = %q, want %q", host, got, want)
		}
	}

	if got := HostNodeName(); got == "" {
		t.Error("HostNodeName is empty")
	} else if _, ok := ParseNodeName(got); !ok {
		t.Errorf("HostNodeName = %q, not a node name", got)
	}
}

// TestSetNodeName: both of the node's names are the name in upper case.
func TestSetNodeName(t *testing.T) {
	t.Parallel()

	sys := &System{NodeName: nominalNodeName, HostName: "BabyGrand"}
	sys.SetNodeName("Dev1")

	if sys.NodeName != "DEV1" || sys.HostName != "DEV1" {
		t.Errorf("after SetNodeName(Dev1), NodeName = %q, HostName = %q; want DEV1 for both", sys.NodeName, sys.HostName)
	}
}
