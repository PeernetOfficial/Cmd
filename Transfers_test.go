/*
File Name:  Transfers_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
	"github.com/PeernetOfficial/core/protocol"
)

// testTransferRows returns the transfers of the tests: with the peers A and B, of the files a and b and of a blockchain.
func testTransferRows() []transferRow {
	peerA, peerB := testPeerID([]byte{0x4a, 0x93, 0xe8, 0x1d}, 0x11), testPeerID([]byte{0xcf, 0xcc, 0x40, 0xcf}, 0x77)
	fileA, fileB := bytes.Repeat([]byte{0xaa}, 32), bytes.Repeat([]byte{0xbb}, 32)

	return []transferRow{
		// File a is received from both peers, the hash tree of it from A.
		{id: "0a000000-0000-0000-0000-000000000001", peer: peerA, target: fileA, offset: 0, limit: 1 << 30, transferred: 300 << 20, size: 1<<30 + 16, sizeKnown: true,
			started: 100 * time.Second, elapsed: 100 * time.Second, packets: 250000, acks: 120000},
		{id: "0a000000-0000-0000-0000-000000000002", peer: peerB, target: fileA, offset: 1 << 30, limit: 1 << 29, transferred: 50 << 20,
			started: 50 * time.Second, elapsed: 50 * time.Second, packets: 40000, acks: 20000},
		{id: "0a000000-0000-0000-0000-000000000003", peer: peerA, target: fileA, hashTree: true, limit: 4096, transferred: 2048, size: 4096, sizeKnown: true,
			started: 4 * time.Second, elapsed: 4 * time.Second, packets: 2, acks: 1},

		// File a is sent to B while it is received, file b is sent to A and B, and a file without a known name to A.
		{id: "0b000000-0000-0000-0000-000000000001", peer: peerB, out: true, target: fileA, offset: 0, limit: 1 << 20, transferred: 183296, size: 300016, sizeKnown: true,
			started: 2 * time.Second, elapsed: 2 * time.Second, sender: true, packets: 160, lost: 3, rtt: 1234567 * time.Nanosecond, window: 65536},
		{id: "0b000000-0000-0000-0000-000000000002", peer: peerA, out: true, target: fileB, offset: 5, limit: 10, transferred: 0, size: 26, sizeKnown: true,
			started: time.Second, elapsed: 0, sender: true, window: 14600},
		{id: "0b03", peer: peerA, out: true, target: bytes.Repeat([]byte{0xcc}, 32), transferred: 1000, started: time.Second, elapsed: time.Second, sender: true, packets: 1},

		// Transfers that ended: file b from A complete, to B ended by the peer, and one that was not available.
		{id: "0c000000-0000-0000-0000-000000000001", peer: peerA, target: fileB, limit: 300000, transferred: 300016, size: 300016, sizeKnown: true,
			started: 3 * time.Hour, elapsed: 2 * time.Second, reason: core.TransferEndComplete, packets: 220, acks: 110},
		{id: "0c000000-0000-0000-0000-000000000002", peer: peerB, out: true, target: fileB, limit: 300000, transferred: 1024, size: 300016, sizeKnown: true,
			started: 90 * time.Second, elapsed: time.Second, reason: core.TransferEndTerminate, sender: true, packets: 4, lost: 1, rtt: 82 * time.Millisecond, window: 1460},
		{id: "0c000000-0000-0000-0000-000000000003", peer: peerB, target: fileB, limit: 300000, started: 80 * time.Second, elapsed: 100 * time.Millisecond, reason: core.TransferEndNotAvailable},

		// Blocks: one from A and two ranges to B that run, and one that ended.
		{id: "0d000000-0000-0000-0000-000000000001", peer: peerA, blocks: true, target: peerA, blockRanges: []protocol.BlockRange{{Offset: 14, Limit: 1}}, transferred: 1229,
			started: time.Second, elapsed: time.Second, packets: 1, acks: 1},
		{id: "0d000000-0000-0000-0000-000000000002", peer: peerB, out: true, blocks: true, target: peerA, blockRanges: []protocol.BlockRange{{Offset: 0, Limit: 3}, {Offset: 7, Limit: 1}}, transferred: 4096,
			started: 2 * time.Second, elapsed: 2 * time.Second, sender: true, packets: 4, rtt: 300 * time.Microsecond, window: 14600},
		{id: "0d000000-0000-0000-0000-000000000003", peer: peerB, blocks: true, target: peerB, blockRanges: []protocol.BlockRange{{Offset: 2, Limit: 2}}, transferred: 900,
			started: 5 * time.Minute, elapsed: 500 * time.Millisecond, reason: core.TransferEndLocal, packets: 1, acks: 1},
	}
}

// TestTransferRow tests the speed of a transfer and its kind.
func TestTransferRow(t *testing.T) {
	tests := []struct {
		row               transferRow
		rate              float64
		running, fileData bool
	}{
		{transferRow{}, 0, true, true},
		{transferRow{transferred: 1000, elapsed: 4 * time.Second}, 250, true, true},
		{transferRow{transferred: 1000, elapsed: 0}, 0, true, true},
		{transferRow{transferred: 1000, elapsed: -time.Second}, 0, true, true},
		{transferRow{transferred: 3, elapsed: 500 * time.Millisecond, reason: core.TransferEndComplete}, 6, false, true},
		{transferRow{hashTree: true, reason: 2}, 0, false, false},
		{transferRow{blocks: true}, 0, true, false},
	}

	for n, test := range tests {
		if rate, running, fileData := test.row.rate(), test.row.running(), test.row.fileData(); rate != test.rate || running != test.running || fileData != test.fileData {
			t.Errorf("row %d: rate %v, running %t, file data %t, expected %v, %t, %t", n, rate, running, fileData, test.rate, test.running, test.fileData)
		}
	}
}

// TestFileTransfers tests the transfers that the line of the status counts: those of file data that run.
func TestFileTransfers(t *testing.T) {
	transfers := fileTransfers(testTransferRows())

	expected := []fileTransfer{
		{hash: strings.Repeat("\xaa", 32), transferred: 300 << 20, elapsed: 100 * time.Second},
		{hash: strings.Repeat("\xaa", 32), transferred: 50 << 20, elapsed: 50 * time.Second},
		{hash: strings.Repeat("\xaa", 32), out: true, transferred: 183296, elapsed: 2 * time.Second},
		{hash: strings.Repeat("\xbb", 32), out: true},
		{hash: strings.Repeat("\xcc", 32), out: true, transferred: 1000, elapsed: time.Second},
	}

	if len(transfers) != len(expected) {
		t.Fatalf("%d transfers, expected %d: %+v", len(transfers), len(expected), transfers)
	}
	for n := range transfers {
		if transfers[n] != expected[n] {
			t.Errorf("transfer %d: %+v, expected %+v", n, transfers[n], expected[n])
		}
	}

	if text := textTransfersSummary(transfers); text != "1 file from other peers at 4.0 MB/s, 3 files to other peers at 90 KB/s" {
		t.Errorf("summary: %q", text)
	}
}

// TestDownloadRows tests the files that are downloaded as the console prints them: what is stored, the speed of the transfers of file data that run, and the count of the peers that send the file.
func TestDownloadRows(t *testing.T) {
	fileA, fileB, fileC := strings.Repeat("\xaa", 32), strings.Repeat("\xbb", 32), strings.Repeat("\xcc", 32)

	files := map[string]downloadRunning{
		fileA: {name: "b file a.zip", size: 3 << 29, count: 1},
		fileB: {name: "a file b.pdf", size: 300000, count: 1},
		fileC: {name: "c.txt", size: 1000, count: 2},
	}

	stored := func(hash []byte) uint64 {
		switch string(hash) {
		case fileA:
			return 350 << 20
		case fileB:
			return 1000
		}
		return 0
	}

	// File a has transfers of data from 2 peers, and one of its hash tree, which adds no speed. The transfers of file b that it receives have ended, and file c is sent only.
	downloads := downloadRows(files, testTransferRows(), stored)

	expected := []downloadRow{
		{name: "a file b.pdf", size: 300000, stored: 1000},
		{name: "b file a.zip", size: 3 << 29, stored: 350 << 20, rate: 4 << 20, peers: 2},
		{name: "c.txt", size: 1000},
	}

	if len(downloads) != len(expected) {
		t.Fatalf("%d downloads, expected %d: %+v", len(downloads), len(expected), downloads)
	}
	for n := range downloads {
		if downloads[n] != expected[n] {
			t.Errorf("download %d: %+v, expected %+v", n, downloads[n], expected[n])
		}
	}

	// A transfer of blocks is none of a file, whatever its blockchain is.
	rows := append(testTransferRows(), transferRow{id: "0e", peer: testPeerID([]byte{0x01}, 0x02), blocks: true, target: []byte(fileA), transferred: 1 << 30, started: time.Second, elapsed: time.Second})
	if downloads = downloadRows(files, rows, stored); len(downloads) != 3 || downloads[1] != expected[1] {
		t.Errorf("downloads with a transfer of blocks: %+v", downloads)
	}

	// A file whose hash tree is the only transfer has the peer of it, and no speed.
	rows = testTransferRows()[2:3]
	if downloads = downloadRows(map[string]downloadRunning{fileA: files[fileA]}, rows, stored); len(downloads) != 1 || downloads[0] != (downloadRow{name: "b file a.zip", size: 3 << 29, stored: 350 << 20, peers: 1}) {
		t.Errorf("download with a transfer of the hash tree only: %+v", downloads)
	}

	if downloads = downloadRows(nil, testTransferRows(), stored); len(downloads) != 0 {
		t.Errorf("no downloads: %+v", downloads)
	}
}

// TestDownloadsRunning tests the list of the files that the command download downloads: a file is in it while a download of it runs.
func TestDownloadsRunning(t *testing.T) {
	hashA, hashB := testRandom(t, 32), testRandom(t, 32)

	removeA := downloadAdd(hashA, "a.txt", 100)
	removeB := downloadAdd(hashB, "b.txt", 200)

	// A second download of file a, under another name: the file keeps the name and the size of the first.
	removeA2 := downloadAdd(hashA, "a (2).txt", 101)

	files := downloadsList()
	if files[string(hashA)] != (downloadRunning{name: "a.txt", size: 100, count: 2}) || files[string(hashB)] != (downloadRunning{name: "b.txt", size: 200, count: 1}) {
		t.Errorf("list with 3 downloads of 2 files: %+v", files)
	}

	// The list that was returned is a copy.
	delete(files, string(hashB))

	removeA2()
	if files = downloadsList(); files[string(hashA)] != (downloadRunning{name: "a.txt", size: 100, count: 1}) || files[string(hashB)].count != 1 {
		t.Errorf("list after the second download of file a ended: %+v", files)
	}

	removeA()
	if _, found := downloadsList()[string(hashA)]; found {
		t.Errorf("file a is in the list after its downloads ended")
	}

	// A download of file a after the others ended is a new entry.
	removeA = downloadAdd(hashA, "a new.txt", 300)
	if files = downloadsList(); files[string(hashA)] != (downloadRunning{name: "a new.txt", size: 300, count: 1}) {
		t.Errorf("list with a new download of file a: %+v", files)
	}

	removeA()
	removeB()

	files = downloadsList()
	if _, found := files[string(hashA)]; found {
		t.Errorf("file a is in the list at the end")
	}
	if _, found := files[string(hashB)]; found {
		t.Errorf("file b is in the list at the end")
	}
}

// TestTextShort tests the short form of a text.
func TestTextShort(t *testing.T) {
	plain, _ := testConsole()
	glyphs, _ := testConsoleStyle(consoleStyle{glyphs: true})

	tests := []struct {
		text, expected, expectedGlyphs string
	}{
		{"", "", ""},
		{"0b03", "0b03", "0b03"},
		{"12345678", "12345678", "12345678"},
		{"123456789", "12345678..", "12345678…"},
		{"0a000000-0000-0000-0000-000000000001", "0a000000..", "0a000000…"},
	}

	for _, test := range tests {
		if text, textGlyphs := plain.textShort(test.text), glyphs.textShort(test.text); text != test.expected || textGlyphs != test.expectedGlyphs {
			t.Errorf("%q: %q and %q, expected %q and %q", test.text, text, textGlyphs, test.expected, test.expectedGlyphs)
		}
	}
}

// TestTextBlockRanges tests the text of block ranges.
func TestTextBlockRanges(t *testing.T) {
	tests := []struct {
		ranges   []protocol.BlockRange
		expected string
	}{
		{nil, ""},
		{[]protocol.BlockRange{{Offset: 14, Limit: 1}}, "14"},
		{[]protocol.BlockRange{{Offset: 0, Limit: 3}, {Offset: 7, Limit: 1}}, "0-2, 7"},
		{[]protocol.BlockRange{{Offset: 5, Limit: 2}}, "5-6"},
		{[]protocol.BlockRange{{Offset: 5, Limit: 0}}, "5 (0 blocks)"},
		{[]protocol.BlockRange{{Offset: 0, Limit: math.MaxUint64}}, "0-18446744073709551614"},
		{[]protocol.BlockRange{{Offset: 1, Limit: math.MaxUint64}}, "1-18446744073709551615"},
		{[]protocol.BlockRange{{Offset: 10, Limit: math.MaxUint64}}, "10-18446744073709551615"},
		{[]protocol.BlockRange{{Offset: math.MaxUint64, Limit: 1}}, "18446744073709551615"},
	}

	for _, test := range tests {
		if text := textBlockRanges(test.ranges); text != test.expected {
			t.Errorf("%v: %q, expected %q", test.ranges, text, test.expected)
		}
	}
}

// TestTextTransferStatus tests the text of the status of a transfer.
func TestTextTransferStatus(t *testing.T) {
	tests := map[int]string{
		0:                            "active",
		core.TransferEndComplete:     "complete",
		core.TransferEndLocal:        "ended by this peer",
		core.TransferEndTerminate:    "ended by the peer",
		core.TransferEndExpired:      "expired",
		core.TransferEndNotAvailable: "not available",
		1:                            "ended, reason 1",
		-5:                           "ended, reason -5",
	}

	for reason, expected := range tests {
		if text := textTransferStatus(reason); text != expected {
			t.Errorf("reason %d: %q, expected %q", reason, text, expected)
		}
	}
}

// TestTransferRowsSort tests the order of the transfers: by the time since they started, the longest first, then by Lite ID.
func TestTransferRowsSort(t *testing.T) {
	rows := []transferRow{
		{id: "b", started: time.Second},
		{id: "d", started: time.Minute},
		{id: "a", started: time.Second},
		{id: "c", started: time.Hour},
		{id: "e", started: 0},
	}

	transferRowsSort(rows)

	var order string
	for _, row := range rows {
		order += row.id
	}
	if order != "cdabe" {
		t.Errorf("order %q, expected %q", order, "cdabe")
	}
}

// TestTransferNames tests the names of the files that are sent to other peers: those of the files that are downloaded come first,
// and the file records of the blockchain are read only if a file is sent that is not one of them.
func TestTransferNames(t *testing.T) {
	fileA, fileB, fileC := strings.Repeat("\xaa", 32), strings.Repeat("\xbb", 32), strings.Repeat("\xcc", 32)
	downloads := map[string]downloadRunning{fileA: {name: "a download.zip", size: 5, count: 1}}

	record := func(hash, name string) blockchain.BlockRecordFile {
		return blockchain.BlockRecordFile{Hash: []byte(hash), Tags: []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagName, name)}}
	}

	calls := 0
	list := func() []blockchain.BlockRecordFile {
		calls++
		return []blockchain.BlockRecordFile{record(fileA, "a record.zip"), record(fileB, "b first.pdf"), record(fileB, "b second.pdf"), record(fileC, "c: record?.txt")}
	}

	// The transfers of the tests send the files a, b and c: the blockchain is read once.
	names := transferNames(downloads, testTransferRows(), list)
	if calls != 1 || len(names) != 3 || names[fileA] != "a download.zip" || names[fileB] != "b first.pdf" || names[fileC] != "c_ record_.txt" {
		t.Errorf("names with %d calls: %q", calls, names)
	}

	// Only file a is sent, which is downloaded: the blockchain is not read. Neither is it for transfers to this peer, of hash trees, of blocks, and for those that ended.
	rows := testTransferRows()

	calls = 0
	if names = transferNames(downloads, rows[:4], list); calls != 0 || len(names) != 1 || names[fileA] != "a download.zip" {
		t.Errorf("names for a file that is downloaded, %d calls: %q", calls, names)
	}

	rows[3].out, rows[4].hashTree, rows[5].reason = false, true, core.TransferEndComplete
	rows[10].target = []byte(fileC)

	if names = transferNames(nil, rows, list); calls != 0 || len(names) != 0 {
		t.Errorf("names without a file that is sent, %d calls: %q", calls, names)
	}

	// Two files are sent that have no file record: the blockchain is read once.
	calls = 0
	if names = transferNames(nil, testTransferRows(), func() []blockchain.BlockRecordFile { calls++; return nil }); calls != 1 || len(names) != 0 {
		t.Errorf("names of files without a file record, %d calls: %q", calls, names)
	}

	// No downloads: file a has the name of its file record.
	calls = 0
	if names = transferNames(nil, testTransferRows()[3:4], list); calls != 1 || names[fileA] != "a record.zip" {
		t.Errorf("names without downloads, %d calls: %q", calls, names)
	}
}

// testTransferDownloads returns the downloads and the names of files of the tests of the command transfers.
func testTransferDownloads() (downloads []downloadRow, names map[string]string) {
	downloads = []downloadRow{
		{name: "a file b.pdf", size: 300000, stored: 1000, peers: 0},
		{name: "Zebrafish handbook 2026 (scan).zip", size: 3 << 29, stored: 350 << 20, rate: 4 << 20, peers: 2},
	}

	return downloads, map[string]string{strings.Repeat("\xaa", 32): "Zebrafish handbook 2026 (scan).zip", strings.Repeat("\xbb", 32): "a file b.pdf"}
}

// TestTextTransfers tests the text of the command transfers: the files that are downloaded, the transfers of file data to other peers that run, and the transfers of blocks that run.
func TestTextTransfers(t *testing.T) {
	c, _ := testConsole()
	downloads, names := testTransferDownloads()

	const hint = "transfers all lists each transfer with its Lite ID and packet counters, also those of hash trees and those that ended."

	expected := []string{
		"Downloads",
		"    0%  --------------------  1000 B of 293 KB         0 B/s  0 peers               a file b.pdf",
		"   22%  ####----------------  350 MB of 1.5 GB      4.0 MB/s  2 peers   5m left     Zebrafish handbook 2026 (scan).zip",
		"",
		"To other peers",
		"   61%  ############--------  179 KB of 293 KB       90 KB/s  to cfcc40cf..         Zebrafish handbook 2026 (scan).zip",
		"    0%  --------------------  0 B of 26 B              0 B/s  to 4a93e81d..         a file b.pdf",
		"    0%  --------------------  1000 B                1000 B/s  to 4a93e81d..         cccccccc..",
		"",
		"Blocks",
		"  block 14 of blockchain 4a93e81d.., from 4a93e81d.., 1.2 KB",
		"  blocks 0-2, 7 of blockchain 4a93e81d.., to cfcc40cf.., 4.0 KB",
		"",
		hint,
	}

	testLines(t, "transfers", strings.Split(strings.TrimSuffix(c.textTransfers(downloads, testTransferRows(), names), "\n"), "\n"), expected)

	// Nothing at all, and transfers of which none is listed: those of a hash tree and those that ended.
	if text := c.textTransfers(nil, nil, nil); text != "No transfers.\n" {
		t.Errorf("no transfers: %q", text)
	}

	rows := testTransferRows()
	if text := c.textTransfers(nil, []transferRow{rows[2], rows[6], rows[7], rows[8]}, names); text != "No transfers run.\n\n"+hint+"\n" {
		t.Errorf("no transfers that are listed: %q", text)
	}

	// One group each. A download that is whole, one without a size, and one at a speed that takes 1000 hours have no time left.
	expected = []string{
		"Downloads",
		"  100%  ####################  5 B of 5 B               9 B/s  1 peer                a",
		"  100%  ####################  0 B of 0 B               0 B/s  0 peers               b",
		"    0%  --------------------  0 B of 3.4 MB            1 B/s  3 peers               c",
		"   50%  ##########----------  1 B of 2 B               1 B/s  1 peer    1s left     d",
		"",
		hint,
	}

	testLines(t, "downloads only", strings.Split(strings.TrimSuffix(c.textTransfers([]downloadRow{
		{name: "a", size: 5, stored: 5, rate: 9, peers: 1}, {name: "b"}, {name: "c", size: 3600000, rate: 1, peers: 3}, {name: "d", size: 2, stored: 1, rate: 1, peers: 1}}, nil, nil), "\n"), "\n"), expected)

	testLines(t, "to other peers only", strings.Split(strings.TrimSuffix(c.textTransfers(nil, rows[3:4], nil), "\n"), "\n"), []string{
		"To other peers",
		"   61%  ############--------  179 KB of 293 KB       90 KB/s  to cfcc40cf..         aaaaaaaa..",
		"",
		hint,
	})

	testLines(t, "blocks only", strings.Split(strings.TrimSuffix(c.textTransfers(nil, rows[9:], nil), "\n"), "\n"), []string{
		"Blocks",
		"  block 14 of blockchain 4a93e81d.., from 4a93e81d.., 1.2 KB",
		"  blocks 0-2, 7 of blockchain 4a93e81d.., to cfcc40cf.., 4.0 KB",
		"",
		hint,
	})

	// One block range of 2 blocks, and 2 block ranges of which the first is one block: both are blocks. A hash tree that is sent to another peer is not listed.
	more := []transferRow{rows[11], rows[10], rows[2]}
	more[0].reason, more[1].blockRanges, more[2].out = 0, []protocol.BlockRange{{Offset: 7, Limit: 1}, {Offset: 0, Limit: 3}}, true

	testLines(t, "blocks of several ranges", strings.Split(strings.TrimSuffix(c.textTransfers(nil, more, nil), "\n"), "\n"), []string{
		"Blocks",
		"  blocks 2-3 of blockchain cfcc40cf.., from cfcc40cf.., 900 B",
		"  blocks 7, 0-2 of blockchain 4a93e81d.., to cfcc40cf.., 4.0 KB",
		"",
		hint,
	})

	// A console with colour and Unicode characters.
	c, _ = testConsoleStyle(consoleStyle{colour: true, glyphs: true})

	expected = []string{
		"\x1b[1mDownloads\x1b[0m",
		"   50%  \x1b[32m██████████\x1b[0m\x1b[90m░░░░░░░░░░\x1b[0m  1 B of 2 B               1 B/s  1 peer    1s left     d",
		"",
		"\x1b[1mTo other peers\x1b[0m",
		"   61%  \x1b[32m████████████\x1b[0m\x1b[90m░░░░░░░░\x1b[0m  179 KB of 293 KB       90 KB/s  to cfcc40cf…          aaaaaaaa…",
		"",
		"\x1b[1mBlocks\x1b[0m",
		"  block 14 of blockchain 4a93e81d…, from 4a93e81d…, 1.2 KB",
		"",
		"\x1b[90m" + hint + "\x1b[0m",
	}

	testLines(t, "transfers with colour", strings.Split(strings.TrimSuffix(c.textTransfers([]downloadRow{{name: "d", size: 2, stored: 1, rate: 1, peers: 1}}, []transferRow{rows[3], rows[9]}, nil), "\n"), "\n"), expected)
}

// TestTextTransfersAll tests the text of the command transfers all: a table of the transfers of files and one of those of blocks, with the counters of the sender or of the receiver.
func TestTextTransfersAll(t *testing.T) {
	c, _ := testConsole()

	expected := []string{
		"Lite ID     Peer        File        Data  Way      Offset       Limit  Transferred       Speed     Packets  Lost    ACKs      RTT  Window  Started  Status",
		"0a000000..  4a93e81d..  aaaaaaaa..  file  in            0  1073741824  300 MB of 1.0 GB  3.0 MB/s   250000     -  120000        -       -  1m ago   active",
		"0a000000..  cfcc40cf..  aaaaaaaa..  file  in   1073741824   536870912  50 MB             1.0 MB/s    40000     -   20000        -       -  50s ago  active",
		"0a000000..  4a93e81d..  aaaaaaaa..  tree  in            0        4096  2.0 KB of 4.0 KB  512 B/s         2     -       1        -       -  4s ago   active",
		"0b000000..  cfcc40cf..  aaaaaaaa..  file  out           0     1048576  179 KB of 293 KB  90 KB/s       160     3       -   1.23ms   65536  2s ago   active",
		"0b000000..  4a93e81d..  bbbbbbbb..  file  out           5          10  0 B of 26 B       0 B/s           0     0       -        -   14600  1s ago   active",
		"0b03        4a93e81d..  cccccccc..  file  out           0           0  1000 B            1000 B/s        1     0       -        -       0  1s ago   active",
		"0c000000..  4a93e81d..  bbbbbbbb..  file  in            0      300000  293 KB of 293 KB  146 KB/s      220     -     110        -       -  3h ago   complete",
		"0c000000..  cfcc40cf..  bbbbbbbb..  file  out           0      300000  1.0 KB of 293 KB  1.0 KB/s        4     1       -  82.00ms    1460  1m ago   ended by the peer",
		"0c000000..  cfcc40cf..  bbbbbbbb..  file  in            0      300000  0 B               0 B/s           0     -       0        -       -  1m ago   not available",
		"",
		"Lite ID     Peer        Blockchain  Blocks  Way  Transferred  Speed     Packets  Lost  ACKs     RTT  Window  Started  Status",
		"0d000000..  4a93e81d..  4a93e81d..  14      in   1.2 KB       1.2 KB/s        1     -     1       -       -  1s ago   active",
		"0d000000..  cfcc40cf..  4a93e81d..  0-2, 7  out  4.0 KB       2.0 KB/s        4     0     -  0.30ms   14600  2s ago   active",
		"0d000000..  cfcc40cf..  cfcc40cf..  2-3     in   900 B        1.8 KB/s        1     -     1       -       -  5m ago   ended by this peer",
	}

	lines := strings.Split(strings.TrimSuffix(c.textTransfersAll(testTransferRows()), "\n"), "\n")
	testLines(t, "transfers all", lines, expected)

	for _, line := range lines {
		if strings.IndexFunc(line, func(char rune) bool { return char > 0x7e }) >= 0 {
			t.Errorf("line of a console without Unicode characters has one: %q", line)
		}
	}

	rows := testTransferRows()

	if text := c.textTransfersAll(nil); text != "No transfers.\n" {
		t.Errorf("no transfers: %q", text)
	}

	// The size of the data is printed if it is known, whatever it is.
	if text := c.textTransfersAll([]transferRow{{id: "0e", peer: rows[0].peer, target: rows[0].target, sizeKnown: true}}); !strings.Contains(text, "  0 B of 0 B   0 B/s ") {
		t.Errorf("transfer of data of the size 0: %q", text)
	}
	if text := c.textTransfersAll([]transferRow{{id: "0e", peer: rows[0].peer, target: rows[0].target, size: 5}}); !strings.Contains(text, "  0 B          0 B/s ") {
		t.Errorf("transfer of data of a size that is not known: %q", text)
	}
	if lines = strings.Split(c.textTransfersAll(rows[:9]), "\n"); len(lines) != 11 || !strings.HasPrefix(lines[0], "Lite ID     Peer        File ") {
		t.Errorf("transfers of files only: %q", lines)
	}
	if lines = strings.Split(c.textTransfersAll(rows[9:]), "\n"); len(lines) != 5 || !strings.HasPrefix(lines[0], "Lite ID     Peer        Blockchain ") {
		t.Errorf("transfers of blocks only: %q", lines)
	}

	// A console with colour: the status of a transfer that runs is green, and the one of a transfer that ended before its data was complete is yellow.
	c, _ = testConsoleStyle(consoleStyle{colour: true, glyphs: true})

	lines = strings.Split(strings.TrimSuffix(c.textTransfersAll([]transferRow{rows[6], rows[7], rows[8], rows[9], rows[11]}), "\n"), "\n")

	expected = []string{
		"\x1b[90mLite ID    Peer       File       Data  Way  Offset   Limit  Transferred       Speed     Packets  Lost  ACKs      RTT  Window  Started  Status\x1b[0m",
		"0c000000…  4a93e81d…  bbbbbbbb…  file  in        0  300000  293 KB of 293 KB  146 KB/s      220     —   110        —       —  3h ago   complete",
		"0c000000…  cfcc40cf…  bbbbbbbb…  file  out       0  300000  1.0 KB of 293 KB  1.0 KB/s        4     1     —  82.00ms    1460  1m ago   \x1b[33mended by the peer\x1b[0m",
		"0c000000…  cfcc40cf…  bbbbbbbb…  file  in        0  300000  0 B               0 B/s           0     —     0        —       —  1m ago   \x1b[33mnot available\x1b[0m",
		"",
		"\x1b[90mLite ID    Peer       Blockchain  Blocks  Way  Transferred  Speed     Packets  Lost  ACKs  RTT  Window  Started  Status\x1b[0m",
		"0d000000…  4a93e81d…  4a93e81d…   14      in   1.2 KB       1.2 KB/s        1     —     1    —       —  1s ago   \x1b[32mactive\x1b[0m",
		"0d000000…  cfcc40cf…  cfcc40cf…   2-3     in   900 B        1.8 KB/s        1     —     1    —       —  5m ago   \x1b[33mended by this peer\x1b[0m",
	}

	testLines(t, "transfers all with colour", lines, expected)
}
