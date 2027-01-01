/*
File Name:  File Search_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
)

// testSearchOwner is the publisher of the file records of the tests. The short form of its Peer ID is 4f2a91c3.
var testSearchOwner = testPeerID([]byte{0x4f, 0x2a, 0x91, 0xc3}, 0x11)

// testSearchFile returns a file record of the publisher of the tests with the name and the size, and with a new File ID.
func testSearchFile(name string, size uint64) (file blockchain.BlockRecordFile) {
	return blockchain.BlockRecordFile{ID: uuid.New(), OwnerPublicKey: testSearchOwner, Hash: bytes.Repeat([]byte{0xab}, 32), Size: size, Tags: []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagName, name)}}
}

// testSearchFind is a search in place of the one of core. It waits for the delay, hands over the file records one after the other, whether it is stopped or not, and returns the error.
// It keeps the text and the stop channel that it was called with, and the count of file records after which the stop channel was closed, -1 if it was not.
type testSearchFind struct {
	files []blockchain.BlockRecordFile
	err   error
	delay time.Duration

	text    string
	stop    <-chan struct{}
	stopped int
}

func (find *testSearchFind) find(text string, stop <-chan struct{}, found func(file blockchain.BlockRecordFile, version, blockNumber uint64)) (err error) {
	find.text, find.stop, find.stopped = text, stop, -1
	time.Sleep(find.delay)

	isStopped := func() bool {
		select {
		case <-stop:
			return true
		default:
			return false
		}
	}

	for n := 0; ; n++ {
		if find.stopped == -1 && isStopped() {
			find.stopped = n
		}
		if n == len(find.files) {
			return find.err
		}

		found(find.files[n], 7, uint64(n)+20)
	}
}

// testSearchLines runs the command search with the text on the console and returns the lines of its output.
// The search runs in a synctest bubble: the time in the line at the end is the delay of the search of the test, 0s without one.
func testSearchLines(t *testing.T, c *console, output *bytes.Buffer, find *testSearchFind, text string) (lines []string) {
	synctest.Test(t, func(t *testing.T) {
		output.Reset()
		searchFiles(c, find.find, text)

		lines = strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
	})

	return lines
}

// testLines compares the lines with the expected ones.
func testLines(t *testing.T, name string, lines, expected []string) {
	t.Helper()

	if len(lines) != len(expected) {
		t.Fatalf("%s: %d lines, expected %d: %q", name, len(lines), len(expected), lines)
	}
	for n := range lines {
		if lines[n] != expected[n] {
			t.Errorf("%s, line %d: %q, expected %q", name, n, lines[n], expected[n])
		}
	}
}

const testSearchHint = " download <number> gets one, info <number> prints its URI."

// TestSearchFiles tests the output of the command search: a line with the names of the columns, a line for each file with its number, its size, its date, its publisher and its name,
// and a line at the end with the count of files. The numbers count on through the searches of a console, and the hint to the commands that take them is printed once.
// The search of core gets the text as it was entered and is not stopped. A name is printed as the command download writes it.
func TestSearchFiles(t *testing.T) {
	text := "Zebrafish  HANDBOOK"

	find := &testSearchFind{files: []blockchain.BlockRecordFile{
		testSearchFile("Zebrafish handbook 2026.pdf", 300000),
		testSearchFile("Straße 😂 handbook zebrafish.txt", 1503238553),
		testSearchFile("zebrafish\x1b[2J\x07handbook\r\nSearch 'x': \u009b31m.txt", 0),
		testSearchFile("../../handbook/zebrafish", 1023),
	}}
	find.files[0].Tags = append(find.files[0].Tags, blockchain.TagFromDate(blockchain.TagDateCreated, time.Date(2026, 3, 14, 23, 59, 59, 0, time.FixedZone("", -3600))))
	find.files[2].OwnerPublicKey = testPeerID([]byte{0x9b, 0xe0, 0x1d, 0x77}, 0x22)
	find.files[3].Tags = append(find.files[3].Tags, blockchain.BlockRecordFileTag{Type: blockchain.TagDateCreated, Data: []byte{1, 2, 3}})

	c, output := testConsole()
	lines := testSearchLines(t, c, output, find, text)

	if find.text != text {
		t.Fatalf("the search got the text %q, expected %q", find.text, text)
	}
	if find.stopped != -1 {
		t.Fatalf("the search was stopped after %d file records", find.stopped)
	}

	testLines(t, "first search", lines, []string{
		"   #      Size  Date        Publisher   Name",
		"   1    293 KB  2026-03-15  4f2a91c3..  Zebrafish handbook 2026.pdf",
		"   2    1.4 GB  -           4f2a91c3..  Straße 😂 handbook zebrafish.txt",
		"   3       0 B  -           9be01d77..  zebrafish_[2J_handbook__Search 'x'_ _31m.txt",
		"   4    1023 B  -           4f2a91c3..  .._.._handbook_zebrafish",
		"search 'Zebrafish  HANDBOOK': 4 files found in 0s." + testSearchHint,
	})

	// The second search of the console.
	find = &testSearchFind{files: []blockchain.BlockRecordFile{testSearchFile("Annual report 2025.pdf", 2202009)}}

	testLines(t, "second search", testSearchLines(t, c, output, find, "annual report"), []string{
		"   #      Size  Date        Publisher   Name",
		"   5    2.1 MB  -           4f2a91c3..  Annual report 2025.pdf",
		"search 'annual report': 1 file found in 0s.",
	})

	// The results of both searches have their numbers.
	for number, name := range []string{"Zebrafish handbook 2026.pdf", "Straße 😂 handbook zebrafish.txt", "", "../../handbook/zebrafish", "Annual report 2025.pdf"} {
		result, valid := c.resultArgument(fmt.Sprint(number + 1))
		if !valid || number != 2 && fileName(&result.file) != name || result.version != 7 || result.blockNumber != uint64(number%4)+20 {
			t.Errorf("result %d: valid %t, name %q, version %d, block %d", number+1, valid, fileName(&result.file), result.version, result.blockNumber)
		}
	}

	// A console with colour and Unicode characters.
	c, output = testConsoleStyle(consoleStyle{colour: true, glyphs: true})
	find = &testSearchFind{files: []blockchain.BlockRecordFile{testSearchFile("Annual report 2025.pdf", 2202009)}}

	testLines(t, "search with colour", testSearchLines(t, c, output, find, "annual report"), []string{
		"\x1b[90m   #      Size  Date        Publisher  Name\x1b[0m",
		"   1    2.1 MB  —           \x1b[90m4f2a91c3…\x1b[0m  Annual report 2025.pdf",
		"\x1b[36msearch\x1b[0m 'annual report': 1 file found in 0s. \x1b[90m" + strings.TrimPrefix(testSearchHint, " ") + "\x1b[0m",
	})

	find = &testSearchFind{err: errors.New("error of the test")}

	testLines(t, "search with colour and an error", testSearchLines(t, c, output, find, "annual"), []string{
		"\x1b[36msearch\x1b[0m 'annual': \x1b[31merror of the test\x1b[0m",
	})
}

// TestSearchFilesCount tests the lines of a search for each count of files up to the highest count that a search prints. The search is stopped at that count, not below it.
func TestSearchFilesCount(t *testing.T) {
	for _, count := range []int{0, 1, 2, searchFilesMax - 1, searchFilesMax, searchFilesMax + 1, searchFilesMax + 50} {
		for _, err := range []error{nil, core.ErrFindFilesStopped} {
			// A search of core that was stopped returns the error. It returns none if it ended at the same time.
			if count < searchFilesMax && err != nil {
				continue
			}

			find := &testSearchFind{err: err}
			for n := range count {
				find.files = append(find.files, testSearchFile(fmt.Sprintf("file %d.txt", n), uint64(n)))
			}

			c, output := testConsole()
			lines := testSearchLines(t, c, output, find, "file")
			printed := min(count, searchFilesMax)

			var expected []string
			if printed > 0 {
				expected = append(expected, "   #      Size  Date        Publisher   Name")
			}
			for n := range printed {
				expected = append(expected, fmt.Sprintf("%4d  %6d B  -           4f2a91c3..  file %d.txt", n+1, n, n))
			}

			stopped := -1
			switch {
			case count == 0:
				expected = append(expected, "search 'file': 0 files found in 0s.")
			case count == 1:
				expected = append(expected, "search 'file': 1 file found in 0s."+testSearchHint)
			case count >= searchFilesMax:
				expected, stopped = append(expected, "search 'file': stopped at 100 files after 0s. A search prints at most 100 files."+testSearchHint), searchFilesMax
			default:
				expected = append(expected, fmt.Sprintf("search 'file': %d files found in 0s.", count)+testSearchHint)
			}

			testLines(t, fmt.Sprintf("%d file records, error %v", count, err), lines, expected)

			if find.stopped != stopped {
				t.Errorf("%d file records, error %v: the search was stopped after %d file records, expected %d (-1: not stopped)", count, err, find.stopped, stopped)
			}

			// The console has the files that were printed, and no further one.
			if _, valid := c.resultArgument(fmt.Sprint(printed)); valid != (printed > 0) {
				t.Errorf("%d file records, error %v: result %d valid %t", count, err, printed, valid)
			}
			if _, valid := c.resultArgument(fmt.Sprint(printed + 1)); valid {
				t.Errorf("%d file records, error %v: result %d is valid", count, err, printed+1)
			}
		}
	}
}

// TestSearchFilesTime tests the time in the line at the end of a search: the time that the search took, rounded to the millisecond.
func TestSearchFilesTime(t *testing.T) {
	find := &testSearchFind{delay: 1234567891 * time.Nanosecond}

	c, output := testConsole()
	testLines(t, "search of 1.234567891 seconds", testSearchLines(t, c, output, find, "text"), []string{"search 'text': 0 files found in 1.235s."})

	find = &testSearchFind{delay: 2*time.Minute + 400*time.Microsecond}
	for n := range searchFilesMax {
		find.files = append(find.files, testSearchFile(fmt.Sprintf("file %d.txt", n), 1))
	}

	if lines := testSearchLines(t, c, output, find, "text"); len(lines) != searchFilesMax+2 || lines[searchFilesMax+1] != "search 'text': stopped at 100 files after 2m0s. A search prints at most 100 files."+testSearchHint {
		t.Errorf("search of 2 minutes and 400 microseconds: %q", lines[len(lines)-1])
	}
}

// TestSearchFilesError tests a search that ends with an error: the error is the line at the end, after the files that were found before it. The hint is kept for a search that ends without one.
func TestSearchFilesError(t *testing.T) {
	c, output := testConsole()

	find := &testSearchFind{err: core.ErrFindFilesKeyword}
	testLines(t, "text without a keyword", testSearchLines(t, c, output, find, "-- !!"), []string{"search '-- !!': find files: the text has no keyword"})

	find = &testSearchFind{err: errors.New("error of the test"), files: []blockchain.BlockRecordFile{testSearchFile("one.txt", 1), testSearchFile("two.txt", 2)}}

	testLines(t, "error after 2 file records", testSearchLines(t, c, output, find, "txt"), []string{
		"   #      Size  Date        Publisher   Name",
		"   1       1 B  -           4f2a91c3..  one.txt",
		"   2       2 B  -           4f2a91c3..  two.txt",
		"search 'txt': error of the test",
	})
	if find.stopped != -1 {
		t.Errorf("error after 2 file records: the search was stopped after %d file records", find.stopped)
	}

	find = &testSearchFind{files: []blockchain.BlockRecordFile{testSearchFile("three.txt", 3)}}

	testLines(t, "search after the error", testSearchLines(t, c, output, find, "txt"), []string{
		"   #      Size  Date        Publisher   Name",
		"   3       3 B  -           4f2a91c3..  three.txt",
		"search 'txt': 1 file found in 0s." + testSearchHint,
	})
}

// TestSearchResults tests the numbers of the search results of a console: they count from 1, the console keeps the last searchResultsKept results, and a number that names none is answered with a message.
func TestSearchResults(t *testing.T) {
	c, output := testConsole()

	message := func(argument, expected string) {
		t.Helper()
		output.Reset()

		if _, valid := c.resultArgument(argument); valid || output.String() != expected {
			t.Errorf("argument %q: valid %t, message %q, expected %q", argument, valid, output.String(), expected)
		}
	}

	valid := func(argument string, size uint64) {
		t.Helper()
		output.Reset()

		if result, valid := c.resultArgument(argument); !valid || result.file.Size != size || result.version != size+1 || result.blockNumber != size+2 || output.Len() != 0 {
			t.Errorf("argument %q: valid %t, file of size %d version %d block %d, expected size %d, message %q", argument, valid, result.file.Size, result.version, result.blockNumber, size, output.String())
		}
	}

	for _, argument := range []string{"0", "1", "3", "x", ""} {
		message(argument, "No search result "+argument+". No search of this console has printed a file.\n")
	}

	// The file of number n has the size n.
	add := func(from, to uint64) {
		t.Helper()

		for size := from; size <= to; size++ {
			if number := c.resultAdd(searchResult{file: blockchain.BlockRecordFile{Size: size}, version: size + 1, blockNumber: size + 2}); number != size {
				t.Fatalf("result %d got the number %d", size, number)
			}
		}
	}

	add(1, 1)
	valid("1", 1)
	valid("01", 1)
	message("0", "No search result 0. The searches of this console printed the results 1 to 1.\n")
	message("2", "No search result 2. The searches of this console printed the results 1 to 1.\n")

	add(2, searchResultsKept)
	valid("1", 1)
	valid("2", 2)
	valid("1000", 1000)
	message("1001", "No search result 1001. The searches of this console printed the results 1 to 1000.\n")
	message("0", "No search result 0. The searches of this console printed the results 1 to 1000.\n")
	message("-1", "No search result -1. The searches of this console printed the results 1 to 1000.\n")
	message("1x", "No search result 1x. The searches of this console printed the results 1 to 1000.\n")
	message("99999999999999999999999", "No search result 99999999999999999999999. The searches of this console printed the results 1 to 1000.\n")

	add(searchResultsKept+1, searchResultsKept+5)
	message("1", "Search result 1 is not kept any more. The console keeps its last 1000 search results: 6 to 1005.\n")
	message("5", "Search result 5 is not kept any more. The console keeps its last 1000 search results: 6 to 1005.\n")
	message("0", "No search result 0. The searches of this console printed the results 6 to 1005.\n")
	message("1006", "No search result 1006. The searches of this console printed the results 6 to 1005.\n")
	valid("6", 6)
	valid("7", 7)
	valid("1004", 1004)
	valid("1005", 1005)

	// A console with colour.
	c, output = testConsoleStyle(consoleStyle{colour: true})
	message("3", "\x1b[31mNo search result 3.\x1b[0m No search of this console has printed a file.\n")
	add(1, searchResultsKept+1)
	message("1", "\x1b[31mSearch result 1 is not kept any more.\x1b[0m The console keeps its last 1000 search results: 2 to 1001.\n")
	message("1002", "\x1b[31mNo search result 1002.\x1b[0m The searches of this console printed the results 2 to 1001.\n")
}

// TestResultNumber tests the number of a search result in the argument of a command: it is written in digits, with or without a "#" before them.
func TestResultNumber(t *testing.T) {
	for _, test := range []struct {
		argument string
		number   string
		valid    bool
	}{
		{"1", "1", true},
		{"#1", "1", true},
		{"0", "0", true},
		{"#0", "0", true},
		{"007", "007", true},
		{"#007", "007", true},
		{"1005", "1005", true},
		{"#1005", "1005", true},
		{"#99999999999999999999999", "99999999999999999999999", true},
		{"", "", false},
		{"#", "", false},
		{"##1", "", false},
		{"#1#", "", false},
		{"1#", "", false},
		{"# 1", "", false},
		{"#1 2", "", false},
		{"#-1", "", false},
		{"#1x", "", false},
		{"#x", "", false},
		{"x", "", false},
		{"-1", "", false},
		{"peer://4f2a91c311111111111111111111111111111111111111111111111111111111/0/7d1e3f0a-52c4-4b8e-9a61-0c2f5e7d8b13", "", false},
	} {
		if number, valid := resultNumber(test.argument); valid != test.valid || (valid && number != test.number) {
			t.Errorf("argument %q: number %q valid %t, expected %q %t", test.argument, number, valid, test.number, test.valid)
		}
	}
}

// TestConsoleCommandResults tests the commands that take the number of a search result, for the numbers and arguments that start no download.
func TestConsoleCommandResults(t *testing.T) {
	c, output := testConsole()

	command := func(line, expected string) {
		t.Helper()
		output.Reset()

		if c.command(line); output.String() != expected {
			t.Errorf("line %q: output %q, expected %q", line, output.String(), expected)
		}
	}

	command("download 3", "No search result 3. No search of this console has printed a file.\n")
	command("info 3", "No search result 3. No search of this console has printed a file.\n")
	command("download #3", "No search result 3. No search of this console has printed a file.\n")
	command("info #3", "No search result 3. No search of this console has printed a file.\n")
	command("info", "Usage: info <n>\n")
	command("info x", "Usage: info <n>\n")
	command("info 1 2", "Usage: info <n>\n")
	command("info -1", "Usage: info <n>\n")
	command("info #", "Usage: info <n>\n")
	command("info ##1", "Usage: info <n>\n")
	command("info #x", "Usage: info <n>\n")
	command("info # 1", "Usage: info <n>\n")

	file := testSearchFile("Zebrafish handbook 2026.pdf", 300000)
	file.ID = uuid.MustParse("7d1e3f0a-52c4-4b8e-9a61-0c2f5e7d8b13")
	c.resultAdd(searchResult{file: testSearchFile("first.txt", 1)})
	c.resultAdd(searchResult{file: file, version: 1, blockNumber: 14})

	command("download 3", "No search result 3. The searches of this console printed the results 1 to 2.\n")
	command("download 0", "No search result 0. The searches of this console printed the results 1 to 2.\n")
	command("download 3x", "Invalid URI: URI: invalid Peer ID\n")
	command("download #3", "No search result 3. The searches of this console printed the results 1 to 2.\n")
	command("download #0", "No search result 0. The searches of this console printed the results 1 to 2.\n")
	command("download #", "Invalid URI: URI: invalid Peer ID\n")
	command("download ##1", "Invalid URI: URI: invalid Peer ID\n")
	command("info 3", "No search result 3. The searches of this console printed the results 1 to 2.\n")
	command("info #3", "No search result 3. The searches of this console printed the results 1 to 2.\n")

	info := "" +
		"Name       Zebrafish handbook 2026.pdf\n" +
		"Size       300000 bytes (293 KB)\n" +
		"Hash       abababababababababababababababababababababababababababababababab\n" +
		"Publisher  4f2a91c311111111111111111111111111111111111111111111111111111111\n" +
		"Block      14 of the blockchain in version 1\n" +
		"URI        peer://4f2a91c311111111111111111111111111111111111111111111111111111111/0/7d1e3f0a-52c4-4b8e-9a61-0c2f5e7d8b13\n"
	command("info 2", info)
	command("info #2", info)
}

// TestTextResultInfo tests the text of the command info for a file record with every tag that it prints. Texts of the file record are printed without their control characters.
func TestTextResultInfo(t *testing.T) {
	file := testSearchFile("Zebra\x1b[2Jfish.pdf", 1023)
	file.ID = uuid.MustParse("7d1e3f0a-52c4-4b8e-9a61-0c2f5e7d8b13")
	file.Tags = append(file.Tags, blockchain.TagFromText(blockchain.TagFolder, "books/zebra\x07fish\r\nURI  x/\xff"), blockchain.TagFromDate(blockchain.TagDateCreated, time.Date(2026, 3, 14, 23, 12, 44, 0, time.FixedZone("", -3600))))

	expected := "" +
		"Name       Zebra_[2Jfish.pdf\n" +
		"Folder     books/zebra_fish__URI  x/_\n" +
		"Size       1023 bytes\n" +
		"Date       2026-03-15 00:12:44 UTC\n" +
		"Hash       abababababababababababababababababababababababababababababababab\n" +
		"Publisher  4f2a91c311111111111111111111111111111111111111111111111111111111\n" +
		"Block      0 of the blockchain in version 3\n" +
		"URI        peer://4f2a91c311111111111111111111111111111111111111111111111111111111/0/7d1e3f0a-52c4-4b8e-9a61-0c2f5e7d8b13\n"

	if text := textResultInfo(&searchResult{file: file, version: 3}); text != expected {
		t.Errorf("info: %q, expected %q", text, expected)
	}

	// The URI of the text names the file record.
	uri, err := core.ParseURI(strings.TrimPrefix(strings.Split(expected, "\n")[7], "URI        "))
	if err != nil || !uri.PeerID.Equal(file.OwnerPublicKey) || uri.Type != core.URIFileID || uri.FileID != file.ID {
		t.Errorf("info: the URI does not name the file record: %v", err)
	}

	// A file record with an empty folder and a date that is not valid.
	file = testSearchFile("a", 1024)
	file.ID = uuid.MustParse("7d1e3f0a-52c4-4b8e-9a61-0c2f5e7d8b13")
	file.Tags = append(file.Tags, blockchain.TagFromText(blockchain.TagFolder, ""), blockchain.BlockRecordFileTag{Type: blockchain.TagDateCreated, Data: []byte{1}})

	expected = "" +
		"Name       a\n" +
		"Size       1024 bytes (1.0 KB)\n" +
		"Hash       abababababababababababababababababababababababababababababababab\n" +
		"Publisher  4f2a91c311111111111111111111111111111111111111111111111111111111\n" +
		"Block      18446744073709551615 of the blockchain in version 18446744073709551614\n" +
		"URI        peer://4f2a91c311111111111111111111111111111111111111111111111111111111/0/7d1e3f0a-52c4-4b8e-9a61-0c2f5e7d8b13\n"

	if text := textResultInfo(&searchResult{file: file, version: 1<<64 - 2, blockNumber: 1<<64 - 1}); text != expected {
		t.Errorf("info without folder and date: %q, expected %q", text, expected)
	}
}

// TestTextSize tests the text of a count of bytes: the unit that fits it, one decimal below 10 of a unit.
func TestTextSize(t *testing.T) {
	tests := []struct {
		size     uint64
		expected string
	}{
		{0, "0 B"},
		{1, "1 B"},
		{1023, "1023 B"},
		{1024, "1.0 KB"},
		{1126, "1.1 KB"},
		{1536, "1.5 KB"},
		{10137, "9.9 KB"},
		{10240, "10 KB"},
		{10752, "10 KB"},
		{11000, "11 KB"},
		{90112, "88 KB"},
		{300000, "293 KB"},
		{1047552, "1023 KB"},
		{1048063, "1023 KB"},
		{1048064, "1.0 MB"},
		{1048576, "1.0 MB"},
		{2202009, "2.1 MB"},
		{150000000, "143 MB"},
		{1073741823, "1.0 GB"},
		{1503238553, "1.4 GB"},
		{700000000000, "652 GB"},
		{1 << 40, "1.0 TB"},
		{5 << 50, "5.0 PB"},
		{1 << 60, "1.0 EB"},
		{1<<64 - 1, "16 EB"},
	}

	for _, test := range tests {
		if text := textSize(test.size); text != test.expected {
			t.Errorf("%d bytes: %q, expected %q", test.size, text, test.expected)
		}
	}
}

// TestTextPrintable tests the text of another peer as the console prints it: without control characters and without bytes that are no UTF-8.
func TestTextPrintable(t *testing.T) {
	tests := []struct {
		text, expected string
	}{
		{"", ""},
		{"Peernet Cmd/Alpha 11", "Peernet Cmd/Alpha 11"},
		{"Straße 😂 — …", "Straße 😂 — …"},
		{"a\x1b[31mb\x07c\r\nd\te\x00f\x7fg", "a_[31mb_c__d_e_f_g"},
		{"a\u009bb\u0085c", "a_b_c"},
		{"a\xffb\xc3", "a_b_"},
	}

	for _, test := range tests {
		if text := textPrintable(test.text); text != test.expected {
			t.Errorf("%q: %q, expected %q", test.text, text, test.expected)
		}
	}
}
