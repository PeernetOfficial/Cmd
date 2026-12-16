/*
File Name:  File Search_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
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

// testSearchFile returns a file record with the name and the size, of a new blockchain and with a new File ID.
func testSearchFile(t *testing.T, name string, size uint64) (file blockchain.BlockRecordFile) {
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return blockchain.BlockRecordFile{ID: uuid.New(), OwnerPublicKey: publicKey, Size: size, Tags: []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagName, name)}}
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

		found(find.files[n], 1, uint64(n))
	}
}

// testSearchLines runs the command search with the text and returns the lines of its output.
// The search runs in a synctest bubble: the time in the line at the end is the delay of the search of the test, 0s without one.
func testSearchLines(t *testing.T, find *testSearchFind, text string) (lines []string) {
	synctest.Test(t, func(t *testing.T) {
		var output bytes.Buffer
		searchFiles(find.find, text, &output)

		lines = strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
	})

	return lines
}

// testSearchLine returns the line that the command search prints for the file record.
func testSearchLine(text, name string, file blockchain.BlockRecordFile) string {
	return fmt.Sprintf("Search '%s': '%s', %d bytes, peer://%x/0/%s", text, name, file.Size, []byte(file.OwnerPublicKey), file.ID.String())
}

// TestSearchFiles tests the output of the command search: a line for each file with its name, its size and the peer:// URI of its file record, and a line at the end with the count of files.
// The search of core gets the text as it was entered and is not stopped. A name is printed as the command download writes it.
func TestSearchFiles(t *testing.T) {
	text := "Zebrafish  HANDBOOK"

	names := [][2]string{
		{"Zebrafish handbook 2026.pdf", "Zebrafish handbook 2026.pdf"},
		{"Straße 😂 handbook zebrafish.txt", "Straße 😂 handbook zebrafish.txt"},
		{"zebrafish\x1b[2J\x07handbook\r\nSearch 'x': \u009b31m.txt", "zebrafish_[2J_handbook__Search 'x'_ _31m.txt"},
		{"../../handbook/zebrafish", ".._.._handbook_zebrafish"},
	}

	find := &testSearchFind{}
	for n, name := range names {
		find.files = append(find.files, testSearchFile(t, name[0], uint64(n)*300000))
	}

	lines := testSearchLines(t, find, text)

	if find.text != text {
		t.Fatalf("the search got the text %q, expected %q", find.text, text)
	}
	if find.stopped != -1 {
		t.Fatalf("the search was stopped after %d file records", find.stopped)
	}

	if len(lines) != len(names)+1 {
		t.Fatalf("%d lines, expected %d: %q", len(lines), len(names)+1, lines)
	}

	for n, name := range names {
		if expected := testSearchLine(text, name[1], find.files[n]); lines[n] != expected {
			t.Errorf("line %d: %q, expected %q", n, lines[n], expected)
		}

		// The URI at the end of the line names the file record.
		uri, err := core.ParseURI(lines[n][strings.LastIndex(lines[n], " ")+1:])
		if err != nil {
			t.Fatalf("line %d: the URI is not valid: %v", n, err)
		}
		if !uri.PeerID.Equal(find.files[n].OwnerPublicKey) || uri.Type != core.URIFileID || uri.FileID != find.files[n].ID {
			t.Errorf("line %d: the URI %s does not name the file record", n, uri.String())
		}
	}

	if expected := "Search 'Zebrafish  HANDBOOK': ended after 0s, 4 files found."; lines[len(names)] != expected {
		t.Errorf("last line: %q, expected %q", lines[len(names)], expected)
	}
}

// TestSearchFilesCount tests the line at the end of a search for each count of files up to the highest count that a search prints. The search is stopped at that count, not below it.
func TestSearchFilesCount(t *testing.T) {
	for _, count := range []int{0, 1, 2, searchFilesMax - 1, searchFilesMax, searchFilesMax + 1, searchFilesMax + 50} {
		for _, err := range []error{nil, core.ErrFindFilesStopped} {
			// A search of core that was stopped returns the error. It returns none if it ended at the same time.
			if count < searchFilesMax && err != nil {
				continue
			}

			find := &testSearchFind{err: err}
			for n := range count {
				find.files = append(find.files, testSearchFile(t, fmt.Sprintf("file %d.txt", n), uint64(n)))
			}

			lines := testSearchLines(t, find, "file")
			printed := min(count, searchFilesMax)

			if len(lines) != printed+1 {
				t.Fatalf("%d file records, error %v: %d lines, expected %d", count, err, len(lines), printed+1)
			}
			for n := range printed {
				if expected := testSearchLine("file", fmt.Sprintf("file %d.txt", n), find.files[n]); lines[n] != expected {
					t.Fatalf("%d file records, error %v: line %d is %q, expected %q", count, err, n, lines[n], expected)
				}
			}

			expected, stopped := fmt.Sprintf("Search 'file': ended after 0s, %d files found.", count), -1
			if count == 1 {
				expected = "Search 'file': ended after 0s, 1 file found."
			} else if count >= searchFilesMax {
				expected, stopped = "Search 'file': stopped after 0s, 100 files found. A search prints at most 100 files.", searchFilesMax
			}

			if lines[printed] != expected {
				t.Errorf("%d file records, error %v: last line %q, expected %q", count, err, lines[printed], expected)
			}
			if find.stopped != stopped {
				t.Errorf("%d file records, error %v: the search was stopped after %d file records, expected %d (-1: not stopped)", count, err, find.stopped, stopped)
			}
		}
	}
}

// TestSearchFilesTime tests the time in the line at the end of a search: the time that the search took, rounded to the millisecond.
func TestSearchFilesTime(t *testing.T) {
	find := &testSearchFind{delay: 1234567891 * time.Nanosecond}

	if lines := testSearchLines(t, find, "text"); len(lines) != 1 || lines[0] != "Search 'text': ended after 1.235s, 0 files found." {
		t.Errorf("search of 1.234567891 seconds: %q", lines)
	}

	find = &testSearchFind{delay: 2*time.Minute + 400*time.Microsecond}
	for n := range searchFilesMax {
		find.files = append(find.files, testSearchFile(t, fmt.Sprintf("file %d.txt", n), 1))
	}

	if lines := testSearchLines(t, find, "text"); len(lines) != searchFilesMax+1 || lines[searchFilesMax] != "Search 'text': stopped after 2m0s, 100 files found. A search prints at most 100 files." {
		t.Errorf("search of 2 minutes and 400 microseconds: %q", lines[len(lines)-1])
	}
}

// TestSearchFilesError tests a search that ends with an error: the error is the line at the end, after the files that were found before it.
func TestSearchFilesError(t *testing.T) {
	find := &testSearchFind{err: core.ErrFindFilesKeyword}

	if lines := testSearchLines(t, find, "-- !!"); len(lines) != 1 || lines[0] != "Search '-- !!': find files: the text has no keyword" {
		t.Errorf("text without a keyword: %q", lines)
	}

	find = &testSearchFind{err: errors.New("error of the test"), files: []blockchain.BlockRecordFile{testSearchFile(t, "one.txt", 1), testSearchFile(t, "two.txt", 2)}}

	lines := testSearchLines(t, find, "txt")
	if len(lines) != 3 || lines[0] != testSearchLine("txt", "one.txt", find.files[0]) || lines[1] != testSearchLine("txt", "two.txt", find.files[1]) || lines[2] != "Search 'txt': error of the test" {
		t.Errorf("error after 2 file records: %q", lines)
	}
	if find.stopped != -1 {
		t.Errorf("error after 2 file records: the search was stopped after %d file records", find.stopped)
	}
}
