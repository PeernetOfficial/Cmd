/*
File Name:  File Download_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/PeernetOfficial/core/blockchain"
	"github.com/PeernetOfficial/core/hashtree"
	"github.com/PeernetOfficial/core/warehouse"
)

// TestCommandArgument tests the command and the argument of a line of input: the commands download, upload and search take the text after them as it was entered, the other commands are the line in lower case.
func TestCommandArgument(t *testing.T) {
	tests := []struct {
		line, command, argument string
	}{
		{"download peer://AB/1/Folder/File Name.txt", "download", "peer://AB/1/Folder/File Name.txt"},
		{"DOWNLOAD   peer://ab/0/id  ", "download", "peer://ab/0/id"},
		{"download ", "download", ""},
		{"download", "download", ""},
		{"Peer List", "peer list", ""},
		{"downloads x", "downloads x", ""},
		{`upload C:\My Files\Report 2026.PDF`, "upload", `C:\My Files\Report 2026.PDF`},
		{"Upload   /home/user/a file  ", "upload", "/home/user/a file"},
		{"upload", "upload", ""},
		{"uploads X", "uploads x", ""},
		{"search Zebrafish Handbook 2026", "search", "Zebrafish Handbook 2026"},
		{"SEARCH   Straße  ", "search", "Straße"},
		{"search file", "search", "file"},
		{"search", "search", ""},
		{"searches X", "searches x", ""},
		{"Debug Search Index", "debug search index", ""},
		{"debug Watch", "debug watch", ""},
		{"", "", ""},
	}

	for _, test := range tests {
		if command, argument := commandArgument(test.line); command != test.command || argument != test.argument {
			t.Errorf("line %q: command %q argument %q, expected %q and %q", test.line, command, argument, test.command, test.argument)
		}
	}
}

// TestFileNameLocal tests the name under which a file is written to the download folder: it is one element of a path, whatever the name of the file record is.
func TestFileNameLocal(t *testing.T) {
	id := uuid.MustParse("0193b6a8-7d2c-7e1f-9a4b-3c5d6e7f8091")

	tests := []struct {
		name, expected string
	}{
		{"report.pdf", "report.pdf"},
		{"Straße 😂 (3).txt", "Straße 😂 (3).txt"},
		{".hidden", ".hidden"},
		{" leading space", " leading space"},
		{"../../outside.txt", ".._.._outside.txt"},
		{`..\..\outside.txt`, ".._.._outside.txt"},
		{"/etc/passwd", "_etc_passwd"},
		{`C:\Windows\system.ini`, "C__Windows_system.ini"},
		{"stream.txt:hidden", "stream.txt_hidden"},
		{`a<b>c"d|e?f*g`, "a_b_c_d_e_f_g"},
		{"line\nbreak\ttab\x00zero\x7Fdelete", "line_break_tab_zero_delete"},
		{"next\u0080line\u0085sequence\u009Bend\u009F", "next_line_sequence_end_"},
		{"no\u00A0break", "no\u00A0break"},
		{"invalid \xff\xfe encoding", "invalid _ encoding"},
		{"name. . ", "name"},
		{"", id.String()},
		{"..", id.String()},
		{" . ", id.String()},
	}

	// Names that Windows reserves for a device.
	for _, reserved := range []string{"NUL", "con", "COM1", "LPT1"} {
		expected := reserved
		if runtime.GOOS == "windows" {
			expected = "_" + reserved
		}
		tests = append(tests, struct{ name, expected string }{reserved, expected})
	}

	for _, test := range tests {
		file := &blockchain.BlockRecordFile{ID: id, Tags: []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagFolder, "folder/of/the/record"), blockchain.TagFromText(blockchain.TagName, test.name)}}

		name := fileNameLocal(file)
		if name != test.expected {
			t.Errorf("name %q: local name %q, expected %q", test.name, name, test.expected)
		}
		if !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) || filepath.Dir(filepath.Join("folder", name)) != "folder" {
			t.Errorf("name %q: local name %q is not one element of a path", test.name, name)
		}
	}

	// A file record without the tag of the name.
	if name := fileNameLocal(&blockchain.BlockRecordFile{ID: id}); name != id.String() {
		t.Errorf("file record without a name: local name %q, expected the File ID", name)
	}
}

// testRandom returns random data of the size.
func testRandom(t *testing.T, size int) (data []byte) {
	data = make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}

	return data
}

// testWarehouse returns a warehouse in a temporary folder.
func testWarehouse(t *testing.T) (wh *warehouse.Warehouse) {
	wh, err := warehouse.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	return wh
}

// testFolderFiles returns the names of the files in the folder.
func testFolderFiles(t *testing.T, folder string) (names []string) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

// TestFileWrite tests the writing of a file from the warehouse to the download folder: the folder is created, the file has the data, a file that exists is kept,
// and no temporary file is left.
func TestFileWrite(t *testing.T) {
	wh := testWarehouse(t)
	data := testRandom(t, 300000)

	hash, status, err := wh.CreateFile(bytes.NewReader(data))
	if status != warehouse.StatusOK {
		t.Fatalf("creating the file in the warehouse: status %d, %v", status, err)
	}

	folder := filepath.Join(t.TempDir(), "new folder", "Downloads")
	target := filepath.Join(folder, "file.bin")

	// The file is written, into a folder that does not exist.
	if exists, err := fileWrite(wh, hash, uint64(len(data)), target); err != nil || exists {
		t.Fatalf("writing the file: exists %t, %v", exists, err)
	}
	if written, err := os.ReadFile(target); err != nil || !bytes.Equal(written, data) {
		t.Fatalf("the file written has %d bytes and is not the data of %d bytes: %v", len(written), len(data), err)
	}
	if names := testFolderFiles(t, folder); len(names) != 1 || names[0] != "file.bin" {
		t.Fatalf("files in the folder: %q, expected the file alone", names)
	}

	// A file that has the name of the first temporary file is kept: the file is written through the next one.
	targetThird := filepath.Join(folder, "third.bin")
	left := []byte("a file that was there before")
	if err := os.WriteFile(targetThird+".0.part", left, 0666); err != nil {
		t.Fatal(err)
	}

	if exists, err := fileWrite(wh, hash, uint64(len(data)), targetThird); err != nil || exists {
		t.Fatalf("writing the file next to a file with the name of the temporary file: exists %t, %v", exists, err)
	}
	if written, err := os.ReadFile(targetThird); err != nil || !bytes.Equal(written, data) {
		t.Fatalf("the file written has %d bytes and is not the data of %d bytes: %v", len(written), len(data), err)
	}
	if written, err := os.ReadFile(targetThird + ".0.part"); err != nil || !bytes.Equal(written, left) {
		t.Fatalf("the file with the name of the temporary file was changed: %d bytes, %v", len(written), err)
	}
	if names := testFolderFiles(t, folder); len(names) != 3 {
		t.Fatalf("files in the folder: %q, expected 3 files", names)
	}
	if err := os.Remove(targetThird); err != nil {
		t.Fatal(err)
	} else if err := os.Remove(targetThird + ".0.part"); err != nil {
		t.Fatal(err)
	}

	// A file that exists is kept.
	other := []byte("another file of the same name")
	if err := os.WriteFile(target, other, 0666); err != nil {
		t.Fatal(err)
	}

	if exists, err := fileWrite(wh, hash, uint64(len(data)), target); err != nil || !exists {
		t.Fatalf("writing the file where one exists: exists %t, %v", exists, err)
	}
	if written, err := os.ReadFile(target); err != nil || !bytes.Equal(written, other) {
		t.Fatalf("the file that existed was changed: %d bytes, %v", len(written), err)
	}
	if names := testFolderFiles(t, folder); len(names) != 1 {
		t.Fatalf("files in the folder: %q, expected the file alone", names)
	}

	// A file that the warehouse does not store, and a file of another size than the file record states: an error, and nothing is left in the folder.
	target = filepath.Join(folder, "second.bin")

	if exists, err := fileWrite(wh, testRandom(t, 32), 100, target); err == nil || exists {
		t.Fatalf("writing a file that the warehouse does not store: exists %t, %v", exists, err)
	}
	if exists, err := fileWrite(wh, hash, uint64(len(data))+1, target); err == nil || exists {
		t.Fatalf("writing a file of another size: exists %t, %v", exists, err)
	}
	if names := testFolderFiles(t, folder); len(names) != 1 || names[0] != "file.bin" {
		t.Fatalf("files in the folder: %q, expected the first file alone", names)
	}
}

// TestFileWriteSameName tests files that are written to the same name at the same time: one of them gets the name, and the file is reported as existing to each other one.
func TestFileWriteSameName(t *testing.T) {
	wh := testWarehouse(t)
	target := filepath.Join(t.TempDir(), "file.bin")

	const count = 8
	var files [count][]byte
	var hashes [count][]byte

	for n := range files {
		files[n] = testRandom(t, 100000+n)

		var status int
		var err error
		if hashes[n], status, err = wh.CreateFile(bytes.NewReader(files[n])); status != warehouse.StatusOK {
			t.Fatalf("creating the file in the warehouse: status %d, %v", status, err)
		}
	}

	type result struct {
		exists bool
		err    error
	}
	results := make(chan result, count)
	start := make(chan struct{})

	for n := range files {
		go func() {
			<-start
			exists, err := fileWrite(wh, hashes[n], uint64(len(files[n])), target)
			results <- result{exists, err}
		}()
	}
	close(start)

	written := -1
	for range files {
		select {
		case result := <-results:
			if result.err != nil {
				t.Fatalf("writing the file: %v", result.err)
			} else if !result.exists {
				written++
			}
		case <-time.After(30 * time.Second):
			t.Fatal("the files were not written in time")
		}
	}
	if written != 0 {
		t.Fatalf("%d of %d files were written to the same name, expected 1", written+1, count)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for n := range files {
		found = found || bytes.Equal(data, files[n])
	}
	if !found {
		t.Fatalf("the file written, %d bytes, is none of the files", len(data))
	}
	if names := testFolderFiles(t, filepath.Dir(target)); len(names) != 1 {
		t.Fatalf("files in the folder: %q, expected the file alone", names)
	}
}

// TestFileWriteRename tests that the check for a file at the target path and the rename are one step: a file that gets the name while another one is written keeps it.
func TestFileWriteRename(t *testing.T) {
	wh := testWarehouse(t)
	data := testRandom(t, 200000)

	hash, status, err := wh.CreateFile(bytes.NewReader(data))
	if status != warehouse.StatusOK {
		t.Fatalf("creating the file in the warehouse: status %d, %v", status, err)
	}

	folder := t.TempDir()
	target := filepath.Join(folder, "file.bin")

	type result struct {
		exists bool
		err    error
	}
	ended := make(chan result, 1)

	// The file is written while the step is held: its data is complete in the temporary file, and it does not have the name yet.
	downloadRename.Lock()

	go func() {
		exists, err := fileWrite(wh, hash, uint64(len(data)), target)
		ended <- result{exists, err}
	}()

	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if info, err := os.Stat(target + ".0.part"); err == nil && info.Size() == int64(len(data)) {
			break
		} else if time.Now().After(deadline) {
			downloadRename.Unlock()
			t.Fatal("the temporary file was not written in time")
		}
	}

	time.Sleep(300 * time.Millisecond)

	if _, err := os.Stat(target); err == nil {
		downloadRename.Unlock()
		t.Fatal("the file got its name while the step was held")
	}

	// Another file gets the name.
	other := []byte("another file of the same name")
	if err := os.WriteFile(target, other, 0666); err != nil {
		downloadRename.Unlock()
		t.Fatal(err)
	}

	downloadRename.Unlock()

	select {
	case result := <-ended:
		if result.err != nil || !result.exists {
			t.Fatalf("writing the file where one exists by now: exists %t, %v", result.exists, result.err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the file was not written in time")
	}

	if written, err := os.ReadFile(target); err != nil || !bytes.Equal(written, other) {
		t.Fatalf("the file that existed was replaced: %d bytes, %v", len(written), err)
	}
	if names := testFolderFiles(t, folder); len(names) != 1 {
		t.Fatalf("files in the folder: %q, expected the file alone", names)
	}
}

// TestFileStored tests the count of bytes that the warehouse stores of a file: of a file that it does not store, of one that it stores fragments of, and of one that it stores whole.
func TestFileStored(t *testing.T) {
	wh := testWarehouse(t)

	// A file of 3 fragments, the last one shorter.
	data := testRandom(t, 2*hashtree.FragmentSize+1000)
	size := uint64(len(data))

	pathTree := filepath.Join(t.TempDir(), "tree")
	fileTree, err := os.Create(pathTree)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := hashtree.Create(fileTree, bytes.NewReader(data), size)
	fileTree.Close()
	if err != nil {
		t.Fatal(err)
	}
	tree, err := os.ReadFile(pathTree)
	if err != nil {
		t.Fatal(err)
	}

	if stored := fileStored(wh, hash); stored != 0 {
		t.Fatalf("file that is not stored: %d bytes stored", stored)
	}

	if complete, status, err := wh.WriteHashTree(hash, size, 0, tree); !complete || status != warehouse.StatusOK {
		t.Fatalf("writing the hash tree: complete %t, status %d, %v", complete, status, err)
	}
	if stored := fileStored(wh, hash); stored != 0 {
		t.Fatalf("file with the hash tree alone: %d bytes stored", stored)
	}

	// The last fragment, then the first one, then the one between them.
	steps := []struct {
		offset, end, stored uint64
	}{
		{2 * hashtree.FragmentSize, size, 1000},
		{0, hashtree.FragmentSize, hashtree.FragmentSize + 1000},
		{hashtree.FragmentSize, 2 * hashtree.FragmentSize, size},
	}

	for _, step := range steps {
		if _, status, err := wh.WriteFragment(hash, size, step.offset, data[step.offset:step.end]); status != warehouse.StatusOK {
			t.Fatalf("writing the fragment at %d: status %d, %v", step.offset, status, err)
		}
		if stored := fileStored(wh, hash); stored != step.stored {
			t.Fatalf("after the fragment at %d: %d bytes stored, expected %d", step.offset, stored, step.stored)
		}
	}

	if _, _, status, _ := wh.FileExists(hash); status != warehouse.StatusOK {
		t.Fatalf("the file is not stored whole: status %d", status)
	}
}

// TestTextProgress tests the texts of the progress of a download.
func TestTextProgress(t *testing.T) {
	if text := textStored(750000, 3000000); text != "25.00 %, 750000 of 3000000 bytes" {
		t.Errorf("stored: %q", text)
	}
	if text := textStored(0, 0); text != "100.00 %, 0 of 0 bytes" {
		t.Errorf("stored, file without data: %q", text)
	}
	if text := textSpeed(1536000, 3*time.Second); text != "500.00 KB/s" {
		t.Errorf("speed: %q", text)
	}
	if text := textSpeed(1000, 0); text != "0.00 KB/s" {
		t.Errorf("speed without time: %q", text)
	}
}
