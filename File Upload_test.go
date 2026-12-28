/*
File Name:  File Upload_test.go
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
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
	"github.com/PeernetOfficial/core/warehouse"
	"github.com/PeernetOfficial/core/webapi"
)

// testUploadBackend returns a backend with a blockchain without blocks and a warehouse without files, each in a temporary folder.
func testUploadBackend(t *testing.T) (backend *core.Backend) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	wh := testWarehouse(t)

	chain, err := blockchain.Init(privateKey, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { chain.Close() })

	return &core.Backend{UserBlockchain: chain, UserWarehouse: wh}
}

// testUploadSource writes a file with the data into a new temporary folder and returns its path.
func testUploadSource(t *testing.T, name string, data []byte, modified time.Time) (path string) {
	path = filepath.Join(t.TempDir(), name)

	if err := os.WriteFile(path, data, 0666); err != nil {
		t.Fatal(err)
	} else if err = os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}

	return path
}

// testUploadRecords returns the file records of the blockchain.
func testUploadRecords(t *testing.T, backend *core.Backend) (files []blockchain.BlockRecordFile) {
	files, status := backend.UserBlockchain.ListFiles()
	if status != blockchain.StatusOK {
		t.Fatalf("reading the file records of the blockchain: status %d", status)
	}

	return files
}

// testUploadStored returns whether the warehouse stores the file.
func testUploadStored(backend *core.Backend, hash []byte) bool {
	_, _, status, _ := backend.UserWarehouse.FileExists(hash)

	return status == warehouse.StatusOK
}

// testUploadLines runs the command upload with the path on a console of the backend and returns the lines of its output.
// The upload runs in a synctest bubble: the time that it takes is 0, and so is its speed.
func testUploadLines(t *testing.T, c *console, output *bytes.Buffer, path string) (lines []string) {
	synctest.Test(t, func(t *testing.T) {
		output.Reset()
		uploadFile(c, path)

		lines = strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
	})

	return lines
}

// testUploadLine returns the line of an upload of a file of the size that has ended: the time and the speed are those of a synctest bubble.
func testUploadLine(size, name string) string {
	return fmt.Sprintf("upload    100%%  ####################  %-18s  %10s%22s  %s", size+" in 0.0s", "0 B/s", "", name)
}

// testUploadHint is the line that the first upload of a console prints at its end.
const testUploadHint = "          The command download takes the URI on any peer. A search finds the file by its name in 1 to 10 minutes."

// testUploadURI returns the URI that is a line of the output.
func testUploadURI(t *testing.T, line string) (uri *core.URI) {
	text, found := strings.CutPrefix(line, "          ")
	if !found {
		t.Fatalf("the line is no further line of an upload: %q", line)
	}

	uri, err := core.ParseURI(text)
	if err != nil {
		t.Fatalf("the URI %q of the line is not valid: %v", text, err)
	}

	return uri
}

// TestUploadPath tests the path of the argument of the command upload: one pair of double quotes around it is taken off, the text between them stays as it was entered.
func TestUploadPath(t *testing.T) {
	tests := []struct {
		argument, path string
	}{
		{`C:\My Files\Report 2026.pdf`, `C:\My Files\Report 2026.pdf`},
		{`"C:\My Files\Report 2026.pdf"`, `C:\My Files\Report 2026.pdf`},
		{`"/home/user/a file"`, `/home/user/a file`},
		{`" a file "`, ` a file `},
		{`""a file""`, `"a file"`},
		{`"a file`, `"a file`},
		{`a file"`, `a file"`},
		{`a "file" b`, `a "file" b`},
		{`""`, ``},
		{`"`, `"`},
		{``, ``},
	}

	for _, test := range tests {
		if path := uploadPath(test.argument); path != test.path {
			t.Errorf("argument %q: path %q, expected %q", test.argument, path, test.path)
		}
	}
}

// TestUploadFile tests the upload of a file: the warehouse stores a copy, the blockchain has the file record with the hash, the size, File Type and File Format and the tags Name and Date created,
// and the URI that is printed names the file record. A file that the blockchain has a file record of under the same name is not added again; the same file under another name and another file under the same name are.
func TestUploadFile(t *testing.T) {
	backend := testUploadBackend(t)
	publicKey, _, _ := backend.UserBlockchain.Header()

	data := testRandom(t, 300000)
	hash := core.Data2Hash(data)
	modified := time.Date(2021, 3, 4, 5, 6, 7, 0, time.UTC)
	path := testUploadSource(t, "Report 2026.TXT", data, modified)

	var output bytes.Buffer
	c := newConsole(backend, &output, consoleStyle{})

	lines := testUploadLines(t, c, &output, path)
	if len(lines) != 5 {
		t.Fatalf("output of the upload: %q", lines)
	}

	uri := testUploadURI(t, lines[3])

	testLines(t, "upload", lines, []string{
		"upload    Report 2026.TXT, 293 KB",
		"upload    100%  ####################  293 KB in 0.0s" + strings.Repeat(" ", 11) + "0 B/s" + strings.Repeat(" ", 24) + "Report 2026.TXT",
		fmt.Sprintf("          hash %x", hash),
		"          " + uri.String(),
		testUploadHint,
	})
	if !uri.PeerID.Equal(publicKey) || uri.Type != core.URIFileID {
		t.Fatalf("the URI %s does not name a file record of the blockchain %x", uri.String(), publicKey)
	}

	// the file record
	files := testUploadRecords(t, backend)
	if len(files) != 1 {
		t.Fatalf("%d file records in the blockchain, expected 1", len(files))
	}

	file := files[0]
	if file.ID != uri.FileID || file.ID[6]>>4 != 7 {
		t.Errorf("File ID %s of the file record, the URI has %s; expected one UUID of version 7", file.ID.String(), uri.FileID.String())
	}
	if !bytes.Equal(file.Hash, hash) || file.Size != uint64(len(data)) {
		t.Errorf("file record with hash %x and size %d, expected %x and %d", file.Hash, file.Size, hash, len(data))
	}
	if file.Type != core.TypeText || file.Format != core.FormatText {
		t.Errorf("file record with File Type %d and File Format %d, expected %d and %d", file.Type, file.Format, core.TypeText, core.FormatText)
	}
	if len(file.Tags) != 2 || fileName(&file) != "Report 2026.TXT" {
		t.Errorf("file record with %d tags and the name %q", len(file.Tags), fileName(&file))
	}
	if date, err := file.GetTag(blockchain.TagDateCreated).Date(); err != nil || !date.Equal(modified) {
		t.Errorf("tag Date created of the file record: %s, %v; expected %s", date, err, modified)
	}

	// the copy in the warehouse, and the file at the path
	var stored bytes.Buffer
	if status, _, err := backend.UserWarehouse.ReadFile(hash, 0, 0, &stored); status != warehouse.StatusOK || !bytes.Equal(stored.Bytes(), data) {
		t.Errorf("reading the file from the warehouse: status %d, %v, %d bytes", status, err, stored.Len())
	}
	if source, err := os.ReadFile(path); err != nil || !bytes.Equal(source, data) {
		t.Errorf("the file at the path after the upload: %d bytes, %v", len(source), err)
	}
	if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(modified) {
		t.Errorf("the file at the path after the upload was modified: %v", err)
	}

	// The same file under the same name is not added again, from the same path and from another one, with the name in another case and another time of modification.
	for _, again := range []string{path, testUploadSource(t, "report 2026.txt", data, modified.Add(time.Hour))} {
		name := filepath.Base(again)

		testLines(t, "upload of the same file under the name "+name, testUploadLines(t, c, &output, again), []string{
			"upload    " + name + ", 293 KB",
			"upload    the blockchain has a file record of the file under this name, none is added.  " + name,
			"          " + uri.String(),
		})
		if files = testUploadRecords(t, backend); len(files) != 1 || files[0].ID != uri.FileID {
			t.Fatalf("%d file records after the upload of the same file under the name %q, expected the one that was added", len(files), name)
		}
	}

	// The same file under another name, and another file under the same name, are added. A name that differs in more than the case is another name.
	tests := []struct {
		name string
		data []byte
	}{
		{"Report 2027.TXT", data},
		{"Report 2026.TXT", testRandom(t, 1000)},
		{"Straße.txt", data},
		{"Strasse.txt", data},
	}

	for n, test := range tests {
		lines = testUploadLines(t, c, &output, testUploadSource(t, test.name, test.data, modified))
		if len(lines) != 4 || lines[1] != testUploadLine(textSize(uint64(len(test.data))), test.name) {
			t.Fatalf("output of the upload of %q: %q", test.name, lines)
		}

		added := testUploadURI(t, lines[3])

		if files = testUploadRecords(t, backend); len(files) != 2+n {
			t.Fatalf("%d file records after the upload of %q, expected %d", len(files), test.name, 2+n)
		} else if file = files[1+n]; file.ID != added.FileID || !bytes.Equal(file.Hash, core.Data2Hash(test.data)) || fileName(&file) != test.name {
			t.Fatalf("file record of the upload of %q: File ID %s, hash %x, name %q; the URI has the File ID %s", test.name, file.ID.String(), file.Hash, fileName(&file), added.FileID.String())
		}
	}
}

// TestUploadFileType tests the File Type and File Format of the file record of an upload: they are the ones of the extension of the name, and the ones of the start of the file if the name has none.
// A file without data is published like any other, with the size 0.
func TestUploadFileType(t *testing.T) {
	backend := testUploadBackend(t)

	typeVideo, formatVideo := webapi.FileTranslateExtension("mp4")
	if typeVideo == core.TypeBinary || formatVideo == core.FormatBinary {
		t.Fatalf("File Type %d and File Format %d of the extension mp4", typeVideo, formatVideo)
	}

	tests := []struct {
		name                 string
		data                 []byte
		fileType, fileFormat uint16
	}{
		{"Movie.MP4", testRandom(t, 5000), typeVideo, formatVideo},
		{"document", append([]byte("%PDF-1.7\n"), testRandom(t, 5000)...), core.TypeDocument, core.FormatPDF},
		{"random.unknown", testRandom(t, 5000), core.TypeBinary, core.FormatBinary},
		{"empty.txt", nil, core.TypeText, core.FormatText},
		{"notes", []byte("a short text\n"), core.TypeText, core.FormatText},
		{"empty", nil, core.TypeText, core.FormatText},
	}

	for n, test := range tests {
		var output bytes.Buffer
		uploadFile(newConsole(backend, &output, consoleStyle{}), testUploadSource(t, test.name, test.data, time.Now()))

		files := testUploadRecords(t, backend)
		if len(files) != n+1 {
			t.Fatalf("%d file records after the upload of %q, expected %d. Output: %q", len(files), test.name, n+1, output.String())
		}

		file := files[n]
		if uint16(file.Type) != test.fileType || file.Format != test.fileFormat || file.Size != uint64(len(test.data)) || !bytes.Equal(file.Hash, core.Data2Hash(test.data)) {
			t.Errorf("file record of %q: File Type %d, File Format %d, size %d, hash %x; expected %d, %d, %d", test.name, file.Type, file.Format, file.Size, file.Hash, test.fileType, test.fileFormat, len(test.data))
		}
		if !testUploadStored(backend, file.Hash) {
			t.Errorf("the warehouse does not store the file %q", test.name)
		}
	}
}

// TestUploadFileError tests the upload of a path that names no file: the message is printed, and no file record is added.
func TestUploadFileError(t *testing.T) {
	backend := testUploadBackend(t)
	folder := t.TempDir()
	missing := filepath.Join(folder, "missing.txt")

	var output bytes.Buffer
	c := newConsole(backend, &output, consoleStyle{})

	if lines := testUploadLines(t, c, &output, missing); len(lines) != 1 || !strings.HasPrefix(lines[0], "upload    open "+missing+": ") {
		t.Errorf("output of the upload of a path without a file: %q", lines)
	}

	testLines(t, "upload of a folder", testUploadLines(t, c, &output, folder), []string{"upload    the path names a folder.  " + folder})

	if files := testUploadRecords(t, backend); len(files) != 0 {
		t.Errorf("%d file records in the blockchain, expected none", len(files))
	}

	// a backend without a warehouse
	path := testUploadSource(t, "file.txt", testRandom(t, 100), time.Now())
	testLines(t, "upload without a warehouse", testUploadLines(t, newConsole(&core.Backend{UserBlockchain: backend.UserBlockchain}, &output, consoleStyle{}), &output, path), []string{"upload    no warehouse.  " + path})
	if files := testUploadRecords(t, backend); len(files) != 0 {
		t.Errorf("%d file records in the blockchain after the upload without a warehouse, expected none", len(files))
	}

	// a warehouse that does not store the file: its temporary folder is gone
	if err := os.RemoveAll(backend.UserWarehouse.Temp); err != nil {
		t.Fatal(err)
	}

	if lines := testUploadLines(t, c, &output, path); len(lines) != 2 || lines[0] != "upload    file.txt, 100 B" || !strings.HasPrefix(lines[1], fmt.Sprintf("upload    error storing the file in the warehouse: warehouse status %d: ", warehouse.StatusErrorCreateTempFile)) || !strings.HasSuffix(lines[1], ".  file.txt") {
		t.Errorf("output of the upload to a warehouse that does not store the file: %q", lines)
	}
	if files := testUploadRecords(t, backend); len(files) != 0 {
		t.Errorf("%d file records in the blockchain after the upload of a file that was not stored, expected none", len(files))
	}
}

// testReaderParts returns the data in parts of a size, each after a delay. If fail is set, it is returned in place of the end of the data.
type testReaderParts struct {
	data  []byte
	size  int
	delay time.Duration
	fail  error
}

func (reader *testReaderParts) Read(data []byte) (n int, err error) {
	if len(reader.data) == 0 && reader.fail != nil {
		return 0, reader.fail
	} else if len(reader.data) == 0 {
		return 0, io.EOF
	}

	time.Sleep(reader.delay)

	n = copy(data, reader.data[:min(reader.size, len(reader.data))])
	reader.data = reader.data[n:]

	return n, nil
}

// TestUploadStore tests the storing of the data of an upload in the warehouse, and the lines of progress while it is read: at every tenth of the size the part that was read, and the speed since the line before.
// The time is the one of a synctest bubble: the parts are read after 2.3, 4.6, 6.9 and 9.2 seconds, and the progress is checked every second.
func TestUploadStore(t *testing.T) {
	wh := testWarehouse(t)
	data := testRandom(t, 100000)

	synctest.Test(t, func(t *testing.T) {
		var output bytes.Buffer

		hash, stored, err := uploadStore(newConsole(nil, &output, consoleStyle{}), wh, &testReaderParts{data: data, size: 25000, delay: 2300 * time.Millisecond}, uint64(len(data)), "file.bin")
		if err != nil {
			t.Fatalf("storing the data: %v", err)
		}
		if !bytes.Equal(hash, core.Data2Hash(data)) || stored != uint64(len(data)) {
			t.Errorf("hash %x and %d bytes stored, expected %x and %d", hash, stored, core.Data2Hash(data), len(data))
		}

		expected := "upload     25%  #####---------------  24 KB of 98 KB" + strings.Repeat(" ", 8) + "8.1 KB/s" + strings.Repeat(" ", 24) + "file.bin\n" +
			"upload     50%  ##########----------  49 KB of 98 KB" + strings.Repeat(" ", 9) + "12 KB/s" + strings.Repeat(" ", 24) + "file.bin\n" +
			"upload     75%  ###############-----  73 KB of 98 KB" + strings.Repeat(" ", 9) + "12 KB/s" + strings.Repeat(" ", 24) + "file.bin\n"
		if output.String() != expected {
			t.Errorf("lines of progress: %q, expected %q", output.String(), expected)
		}
	})

	var written bytes.Buffer
	if status, _, err := wh.ReadFile(core.Data2Hash(data), 0, 0, &written); status != warehouse.StatusOK || !bytes.Equal(written.Bytes(), data) {
		t.Errorf("reading the file from the warehouse: status %d, %v, %d bytes", status, err, written.Len())
	}

	// The count of bytes stored is the count that was read, whatever size was known before.
	if _, stored, err := uploadStore(newConsole(nil, io.Discard, consoleStyle{}), wh, bytes.NewReader(data[:1000]), 5, "short.bin"); err != nil || stored != 1000 {
		t.Errorf("storing 1000 bytes of data with a known size of 5: %d bytes stored, %v", stored, err)
	}
}

// TestUploadStoreError tests the storing of data that is not read to its end: the error is returned with the status of the warehouse, and the warehouse stores nothing of the data.
func TestUploadStoreError(t *testing.T) {
	wh := testWarehouse(t)
	data := testRandom(t, 50000)
	fail := errors.New("the data ends here")

	var output bytes.Buffer

	hash, stored, err := uploadStore(newConsole(nil, &output, consoleStyle{}), wh, &testReaderParts{data: data, size: 25000, fail: fail}, 100000, "file.bin")
	if err == nil || hash != nil || stored != 0 {
		t.Fatalf("storing data that is not read to its end: hash %x, %d bytes stored, %v", hash, stored, err)
	}
	if text := err.Error(); text != fmt.Sprintf("warehouse status %d: the data ends here", warehouse.StatusErrorWriteTempFile) {
		t.Errorf("error of the storing: %q", text)
	}

	if _, _, status, _ := wh.FileExists(core.Data2Hash(data)); status != warehouse.StatusFileNotFound {
		t.Errorf("the warehouse stores the data that was read: status %d", status)
	}
	if names := testFolderFiles(t, wh.Temp); len(names) != 0 {
		t.Errorf("files in the temporary folder of the warehouse: %q", names)
	}
}

// testUploadCreate stores random data as a file in the warehouse and returns a file record of it with the name.
func testUploadCreate(t *testing.T, backend *core.Backend, name string) (record blockchain.BlockRecordFile) {
	data := testRandom(t, 2000)

	hash, status, err := backend.UserWarehouse.CreateFile(bytes.NewReader(data))
	if status != warehouse.StatusOK {
		t.Fatalf("creating the file in the warehouse: status %d, %v", status, err)
	}

	return blockchain.BlockRecordFile{Hash: hash, Size: uint64(len(data)), Tags: []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagName, name)}}
}

// TestUploadRecord tests the adding of the file record of an upload: it is added with a File ID, and a file record of the same file under the same name is returned in its place, whatever folder it has.
// A file record of the file without a name is not one under the same name.
func TestUploadRecord(t *testing.T) {
	backend := testUploadBackend(t)
	record := testUploadCreate(t, backend, "file.txt")

	if _, _, status := backend.UserBlockchain.AddFiles([]blockchain.BlockRecordFile{{Hash: record.Hash, Size: record.Size}}); status != blockchain.StatusOK {
		t.Fatalf("adding a file record without a name: status %d", status)
	}

	file, exists, err := uploadRecord(backend, record)
	if err != nil || exists {
		t.Fatalf("adding the file record: exists %t, %v", exists, err)
	}
	if files := testUploadRecords(t, backend); len(files) != 2 || files[1].ID != file.ID || file.ID[6]>>4 != 7 || !bytes.Equal(file.Hash, record.Hash) {
		t.Fatalf("%d file records, File ID %s returned", len(files), file.ID.String())
	}

	again, exists, err := uploadRecord(backend, record)
	if err != nil || !exists || again.ID != file.ID {
		t.Fatalf("adding the file record again: exists %t, %v, File ID %s, expected %s", exists, err, again.ID.String(), file.ID.String())
	}

	// A file record of the file in a folder, added by another client of the blockchain: the first file record of the name is returned.
	other := testUploadCreate(t, backend, "Other.txt")
	inFolder := []blockchain.BlockRecordFile{other, other}
	inFolder[0].Tags = []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagFolder, "documents"), blockchain.TagFromText(blockchain.TagName, "another name")}
	inFolder[1].Tags = []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagFolder, "documents"), blockchain.TagFromText(blockchain.TagName, "other.TXT")}

	if _, _, status := backend.UserBlockchain.AddFiles(inFolder); status != blockchain.StatusOK {
		t.Fatalf("adding file records: status %d", status)
	}

	found, exists, err := uploadRecord(backend, other)
	if err != nil || !exists || found.ID != inFolder[1].ID {
		t.Fatalf("adding the file record of a file that has one in a folder: exists %t, %v, File ID %s, expected %s", exists, err, found.ID.String(), inFolder[1].ID.String())
	}
	if files := testUploadRecords(t, backend); len(files) != 4 {
		t.Fatalf("%d file records, expected 4", len(files))
	}
}

// TestUploadRecordFailed tests the file record of an upload that is not added: the file is deleted from the warehouse again, unless a file record names it.
func TestUploadRecordFailed(t *testing.T) {
	backend := testUploadBackend(t)

	// A file that the warehouse does not store gets no file record.
	missing := blockchain.BlockRecordFile{Hash: core.Data2Hash(testRandom(t, 2000)), Size: 2000, Tags: []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagName, "missing.txt")}}

	if _, exists, err := uploadRecord(backend, missing); err == nil || exists || err.Error() != "the warehouse does not store the file" {
		t.Fatalf("adding the file record of a file that the warehouse does not store: exists %t, %v", exists, err)
	}

	// The blockchain refuses a file record with a tag that occurs twice.
	invalid := testUploadCreate(t, backend, "invalid.txt")
	invalid.Tags = append(invalid.Tags, blockchain.TagFromText(blockchain.TagName, "second name"))

	_, exists, err := uploadRecord(backend, invalid)
	if err == nil || exists || err.Error() != fmt.Sprintf("error adding the file record to the blockchain: status %d", blockchain.StatusCorruptBlockRecord) {
		t.Fatalf("adding a file record that the blockchain refuses: exists %t, %v", exists, err)
	}
	if testUploadStored(backend, invalid.Hash) {
		t.Fatal("the file of the file record that was not added is stored in the warehouse")
	}
	if files := testUploadRecords(t, backend); len(files) != 0 {
		t.Fatalf("%d file records, expected none", len(files))
	}

	// The file stays if a file record names it.
	named := testUploadCreate(t, backend, "named.txt")
	if _, exists, err = uploadRecord(backend, named); err != nil || exists {
		t.Fatalf("adding the file record: exists %t, %v", exists, err)
	}

	invalid = named
	invalid.Tags = []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagName, "other name"), blockchain.TagFromText(blockchain.TagName, "second name")}

	if _, exists, err = uploadRecord(backend, invalid); err == nil || exists {
		t.Fatalf("adding a file record that the blockchain refuses: exists %t, %v", exists, err)
	}
	if !testUploadStored(backend, named.Hash) {
		t.Fatal("the file that a file record names was deleted from the warehouse")
	}
	if files := testUploadRecords(t, backend); len(files) != 1 {
		t.Fatalf("%d file records, expected 1", len(files))
	}

	// A file that is not deleted is reported. Windows does not delete a file that is open.
	if runtime.GOOS == "windows" {
		invalid = testUploadCreate(t, backend, "open.txt")
		invalid.Tags = append(invalid.Tags, blockchain.TagFromText(blockchain.TagName, "second name"))

		path, _, _, _ := backend.UserWarehouse.FileExists(invalid.Hash)
		open, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}

		_, exists, err = uploadRecord(backend, invalid)
		open.Close()

		if err == nil || exists || !strings.HasPrefix(err.Error(), fmt.Sprintf("error adding the file record to the blockchain: status %d. Error deleting the file from the warehouse: ", blockchain.StatusCorruptBlockRecord)) {
			t.Fatalf("adding a file record that the blockchain refuses, of a file that is not deleted: exists %t, %v", exists, err)
		}
	}
}

// TestUploadRecordBlockchain tests the file record of an upload to a blockchain that is not read: none is added, and the file stays in the warehouse.
func TestUploadRecordBlockchain(t *testing.T) {
	backend := testUploadBackend(t)

	// a block with a file record that is not decoded
	if _, _, status := backend.UserBlockchain.Append([]blockchain.BlockRecordRaw{{Type: blockchain.RecordTypeFile, Date: time.Now(), Data: []byte{1, 2, 3}}}); status != blockchain.StatusOK {
		t.Fatalf("appending the block: status %d", status)
	}

	record := testUploadCreate(t, backend, "file.txt")

	_, exists, err := uploadRecord(backend, record)
	if err == nil || exists || err.Error() != fmt.Sprintf("error reading the blockchain: status %d. The file stays in the warehouse.", blockchain.StatusCorruptBlockRecord) {
		t.Fatalf("adding a file record to a blockchain that is not read: exists %t, %v", exists, err)
	}
	if !testUploadStored(backend, record.Hash) {
		t.Fatal("the file was deleted from the warehouse")
	}
	if _, height, _ := backend.UserBlockchain.Header(); height != 1 {
		t.Fatalf("height %d of the blockchain, expected 1", height)
	}

	// The upload of a file prints the error.
	var output bytes.Buffer

	expected := []string{"upload    other.txt, 100 B", fmt.Sprintf("upload    error reading the blockchain: status %d. The file stays in the warehouse.  other.txt", blockchain.StatusCorruptBlockRecord)}
	if lines := testUploadLines(t, newConsole(backend, &output, consoleStyle{}), &output, testUploadSource(t, "other.txt", testRandom(t, 100), time.Now())); !slices.Equal(lines, expected) {
		t.Fatalf("output of the upload to a blockchain that is not read: %q", lines)
	}
	if _, height, _ := backend.UserBlockchain.Header(); height != 1 {
		t.Fatalf("height %d of the blockchain after the upload, expected 1", height)
	}
}

// TestUploadRecordStep tests that the check for a file record of the file and the step that adds one are one step: an upload that waits while another one adds the file record of the same file under the same name adds none.
func TestUploadRecordStep(t *testing.T) {
	backend := testUploadBackend(t)
	record := testUploadCreate(t, backend, "file.txt")

	type result struct {
		file   blockchain.BlockRecordFile
		exists bool
		err    error
	}
	ended := make(chan result, 1)

	uploadAdd.Lock()

	go func() {
		file, exists, err := uploadRecord(backend, record)
		ended <- result{file, exists, err}
	}()

	time.Sleep(300 * time.Millisecond)

	if files, status := backend.UserBlockchain.ListFiles(); status != blockchain.StatusOK || len(files) != 0 {
		uploadAdd.Unlock()
		t.Fatalf("%d file records were added while the step was held, status %d", len(files), status)
	}

	// Another upload adds the file record.
	added := []blockchain.BlockRecordFile{record}
	if _, _, status := backend.UserBlockchain.AddFiles(added); status != blockchain.StatusOK {
		uploadAdd.Unlock()
		t.Fatalf("adding the file record: status %d", status)
	}

	uploadAdd.Unlock()

	select {
	case result := <-ended:
		if result.err != nil || !result.exists || result.file.ID != added[0].ID {
			t.Fatalf("adding the file record where one exists by now: exists %t, %v, File ID %s, expected %s", result.exists, result.err, result.file.ID.String(), added[0].ID.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the file record was not added in time")
	}

	if files := testUploadRecords(t, backend); len(files) != 1 {
		t.Fatalf("%d file records, expected 1", len(files))
	}
}
