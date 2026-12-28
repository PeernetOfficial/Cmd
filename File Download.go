/*
File Name:  File Download.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The command download: it downloads the file that a peer:// URI names (whitepaper § File Discovery, URI) and writes it to the download folder.
*/

package main

import (
	"bytes"
	"errors"
	"fmt"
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

// downloadRename synchronizes the step that gives a file in the download folder its name, see fileWrite.
var downloadRename sync.Mutex

// downloadFile downloads the file that the URI names: it finds the file record, see core.FindFile, and downloads the file of it, see downloadRecord.
func downloadFile(c *console, uri *core.URI, folder string) {
	fmt.Fprintf(c.output, "%s  finding the file record of the URI.\n", c.textCommand("download"))

	file, version, blockNumber, isFolder, err := c.backend.FindFile(uri, nil)
	if err != nil {
		fmt.Fprintf(c.output, "%s  %s  %s\n", c.textCommand("download"), c.colour(colourRed, strings.TrimPrefix(err.Error(), "find file: ")+"."), uri.String())
		return
	} else if isFolder {
		fmt.Fprintf(c.output, "%s  %s  %s\n", c.textCommand("download"), c.colour(colourRed, "the URI names a folder."), uri.String())
		return
	}

	downloadRecord(c, file, version, blockNumber, folder)
}

// downloadRecord downloads the file of a file record into the warehouse, see core.FileDownload, and writes it to the download folder under the name of the file record.
// version and blockNumber name the version of the blockchain and the block that hold the file record.
// The progress is printed while the download runs, see progressLines. The fragments that the warehouse stores of the file are kept: a download that ended before the file was whole is continued by a further call.
// A file that exists in the download folder under the name is kept: the download ends with that message before it requests the file.
func downloadRecord(c *console, file blockchain.BlockRecordFile, version, blockNumber uint64, folder string) {
	backend, command := c.backend, c.textCommand("download")

	name := fileNameLocal(&file)
	target := filepath.Join(downloadFolderPath(folder), name)

	if _, err := os.Stat(target); err == nil {
		fmt.Fprintf(c.output, "%s  %s  %s\n", command, c.colour(colourRed, "the file exists and is kept."), target)
		return
	}

	defer downloadAdd(file.Hash, name, file.Size)()

	timeStart := time.Now()
	storedStart := fileStored(backend.UserWarehouse, file.Hash)

	fmt.Fprint(c.output, textDownloadStart(c, name, &file, storedStart))

	ended := make(chan error, 1)
	go func() {
		ended <- backend.FileDownload(file, version, blockNumber, nil, downloadTransfers, nil)
	}()

	err := progressLines(c, "download", name, file.Size, func() (done uint64, peers int) {
		return fileStored(backend.UserWarehouse, file.Hash), downloadPeers(backend, file.Hash)
	}, ended)

	stored := fileStored(backend.UserWarehouse, file.Hash)

	if err != nil {
		fmt.Fprint(c.output, textDownloadStopped(c, name, file.Size, stored, err))
		return
	}

	elapsed := time.Since(timeStart)

	if exists, err := fileWrite(backend.UserWarehouse, file.Hash, file.Size, target); err != nil {
		fmt.Fprintf(c.output, "%s  %s  %s\n", command, c.colour(colourRed, "error writing the file: "+err.Error()+"."), target)
	} else if exists {
		fmt.Fprintf(c.output, "%s  %s  %s\n", command, c.colour(colourRed, "the file exists and is kept."), target)
	} else {
		fmt.Fprint(c.output, c.textProgress("download", 100, textSize(file.Size)+" in "+textDuration(elapsed), textRate(stored-min(stored, storedStart), elapsed), "", "", name)+progressIndent+target+"\n")
	}
}

// downloadRunning is a file that the command download downloads.
type downloadRunning struct {
	name  string // Name under which the file is written to the download folder.
	size  uint64 // Size of the file.
	count int    // Count of the downloads of the file that run. A second one of a file ends at once, see core.ErrFileDownloadRunning.
}

// downloadsRunning are the files that the command download downloads, by their hash. The command transfers lists them.
var (
	downloadsRunning = make(map[string]*downloadRunning)
	downloadsMutex   sync.Mutex
)

// downloadAdd adds a download of the file to downloadsRunning. The function that it returns removes the download.
func downloadAdd(hash []byte, name string, size uint64) (remove func()) {
	downloadsMutex.Lock()
	defer downloadsMutex.Unlock()

	running := downloadsRunning[string(hash)]
	if running == nil {
		running = &downloadRunning{name: name, size: size}
		downloadsRunning[string(hash)] = running
	}
	running.count++

	return func() {
		downloadsMutex.Lock()
		defer downloadsMutex.Unlock()

		if running.count--; running.count == 0 {
			delete(downloadsRunning, string(hash))
		}
	}
}

// downloadsList returns the files that the command download downloads, by their hash.
func downloadsList() (files map[string]downloadRunning) {
	downloadsMutex.Lock()
	defer downloadsMutex.Unlock()

	files = make(map[string]downloadRunning)
	for hash, running := range downloadsRunning {
		files[hash] = *running
	}

	return files
}

// textDownloadStart returns the lines at the start of a download: the name and the size of the file, what the warehouse stores of it if a download before stored a part, and its hash.
func textDownloadStart(c *console, name string, file *blockchain.BlockRecordFile, stored uint64) (text string) {
	text = fmt.Sprintf("%s  %s, %s", c.textCommand("download"), name, textSize(file.Size))
	if stored > 0 {
		text += fmt.Sprintf(", %s stored", textSize(stored))
	}

	return text + "\n" + progressIndent + fmt.Sprintf("hash %x\n", file.Hash)
}

// textDownloadStopped returns the lines of a download that ended with an error before the file was whole: the percent that is stored and the error, and what is kept.
// The download of a file that another download of it found running has stopped nothing: its line is the error.
func textDownloadStopped(c *console, name string, size, stored uint64, err error) (text string) {
	reason := strings.TrimPrefix(err.Error(), "file download: ")

	if errors.Is(err, core.ErrFileDownloadRunning) {
		return fmt.Sprintf("%s  %s  %s\n", c.textCommand("download"), c.colour(colourRed, reason+"."), name)
	}

	text = fmt.Sprintf("%s  %s  %s\n", c.textCommand("download"), c.colour(colourRed, fmt.Sprintf("stopped at %d%%: %s.", int(percentOf(stored, size)), reason)), name)

	return text + progressIndent + fmt.Sprintf("%s of %s are stored. The download continues from there when the command is entered again.\n", textSize(stored), textSize(size))
}

// downloadPeers returns the count of peers that send data of the file: the peers of the transfers of the file to this peer that run.
func downloadPeers(backend *core.Backend, hash []byte) int {
	peers := make(map[string]struct{})

	for _, session := range backend.LiteSessions() {
		if virtualConn, ok := session.Data.(*core.VirtualPacketConn); ok && virtualConn.GetTerminateReason() == 0 {
			if stats, ok := virtualConn.Stats.(*core.FileTransferStats); ok && stats.Direction == core.DirectionIn && bytes.Equal(stats.Hash, hash) {
				peers[string(virtualConn.Peer.PublicKey)] = struct{}{}
			}
		}
	}

	return len(peers)
}

// fileStored returns the count of bytes that the warehouse stores of the file.
func fileStored(wh *warehouse.Warehouse, hash []byte) (stored uint64) {
	_, ranges, _ := wh.StoredRanges(hash)
	for _, part := range ranges {
		stored += part.Size
	}

	return stored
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
