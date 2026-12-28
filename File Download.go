/*
File Name:  File Download.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The command download: it downloads the file that a peer:// URI names (whitepaper § File Discovery, URI) and writes it to the download folder.
*/

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
	"github.com/PeernetOfficial/core/warehouse"
)

// downloadFolderDefault is the download folder of a config file that names none. It is relative to the folder that the client runs in.
const downloadFolderDefault = "Downloads"

// downloadTransfers is the highest count of transfers of a download that run at the same time, each with another peer.
const downloadTransfers = 5

// downloadProgress is the time between two lines of progress of a download.
const downloadProgress = 5 * time.Second

// downloadRename synchronizes the step that gives a file in the download folder its name, see fileWrite.
var downloadRename sync.Mutex

// downloadFile downloads the file that the URI names: it finds the file record, see core.FindFile, and downloads the file of it, see downloadRecord.
func downloadFile(backend *core.Backend, uri *core.URI, folder string, output io.Writer) {
	fmt.Fprintf(output, "Download %s: finding the file record.\n", uri.String())

	file, version, blockNumber, isFolder, err := backend.FindFile(uri, nil)
	if err != nil {
		fmt.Fprintf(output, "Download %s: %s\n", uri.String(), err.Error())
		return
	} else if isFolder {
		fmt.Fprintf(output, "Download %s: the URI names a folder.\n", uri.String())
		return
	}

	downloadRecord(backend, file, version, blockNumber, folder, output)
}

// downloadRecord downloads the file of a file record into the warehouse, see core.FileDownload, and writes it to the download folder under the name of the file record.
// version and blockNumber name the version of the blockchain and the block that hold the file record.
// The progress is printed while the download runs. The fragments that the warehouse stores of the file are kept: a download that ended before the file was whole is continued by a further call.
// A file that exists in the download folder under the name is kept: the download ends with that message before it requests the file.
func downloadRecord(backend *core.Backend, file blockchain.BlockRecordFile, version, blockNumber uint64, folder string, output io.Writer) {
	var err error

	name := fileNameLocal(&file)
	target := filepath.Join(folder, name)

	if _, err := os.Stat(target); err == nil {
		fmt.Fprintf(output, "Download '%s': the file %s exists and is kept.\n", name, target)
		return
	}

	fmt.Fprintf(output, "Download '%s': size %d bytes, hash %x.\n", name, file.Size, file.Hash)

	timeStart := time.Now()
	storedStart := fileStored(backend.UserWarehouse, file.Hash)

	ended := make(chan error, 1)
	go func() {
		ended <- backend.FileDownload(file, version, blockNumber, nil, downloadTransfers, nil)
	}()

	ticker := time.NewTicker(downloadProgress)
	defer ticker.Stop()

	storedLast, timeLast := storedStart, timeStart

	for running := true; running; {
		select {
		case err = <-ended:
			running = false

		case now := <-ticker.C:
			stored := fileStored(backend.UserWarehouse, file.Hash)
			fmt.Fprintf(output, "Download '%s': %s, %s\n", name, textStored(stored, file.Size), textSpeed(stored-min(stored, storedLast), now.Sub(timeLast)))

			storedLast, timeLast = stored, now
		}
	}

	stored := fileStored(backend.UserWarehouse, file.Hash)

	if err != nil {
		fmt.Fprintf(output, "Download '%s': %s. Stored: %s.\n", name, err.Error(), textStored(stored, file.Size))
		return
	}

	elapsed := time.Since(timeStart)

	if exists, err := fileWrite(backend.UserWarehouse, file.Hash, file.Size, target); err != nil {
		fmt.Fprintf(output, "Download '%s': error writing the file %s: %s\n", name, target, err.Error())
	} else if exists {
		fmt.Fprintf(output, "Download '%s': the file %s exists and is kept.\n", name, target)
	} else {
		fmt.Fprintf(output, "Download '%s': finished in %s, %s. File: %s\n", name, elapsed.Round(time.Millisecond).String(), textSpeed(stored-min(stored, storedStart), elapsed), target)
	}
}

