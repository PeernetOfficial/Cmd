/*
File Name:  Transfers.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The commands transfers and transfers all: the files and blocks that are transferred with other peers now, and each transfer with its packet counters.
*/

package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
	"github.com/PeernetOfficial/core/protocol"
)

// transferRow is a transfer with another peer as the console prints it: one of file data, of the hash tree of a file, or of blocks.
type transferRow struct {
	id          string                // Lite ID of the transfer.
	peer        ed25519.PublicKey     // Peer of the transfer.
	out         bool                  // Whether this peer sends the data.
	blocks      bool                  // Whether blocks are transferred.
	hashTree    bool                  // Whether the hash tree of a file is transferred.
	target      []byte                // Hash of the file, or public key of the blockchain of the blocks.
	offset      uint64                // File: offset of the data in the file.
	limit       uint64                // File: count of bytes of the data.
	blockRanges []protocol.BlockRange // Blocks: the block ranges.
	transferred uint64                // Count of bytes that arrived at the peer that requested the transfer.
	size        uint64                // Size of the data of the transfer. It is valid if sizeKnown is set.
	sizeKnown   bool
	started     time.Duration // Time since the transfer started.
	elapsed     time.Duration // Time from the start of the transfer to its end, or to now while it runs.
	reason      int           // Reason of the end of the transfer, see core.TransferEndComplete. 0 while it runs.
	sender      bool          // Whether this peer sends the data: it has the counters lost, rtt and window then, and acks otherwise.
	packets     uint64        // Count of data packets sent, or received.
	lost        uint64        // Count of data packets declared lost.
	acks        uint64        // Count of acknowledgment packets sent.
	rtt         time.Duration // Smoothed round-trip time. 0 before the first sample.
	window      int           // Congestion window in bytes.
}

// running returns whether the transfer runs.
func (row *transferRow) running() bool {
	return row.reason == 0
}

// fileData returns whether the transfer is one of file data.
func (row *transferRow) fileData() bool {
	return !row.blocks && !row.hashTree
}

// rate returns the speed of the transfer in bytes per second, from its start to its end, or to now while it runs.
func (row *transferRow) rate() float64 {
	if row.elapsed <= 0 {
		return 0
	}

	return float64(row.transferred) / row.elapsed.Seconds()
}

// transferRows returns the transfers with other peers as the console prints them at the time now, the one that started first at the start.
// They are the transfers that run, and those that ended for as long as core lists them.
func transferRows(backend *core.Backend, now time.Time) (rows []transferRow) {
	for _, session := range backend.LiteSessions() {
		virtualConn, ok := session.Data.(*core.VirtualPacketConn)
		if !ok {
			continue
		}

		row := transferRow{id: session.ID.String(), peer: virtualConn.Peer.PublicKey, transferred: virtualConn.BytesTransferred(), reason: virtualConn.GetTerminateReason(), started: now.Sub(virtualConn.Started)}

		switch stats := virtualConn.Stats.(type) {
		case *core.FileTransferStats:
			row.target, row.hashTree, row.out, row.offset, row.limit = stats.Hash, stats.HashTree, stats.Direction == core.DirectionOut, stats.Offset, stats.Limit
		case *core.BlockTransferStats:
			row.target, row.blocks, row.out, row.blockRanges = stats.BlockchainPublicKey, true, stats.Direction == core.DirectionOut, stats.TargetBlocks
		default:
			continue
		}

		row.size, row.sizeKnown = virtualConn.DataSize()

		end := virtualConn.Ended()
		if end.IsZero() {
			end = now
		}
		row.elapsed = end.Sub(virtualConn.Started)

		if stats, ok := virtualConn.SenderStats(); ok {
			row.sender, row.packets, row.lost, row.rtt, row.window = true, stats.PacketsSent, stats.PacketsLost, stats.SmoothedRTT, stats.CongestionWindow
		} else if stats, ok := virtualConn.ReceiverStats(); ok {
			row.packets, row.acks = stats.PacketsReceived, stats.AcksSent
		}

		rows = append(rows, row)
	}

	transferRowsSort(rows)

	return rows
}

// transferRowsSort sorts the transfers: the one that started first is at the start, and those that started at the same time are in the order of their Lite IDs.
func transferRowsSort(rows []transferRow) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].started != rows[j].started {
			return rows[i].started > rows[j].started
		}
		return rows[i].id < rows[j].id
	})
}

// downloadRow is a file that the command download downloads, as the console prints it.
type downloadRow struct {
	name   string  // Name under which the file is written.
	size   uint64  // Size of the file.
	stored uint64  // Count of bytes that the warehouse stores of the file.
	rate   float64 // Speed of the transfers of data of the file that run, in bytes per second.
	peers  int     // Count of peers that send the file.
}

