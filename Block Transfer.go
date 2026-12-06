/*
File Name:  Block Transfer.go
Copyright:  2021 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
	"github.com/PeernetOfficial/core/protocol"
)

// blockTransferStored requests a block of the blockchain from the peer and prints it. The blockchain is one that the peer stores data of.
// The version and the count of blocks that the peer stores are read from its blockchain record, which a lookup in DHT B for the blockchain returns.
func blockTransferStored(backend *core.Backend, peer *core.PeerInfo, blockchainPublicKey ed25519.PublicKey, blockNumber uint64, output io.Writer) {
	search, err := backend.FindBlockchain(blockchainPublicKey)
	if err != nil {
		fmt.Fprintf(output, "Error starting the lookup: %s\n", err.Error())
		return
	}

	for {
		select {
		case result := <-search.Storing:
			storing := result.StoringNode.Info.(*core.BlockchainStoring)
			if !storing.Peer.PublicKey.Equal(peer.PublicKey) {
				continue
			}
			search.Terminate()

			fmt.Fprintf(output, "Peer %s stores data of blockchain %s: version %d, blocks %d, COMPLETE_BLOCKS %t\n", hex.EncodeToString(peer.PublicKey), hex.EncodeToString(blockchainPublicKey), storing.Version, storing.Count, storing.CompleteBlocks)

			// With COMPLETE_BLOCKS the peer stores the blocks 0 to count - 1. Without it, it may store any blocks.
			if storing.CompleteBlocks && blockNumber >= storing.Count {
				fmt.Fprintf(output, "Error requested block %d is above the blocks that the peer stores\n", blockNumber)
				return
			}

			blockTransfer(peer, blockchainPublicKey, storing.Version, blockNumber, output)
			return

		case <-search.TerminateSignal:
			fmt.Fprintf(output, "Peer %s was not reported as storing blockchain %s\n", hex.EncodeToString(peer.PublicKey), hex.EncodeToString(blockchainPublicKey))
			return
		}
	}
}

// blockTransfer requests a block of the blockchain in the given version from the peer and prints it.
func blockTransfer(peer *core.PeerInfo, blockchainPublicKey ed25519.PublicKey, blockchainVersion, blockNumber uint64, output io.Writer) {
	var data []byte

	err := peer.BlockDownload(blockchainPublicKey, blockchainVersion, []protocol.BlockRange{{Offset: blockNumber, Limit: 1}}, func(block []byte, number uint64) (err error) {
		data = block
		return nil
	})

	if err != nil {
		fmt.Fprintf(output, "Error block transfer: %s\n", err.Error())
		return
	} else if data == nil {
		fmt.Fprintf(output, "Error the peer did not send block %d\n", blockNumber)
		return
	}

	decoded, status, err := blockchain.DecodeBlockRaw(data, blockchainPublicKey)

	if err != nil {
		fmt.Fprintf(output, "Error decoding block: %s\n", err.Error())
		return
	} else if status != blockchain.StatusOK {
		fmt.Fprintf(output, "Error decoding block status is %d\n", status)
		return
	}

	fmt.Fprintf(output, "Block %d of blockchain %s from %s: version %d, number %d, block size %d, decoded %d records\n", blockNumber, hex.EncodeToString(blockchainPublicKey), hex.EncodeToString(peer.PublicKey), decoded.BlockchainVersion, decoded.Number, len(data), len(decoded.RecordsDecoded))

	for _, decodedR := range decoded.RecordsDecoded {
		if file, ok := decodedR.(blockchain.BlockRecordFile); ok {
			blockPrintFile(file, output)
		} else if recordsProfile, ok := decodedR.([]blockchain.BlockRecordProfile); ok {
			for _, recordP := range recordsProfile {
				blockPrintProfileField(recordP, output)
			}
		} else {
			fmt.Fprintf(output, "* Unknown record.\n")
		}
	}
}

func blockPrintFile(file blockchain.BlockRecordFile, output io.Writer) {
	fmt.Fprintf(output, "* File                %s\n", file.ID.String())
	fmt.Fprintf(output, "  Size                %d\n", file.Size)
	fmt.Fprintf(output, "  Type                %d\n", file.Type)
	fmt.Fprintf(output, "  Format              %d\n", file.Format)
	fmt.Fprintf(output, "  Hash                %s\n", hex.EncodeToString(file.Hash))
	fmt.Fprintf(output, "  Merkle Root Hash    %s\n", hex.EncodeToString(file.MerkleRootHash))
	fmt.Fprintf(output, "  Fragment Size       %d\n", file.FragmentSize)

	for _, tag := range file.Tags {
		switch tag.Type {
		case blockchain.TagName:
			fmt.Fprintf(output, "  Name                %s\n", tag.Text())
		case blockchain.TagFolder:
			fmt.Fprintf(output, "  Folder              %s\n", tag.Text())
		case blockchain.TagDescription:
			fmt.Fprintf(output, "  Description         %s\n", tag.Text())
		}
	}
}

func blockPrintProfileField(field blockchain.BlockRecordProfile, output io.Writer) {
	switch field.Type {
	case blockchain.ProfileName:
		fmt.Fprintf(output, "* Profile Name     =  %s\n", string(field.Data))

	case blockchain.ProfileEmail:
		fmt.Fprintf(output, "* Profile Email    =  %s\n", string(field.Data))

	case blockchain.ProfileWebsite:
		fmt.Fprintf(output, "* Profile Website  =  %s\n", string(field.Data))

	case blockchain.ProfileTwitter:
		fmt.Fprintf(output, "* Profile Twitter  =  %s\n", string(field.Data))

	case blockchain.ProfileYouTube:
		fmt.Fprintf(output, "* Profile YouTube  =  %s\n", string(field.Data))

	case blockchain.ProfileAddress:
		fmt.Fprintf(output, "* Profile Address  =  %s\n", string(field.Data))

	case blockchain.ProfilePicture:
		fmt.Fprintf(output, "* Profile Picture. Size %d\n", len(field.Data))

	default:
		fmt.Fprintf(output, "* Field  %d  =  %s\n", field.Type, hex.EncodeToString(field.Data))
	}
}
