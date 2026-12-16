/*
File Name:  File Search.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The command search: it finds the files whose names have the keywords of a text (whitepaper § File Discovery) and prints the name, the size and the peer:// URI of each one.
*/

package main

import (
	"fmt"
	"io"
	"time"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
)

// searchFilesMax is the highest count of files that a search prints. The search is stopped when it is reached.
const searchFilesMax = 100

// searchFind is the search of core, see core.FindFiles.
type searchFind func(text string, stop <-chan struct{}, found func(file blockchain.BlockRecordFile, version, blockNumber uint64)) (err error)

// searchFiles finds the files whose names have every keyword of the text, see core.FindFiles, and prints each one when it is found:
// its name, its size and the peer:// URI with the File ID of its file record, which the command download takes.
// The name comes from another peer. It is printed as the command download writes it, see fileNameLocal: no control character of it reaches the output.
// The search is stopped once searchFilesMax files are printed. The line at the end states the time that the search took and the count of files found, or the error of the search.
func searchFiles(find searchFind, text string, output io.Writer) {
	started := time.Now()
	stop := make(chan struct{})
	count := 0

	err := find(text, stop, func(file blockchain.BlockRecordFile, version, blockNumber uint64) {
		// The search may hand over further file records after it is stopped.
		if count == searchFilesMax {
			return
		}

		uri := &core.URI{PeerID: file.OwnerPublicKey, Type: core.URIFileID, FileID: file.ID}
		fmt.Fprintf(output, "Search '%s': '%s', %d bytes, %s\n", text, fileNameLocal(&file), file.Size, uri.String())

		if count++; count == searchFilesMax {
			close(stop)
		}
	})

	elapsed := time.Since(started).Round(time.Millisecond).String()

	switch {
	case count == searchFilesMax:
		fmt.Fprintf(output, "Search '%s': stopped after %s, %d files found. A search prints at most %d files.\n", text, elapsed, count, searchFilesMax)
	case err != nil:
		fmt.Fprintf(output, "Search '%s': %s\n", text, err.Error())
	case count == 1:
		fmt.Fprintf(output, "Search '%s': ended after %s, 1 file found.\n", text, elapsed)
	default:
		fmt.Fprintf(output, "Search '%s': ended after %s, %d files found.\n", text, elapsed, count)
	}
}