// downloadRows returns the files that the command download downloads, in the order of their names. files are those files by their hash, and rows the transfers.
// stored returns the count of bytes that are stored of the file of a hash.
func downloadRows(files map[string]downloadRunning, rows []transferRow, stored func(hash []byte) uint64) (downloads []downloadRow) {
	for hash, file := range files {
		download := downloadRow{name: file.name, size: file.size, stored: stored([]byte(hash))}
		peers := make(map[string]struct{})

		for n := range rows {
			if row := &rows[n]; row.running() && !row.out && !row.blocks && bytes.Equal(row.target, []byte(hash)) {
				peers[string(row.peer)] = struct{}{}

				if !row.hashTree {
					download.rate += row.rate()
				}
			}
		}

		download.peers = len(peers)
		downloads = append(downloads, download)
	}

	sort.Slice(downloads, func(i, j int) bool { return downloads[i].name < downloads[j].name })

	return downloads
}

// textShort returns the first 8 characters of a text, and what stands for the rest of it if it is longer.
func (c *console) textShort(text string) string {
	if len(text) <= 8 {
		return text
	}

	return text[:8] + c.glyph("…", "..")
}

// textBlockRanges returns block ranges as text: the number of a block, or the numbers of the first and the last block of a range.
func textBlockRanges(ranges []protocol.BlockRange) string {
	var texts []string

	for _, blocks := range ranges {
		switch {
		case blocks.Limit == 0:
			texts = append(texts, fmt.Sprintf("%d (0 blocks)", blocks.Offset))
		case blocks.Limit == 1:
			texts = append(texts, strconv.FormatUint(blocks.Offset, 10))
		case blocks.Offset+blocks.Limit-1 < blocks.Offset:
			texts = append(texts, fmt.Sprintf("%d-%d", blocks.Offset, uint64(math.MaxUint64)))
		default:
			texts = append(texts, fmt.Sprintf("%d-%d", blocks.Offset, blocks.Offset+blocks.Limit-1))
		}
	}

	return strings.Join(texts, ", ")
}

// textTransferStatus returns the status of a transfer as text: whether it runs, or why it ended.
func textTransferStatus(reason int) string {
	switch reason {
	case 0:
		return "active"
	case core.TransferEndComplete:
		return "complete"
	case core.TransferEndLocal:
		return "ended by this peer"
	case core.TransferEndTerminate:
		return "ended by the peer"
	case core.TransferEndExpired:
		return "expired"
	case core.TransferEndNotAvailable:
		return "not available"
	}

	return fmt.Sprintf("ended, reason %d", reason)
}

// transfersHint is the line at the end of the command transfers.
const transfersHint = "transfers all lists each transfer with its Lite ID and packet counters, also those of hash trees and those that ended."

// textTransfers returns the text of the command transfers: what is transferred with other peers now.
// downloads are the files that the command download downloads, rows the transfers, and names the names of files by their hash as far as they are known.
// A file that is sent to another peer has a line for each transfer of it: a transfer is one of a part of the file, and the line has the progress of that part.
func (c *console) textTransfers(downloads []downloadRow, rows []transferRow, names map[string]string) string {
	if len(downloads) == 0 && len(rows) == 0 {
		return "No transfers.\n"
	}

	var groups []string

	if len(downloads) > 0 {
		text := c.colour(colourBold, "Downloads") + "\n"

		for _, download := range downloads {
			// A download without speed has no time left: the time is no number then.
			var left string
			if download.stored < download.size {
				left = textLeftOf(float64(download.size-download.stored) / download.rate * float64(time.Second))
			}

			text += "  " + c.textProgressColumns(percentOf(download.stored, download.size), textSize(download.stored)+" of "+textSize(download.size), textSize(uint64(download.rate))+"/s", textPeers(download.peers), left, download.name)
		}

		groups = append(groups, text)
	}

	var textOut, textBlocks string

	for n := range rows {
		row := &rows[n]

		switch {
		case !row.running():

		case row.blocks:
			way, noun := "from", "blocks"
			if row.out {
				way = "to"
			}
			if len(row.blockRanges) == 1 && row.blockRanges[0].Limit == 1 {
				noun = "block"
			}

			textBlocks += fmt.Sprintf("  %s %s of blockchain %s, %s %s, %s\n", noun, textBlockRanges(row.blockRanges), c.textShort(hex.EncodeToString(row.target)), way, c.textPeerShort(row.peer), textSize(row.transferred))

		case row.out && row.fileData():
			name := names[string(row.target)]
			if name == "" {
				name = c.textShort(hex.EncodeToString(row.target))
			}

			percent, done := float64(0), textSize(row.transferred)
			if row.sizeKnown {
				percent, done = percentOf(row.transferred, row.size), done+" of "+textSize(row.size)
			}

			textOut += "  " + c.textProgressColumns(percent, done, textSize(uint64(row.rate()))+"/s", "to "+c.textPeerShort(row.peer), "", name)
		}
	}

	if textOut != "" {
		groups = append(groups, c.colour(colourBold, "To other peers")+"\n"+textOut)
	}
	if textBlocks != "" {
		groups = append(groups, c.colour(colourBold, "Blocks")+"\n"+textBlocks)
	}
	if len(groups) == 0 {
		groups = append(groups, "No transfers run.\n")
	}

	return strings.Join(groups, "\n") + "\n" + c.colour(colourGrey, transfersHint) + "\n"
}

