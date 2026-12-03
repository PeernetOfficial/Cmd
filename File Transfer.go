/*
File Name:  File Transfer.go
Copyright:  2021 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"time"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/warehouse"
)

// transferCompareFile downloads a file from a remote peer and compares it with the same file in the local warehouse.
// This function exists to test a file transfer.
// Note: The file MUST be stored locally, otherwise this function fails.
func transferCompareFile(peer *core.PeerInfo, fileHash []byte, output io.Writer) {
	// check if the file exists locally
	_, fileSizeLocal, status, _ := peer.Backend.UserWarehouse.FileExists(fileHash)
	if status != warehouse.StatusOK {
		fmt.Fprintf(output, "File does not exist in local warehouse: %s\n", hex.EncodeToString(fileHash))
		return
	}

	fmt.Fprintf(output, "1. Peer found: %s\n", hex.EncodeToString(peer.PublicKey))

	// request file transfer
	reader, fileSize, transferSize, virtualConn, err := peer.FileTransferRequest(fileHash, 0, fileSizeLocal)
	if err != nil {
		fmt.Fprintf(output, "Error requesting file transfer: %s\n", err)
		return
	}
	defer reader.Close()

	fmt.Fprintf(output, "2. Transfer started for file: %s\n", hex.EncodeToString(fileHash))

	if fileSize != fileSizeLocal {
		fmt.Fprintf(output, "Error expected local file size %d mismatch with remote file size %d\n", fileSizeLocal, fileSize)
		return
	} else if fileSize != transferSize {
		fmt.Fprintf(output, "Error remote peer only offering %d of total file size %d\n", transferSize, fileSize)
		return
	}

	fmt.Fprintf(output, "3. Matching transfer size %d and file size %d\n", transferSize, fileSizeLocal)

	// Previous: Loop in explicitly 512 bytes (which is the same buffer as io.Copy apparently) and compare with what is expected.
	// Now use 4 KB buffer.
	fileOffset := 0
	totalRead := 0
	totalReadLast := 0
	timeStart := time.Now()
	timeUpdateLast := time.Now()
	dataRemaining := fileSize

	for {
		maxSize := uint64(4096)
		if dataRemaining < maxSize {
			maxSize = dataRemaining
		}

		data := make([]byte, maxSize)
		n, err := reader.Read(data)

		totalRead += n
		dataRemaining -= uint64(n)
		data = data[:n]

		if err != nil {
			fmt.Fprintf(output, "-- TERMINATE: ERROR READING. Read %d bytes. Total read %d : %v\n", n, fileOffset+n, err)
			break
		} else if n == 0 {
			fmt.Fprintf(output, "-- TERMINATE: EMPTY READ but no error indicated. Read %d bytes. Total read %d : %v\n", n, fileOffset+n, err)
			break
		} else if dataRemaining <= 0 {
			fmt.Fprintf(output, "-- TERMINATE: EVERYTHING READ. Read %d bytes. Total read %d : %v\n", n, fileOffset+n, err)
			timeUpdateLast = time.Now()
			break
		}

		// read the exact piece from the local file for comparison
		dataCompare := make([]byte, 0, n)
		compareBuffer := bytes.NewBuffer(dataCompare)
		_, bytesRead, err := peer.Backend.UserWarehouse.ReadFile(fileHash, int64(fileOffset), int64(n), compareBuffer)
		if err != nil {
			fmt.Fprintf(output, "Warehouse error reading at offset %d length %d: %v\n", fileOffset, n, err)
			break
		} else if int(bytesRead) != n {
			fmt.Fprintf(output, "Warehouse did not read full data. Requested %d, provided %d.\n", n, bytesRead)
			break
		}
		dataCompare = compareBuffer.Bytes()

		// make the comparison
		if !bytes.Equal(data, dataCompare) {
			fmt.Fprintf(output, "Offset %08X   read %d   DATA MISMATCH:\n", fileOffset, n)
			fmt.Fprintf(output, "---- DATA FROM REMOTE:\n%s\n", hex.Dump(data))
			fmt.Fprintf(output, "---- DATA FROM LOCAL WAREHOUSE:\n%s\n", hex.Dump(dataCompare))

			break
		}

		// status update every few seconds
		//fmt.Fprintf(output, "Offset %08X   read %d   SUCCESS\n", fileOffset, n)
		if time.Now().After(timeUpdateLast.Add(time.Second)) {
			speed := float64(totalRead-totalReadLast) / time.Since(timeUpdateLast).Seconds() / 1024
			fmt.Fprintf(output, "Offset %08X   progress %.2f %%   MATCHING. Speed: %.2f KB/s\n", fileOffset, float64((fileOffset+n)*100)/float64(fileSize), speed)

			timeUpdateLast = time.Now()
			totalReadLast = totalRead
		}

		fileOffset += n
	}

	fmt.Fprintf(output, "Terminate reason %d: %s\n", virtualConn.GetTerminateReason(), translateTerminateReason(virtualConn.GetTerminateReason()))

	speed := float64(totalRead) / timeUpdateLast.Sub(timeStart).Seconds() / 1024

	fmt.Fprintf(output, "Transfer took %s. Average speed is %.2f KB/s\n", timeUpdateLast.Sub(timeStart).String(), speed)

	if totalRead != int(fileSizeLocal) {
		fmt.Fprintf(output, "Error transferred data %d mismatch with reported file size %d\n", totalRead, fileSize)
	} else {
		fmt.Fprintf(output, "Finished reading total of %d bytes. Expected %d bytes.\n", totalRead, fileSize)
	}

	if stats, ok := virtualConn.ReceiverStats(); ok {
		fmt.Fprintf(output, "Data packets received: %d. Acknowledgment packets sent: %d.\n", stats.PacketsReceived, stats.AcksSent)
	}
}

func translateTerminateReason(reason int) string {
	switch reason {
	case 0:
		return "Virtual connection does not indicated a shutdown."
	case 404:
		return "Remote peer does not store the file."
	case 2:
		return "Remote termination signal (upstream)"
	case 3:
		return "Sequence invalidation or expiration (upstream)"

	case core.TransferEndComplete:
		return "Data complete."
	case core.TransferEndLocal:
		return "Ended by this peer before the data was complete."
	default:
		return "Unknown."
	}
}

// transferStatsText returns the statistics of a transfer as the columns of the transfer list.
// The peer that serves the transfer has the statistics of the sender of the data, the peer that requested it those of the receiver.
// The speed is the average from the start of the transfer to its end, or to now while it runs. The percent is printed if the size of the data of the transfer is known.
func transferStatsText(virtualConn *core.VirtualPacketConn) string {
	var counters, speed, percent string

	if stats, ok := virtualConn.SenderStats(); ok {
		counters = fmt.Sprintf("%-10d %-8d %-8s %-12d %-10s %-10d", stats.PacketsSent, stats.PacketsLost, "", stats.BytesAcknowledged, stats.SmoothedRTT.Round(time.Microsecond), stats.CongestionWindow)
	} else {
		stats, _ := virtualConn.ReceiverStats()
		counters = fmt.Sprintf("%-10d %-8s %-8d %-12s %-10s %-10s", stats.PacketsReceived, "", stats.AcksSent, "", "", "")
	}

	transferred := virtualConn.BytesTransferred()

	end := virtualConn.Ended()
	if end.IsZero() {
		end = time.Now()
	}
	if elapsed := end.Sub(virtualConn.Started).Seconds(); elapsed > 0 {
		speed = fmt.Sprintf("%.2f KB/s", float64(transferred)/elapsed/1024)
	}

	if size, known := virtualConn.DataSize(); known && size > 0 {
		percent = fmt.Sprintf("%.2f%%", float64(transferred)*100/float64(size))
	}

	return fmt.Sprintf("%s %-14s %-7s %-20s", counters, speed, percent, virtualConn.Started.Format(dateFormat))
}
