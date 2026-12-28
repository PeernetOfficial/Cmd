/*
File Name:  Status.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The commands status and net: the state of the client on one screen, and its listen addresses with the network adapters.
*/

package main

import (
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PeernetOfficial/core"
)

// started is the time at which the client was started.
var started = time.Now()

// textTable returns a table as text: a line with the names of the columns, and a line for each row. A column is as wide as its widest cell.
// The cells of the columns of right are aligned to the right. The last column is not filled up: its cells have any length.
// colour is called for each cell of a row with the cell as it is printed, and returns it with its colour. It may be nil.
func (c *console) textTable(head []string, rows [][]string, right []int, colour func(column int, cell string) string) (text string) {
	widths := make([]int, len(head))
	for _, row := range append([][]string{head}, rows...) {
		for column, cell := range row {
			widths[column] = max(widths[column], utf8.RuneCountInString(cell))
		}
	}

	isRight := make(map[int]bool)
	for _, column := range right {
		isRight[column] = true
	}

	line := func(row []string, colour func(column int, cell string) string) string {
		var cells []string

		for column, cell := range row {
			switch {
			case isRight[column]:
				cell = textPadLeft(cell, widths[column])
			case column < len(row)-1:
				cell = textPad(cell, widths[column])
			}

			if colour != nil {
				cell = colour(column, cell)
			}
			cells = append(cells, cell)
		}

		return strings.Join(cells, "  ") + "\n"
	}

	text = c.colour(colourGrey, strings.TrimSuffix(line(head, nil), "\n")) + "\n"
	for _, row := range rows {
		text += line(row, colour)
	}

	return text
}

// peerCounts are the counts of the peers of the peer list by their kind, and the count of the peers of the relayed peer list.
type peerCounts struct {
	total, root, active, passive, nat, relayed int
}

// add counts a peer: whether it is a root peer, whether it is active, passive otherwise, and whether it is behind a NAT.
func (counts *peerCounts) add(root, active, nat bool) {
	counts.total++

	if root {
		counts.root++
	}
	if active {
		counts.active++
	} else {
		counts.passive++
	}
	if nat {
		counts.nat++
	}
}

// addRelayed counts a peer of the relayed peer list.
func (counts *peerCounts) addRelayed() {
	counts.total++
	counts.relayed++
}

// peersCount returns the counts of the peers of the peer list by their kind, with the count of the peers of the relayed peer list.
func peersCount(peers []*core.PeerInfo, relayed int) (counts peerCounts) {
	for _, peer := range peers {
		counts.add(peer.IsRootPeer, peer.IsActive(), peer.IsBehindNAT())
	}

	for n := 0; n < relayed; n++ {
		counts.addRelayed()
	}

	return counts
}

// textPeerKinds returns the counts of the peers of each kind as text. The peers that are reached via a relay are named if there is one.
func (c *console) textPeerKinds(counts peerCounts) (text string) {
	text = fmt.Sprintf("%d root, %d %s, %d %s, %d behind NAT", counts.root, counts.active, c.colour(colourGreen, "active"), counts.passive, c.colour(colourYellow, "passive"), counts.nat)
	if counts.relayed > 0 {
		text += fmt.Sprintf(", %d via relay", counts.relayed)
	}

	return text
}

// textPeerCounts returns the count of the peers and the counts of each kind as text.
func (c *console) textPeerCounts(counts peerCounts) string {
	if counts.total == 0 {
		return "none"
	}

	return fmt.Sprintf("%d: %s", counts.total, c.textPeerKinds(counts))
}

// listenAddress is a listen address of the client: the network adapter that it is on, the addresses that it sends multicast and broadcast to,
// and the external address of it as far as it is known, which is its IP address and port from outside.
type listenAddress struct {
	address   string
	adapter   string
	multicast string
	external  string
}

// listenAddresses returns the listen addresses of the client, those of IPv4 first.
func listenAddresses(backend *core.Backend) (addresses []listenAddress) {
	for _, network := range backend.GetNetworks(4) {
		address, _, broadcastIPv4, ipExternal, portExternal := network.GetListen()

		var broadcast []string
		for _, ip := range broadcastIPv4 {
			broadcast = append(broadcast, ip.String())
		}

		addresses = append(addresses, listenAddress{address: address.String(), adapter: network.GetAdapterName(), multicast: strings.Join(broadcast, ", "), external: textExternal(ipExternal, portExternal)})
	}

	for _, network := range backend.GetNetworks(6) {
		address, multicastIP, _, _, portExternal := network.GetListen()

		addresses = append(addresses, listenAddress{address: address.String(), adapter: network.GetAdapterName(), multicast: multicastIP.String(), external: textExternal(nil, portExternal)})
	}

	return addresses
}

// textExternal returns an external address as text: the IP address and the port, each as far as it is known. It is empty if none of them is.
func textExternal(ip net.IP, port uint16) string {
	known := ip != nil && !ip.IsUnspecified()

	switch {
	case known && port > 0:
		return net.JoinHostPort(ip.String(), strconv.Itoa(int(port)))
	case known:
		return ip.String()
	case port > 0:
		return "port " + strconv.Itoa(int(port))
	}

	return ""
}

