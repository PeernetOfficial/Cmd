/*
File Name:  Status_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"net"
	"strings"
	"testing"
	"time"
)

// TestTextTable tests the text of a table: each column is as wide as its widest cell, in characters, the last one is not filled up, and the columns named are aligned to the right.
func TestTextTable(t *testing.T) {
	c, _ := testConsole()

	head := []string{"Peer ID", "RTT", "Sent", "Client"}
	rows := [][]string{
		{"4a93e81d..", "82ms", "10", "Peernet Root"},
		{"cf", "360ms", "123456", "Straße"},
		{"—", "—", "", ""},
	}

	expected := "" +
		"Peer ID       RTT    Sent  Client\n" +
		"4a93e81d..   82ms      10  Peernet Root\n" +
		"cf          360ms  123456  Straße\n" +
		"—               —          \n"

	if text := c.textTable(head, rows, []int{1, 2}, nil); text != expected {
		t.Errorf("table:\n%s\nexpected:\n%s", text, expected)
	}

	// A table without rows is its head. A column that is wider in the head than in the rows has the width of the head.
	if text := c.textTable([]string{"Listen", "Adapter", "External"}, nil, nil, nil); text != "Listen  Adapter  External\n" {
		t.Errorf("table without rows: %q", text)
	}
	if text := c.textTable([]string{"Listen", "Adapter", "External"}, [][]string{{"a", "b", "c"}}, nil, nil); text != "Listen  Adapter  External\na       b        c\n" {
		t.Errorf("table with a wide head: %q", text)
	}

	// The head is grey on a console with colour, and each cell of a row gets its colour as it is printed.
	c, _ = testConsoleStyle(consoleStyle{colour: true})

	colour := func(column int, cell string) string {
		if column == 1 {
			return "<" + cell + ">"
		}
		return cell
	}

	expected = "\x1b[90mID  Flags  Sent\x1b[0m\n" +
		"a   <R    >    10\n" +
		"bb  <NP   >     1\n"

	if text := c.textTable([]string{"ID", "Flags", "Sent"}, [][]string{{"a", "R", "10"}, {"bb", "NP", "1"}}, []int{2}, colour); text != expected {
		t.Errorf("table with colour:\n%q\nexpected:\n%q", text, expected)
	}
}

// TestPeersCount tests the counts of the peers by their kind, and their text. The peers that are reached via a relay are counted and named if there is one.
func TestPeersCount(t *testing.T) {
	c, _ := testConsole()

	if counts := peersCount(nil, 0); counts != (peerCounts{}) || c.textPeerCounts(counts) != "none" {
		t.Errorf("no peers: %+v, %q", counts, c.textPeerCounts(counts))
	}
	if counts := peersCount(nil, 3); counts != (peerCounts{total: 3, relayed: 3}) || c.textPeerCounts(counts) != "3: 0 root, 0 active, 0 passive, 0 behind NAT, 3 via relay" {
		t.Errorf("3 peers via relay: %+v, %q", counts, c.textPeerCounts(counts))
	}

	// A root peer is counted as one whether it is active or not, and so is a peer behind a NAT.
	var counts peerCounts
	counts.add(true, true, false)
	counts.add(true, false, false)
	counts.add(false, true, true)
	counts.add(false, false, true)
	counts.add(false, true, false)
	counts.add(false, true, true)
	counts.add(false, true, true)

	if counts != (peerCounts{total: 7, root: 2, active: 5, passive: 2, nat: 4}) {
		t.Errorf("7 peers: %+v", counts)
	}
	if text := c.textPeerCounts(counts); text != "7: 2 root, 5 active, 2 passive, 4 behind NAT" {
		t.Errorf("7 peers: %q", text)
	}

	if text := c.textPeerCounts(peerCounts{total: 6, root: 2, active: 5, passive: 1, nat: 3}); text != "6: 2 root, 5 active, 1 passive, 3 behind NAT" {
		t.Errorf("6 peers: %q", text)
	}

	counts.addRelayed()
	counts.addRelayed()
	if counts != (peerCounts{total: 9, root: 2, active: 5, passive: 2, nat: 4, relayed: 2}) || c.textPeerCounts(counts) != "9: 2 root, 5 active, 2 passive, 4 behind NAT, 2 via relay" {
		t.Errorf("9 peers, 2 via relay: %+v, %q", counts, c.textPeerCounts(counts))
	}

	c, _ = testConsoleStyle(consoleStyle{colour: true})
	if text := c.textPeerCounts(peerCounts{total: 6, root: 2, active: 5, passive: 1, nat: 3}); text != "6: 2 root, 5 \x1b[32mactive\x1b[0m, 1 \x1b[33mpassive\x1b[0m, 3 behind NAT" {
		t.Errorf("6 peers with colour: %q", text)
	}
}

// TestTextExternal tests the text of an external address: the IP address and the port as far as they are known.
func TestTextExternal(t *testing.T) {
	tests := []struct {
		ip       net.IP
		port     uint16
		expected string
	}{
		{nil, 0, ""},
		{net.IPv4zero, 0, ""},
		{net.IPv6unspecified, 0, ""},
		{net.ParseIP("192.0.2.231"), 0, "192.0.2.231"},
		{net.ParseIP("192.0.2.231"), 112, "192.0.2.231:112"},
		{net.ParseIP("2001:db8::1"), 40000, "[2001:db8::1]:40000"},
		{nil, 112, "port 112"},
		{net.IPv4zero, 65535, "port 65535"},
	}

	for _, test := range tests {
		if text := textExternal(test.ip, test.port); text != test.expected {
			t.Errorf("%v port %d: %q, expected %q", test.ip, test.port, text, test.expected)
		}
	}
}

// TestTextTransfersSummary tests the line of the transfers that run: the files that are received and those that are sent, each with the speed of its transfers together.
func TestTextTransfersSummary(t *testing.T) {
	const MB = 1 << 20

	if text := textTransfersSummary(nil); text != "" {
		t.Errorf("no transfers: %q", text)
	}

	tests := []struct {
		transfers []fileTransfer
		expected  string
	}{
		{[]fileTransfer{{hash: "a", transferred: 20 * MB, elapsed: 10 * time.Second}}, "1 file from other peers at 2.0 MB/s"},
		{[]fileTransfer{{hash: "a", out: true, transferred: 3400, elapsed: 10 * time.Second}}, "1 file to other peers at 340 B/s"},
		{[]fileTransfer{{hash: "a", transferred: 1000}, {hash: "a", out: true, transferred: 1000, elapsed: -time.Second}}, "1 file from other peers at 0 B/s, 1 file to other peers at 0 B/s"},
		{[]fileTransfer{
			{hash: "a", transferred: 20 * MB, elapsed: 10 * time.Second},
			{hash: "a", transferred: 30 * MB, elapsed: 5 * time.Second},
			{hash: "b", out: true, transferred: 512, elapsed: time.Second},
			{hash: "b", transferred: 1 * MB, elapsed: 2 * time.Second},
			{hash: "c", out: true, transferred: 512, elapsed: time.Second},
			{hash: "a", out: true, transferred: 1000, elapsed: time.Second},
		}, "2 files from other peers at 8.5 MB/s, 3 files to other peers at 2.0 KB/s"},
	}

	for _, test := range tests {
		if text := textTransfersSummary(test.transfers); text != test.expected {
			t.Errorf("%d transfers: %q, expected %q", len(test.transfers), text, test.expected)
		}
	}
}

// TestTextStatus tests the text of the command status, and the table of the listen addresses as the command net prints it.
func TestTextStatus(t *testing.T) {
	c, _ := testConsole()

	status := &statusData{
		version:           "Alpha 11/2026-12-10",
		peerID:            "af3602638473c1b41615e05b1abb9a7c0df4d3ac72e3c375d24d3cb6e3d76eaf",
		running:           2*time.Hour + 14*time.Minute + 3*time.Second,
		peers:             peerCounts{total: 6, root: 2, active: 5, passive: 1, nat: 3},
		blockchainVersion: 1,
		blockchainHeight:  3,
		transfers:         []fileTransfer{{hash: "a", transferred: 23 << 20, elapsed: 10 * time.Second}},
		downloads:         `C:\Peernet\Downloads`,
		proxy:             "127.0.0.1:1080",
		listen: []listenAddress{
			{address: "192.0.2.231:112", adapter: "WAN", multicast: "255.255.255.255, 192.0.2.255", external: "198.51.100.7:40112"},
			{address: "[2001:db8:cf12:1::12]:112", adapter: "LAN", multicast: "ff05::112"},
			{address: "[fe80::1:2ff:fe03:405]:112", adapter: "Ethernet 2", multicast: "ff05::112", external: "port 112"},
		},
	}

	expected := "" +
		appName + "  Alpha 11/2026-12-10\n" +
		"\n" +
		"Peer ID     af3602638473c1b41615e05b1abb9a7c0df4d3ac72e3c375d24d3cb6e3d76eaf\n" +
		"Running     2h 14m\n" +
		"Peers       6: 2 root, 5 active, 1 passive, 3 behind NAT\n" +
		"Blockchain  version 1, height 3\n" +
		"Transfers   1 file from other peers at 2.3 MB/s\n" +
		"Downloads   C:\\Peernet\\Downloads\n" +
		"Proxy       127.0.0.1:1080\n" +
		"\n" +
		"Listen                      Adapter     External\n" +
		"192.0.2.231:112             WAN         198.51.100.7:40112\n" +
		"[2001:db8:cf12:1::12]:112   LAN         -\n" +
		"[fe80::1:2ff:fe03:405]:112  Ethernet 2  port 112\n" +
		"\n" +
		"peers lists the peers, transfers the transfers, net the listen addresses with the network adapters.\n"

	if text := c.textStatus(status); text != expected {
		t.Errorf("status:\n%s\nexpected:\n%s", text, expected)
	}

	expected = "" +
		"Listen                      Adapter     Multicast and broadcast to    External\n" +
		"192.0.2.231:112             WAN         255.255.255.255, 192.0.2.255  198.51.100.7:40112\n" +
		"[2001:db8:cf12:1::12]:112   LAN         ff05::112                     -\n" +
		"[fe80::1:2ff:fe03:405]:112  Ethernet 2  ff05::112                     port 112\n"

	if text := c.textListen(status.listen, true); text != expected {
		t.Errorf("listen addresses with multicast:\n%s\nexpected:\n%s", text, expected)
	}

	// A client without a peer, a transfer, a proxy and a network: the transfers and the proxy have no line.
	expected = "" +
		appName + "  \n" +
		"\n" +
		"Peer ID     \n" +
		"Running     0.0s\n" +
		"Peers       none\n" +
		"Blockchain  version 0, height 0\n" +
		"Downloads   \n" +
		"\n" +
		"Listen      no network\n" +
		"\n" +
		"peers lists the peers, transfers the transfers, net the listen addresses with the network adapters.\n"

	if text := c.textStatus(&statusData{}); text != expected {
		t.Errorf("status of a client without anything:\n%s\nexpected:\n%s", text, expected)
	}

	// A transfer without a proxy, and a proxy without a transfer: each line is printed on its own.
	lines := strings.Split(c.textStatus(&statusData{transfers: status.transfers}), "\n")
	testLines(t, "status with a transfer", lines[5:9], []string{"Blockchain  version 0, height 0", "Transfers   1 file from other peers at 2.3 MB/s", "Downloads   ", ""})

	lines = strings.Split(c.textStatus(&statusData{proxy: "[2001:db8::1]:1080"}), "\n")
	testLines(t, "status with a proxy", lines[5:9], []string{"Blockchain  version 0, height 0", "Downloads   ", "Proxy       [2001:db8::1]:1080", ""})

	// A console with colour and Unicode characters.
	c, _ = testConsoleStyle(consoleStyle{colour: true, glyphs: true})
	text := c.textStatus(status)

	for _, part := range []string{
		"5 \x1b[32mactive\x1b[0m, 1 \x1b[33mpassive\x1b[0m",
		"\x1b[90mListen                      Adapter     External\x1b[0m\n",
		"[2001:db8:cf12:1::12]:112   LAN         —\n",
		"\x1b[90mpeers lists the peers, transfers the transfers, net the listen addresses with the network adapters.\x1b[0m\n",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("status with colour: %q is not in %q", part, text)
		}
	}
}
