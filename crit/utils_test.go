package crit

import (
	"testing"
)

func TestFindPs(t *testing.T) {
	root := &PsTree{
		PID: 1,
		Children: []*PsTree{
			{
				PID: 2,
				Children: []*PsTree{
					{
						PID: 3,
					},
				},
			},
			{
				PID: 4,
				Children: []*PsTree{
					{
						PID: 5,
					},
				},
			},
		},
	}

	// Test Case 1: Find an existing process with a valid PID
	ps := root.FindPs(3)
	if ps == nil {
		t.Errorf("FindPs(3) returned nil, expected a valid process")
	}
	if ps != nil && ps.PID != 3 {
		t.Errorf("FindPs(3) returned a process with PID %d, expected 3", ps.PID)
	}

	// Test Case 2: Find a non-existing process with an invalid PID
	nonExistentPID := uint32(999)
	notFoundProcess := root.FindPs(nonExistentPID)
	if notFoundProcess != nil {
		t.Errorf("FindPs(%d) returned a process, expected nil", nonExistentPID)
	}
}

func TestCountBytes(t *testing.T) {
	tests := []struct {
		input int64
		want  string
	}{
		{1000, "1000 B"},
		{5120, "5.0 KB"},
		{100000, "97.7 KB"},
	}

	for _, test := range tests {
		got := countBytes(test.input)
		if got != test.want {
			t.Errorf("want: %s, got: %s", test.want, got)
		}
	}
}

func TestProcessIP(t *testing.T) {
	tests := []struct {
		input []uint32
		want  string
	}{
		{[]uint32{}, ""},
		{[]uint32{0}, "0.0.0.0"},
		{[]uint32{16777343}, "127.0.0.1"},
		{[]uint32{0, 0, 0, 0}, "::"},
		{[]uint32{0, 0, 4294901760, 16777343}, "::ffff:127.0.0.1"},
		{[]uint32{33022, 0, 0, 16777216}, "fe80::1"},
	}

	for _, test := range tests {
		got := processIP(test.input)
		if got != test.want {
			t.Errorf("want: %s, got: %s", test.want, got)
		}
	}
}

func TestSocketHumanNames(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"syn received", getSkState(tcpSynReceived), "SYN_RECV"},
		{"fin wait 1", getSkState(tcpFinWait1), "FIN_WAIT1"},
		{"fin wait 2", getSkState(tcpFinWait2), "FIN_WAIT2"},
		{"ip protocol", getSkProtocol(0), "IP"},
		{"netlink route", getNetlinkProtocol(0), "ROUTE"},
		{"netlink xfrm", getNetlinkProtocol(6), "XFRM"},
		{"unknown netlink protocol", getNetlinkProtocol(42), "42"},
		{"netlink unconnected", getNetlinkState(0), "UNCONNECTED"},
		{"netlink connected", getNetlinkState(1), "CONNECTED"},
		{"unknown netlink state", getNetlinkState(42), "42"},
		{"packet all", getPacketProtocol(0x0300), "ALL"},
		{"packet ipv4", getPacketProtocol(0x0008), "IPV4"},
		{"packet lldp", getPacketProtocol(0xcc88), "0x88cc"},
		{"packet without protocol", getPacketProtocol(0), ""},
		{"unknown family", getAddressFamily(42), "42"},
		{"unknown type", getSkType(42), "42"},
		{"unknown protocol", getSkProtocol(42), "42"},
		{"unknown state", getSkState(tcpState(42)), "42"},
		{"zero state", getSkState(0), ""},
	}

	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("%s: want %q, got %q", test.name, test.want, test.got)
		}
	}
}