// fileStored returns the count of bytes that the warehouse stores of the file.
func fileStored(wh *warehouse.Warehouse, hash []byte) (stored uint64) {
	_, ranges, _ := wh.StoredRanges(hash)
	for _, part := range ranges {
		stored += part.Size
	}

	return stored
}

// textStored returns the part of a file that is stored as text: the percent, and the bytes of the size.
func textStored(stored, size uint64) string {
	percent := float64(100)
	if size > 0 {
		percent = float64(stored) * 100 / float64(size)
	}

	return fmt.Sprintf("%.2f %%, %d of %d bytes", percent, stored, size)
}

// textSpeed returns the speed at which the bytes were stored in the time as text.
func textSpeed(stored uint64, elapsed time.Duration) string {
	if elapsed <= 0 {
		return "0.00 KB/s"
	}

	return fmt.Sprintf("%.2f KB/s", float64(stored)/elapsed.Seconds()/1024)
}

// fileNameLocal returns the name under which the file of a file record is written to the download folder: the name of the file record as the name of a file in the file systems of Windows, Linux and macOS.
// Each of the characters < > : " / \ | ? * and each control character, see unicode.IsControl, is replaced by "_", and the spaces and dots at the end of the name are removed: the name is one element of a path on each of them.
// A name that the operating system reserves, like NUL on Windows, gets "_" in front, see filepath.IsLocal. If no name is left, the file is written under its File ID.
func fileNameLocal(file *blockchain.BlockRecordFile) (name string) {
	if tag := file.GetTag(blockchain.TagName); tag != nil {
		name = tag.Text()
	}

	name = strings.Map(func(char rune) rune {
		if unicode.IsControl(char) || strings.ContainsRune(`<>:"/\|?*`, char) {
			return '_'
		}
		return char
	}, strings.ToValidUTF8(name, "_"))

	if name = strings.TrimRight(name, " ."); name == "" {
		return file.ID.String()
	} else if !filepath.IsLocal(name) {
		return "_" + name
	}

	return name
}

// fileCreateTemp creates the temporary file that a file is written to before it gets the name of the target: a new file in the folder of the target,
// named as the target with a number and ".part" at its end. The number is the first one from 0 on that no file exists with.
func fileCreateTemp(target string) (file *os.File, err error) {
	for number := 0; ; number++ {
		if file, err = os.OpenFile(fmt.Sprintf("%s.%d.part", target, number), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666); !os.IsExist(err) {
			return file, err
		}
	}
}

// fileWrite writes the file, which the warehouse stores whole, to the target path. The folder of the target is created if it does not exist.
// The data is written to a temporary file in that folder, which gets the name of the target once it is complete: a file under that name is whole.
// A file that exists at the target path is kept: exists is true then.
func fileWrite(wh *warehouse.Warehouse, hash []byte, size uint64, target string) (exists bool, err error) {
	if err = os.MkdirAll(filepath.Dir(target), os.ModePerm); err != nil {
		return false, err
	}

	fileTemp, err := fileCreateTemp(target)
	if err != nil {
		return false, err
	}
	pathTemp := fileTemp.Name()

	_, written, err := wh.ReadFile(hash, 0, 0, fileTemp)

	if errClose := fileTemp.Close(); err == nil {
		err = errClose
	}
	if err == nil && uint64(written) != size {
		err = fmt.Errorf("%d of %d bytes were written", written, size)
	}

	if err != nil {
		os.Remove(pathTemp)
		return false, err
	}

	// The check for a file at the target path and the rename are one step for the downloads of this client: of two files of the same name, the first one keeps it.
	downloadRename.Lock()
	defer downloadRename.Unlock()

	if _, err = os.Stat(target); err == nil {
		os.Remove(pathTemp)
		return true, nil
	} else if err = os.Rename(pathTemp, target); err != nil {
		os.Remove(pathTemp)
		return false, err
	}

	return false, nil
}
