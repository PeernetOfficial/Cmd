/*
File Name:  File Search.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The command search: it finds the files whose names have the keywords of a text (whitepaper § File Discovery) and prints each one with a number, which the commands download and info take.
*/

package main

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
)

// searchFilesMax is the highest count of files that a search prints. The search is stopped when it is reached.
const searchFilesMax = 100

// searchResultsKept is the highest count of search results that a console keeps: the last ones that its searches printed.
const searchResultsKept = 1000

// searchFind is the search of core, see core.FindFiles.
type searchFind func(text string, stop <-chan struct{}, found func(file blockchain.BlockRecordFile, version, blockNumber uint64)) (err error)

// searchResult is a file that a search has printed: its file record, and the version of the blockchain and the block that hold it.
type searchResult struct {
	file        blockchain.BlockRecordFile
	version     uint64
	blockNumber uint64
}

// dateFormatDay is the format of the date in the line of a search result.
const dateFormatDay = "2006-01-02"

// resultAdd keeps a search result and returns its number. The numbers count from 1 through all searches of the console.
// The console keeps the last searchResultsKept results.
func (c *console) resultAdd(result searchResult) (number uint64) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.results = append(c.results, result); len(c.results) > searchResultsKept {
		c.results = c.results[1:]
		c.resultsDropped++
	}

	return c.resultsDropped + uint64(len(c.results))
}

// resultNumber returns the number of a search result that the argument of a command names. It is written in digits, with or without a "#" before them.
func resultNumber(argument string) (number string, valid bool) {
	number = strings.TrimPrefix(argument, "#")

	return number, number != "" && strings.Trim(number, "0123456789") == ""
}

// resultArgument returns the search result that the argument of a command names by its number. A number that names none is answered with a message.
func (c *console) resultArgument(argument string) (result searchResult, valid bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	// An argument that is no number is the number 0, and one above the highest number is that number: both name no result.
	number, _ := strconv.ParseUint(argument, 10, 64)
	first, last := c.resultsDropped+1, c.resultsDropped+uint64(len(c.results))

	switch {
	case last == 0:
		fmt.Fprintf(c.output, "%s No search of this console has printed a file.\n", c.colour(colourRed, "No search result "+argument+"."))

	case number > 0 && number < first:
		fmt.Fprintf(c.output, "%s The console keeps its last %d search results: %d to %d.\n", c.colour(colourRed, "Search result "+argument+" is not kept any more."), searchResultsKept, first, last)

	case number < first || number > last:
		fmt.Fprintf(c.output, "%s The searches of this console printed the results %d to %d.\n", c.colour(colourRed, "No search result "+argument+"."), first, last)

	default:
		return c.results[number-first], true
	}

	return result, false
}

// textSize returns a count of bytes as text in the unit that fits it, with 1024 bytes in a KB: with one decimal below 10 of a unit, and without one from there on.
func textSize(size uint64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}

	units := []string{"KB", "MB", "GB", "TB", "PB", "EB"}
	value, unit := float64(size)/1024, 0

	// A value that is rounded to 1024 is 1.0 of the next unit.
	for value >= 1023.5 && unit < len(units)-1 {
		value, unit = value/1024, unit+1
	}

	if value < 9.95 {
		return fmt.Sprintf("%.1f %s", value, units[unit])
	}

	return fmt.Sprintf("%.0f %s", value, units[unit])
}

// textPrintable returns a text of another peer as the console prints it: each control character, see unicode.IsControl, and each byte that is no valid UTF-8 is replaced by "_".
func textPrintable(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return '_'
		}
		return char
	}, strings.ToValidUTF8(text, "_"))
}

// textFileDate returns the date of the tag Date created of the file record in the format. The date is in UTC. It returns an empty text for a file record without a valid one.
func textFileDate(file *blockchain.BlockRecordFile, format string) string {
	if tag := file.GetTag(blockchain.TagDateCreated); tag != nil {
		if date, err := tag.Date(); err == nil {
			return date.Format(format)
		}
	}

	return ""
}

