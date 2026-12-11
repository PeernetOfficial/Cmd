/*
File Name:  File Upload.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The command upload: it publishes a file on the blockchain of the user (whitepaper § Blockchain). The file is stored in the warehouse and its file record is added to the blockchain.
*/

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
	"github.com/PeernetOfficial/core/warehouse"
	"github.com/PeernetOfficial/core/webapi"
)

// uploadProgress is the time between two lines of progress of an upload.
const uploadProgress = 5 * time.Second

// uploadAdd synchronizes the step that adds the file record of an upload to the blockchain, see uploadRecord.
var uploadAdd sync.Mutex

// uploadPath returns the path of the argument of the command upload: a path that is entered in double quotes is the text between them.
func uploadPath(argument string) (path string) {
	if len(argument) >= 2 && strings.HasPrefix(argument, `"`) && strings.HasSuffix(argument, `"`) {
		return argument[1 : len(argument)-1]
	}

	return argument
}

// uploadFile publishes the file at the path on the blockchain of the user: it stores a copy of the file in the warehouse and adds a file record of it to the blockchain.
// The file record gets the tags Name and Date created: the name of the file at the path, and the time the file was last modified. The file at the path stays as it is.
// The progress is printed while the file is stored. At the end the peer:// URI with the File ID of the file record is printed, which the command download takes.
// If the blockchain has a file record of the file under the same name, none is added: the URI of that file record is printed.
func uploadFile(backend *core.Backend, path string, output io.Writer) {
	if backend.UserWarehouse == nil {
		fmt.Fprintf(output, "Upload %s: no warehouse.\n", path)
		return
	}

	file, err := os.Open(path)
	if err != nil {
		fmt.Fprintf(output, "Upload: %s\n", err.Error())
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		fmt.Fprintf(output, "Upload: %s\n", err.Error())
		return
	} else if info.IsDir() {
		fmt.Fprintf(output, "Upload %s: the path names a folder.\n", path)
		return
	}

	name := info.Name()

	fmt.Fprintf(output, "Upload '%s': size %d bytes.\n", name, info.Size())

	timeStart := time.Now()

	hash, stored, err := uploadStore(backend.UserWarehouse, file, uint64(info.Size()), name, output)
	if err != nil {
		fmt.Fprintf(output, "Upload '%s': error storing the file in the warehouse: %s\n", name, err.Error())
		return
	}

	elapsed := time.Since(timeStart)

	// File Type and File Format are detected from the extension of the name, and from the start of the file if the name has none. A file that is not detected is binary.
	fileType, fileFormat, _ := webapi.FileDetectType(path)

	record := blockchain.BlockRecordFile{Hash: hash, Type: uint8(fileType), Format: fileFormat, Size: stored}
	record.Tags = []blockchain.BlockRecordFileTag{blockchain.TagFromText(blockchain.TagName, name), blockchain.TagFromDate(blockchain.TagDateCreated, info.ModTime())}

	record, exists, err := uploadRecord(backend, record)
	if err != nil {
		fmt.Fprintf(output, "Upload '%s': %s\n", name, err.Error())
		return
	}

	// The Peer ID of the URI is the one of the blockchain that holds the file record.
	publicKey, _, _ := backend.UserBlockchain.Header()
	uri := &core.URI{PeerID: publicKey, Type: core.URIFileID, FileID: record.ID}

	if exists {
		fmt.Fprintf(output, "Upload '%s': the blockchain has a file record of the file under this name, none is added. URI: %s\n", name, uri.String())
	} else {
		fmt.Fprintf(output, "Upload '%s': finished in %s, %s, hash %x. URI: %s\n", name, elapsed.Round(time.Millisecond).String(), textSpeed(stored, elapsed), hash, uri.String())
	}
}

// readCounter counts the bytes that are read from the reader.
type readCounter struct {
	reader io.Reader
	count  atomic.Uint64
}

func (counter *readCounter) Read(data []byte) (n int, err error) {
	n, err = counter.reader.Read(data)
	counter.count.Add(uint64(n))

	return n, err
}

// uploadStore stores the data as a file in the warehouse, see warehouse.CreateFile. It returns the hash of the file and the count of bytes that were stored.
// The progress is printed while the data is read: the part that was read of the size, which is the size of the data as it is known before it is read.
func uploadStore(wh *warehouse.Warehouse, data io.Reader, size uint64, name string, output io.Writer) (hash []byte, stored uint64, err error) {
	reader := &readCounter{reader: data}

	type result struct {
		hash   []byte
		status int
		err    error
	}

	ended := make(chan result, 1)
	go func() {
		hash, status, err := wh.CreateFile(reader)
		ended <- result{hash: hash, status: status, err: err}
	}()

	ticker := time.NewTicker(uploadProgress)
	defer ticker.Stop()

	readLast, timeLast := uint64(0), time.Now()

	for {
		select {
		case created := <-ended:
			if created.status != warehouse.StatusOK {
				return nil, 0, fmt.Errorf("warehouse status %d: %v", created.status, created.err)
			}

			return created.hash, reader.count.Load(), nil

		case now := <-ticker.C:
			read := reader.count.Load()
			fmt.Fprintf(output, "Upload '%s': %s, %s\n", name, textStored(read, size), textSpeed(read-readLast, now.Sub(timeLast)))

			readLast, timeLast = read, now
		}
	}
}

// fileName returns the name of the file of a file record. It is empty for a file record without the tag Name.
func fileName(file *blockchain.BlockRecordFile) string {
	if tag := file.GetTag(blockchain.TagName); tag != nil {
		return tag.Text()
	}

	return ""
}

// uploadRecord adds the file record of a file that the warehouse stores to the blockchain of the user. The file record is returned with its File ID, which AddFiles sets.
// If the blockchain has a file record of the file under the same name, none is added: exists is true, and the first such file record of the blockchain is returned.
// The names are compared without regard to case, as the folder and file name of a URI are.
// If adding the file record fails, the file is deleted from the warehouse again unless a file record names it, see core.DeleteFileUnused.
func uploadRecord(backend *core.Backend, record blockchain.BlockRecordFile) (file blockchain.BlockRecordFile, exists bool, err error) {
	// The check for a file record of the file, the step that adds one and the step that deletes the file are one step for the uploads of this client:
	// of two uploads of the same file under the same name, the first one adds the file record, and a file is deleted only if no upload has added a file record of it.
	uploadAdd.Lock()
	defer uploadAdd.Unlock()

	// If the blockchain is not read, it is not known whether a file record names the file: the file stays in the warehouse.
	files, status := backend.UserBlockchain.FileExists(record.Hash)
	if status != blockchain.StatusOK {
		return record, false, fmt.Errorf("error reading the blockchain: status %d. The file stays in the warehouse.", status)
	}

	for n := range files {
		if strings.EqualFold(fileName(&files[n]), fileName(&record)) {
			return files[n], true, nil
		}
	}

	// A file that another upload deleted in the meantime, after its file record was not added, gets no file record.
	if _, _, status, _ := backend.UserWarehouse.FileExists(record.Hash); status != warehouse.StatusOK {
		return record, false, errors.New("the warehouse does not store the file")
	}

	added := []blockchain.BlockRecordFile{record}

	if _, _, status = backend.UserBlockchain.AddFiles(added); status != blockchain.StatusOK {
		err = fmt.Errorf("error adding the file record to the blockchain: status %d", status)

		if _, _, errDelete := backend.DeleteFileUnused(record.Hash); errDelete != nil {
			err = fmt.Errorf("%w. Error deleting the file from the warehouse: %s", err, errDelete.Error())
		}

		return record, false, err
	}

	return added[0], false, nil
}