// textTransfersAll returns the text of the command transfers all: a table of the transfers of files and one of the transfers of blocks, with a line for each transfer.
// The peer that sends the data of a transfer has the counters of the sender, the other peer those of the receiver. The speed is the one from the start of the transfer to its end, or to now while it runs.
func (c *console) textTransfersAll(rows []transferRow) string {
	var files, blocks [][]string

	for n := range rows {
		row := &rows[n]
		none := c.textNone()

		way := "in"
		if row.out {
			way = "out"
		}

		transferred := textSize(row.transferred)
		if row.sizeKnown {
			transferred += " of " + textSize(row.size)
		}

		lost, acks, rtt, window := none, strconv.FormatUint(row.acks, 10), none, none
		if row.sender {
			lost, acks, window = strconv.FormatUint(row.lost, 10), none, strconv.Itoa(row.window)

			if row.rtt > 0 {
				rtt = fmt.Sprintf("%.2fms", float64(row.rtt)/float64(time.Millisecond))
			}
		}

		counters := []string{transferred, textSize(uint64(row.rate())) + "/s", strconv.FormatUint(row.packets, 10), lost, acks, rtt, window, textAge(row.started) + " ago", textTransferStatus(row.reason)}

		if row.blocks {
			blocks = append(blocks, append([]string{c.textShort(row.id), c.textPeerShort(row.peer), c.textShort(hex.EncodeToString(row.target)), textBlockRanges(row.blockRanges), way}, counters...))
			continue
		}

		data := "file"
		if row.hashTree {
			data = "tree"
		}

		files = append(files, append([]string{c.textShort(row.id), c.textPeerShort(row.peer), c.textShort(hex.EncodeToString(row.target)), data, way, strconv.FormatUint(row.offset, 10), strconv.FormatUint(row.limit, 10)}, counters...))
	}

	counters := []string{"Transferred", "Speed", "Packets", "Lost", "ACKs", "RTT", "Window", "Started", "Status"}

	// The status is the last column of both tables. A transfer that runs is green, and one that ended before its data was complete is yellow.
	status := func(last int) func(column int, cell string) string {
		return func(column int, cell string) string {
			switch {
			case column != last || cell == textTransferStatus(core.TransferEndComplete):
				return cell
			case cell == textTransferStatus(0):
				return c.colour(colourGreen, cell)
			}
			return c.colour(colourYellow, cell)
		}
	}

	var tables []string

	if len(files) > 0 {
		tables = append(tables, c.textTable(append([]string{"Lite ID", "Peer", "File", "Data", "Way", "Offset", "Limit"}, counters...), files, []int{5, 6, 9, 10, 11, 12, 13}, status(15)))
	}
	if len(blocks) > 0 {
		tables = append(tables, c.textTable(append([]string{"Lite ID", "Peer", "Blockchain", "Blocks", "Way"}, counters...), blocks, []int{7, 8, 9, 10, 11}, status(13)))
	}
	if len(tables) == 0 {
		return "No transfers.\n"
	}

	return strings.Join(tables, "\n")
}

// transfers prints what is transferred with other peers now, or each transfer with its counters.
func (c *console) transfers(all bool) {
	backend := c.backend
	rows := transferRows(backend, time.Now())

	if all {
		fmt.Fprint(c.output, c.textTransfersAll(rows))
		return
	}

	downloads := downloadsList()

	names := transferNames(downloads, rows, func() (files []blockchain.BlockRecordFile) {
		files, _ = backend.UserBlockchain.ListFiles()
		return files
	})

	fmt.Fprint(c.output, c.textTransfers(downloadRows(downloads, rows, func(hash []byte) uint64 { return fileStored(backend.UserWarehouse, hash) }), rows, names))
}

// transferNames returns the names of files by their hash, for the files that are sent to other peers: the names of the files that are downloaded, and those of the file records of the blockchain of the user.
// list returns the file records of the blockchain. It is called if a file is sent that is not one of those that are downloaded. The name of a file with several file records is the one of the first.
func transferNames(downloads map[string]downloadRunning, rows []transferRow, list func() []blockchain.BlockRecordFile) (names map[string]string) {
	names = make(map[string]string)
	for hash, download := range downloads {
		names[hash] = download.name
	}

	for n := range rows {
		if row := &rows[n]; row.running() && row.out && row.fileData() && names[string(row.target)] == "" {
			files := list()
			for n := range files {
				if _, known := names[string(files[n].Hash)]; !known {
					names[string(files[n].Hash)] = fileNameLocal(&files[n])
				}
			}

			break
		}
	}

	return names
}
