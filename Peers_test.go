/*
File Name:  Peers_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/protocol"
)

// TestTextAge tests the text of a time that has passed: its highest unit, hours below 2 days.
func TestTextAge(t *testing.T) {
	tests := []struct {
		age      time.Duration
		expected string
	}{
		{0, "0s"},
		{999 * time.Millisecond, "0s"},
		{2 * time.Second, "2s"},
		{59*time.Second + 999*time.Millisecond, "59s"},
		{time.Minute, "1m"},
		{725 * time.Second, "12m"},
		{time.Hour - time.Second, "59m"},
		{time.Hour, "1h"},
		{47*time.Hour + 59*time.Minute, "47h"},
		{48 * time.Hour, "2d"},
		{30 * 24 * time.Hour, "30d"},
	}

	for _, test := range tests {
		if text := textAge(test.age); text != test.expected {
			t.Errorf("%s: %q, expected %q", test.age, text, test.expected)
		}
	}

	c, _ := testConsole()
	if text := c.textAgeOrNone(-1, " ago"); text != "-" {
		t.Errorf("no time: %q", text)
	}
	if text := c.textAgeOrNone(0, " ago"); text != "0s ago" {
		t.Errorf("time 0: %q", text)
	}
	if text := c.textAgeOrNone(3*time.Minute, ""); text != "3m" {
		t.Errorf("3 minutes: %q", text)
	}
}

// TestSince tests the time from a moment to now: negative for a moment that is not set, and 0 for one after now.
func TestSince(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	if age := since(time.Time{}, now); age >= 0 {
		t.Errorf("moment that is not set: %s", age)
	}
	if age := since(now.Add(-90*time.Second), now); age != 90*time.Second {
		t.Errorf("moment 90 seconds ago: %s", age)
	}
	if age := since(now, now); age != 0 {
		t.Errorf("moment now: %s", age)
	}
	if age := since(now.Add(time.Second), now); age != 0 {
		t.Errorf("moment after now: %s", age)
	}
}

// TestTextRTT tests the text of a round-trip time.
func TestTextRTT(t *testing.T) {
	c, _ := testConsole()

	tests := []struct {
		rtt      time.Duration
		expected string
	}{
		{0, "-"},
		{-time.Millisecond, "-"},
		{82 * time.Millisecond, "82ms"},
		{360400 * time.Microsecond, "360ms"},
		{360500 * time.Microsecond, "361ms"},
		{1203 * time.Millisecond, "1.203s"},
		{300 * time.Microsecond, "0s"},
	}

	for _, test := range tests {
		if text := c.textRTT(test.rtt); text != test.expected {
			t.Errorf("%s: %q, expected %q", test.rtt, text, test.expected)
		}
	}
}

// testPeerRows returns the peers of the tests of the peer list.
func testPeerRows() []peerRow {
	return []peerRow{
		{publicKey: testPeerID([]byte{0x4a, 0x93, 0xe8, 0x1d}, 0x11), root: true, active: true, features: 1<<protocol.FeatureIPv4Listen | 1<<protocol.FeatureIPv6Listen | 1<<protocol.FeatureRelayFile, address: "198.51.100.141:112", rtt: 82 * time.Millisecond, seen: 2 * time.Second,
			sent: 10, received: 12, client: "Peernet Root/Alpha 11/2026-12-10", geo: geoRecord{country: "NL", city: "Amsterdam", asNumber: 64496, organization: "Example Network B.V."}},
		{publicKey: testPeerID([]byte{0xcf, 0xcc, 0x40, 0xcf}, 0x77), nat: true, active: true, features: 1 << protocol.FeatureIPv4Listen, address: "198.51.100.22:41665", rtt: 360400 * time.Microsecond, seen: 59 * time.Second,
			sent: 9, received: 11, client: "Peernet Cmd/Alpha 11/2026-12-10", geo: geoRecord{country: "DE", asNumber: 64511, organization: "Example Telecommunications Holding B.V."}, connections: []connectionRow{
				{status: core.ConnectionActive, adapter: "WAN", local: "192.0.2.231:112", remote: "198.51.100.22:41665", rtt: 360400 * time.Microsecond, lastIn: 2 * time.Second, lastOut: 3 * time.Minute, portInternal: 58546,
					geo: geoRecord{country: "DE", subdivision: "Hesse", asNumber: 64511, organization: "Example Telecommunications Holding B.V."}},
				{status: core.ConnectionInactive, adapter: "WAN", local: "192.0.2.231:112", remote: "198.51.100.22:112", lastIn: -1, lastOut: 50 * time.Hour, portExternal: 112,
					geo: geoRecord{country: "D\x07", subdivision: "Hesse\x1b[2J", city: "Frankfurt\r\nam Main", asNumber: 64511, organization: "Évil\x1b[2J Net\r\n"}},
				{status: core.ConnectionRemoved, adapter: "Ethernet 2", local: "[2001:db8::12]:112", remote: "[2001:db8:77::9]:112", rtt: time.Millisecond, lastIn: 0, lastOut: -1, portInternal: 112, portExternal: 40112,
					geo: geoRecord{city: "Zürich"}},
			}},
		{publicKey: testPeerID([]byte{0x9b, 0xe0, 0x1d, 0x77}, 0x22), root: true, nat: true, active: true, features: 1 << protocol.FeatureIPv6Listen, address: "[2001:db8:77::9]:112", rtt: 1203 * time.Millisecond, seen: 725 * time.Second,
			sent: 48, received: 51, version: 2, height: 118, client: "Evil\x1b[2J Client\r\n", geo: geoRecord{country: "C\x07", city: "Zürich\x1b[2J", asNumber: 4200000000, organization: "Évil\x1b[2J Net\r\n"}},
		{publicKey: testPeerID([]byte{0x07, 0xd4, 0xc1, 0xaa}, 0x33), nat: true, seen: -1, sent: 12345, received: 2, height: 1},
		{publicKey: testPeerID([]byte{0x5e, 0x2f, 0x90, 0x0b}, 0x44), relayed: true, features: 1 << protocol.FeatureIPv4Listen, seen: 3 * time.Second, sent: 7, received: 8, version: 1, height: 5,
			client: "Peernet Cmd/Alpha 12/2026-12-28", relays: []relayRow{
				{publicKey: testPeerID([]byte{0x4a, 0x93, 0xe8, 0x1d}, 0x11), lastIn: 3 * time.Second, sent: 5, received: 6},
				{publicKey: testPeerID([]byte{0x9b, 0xe0, 0x1d, 0x77}, 0x22), lastIn: 95 * time.Second, sent: 2, received: 2},
			}},
	}
}

// TestTextPeers tests the text of the command peers: the counts of the peers, and a table with a line per peer whose columns are as wide as their cells.
// A peer that is reached via a relay is counted as that, and its line has the relay of the last packet and the count of its further relays in place of an address.
func TestTextPeers(t *testing.T) {
	c, _ := testConsole()

	if text := c.textPeers(nil, false); text != "No peers.\n" {
		t.Errorf("no peers: %q", text)
	}

	line := func(cells ...any) string {
		return fmt.Sprintf("%-10s  %-5s  %-20s  %6s  %4s  %5s  %4s  %3s  %6s  %s", cells...)
	}

	expected := []string{
		"5 peers: 2 root, 3 active, 1 passive, 3 behind NAT, 1 via relay",
		"",
		line("Peer ID", "Flags", "Address", "RTT", "Seen", "Sent", "Recv", "Ver", "Height", "Client"),
		line("4a93e81d..", "RF46", "198.51.100.141:112", "82ms", "2s", "10", "12", "0", "0", "Peernet Root/Alpha 11/2026-12-10"),
		line("cfcc40cf..", "N4", "198.51.100.22:41665", "360ms", "59s", "9", "11", "0", "0", "Peernet Cmd/Alpha 11/2026-12-10"),
		line("9be01d77..", "RN6", "[2001:db8:77::9]:112", "1.203s", "12m", "48", "51", "2", "118", "Evil_[2J Client__"),
		line("07d4c1aa..", "NP", "-", "-", "-", "12345", "2", "0", "1", ""),
		line("5e2f900b..", "T4", "via 4a93e81d.. +1", "-", "3s", "7", "8", "1", "5", "Peernet Cmd/Alpha 12/2026-12-28"),
		"",
		"R root peer   N behind NAT   P passive   T via relay   F relays files   4 listens on IPv4   6 listens on IPv6",
		"peer <peer> prints one peer with its connections.",
	}

	testLines(t, "peers", strings.Split(strings.TrimSuffix(c.textPeers(testPeerRows(), false), "\n"), "\n"), expected)

	// One peer.
	expected = []string{
		"1 peer: 1 root, 1 active, 0 passive, 0 behind NAT",
		"",
		"Peer ID     Flags  Address              RTT  Seen  Sent  Recv  Ver  Height  Client",
		"4a93e81d..  RF46   198.51.100.141:112  82ms    2s    10    12    0       0  Peernet Root/Alpha 11/2026-12-10",
		"",
		"R root peer   N behind NAT   P passive   T via relay   F relays files   4 listens on IPv4   6 listens on IPv6",
		"peer <peer> prints one peer with its connections.",
	}

	testLines(t, "one peer", strings.Split(strings.TrimSuffix(c.textPeers(testPeerRows()[:1], false), "\n"), "\n"), expected)

	// A console with colour and Unicode characters: the Peer ID is grey, the flags have their colours, and the columns keep their width.
	c, _ = testConsoleStyle(consoleStyle{colour: true, glyphs: true})

	expected = []string{
		"3 peers: 1 root, 1 \x1b[32mactive\x1b[0m, 1 \x1b[33mpassive\x1b[0m, 2 behind NAT, 1 via relay",
		"",
		"\x1b[90mPeer ID    Flags  Address                  RTT  Seen   Sent  Recv  Ver  Height  Client\x1b[0m",
		"\x1b[90m9be01d77…\x1b[0m  \x1b[36mR\x1b[0m\x1b[33mN\x1b[0m6    [2001:db8:77::9]:112  1.203s   12m     48    51    2     118  Evil_[2J Client__",
		"\x1b[90m07d4c1aa…\x1b[0m  \x1b[33mN\x1b[0m\x1b[33mP\x1b[0m     —                          —     —  12345     2    0       1  ",
		"\x1b[90m5e2f900b…\x1b[0m  T4     via 4a93e81d… +1           —    3s      7     8    1       5  Peernet Cmd/Alpha 12/2026-12-28",
		"",
		"\x1b[36mR\x1b[0m root peer   \x1b[33mN\x1b[0m behind NAT   \x1b[33mP\x1b[0m passive   T via relay   F relays files   4 listens on IPv4   6 listens on IPv6",
		"\x1b[90mpeer <peer> prints one peer with its connections.\x1b[0m",
	}

	testLines(t, "peers with colour", strings.Split(strings.TrimSuffix(c.textPeers(testPeerRows()[2:], false), "\n"), "\n"), expected)

	// The relays of a peer in the column of the address: none, one, and several.
	c, _ = testConsole()
	relays := testPeerRows()[4].relays

	for n, expected := range []string{"", "via 4a93e81d..", "via 4a93e81d.. +1"} {
		if text := c.textRelays(relays[:n]); text != expected {
			t.Errorf("%d relays: %q, expected %q", n, text, expected)
		}
	}
	if text := c.textRelays([]relayRow{relays[1], relays[0], relays[1]}); text != "via 9be01d77.. +2" {
		t.Errorf("3 relays: %q", text)
	}
	if lines := strings.Split(c.textPeers([]peerRow{{publicKey: relays[0].publicKey, relayed: true}}, false), "\n"); lines[0] != "1 peer: 0 root, 0 active, 0 passive, 0 behind NAT, 1 via relay" || !strings.HasPrefix(lines[3], "4a93e81d..  T      -  ") {
		t.Errorf("relayed peer without a relay: %q, %q", lines[0], lines[3])
	}
}

// TestTextPeersGeoIP tests the text of the command peers with GeoIP: each line has the country, the city, the AS and the ISP of its address at its end.
// A value that the GeoIP files lack, and each value of a peer without an address, is the text for no value. The ISP is cut at 24 characters, and no control character of a value reaches the output.
func TestTextPeersGeoIP(t *testing.T) {
	c, _ := testConsole()

	if text := c.textPeers(nil, true); text != "No peers.\n" {
		t.Errorf("no peers: %q", text)
	}

	line := func(cells ...any) string {
		return fmt.Sprintf("%-10s  %-5s  %-20s  %6s  %4s  %5s  %4s  %3s  %6s  %-32s  %-7s  %-10s  %-12s  %s", cells...)
	}

	expected := []string{
		"5 peers: 2 root, 3 active, 1 passive, 3 behind NAT, 1 via relay",
		"",
		line("Peer ID", "Flags", "Address", "RTT", "Seen", "Sent", "Recv", "Ver", "Height", "Client", "Country", "City", "AS", "ISP"),
		line("4a93e81d..", "RF46", "198.51.100.141:112", "82ms", "2s", "10", "12", "0", "0", "Peernet Root/Alpha 11/2026-12-10", "NL", "Amsterdam", "AS64496", "Example Network B.V."),
		line("cfcc40cf..", "N4", "198.51.100.22:41665", "360ms", "59s", "9", "11", "0", "0", "Peernet Cmd/Alpha 11/2026-12-10", "DE", "-", "AS64511", "Example Telecommunicat.."),
		line("9be01d77..", "RN6", "[2001:db8:77::9]:112", "1.203s", "12m", "48", "51", "2", "118", "Evil_[2J Client__", "C_", "Zürich_[2J", "AS4200000000", "Évil_[2J Net__"),
		line("07d4c1aa..", "NP", "-", "-", "-", "12345", "2", "0", "1", "", "-", "-", "-", "-"),
		line("5e2f900b..", "T4", "via 4a93e81d.. +1", "-", "3s", "7", "8", "1", "5", "Peernet Cmd/Alpha 12/2026-12-28", "-", "-", "-", "-"),
		"",
		"R root peer   N behind NAT   P passive   T via relay   F relays files   4 listens on IPv4   6 listens on IPv6",
		"peer <peer> prints one peer with its connections.",
	}

	testLines(t, "peers", strings.Split(strings.TrimSuffix(c.textPeers(testPeerRows(), true), "\n"), "\n"), expected)

	// A console with colour and Unicode characters: the columns of GeoIP have no colour, and the text for no value and the sign of a cut ISP are Unicode characters.
	c, _ = testConsoleStyle(consoleStyle{colour: true, glyphs: true})

	expected = []string{
		"2 peers: 0 root, 1 \x1b[32mactive\x1b[0m, 1 \x1b[33mpassive\x1b[0m, 2 behind NAT",
		"",
		"\x1b[90mPeer ID    Flags  Address                RTT  Seen   Sent  Recv  Ver  Height  Client                           Country  City  AS       ISP\x1b[0m",
		"\x1b[90mcfcc40cf…\x1b[0m  \x1b[33mN\x1b[0m4     198.51.100.22:41665  360ms   59s      9    11    0       0  Peernet Cmd/Alpha 11/2026-12-10  DE       —     AS64511  Example Telecommunicati…",
		"\x1b[90m07d4c1aa…\x1b[0m  \x1b[33mN\x1b[0m\x1b[33mP\x1b[0m     —                        —     —  12345     2    0       1                                   —        —     —        —",
		"",
		"\x1b[36mR\x1b[0m root peer   \x1b[33mN\x1b[0m behind NAT   \x1b[33mP\x1b[0m passive   T via relay   F relays files   4 listens on IPv4   6 listens on IPv6",
		"\x1b[90mpeer <peer> prints one peer with its connections.\x1b[0m",
	}

	rows := testPeerRows()
	testLines(t, "peers with colour", strings.Split(strings.TrimSuffix(c.textPeers([]peerRow{rows[1], rows[3]}, true), "\n"), "\n"), expected)
}

// TestTextCut tests the text that is cut to a count of characters: a longer text ends with the sign that it is cut, and has the count of characters with it.
func TestTextCut(t *testing.T) {
	plain, _ := testConsole()
	glyphs, _ := testConsoleStyle(consoleStyle{glyphs: true})

	tests := []struct {
		text                          string
		count                         int
		expectedPlain, expectedGlyphs string
	}{
		{"", 24, "", ""},
		{"Example Network B.V.", 24, "Example Network B.V.", "Example Network B.V."},
		{"Example Telecommunicati", 24, "Example Telecommunicati", "Example Telecommunicati"},     // 23 characters
		{"Example Telecommunicatio", 24, "Example Telecommunicatio", "Example Telecommunicatio"},  // 24 characters
		{"Example Telecommunication", 24, "Example Telecommunicat..", "Example Telecommunicati…"}, // 25 characters
		{"Example Telecommunications Holding B.V.", 24, "Example Telecommunicat..", "Example Telecommunicati…"},
		{"Éxämplé Télécömmünïcätïö", 24, "Éxämplé Télécömmünïcätïö", "Éxämplé Télécömmünïcätïö"}, // 24 characters of 2 bytes and more
		{"Éxämplé Télécömmünïcätïön", 24, "Éxämplé Télécömmünïcät..", "Éxämplé Télécömmünïcätï…"},
		{"abcdef", 5, "abc..", "abcd…"},
		{"abcdef", 6, "abcdef", "abcdef"},
	}

	for _, test := range tests {
		if text := plain.textCut(test.text, test.count); text != test.expectedPlain {
			t.Errorf("%q to %d characters: %q, expected %q", test.text, test.count, text, test.expectedPlain)
		}
		if text := glyphs.textCut(test.text, test.count); text != test.expectedGlyphs {
			t.Errorf("%q to %d characters with Unicode characters: %q, expected %q", test.text, test.count, text, test.expectedGlyphs)
		}
	}
}

// TestTextAS tests the text of an autonomous system, and the text of a value that may be none.
func TestTextAS(t *testing.T) {
	for number, expected := range map[uint32]string{0: "", 1: "AS1", 64496: "AS64496", 4294967295: "AS4294967295"} {
		if text := textAS(number); text != expected {
			t.Errorf("%d: %q, expected %q", number, text, expected)
		}
	}

	c, _ := testConsole()
	if text := c.textOrNone(""); text != "-" {
		t.Errorf("no text: %q", text)
	}
	if text := c.textOrNone("NL"); text != "NL" {
		t.Errorf("text: %q", text)
	}
}

// TestTextPeer tests the text of the command peer: a peer with its flags in words, the features that it reports, and the table of its connections.
// A peer that is reached via a relay has the table of its relays.
func TestTextPeer(t *testing.T) {
	c, _ := testConsole()
	peers := testPeerRows()

	line := func(cells ...any) string {
		return fmt.Sprintf("%-8s  %-10s  %-18s  %-20s  %5s  %-7s  %-8s  %s", cells...)
	}

	expected := []string{
		"Peer ID     cfcc40cf77777777777777777777777777777777777777777777777777777777",
		"Client      Peernet Cmd/Alpha 11/2026-12-10",
		"Flags       behind NAT",
		"Features    IPv4_LISTEN",
		"Blockchain  version 0, height 0",
		"Packets     9 sent, 11 received",
		"",
		line("Status", "Adapter", "Local", "Remote", "RTT", "Last in", "Last out", "Port int / ext"),
		line("active", "WAN", "192.0.2.231:112", "198.51.100.22:41665", "360ms", "2s ago", "3m ago", "58546 / -"),
		line("inactive", "WAN", "192.0.2.231:112", "198.51.100.22:112", "-", "-", "2d ago", "- / 112"),
		line("removed", "Ethernet 2", "[2001:db8::12]:112", "[2001:db8:77::9]:112", "1ms", "0s ago", "-", "112 / 40112"),
	}

	testLines(t, "peer with connections", strings.Split(strings.TrimSuffix(c.textPeer(&peers[1], false), "\n"), "\n"), expected)

	expected = []string{
		"Peer ID     9be01d7722222222222222222222222222222222222222222222222222222222",
		"Client      Evil_[2J Client__",
		"Flags       root peer, behind NAT",
		"Features    IPv6_LISTEN",
		"Blockchain  version 2, height 118",
		"Packets     48 sent, 51 received",
		"",
		"No connections.",
	}

	testLines(t, "peer without connections", strings.Split(strings.TrimSuffix(c.textPeer(&peers[2], false), "\n"), "\n"), expected)

	expected = []string{
		"Peer ID     5e2f900b44444444444444444444444444444444444444444444444444444444",
		"Client      Peernet Cmd/Alpha 12/2026-12-28",
		"Flags       via relay",
		"Features    IPv4_LISTEN",
		"Blockchain  version 1, height 5",
		"Packets     7 sent, 8 received",
		"",
		"Relay       Last in  Sent  Recv",
		"4a93e81d..  3s ago      5     6",
		"9be01d77..  1m ago      2     2",
	}

	testLines(t, "peer via relays", strings.Split(strings.TrimSuffix(c.textPeer(&peers[4], false), "\n"), "\n"), expected)

	if lines := strings.Split(c.textPeer(&peers[3], false), "\n"); lines[2] != "Flags       behind NAT, passive" {
		t.Errorf("flags of a passive peer: %q", lines[2])
	}
	if lines := strings.Split(c.textPeer(&peerRow{publicKey: peers[0].publicKey, active: true}, false), "\n"); lines[2] != "Flags       none" || lines[3] != "Features    none" {
		t.Errorf("flags and features of a peer without one: %q, %q", lines[2], lines[3])
	}
	if lines := strings.Split(c.textPeer(&peers[0], false), "\n"); lines[3] != "Features    IPv4_LISTEN, IPv6_LISTEN, RELAY_FILE" {
		t.Errorf("features of a peer that reports each one: %q", lines[3])
	}

	// A console with colour.
	c, _ = testConsoleStyle(consoleStyle{colour: true})

	text := c.textPeer(&peers[1], false)
	for _, part := range []string{
		"\x1b[90mStatus    Adapter ",
		"\n\x1b[32mactive  \x1b[0m  WAN ",
		"\n\x1b[33minactive\x1b[0m  WAN ",
		"\n\x1b[90mremoved \x1b[0m  Ethernet 2 ",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("peer with colour: %q is not in %q", part, text)
		}
	}
	if lines := strings.Split(c.textPeer(&peers[3], false), "\n"); lines[2] != "Flags       behind NAT, \x1b[33mpassive\x1b[0m" {
		t.Errorf("flags of a passive peer with colour: %q", lines[2])
	}
	if lines := strings.Split(c.textPeer(&peers[4], false), "\n"); lines[2] != "Flags       via relay" || lines[7] != "\x1b[90mRelay       Last in  Sent  Recv\x1b[0m" || lines[8] != "\x1b[90m4a93e81d..\x1b[0m  3s ago      5     6" {
		t.Errorf("peer via relays with colour: %q, %q, %q", lines[2], lines[7], lines[8])
	}
}

// TestTextPeerGeoIP tests the text of the command peer with GeoIP: each connection has the country, its subdivision, the city, the AS and the ISP with its full name at its end.
// A value that the GeoIP files lack is the text for no value, and no control character of a value reaches the output. A peer that is reached via a relay has the table of its relays as it is.
func TestTextPeerGeoIP(t *testing.T) {
	c, _ := testConsole()
	peers := testPeerRows()

	line := func(cells ...any) string {
		return fmt.Sprintf("%-8s  %-10s  %-18s  %-20s  %5s  %-7s  %-8s  %-14s  %-7s  %-11s  %-18s  %-7s  %s", cells...)
	}

	expected := []string{
		"Peer ID     cfcc40cf77777777777777777777777777777777777777777777777777777777",
		"Client      Peernet Cmd/Alpha 11/2026-12-10",
		"Flags       behind NAT",
		"Features    IPv4_LISTEN",
		"Blockchain  version 0, height 0",
		"Packets     9 sent, 11 received",
		"",
		line("Status", "Adapter", "Local", "Remote", "RTT", "Last in", "Last out", "Port int / ext", "Country", "Subdivision", "City", "AS", "ISP"),
		line("active", "WAN", "192.0.2.231:112", "198.51.100.22:41665", "360ms", "2s ago", "3m ago", "58546 / -", "DE", "Hesse", "-", "AS64511", "Example Telecommunications Holding B.V."),
		line("inactive", "WAN", "192.0.2.231:112", "198.51.100.22:112", "-", "-", "2d ago", "- / 112", "D_", "Hesse_[2J", "Frankfurt__am Main", "AS64511", "Évil_[2J Net__"),
		line("removed", "Ethernet 2", "[2001:db8::12]:112", "[2001:db8:77::9]:112", "1ms", "0s ago", "-", "112 / 40112", "-", "-", "Zürich", "-", "-"),
	}

	testLines(t, "peer with connections", strings.Split(strings.TrimSuffix(c.textPeer(&peers[1], true), "\n"), "\n"), expected)

	if lines := strings.Split(c.textPeer(&peers[2], true), "\n"); lines[7] != "No connections." {
		t.Errorf("peer without connections: %q", lines[7])
	}
	if text := c.textPeer(&peers[4], true); text != c.textPeer(&peers[4], false) {
		t.Errorf("peer via relays: %q", text)
	}

	// A console with colour and Unicode characters: the columns of GeoIP have no colour, and the text for no value is a Unicode character.
	c, _ = testConsoleStyle(consoleStyle{colour: true, glyphs: true})

	lines := strings.Split(c.textPeer(&peers[1], true), "\n")
	if !strings.HasSuffix(lines[7], "  Port int / ext  Country  Subdivision  City                AS       ISP\x1b[0m") ||
		!strings.HasSuffix(lines[8], "  58546 / —       DE       Hesse        —                   AS64511  Example Telecommunications Holding B.V.") ||
		!strings.HasSuffix(lines[10], "  112 / 40112     —        —            Zürich              —        —") {
		t.Errorf("peer with colour: %q, %q, %q", lines[7], lines[8], lines[10])
	}
}

// TestTextPeerFlags tests the letters of the flags of a peer.
func TestTextPeerFlags(t *testing.T) {
	tests := []struct {
		row      peerRow
		expected string
	}{
		{peerRow{active: true}, ""},
		{peerRow{root: true, active: true}, "R"},
		{peerRow{nat: true, active: true}, "N"},
		{peerRow{}, "P"},
		{peerRow{root: true, nat: true}, "RNP"},
		{peerRow{active: true, features: 1 << protocol.FeatureRelayFile}, "F"},
		{peerRow{active: true, features: 1 << protocol.FeatureIPv4Listen}, "4"},
		{peerRow{active: true, features: 1 << protocol.FeatureIPv6Listen}, "6"},
		{peerRow{root: true, nat: true, features: 1<<protocol.FeatureRelayFile | 1<<protocol.FeatureIPv4Listen | 1<<protocol.FeatureIPv6Listen}, "RNPF46"},
		{peerRow{active: true, features: 0xf8}, ""},
		{peerRow{relayed: true}, "T"},
		{peerRow{relayed: true, active: true}, "T"},
		{peerRow{relayed: true, features: 1<<protocol.FeatureRelayFile | 1<<protocol.FeatureIPv4Listen}, "TF4"},
	}

	for _, test := range tests {
		if flags := textPeerFlags(&test.row); flags != test.expected {
			t.Errorf("%+v: %q, expected %q", test.row, flags, test.expected)
		}
	}
}