// textResultLine returns the line of a search result: its number, the size of the file, its date, the publisher in the short form of its Peer ID, and the name.
// The name stands at the end: it has any length. It comes from another peer and is printed as the command download writes it, see fileNameLocal: no control character of it reaches the output.
func (c *console) textResultLine(number uint64, file *blockchain.BlockRecordFile) string {
	date := textFileDate(file, dateFormatDay)
	if date == "" {
		date = c.textNone()
	}

	return fmt.Sprintf("%4d  %8s  %s  %s  %s\n", number, textSize(file.Size), textPad(date, len(dateFormatDay)), c.colour(colourGrey, c.textPeerShort(file.OwnerPublicKey)), fileNameLocal(file))
}

// textResultHead returns the line with the names of the columns of the search results.
func (c *console) textResultHead() string {
	publisher := textPad("Publisher", utf8.RuneCountInString(c.textPeerShort(make([]byte, 32))))

	return c.colour(colourGrey, fmt.Sprintf("%4s  %8s  %s  %s  %s", "#", "Size", textPad("Date", len(dateFormatDay)), publisher, "Name")) + "\n"
}

// resultsHint returns the hint to the commands that take the number of a search result. It is not empty once per console.
func (c *console) resultsHint() string {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.resultsHinted {
		return ""
	}
	c.resultsHinted = true

	return " " + c.colour(colourGrey, "download <number> gets one, info <number> prints its URI.")
}

// searchFiles finds the files whose names have every keyword of the text, see core.FindFiles, and prints each one when it is found, see textResultLine.
// Each file gets a number, see resultAdd, which the commands download and info take.
// The search is stopped once searchFilesMax files are printed. The line at the end states the count of files found and the time that the search took, or the error of the search.
func searchFiles(c *console, find searchFind, text string) {
	started := time.Now()
	stop := make(chan struct{})
	count := 0

	err := find(text, stop, func(file blockchain.BlockRecordFile, version, blockNumber uint64) {
		// The search may hand over further file records after it is stopped.
		if count == searchFilesMax {
			return
		}

		line := c.textResultLine(c.resultAdd(searchResult{file: file, version: version, blockNumber: blockNumber}), &file)
		if count == 0 {
			line = c.textResultHead() + line
		}
		fmt.Fprint(c.output, line)

		if count++; count == searchFilesMax {
			close(stop)
		}
	})

	elapsed := time.Since(started).Round(time.Millisecond).String()
	head := fmt.Sprintf("%s '%s':", c.colour(colourCyan, "search"), text)

	hint := ""
	if count > 0 && (err == nil || count == searchFilesMax) {
		hint = c.resultsHint()
	}

	switch {
	case count == searchFilesMax:
		fmt.Fprintf(c.output, "%s stopped at %d files after %s. A search prints at most %d files.%s\n", head, count, elapsed, searchFilesMax, hint)
	case err != nil:
		fmt.Fprintf(c.output, "%s %s\n", head, c.colour(colourRed, err.Error()))
	case count == 1:
		fmt.Fprintf(c.output, "%s 1 file found in %s.%s\n", head, elapsed, hint)
	default:
		fmt.Fprintf(c.output, "%s %d files found in %s.%s\n", head, count, elapsed, hint)
	}
}

// textResultInfo returns the text of the command info: the file record of a search result with the peer:// URI of it, which the command download takes on any peer.
// The name and the folder come from another peer: no control character of them reaches the output.
func textResultInfo(result *searchResult) (text string) {
	file := &result.file

	text = fmt.Sprintf("Name       %s\n", fileNameLocal(file))

	if tag := file.GetTag(blockchain.TagFolder); tag != nil && tag.Text() != "" {
		text += fmt.Sprintf("Folder     %s\n", textPrintable(tag.Text()))
	}

	if file.Size < 1024 {
		text += fmt.Sprintf("Size       %d bytes\n", file.Size)
	} else {
		text += fmt.Sprintf("Size       %d bytes (%s)\n", file.Size, textSize(file.Size))
	}

	if date := textFileDate(file, dateFormat); date != "" {
		text += fmt.Sprintf("Date       %s UTC\n", date)
	}

	uri := &core.URI{PeerID: file.OwnerPublicKey, Type: core.URIFileID, FileID: file.ID}

	text += fmt.Sprintf("Hash       %s\n", hex.EncodeToString(file.Hash))
	text += fmt.Sprintf("Publisher  %s\n", hex.EncodeToString(file.OwnerPublicKey))
	text += fmt.Sprintf("Block      %d of the blockchain in version %d\n", result.blockNumber, result.version)
	text += fmt.Sprintf("URI        %s\n", uri.String())

	return text
}