// textListen returns the table of the listen addresses. The addresses that multicast and broadcast are sent to are a column of it if multicast is set.
func (c *console) textListen(addresses []listenAddress, multicast bool) string {
	head := []string{"Listen", "Adapter", "External"}
	if multicast {
		head = []string{"Listen", "Adapter", "Multicast and broadcast to", "External"}
	}

	var rows [][]string
	for _, address := range addresses {
		external := address.external
		if external == "" {
			external = c.textNone()
		}

		if multicast {
			rows = append(rows, []string{address.address, address.adapter, address.multicast, external})
		} else {
			rows = append(rows, []string{address.address, address.adapter, external})
		}
	}

	return c.textTable(head, rows, nil, nil)
}

// fileTransfer is a transfer of file data with another peer that runs.
type fileTransfer struct {
	hash        string        // Hash of the file.
	out         bool          // Whether this peer sends the data.
	transferred uint64        // Count of bytes that were transferred.
	elapsed     time.Duration // Time since the transfer started.
}

// fileTransfers returns the transfers of file data that run, of the transfers.
func fileTransfers(rows []transferRow) (transfers []fileTransfer) {
	for n := range rows {
		if row := &rows[n]; row.running() && row.fileData() {
			transfers = append(transfers, fileTransfer{hash: string(row.target), out: row.out, transferred: row.transferred, elapsed: row.elapsed})
		}
	}

	return transfers
}

// textTransfersSummary returns the transfers that run in one line: the count of files that are received from other peers and of those that are sent to other peers,
// each with the speed of its transfers together. The speed of a transfer is the one since its start. The text is empty if no transfer runs.
func textTransfersSummary(transfers []fileTransfer) string {
	var texts []string

	for _, out := range []bool{false, true} {
		files := make(map[string]struct{})
		var rate float64

		for _, transfer := range transfers {
			if transfer.out == out {
				files[transfer.hash] = struct{}{}

				if transfer.elapsed > 0 {
					rate += float64(transfer.transferred) / transfer.elapsed.Seconds()
				}
			}
		}

		if len(files) == 0 {
			continue
		}

		text := fmt.Sprintf("%d files", len(files))
		if len(files) == 1 {
			text = "1 file"
		}
		if out {
			text += " to other peers"
		} else {
			text += " from other peers"
		}

		texts = append(texts, text+" at "+textSize(uint64(rate))+"/s")
	}

	return strings.Join(texts, ", ")
}

// statusData is what the command status prints.
type statusData struct {
	version           string
	peerID            string
	running           time.Duration
	peers             peerCounts
	blockchainVersion uint64
	blockchainHeight  uint64
	transfers         []fileTransfer
	downloads         string
	proxy             string
	listen            []listenAddress
}

// textStatus returns the text of the command status: the state of the client on one screen.
// The transfers have a line if one runs, and the proxy has one if one is set.
func (c *console) textStatus(status *statusData) (text string) {
	text = fmt.Sprintf("%s  %s\n\n", appName, status.version)
	text += fmt.Sprintf("Peer ID     %s\n", status.peerID)
	text += fmt.Sprintf("Running     %s\n", textDuration(status.running))
	text += fmt.Sprintf("Peers       %s\n", c.textPeerCounts(status.peers))
	text += fmt.Sprintf("Blockchain  version %d, height %d\n", status.blockchainVersion, status.blockchainHeight)
	if transfers := textTransfersSummary(status.transfers); transfers != "" {
		text += fmt.Sprintf("Transfers   %s\n", transfers)
	}
	text += fmt.Sprintf("Downloads   %s\n", status.downloads)
	if status.proxy != "" {
		text += fmt.Sprintf("Proxy       %s\n", status.proxy)
	}
	text += "\n"

	if len(status.listen) == 0 {
		text += "Listen      no network\n\n"
	} else {
		text += c.textListen(status.listen, false) + "\n"
	}

	return text + c.colour(colourGrey, "peers lists the peers, transfers the transfers, net the listen addresses with the network adapters.") + "\n"
}

// status prints the state of the client.
func (c *console) status() {
	backend := c.backend
	_, height, version := backend.UserBlockchain.Header()

	fmt.Fprint(c.output, c.textStatus(&statusData{
		version:           core.Version,
		peerID:            hex.EncodeToString(backend.SelfPublicKey()),
		running:           time.Since(started),
		peers:             peersCount(backend.PeerlistGet(), len(backend.PeerlistRelayedGet())),
		blockchainVersion: version,
		blockchainHeight:  height,
		transfers:         fileTransfers(transferRows(backend, time.Now())),
		downloads:         downloadFolderPath(config.DownloadFolder),
		proxy:             proxyAddress(backend.Config.Proxy),
		listen:            listenAddresses(backend),
	}))
}

// net prints the listen addresses of the client with the addresses that it sends multicast and broadcast to, and the network adapters of the operating system with their IP addresses.
func (c *console) net() {
	text := "Listen      no network\n"
	if addresses := listenAddresses(c.backend); len(addresses) > 0 {
		text = c.textListen(addresses, true)
	}

	fmt.Fprint(c.output, text+"\n"+NetworkListOutput())
}
