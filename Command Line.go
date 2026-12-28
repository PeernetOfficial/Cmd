/*
File Name:  Command Line.go
Copyright:  2021 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/dht"
	"github.com/PeernetOfficial/core/protocol"
	"github.com/PeernetOfficial/core/webapi"
)

func showHelp(output io.Writer) {
	fmt.Fprint(output, "Please enter a command:\n"+
		"help                          Show this help\n"+
		"net list                      Lists all network adapters and their IPs\n"+
		"status                        Get current status\n"+
		"chat                          Send text to a peer\n"+
		"peer list                     List current peers\n"+
		"debug key create              Create Public-Private Key pair\n"+
		"debug key self                List current Public-Private Key pair\n"+
		"debug connect                 Attempts to connect to the target peer\n"+
		"debug find blockchain         Looks up the peers that store a blockchain\n"+
		"debug find keyword            Looks up the peers that announced a keyword\n"+
		"debug search index            Search the local search index for files\n"+
		"debug watch searches          Watch all outgoing DHT searches\n"+
		"debug watch incoming          Watch all incoming information requests\n"+
		"debug watch                   Watch packets and info requests for hash\n"+
		"probe file transfer           Attempts to transfer and validate a remote file against a local file\n"+
		"hash                          Create blake3 hash of input\n"+
		"get block                     Get block from remote peer\n"+
		"log error                     Set error log output\n"+
		"exit                          Exit\n"+
		"upload <path>                 Publish the file at the path on the blockchain of the user\n"+
		"search <text>                 Find the files whose names have the keywords of the text\n"+
		"download <URI>                Download the file that a peer:// URI names\n"+
		"transfer list                 List of transfers\n"+
		"\n")
}

func userCommands(backend *core.Backend, input io.Reader, output io.Writer, terminateSignal chan struct{}) {
	reader := bufio.NewReader(input)
	monitoredHashes := make(map[string]struct{})

	defer func() { // unmonitor hashes in case of terminate signal
		for hash := range monitoredHashes {
			hashMonitorControl([]byte(hash), 1, nil)
		}
	}()

	fmt.Fprint(output, appName+" "+core.Version+"\n------------------------------\n")
	showHelp(output)

	for {
		command, _, terminate := getUserOptionString(reader, terminateSignal)
		if terminate {
			return
		}

		command, argument := commandArgument(command)

		switch command {
		case "help", "?":
			showHelp(output)

		case "net list":
			fmt.Fprint(output, NetworkListOutput())

		case "debug key create":
			publicKey, privateKey, err := core.NewPrivateKey()
			if err != nil {
				fmt.Fprintf(output, "Error: %s\n", err.Error())
				return
			}

			fmt.Fprintf(output, "Private Key: %s\n", hex.EncodeToString(privateKey.Seed()))
			fmt.Fprintf(output, "Public Key:  %s\n", hex.EncodeToString(publicKey))

		case "debug key self":
			privateKey, publicKey := backend.ExportPrivateKey()
			fmt.Fprintf(output, "Private Key: %s\n", hex.EncodeToString(privateKey.Seed()))
			fmt.Fprintf(output, "Public Key:  %s\n", hex.EncodeToString(publicKey))

		case "peer list":
			for _, peer := range GetPeerlistSorted(backend) {
				info := ""
				if peer.IsRootPeer {
					info = " [root peer]"
				}
				if peer.IsBehindNAT() {
					info += " [NAT]"
				}
				if !peer.IsActive() {
					info += " [passive]"
				}
				userAgent := strings.ToValidUTF8(peer.UserAgent, "?")

				fmt.Fprintf(output, "* Peer ID %s%s\n  User Agent: %s\n  Blockchain: version %d, height %d\n\n%s\n  Packets sent:      %d\n  Packets received:  %d\n\n", hex.EncodeToString(peer.PublicKey), info, userAgent, peer.BlockchainVersion, peer.BlockchainHeight, textPeerConnections(peer), peer.StatsPacketSent, peer.StatsPacketReceived)
			}

		case "chat":
			fmt.Fprintf(output, "Enter peer ID:\n")
			peerIDA, _, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			}

			publicKey, err := core.PublicKeyFromPeerID(peerIDA)
			if err != nil {
				fmt.Fprintf(output, "Invalid peer ID. It must be hex-encoded and 64 characters long.\n")
				break
			}

			peer := backend.PeerlistLookup(publicKey)
			if peer == nil {
				fmt.Fprintf(output, "The peer is not in the peer list.\n")
				break
			}

			fmt.Fprintf(output, "Enter text:\n")
			text, _, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			}

			peer.Chat(text)

		case "status":
			_, publicKey := backend.ExportPrivateKey()
			fmt.Fprintf(output, "----------------\nPublic Key: %s\n\n", hex.EncodeToString(publicKey))

			features := ""
			featureSupport := backend.FeatureSupport()
			if featureSupport&(1<<protocol.FeatureIPv4Listen) > 0 {
				features = "IPv4"
			}
			if featureSupport&(1<<protocol.FeatureIPv6Listen) > 0 {
				if len(features) > 0 {
					features += ", "
				}
				features += "IPv6"
			}

			fmt.Fprintf(output, "User Agent: %s\nFeatures:   %s\n", backend.SelfUserAgent(), features)
			if proxy := proxyAddress(backend.Config.Proxy); proxy != "" {
				fmt.Fprintf(output, "Proxy:      %s\n", proxy)
			}
			fmt.Fprintf(output, "\n")

			fmt.Fprintf(output, "Listen Address                                  Multicast IP out                  External Address\n")

			for _, network := range backend.GetNetworks(4) {
				address, _, broadcastIPv4, ipExternal, externalPort := network.GetListen()

				broadcastIPsA := ""
				for n, broadcastIP := range broadcastIPv4 {
					if n > 0 {
						broadcastIPsA += ", "
					}
					broadcastIPsA += broadcastIP.String()
				}

				externalAddress := ""

				if ipExternal != nil && !ipExternal.IsUnspecified() || externalPort > 0 {
					externalIPA := "[unknown]"
					externalPortA := ""
					if ipExternal != nil && !ipExternal.IsUnspecified() {
						externalIPA = ipExternal.String()
					}
					if externalPort > 0 {
						externalPortA = strconv.Itoa(int(externalPort))
					}

					externalAddress = net.JoinHostPort(externalIPA, externalPortA)
				}

				fmt.Fprintf(output, "%-46s  %-32s  %s\n", address.String(), broadcastIPsA, externalAddress)
			}
			for _, network := range backend.GetNetworks(6) {
				address, multicastIP, _, _, externalPort := network.GetListen()

				externalPortA := ""
				if externalPort > 0 {
					externalPortA = strconv.Itoa(int(externalPort))
				}

				fmt.Fprintf(output, "%-46s  %-31s  %s\n", address.String(), multicastIP.String(), externalPortA)
			}

			fmt.Fprintf(output, "\nPeer ID                                                             Sent      Received  IP                                   Flags   RTT     \n")
			for _, peer := range GetPeerlistSorted(backend) {
				addressA := "N/A"
				rttA := "N/A"
				if connectionsActive := peer.GetConnections(true); len(connectionsActive) > 0 {
					addressA = addressToA(connectionsActive[0].Address)
				}
				if rtt := peer.GetRTT(); rtt > 0 {
					rttA = rtt.Round(time.Millisecond).String()
				}
				flagsA := ""
				if peer.IsRootPeer {
					flagsA = "R"
				}
				if peer.IsBehindNAT() {
					flagsA += "N"
				}
				fmt.Fprintf(output, "%-66s  %-8d  %-8d  %-35s  %-6s  %-6s\n", hex.EncodeToString(peer.PublicKey), peer.StatsPacketSent, peer.StatsPacketReceived, addressA, flagsA, rttA)
			}

			fmt.Fprintf(output, "\n")

		case "hash":
			if text, valid, terminate := getUserOptionString(reader, terminateSignal); valid {
				hash := core.Data2Hash([]byte(text))
				fmt.Fprintf(output, "blake3 hash: %s\n", hex.EncodeToString(hash))
			} else if terminate {
				return
			}

		case "log error":
			fmt.Fprintf(output, "Please choose the target output of error messages:\n0 = Log file (default)\n1 = Command line\n2 = Log file + command line\n3 = None\n")
			if number, valid, terminate := getUserOptionInt(reader, terminateSignal); valid && number >= 0 && number <= 3 {
				backend.Config.LogTarget = number
			} else if terminate {
				return
			} else {
				fmt.Fprintf(output, "Invalid option.\n")
			}

		case "debug connect":
			fmt.Fprintf(output, "Please specify the target peer to connect to via DHT lookup by peer ID:\n")
			text, valid, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			} else if !valid {
				break
			}

			publicKey, err := core.PublicKeyFromPeerID(text)
			if err != nil {
				fmt.Fprintf(output, "Invalid peer ID. It must be hex-encoded and 64 characters long.\n")
				break
			}

			// is self?
			if publicKey.Equal(backend.SelfPublicKey()) {
				fmt.Fprintf(output, "Target node is self.\n")
				break
			}

			debugCmdConnect(backend, publicKey, output)

		case "debug find blockchain":
			fmt.Fprintf(output, "Please specify the peer ID of the blockchain to look up the peers that store it:\n")
			text, valid, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			} else if !valid {
				break
			}

			publicKey, err := core.PublicKeyFromPeerID(text)
			if err != nil {
				fmt.Fprintf(output, "Invalid peer ID. It must be hex-encoded and 64 characters long.\n")
				break
			}

			debugCmdFindBlockchain(backend, publicKey, output)

		case "debug find keyword":
			fmt.Fprintf(output, "Please specify the text to look up the peers that announced its keywords:\n")
			text, valid, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			} else if !valid {
				break
			}

			debugCmdFindKeyword(backend, text, output)

		case "debug watch searches":
			fmt.Fprintf(output, "Enable (1) or disable (0) watching of all outgoing DHT searches?\n")
			if number, valid, terminate := getUserOptionInt(reader, terminateSignal); valid && number >= 0 && number <= 1 {
				if number == 1 {
					hashMonitorControl([]byte(keyMonitorAllSearches), 0, output)
					monitoredHashes[keyMonitorAllSearches] = struct{}{}
				} else {
					hashMonitorControl([]byte(keyMonitorAllSearches), 1, output)
					delete(monitoredHashes, keyMonitorAllSearches)
				}
			} else if terminate {
				return
			} else {
				fmt.Fprintf(output, "Invalid option.\n")
			}

		case "debug watch incoming":
			fmt.Fprintf(output, "Enable (1) or disable (0) watching of all incoming information requests?\n")
			if number, valid, terminate := getUserOptionInt(reader, terminateSignal); valid && number >= 0 && number <= 1 {
				if number == 1 {
					hashMonitorControl([]byte(keyMonitorAllRequests), 0, output)
					monitoredHashes[keyMonitorAllRequests] = struct{}{}
				} else {
					hashMonitorControl([]byte(keyMonitorAllRequests), 1, output)
					delete(monitoredHashes, keyMonitorAllRequests)
				}
			} else if terminate {
				return
			} else {
				fmt.Fprintf(output, "Invalid option.\n")
			}

		case "debug bucket refresh":
			fmt.Fprintf(output, "Disable (1) or enable (0) bucket refresh. This can be useful to disable bucket refresh when debugging outgoing DHT searches. (current setting: %t)\n", dht.DisableBucketRefresh)
			if number, valid, terminate := getUserOptionInt(reader, terminateSignal); valid && number >= 0 && number <= 1 {
				dht.DisableBucketRefresh = number == 1
			} else if terminate {
				return
			} else {
				fmt.Fprintf(output, "Invalid option.\n")
			}

		case "debug watch":
			fmt.Fprintf(output, "Enter hash of data or peer ID to watch. This monitors info requests and packets. Enter same hash again to remove from list.\n")
			text, _, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			}
			var hash []byte
			var err error
			if hash, err = hex.DecodeString(text); err != nil || len(hash) != 256/8 {
				fmt.Fprintf(output, "Invalid hash. Hex-encoded 64 character hash expected.\n")
				break
			}

			added := hashMonitorControl(hash, 2, output)
			if added {
				monitoredHashes[string(hash)] = struct{}{}
				fmt.Fprintf(output, "The hash was added to the monitoring list.\n")
			} else {
				delete(monitoredHashes, string(hash))
				fmt.Fprintf(output, "The hash was removed from the monitoring list.\n")
			}

		case "probe file transfer":
			fmt.Fprintf(output, "Enter peer ID to connect:\n")
			peerIDA, _, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			}
			fmt.Fprintf(output, "Enter file hash:\n")
			fileHashA, _, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			}

			fileHash, valid1 := webapi.DecodeBlake3Hash(fileHashA)
			publicKey, errPeer := core.PublicKeyFromPeerID(peerIDA)

			if errPeer != nil {
				fmt.Fprintf(output, "Invalid peer ID.\n")
				break
			} else if !valid1 {
				fmt.Fprintf(output, "Invalid file hash.\n")
				break
			}

			peer, err := webapi.PeerConnectPublicKey(backend, publicKey, time.Second*10)
			if err != nil {
				fmt.Fprintf(output, "Could not connect to peer: %s\n", err.Error())
				break
			}

			go transferCompareFile(peer, fileHash, output)

		case "get block":
			fmt.Fprintf(output, "Enter peer ID:\n")
			peerIDA, _, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			}
			fmt.Fprintf(output, "Enter peer ID of the blockchain, or nothing for the blockchain of the peer:\n")
			blockchainIDA, _, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			}
			fmt.Fprintf(output, "Enter block number:\n")
			blockNumber, _, terminate := getUserOptionInt(reader, terminateSignal)
			if terminate {
				return
			}

			publicKey, errPeer := core.PublicKeyFromPeerID(peerIDA)

			if errPeer != nil {
				fmt.Fprintf(output, "Invalid peer ID.\n")
				break
			} else if blockNumber < 0 {
				fmt.Fprintf(output, "Invalid block number.\n")
				break
			}

			blockchainPublicKey := publicKey
			if blockchainIDA != "" {
				if blockchainPublicKey, errPeer = core.PublicKeyFromPeerID(blockchainIDA); errPeer != nil {
					fmt.Fprintf(output, "Invalid peer ID of the blockchain.\n")
					break
				}
			}

			peer, err := webapi.PeerConnectPublicKey(backend, publicKey, time.Second*10)
			if err != nil {
				fmt.Fprintf(output, "Could not connect to peer: %s\n", err.Error())
				break
			}

			// The blockchain of the peer is requested in the version that the peer reports.
			if blockchainIDA == "" {
				go blockTransfer(peer, peer.PublicKey, peer.BlockchainVersion, uint64(blockNumber), output)
			} else {
				go blockTransferStored(backend, peer, blockchainPublicKey, uint64(blockNumber), output)
			}

		case "exit":
			backend.LogError("userCommands", "graceful exit via user terminal command\n")
			os.Exit(core.ExitGraceful)

		case "debug search index":
			text, _, terminate := getUserOptionString(reader, terminateSignal)
			if terminate {
				return
			}

			results := backend.SearchIndex.Search(text)
			if len(results) == 0 {
				fmt.Fprintf(output, "No results found.\n")
				break
			}

			for _, result := range results {
				fmt.Fprintf(output, "- File ID               %s\n", result.FileID.String())
				fmt.Fprintf(output, "  Public Key            %s\n", hex.EncodeToString(result.PublicKey))
				fmt.Fprintf(output, "  Block Number          %d\n", result.BlockNumber)
				keywords := ""
				for n, selector := range result.Selectors {
					if n > 0 {
						keywords += ", "
					}
					keywords += selector.Word
				}
				fmt.Fprintf(output, "  Found via keywords    %s\n", keywords)
			}

		case "download":
			if argument == "" {
				fmt.Fprintf(output, "Usage: download <URI>\n")
				break
			}

			uri, err := core.ParseURI(argument)
			if err != nil {
				fmt.Fprintf(output, "Invalid URI: %s\n", err.Error())
				break
			}

			go downloadFile(backend, uri, config.DownloadFolder, output)

		case "upload":
			path := uploadPath(argument)
			if path == "" {
				fmt.Fprintf(output, "Usage: upload <path>\n")
				break
			}

			go uploadFile(backend, path, output)

		case "search":
			if argument == "" {
				fmt.Fprintf(output, "Usage: search <text>\n")
				break
			}

			go searchFiles(backend.FindFiles, argument, output)

		case "transfer list":
			var textF, textB string

			for _, session := range backend.LiteSessions() {
				if virtualConn, ok := session.Data.(*core.VirtualPacketConn); ok {
					if fileStats, ok := virtualConn.Stats.(*core.FileTransferStats); ok {
						var direction string
						switch fileStats.Direction {
						case core.DirectionIn:
							direction = "In"
						case core.DirectionOut:
							direction = "Out"
						case core.DirectionBi:
							direction = "Bi"
						}

						textF += fmt.Sprintf("%-12s  %-12s  %-12s  %-3s  %-10d %-10d %-20d",
							shortenText(session.ID.String(), 8), shortenText(hex.EncodeToString(virtualConn.Peer.PublicKey), 8), shortenText(hex.EncodeToString(fileStats.Hash), 8),
							direction, fileStats.FileSize, fileStats.Offset, fileStats.Limit)

						status := "Active"
						if reason := virtualConn.GetTerminateReason(); reason > 0 {
							status = "Terminated. " + translateTerminateReason(reason)
						}

						textF += fmt.Sprintf(" | %s %s\n", transferStatsText(virtualConn), status)
					} else if blockStats, ok := virtualConn.Stats.(*core.BlockTransferStats); ok {
						var direction, targetBlocks string
						switch blockStats.Direction {
						case core.DirectionIn:
							direction = "In"
						case core.DirectionOut:
							direction = "Out"
						case core.DirectionBi:
							direction = "Bi"
						}

						for n, block := range blockStats.TargetBlocks {
							if n > 0 {
								targetBlocks += ", "
							}
							targetBlocks += fmt.Sprintf("%d-%d", block.Offset, block.Limit)
						}

						textB += fmt.Sprintf("%-12s  %-12s  %-12s  %-17s %-3s ",
							shortenText(session.ID.String(), 8), shortenText(hex.EncodeToString(virtualConn.Peer.PublicKey), 8), shortenText(hex.EncodeToString(blockStats.BlockchainPublicKey), 8),
							targetBlocks, direction)

						status := "Active"
						if reason := virtualConn.GetTerminateReason(); reason > 0 {
							status = "Terminated. " + translateTerminateReason(reason)
						}

						textB += fmt.Sprintf(" | %s %s\n", transferStatsText(virtualConn), status)
					}
				}
			}

			if textF != "" {
				fmt.Fprintf(output, "Lite ID       Peer          Hash          Way  File Size  Offset     Limit                | Data       Lost     ACK      Acknowledged RTT        Window     Speed          %%       Started              Status\n%s", textF)
			}
			if textB != "" {
				fmt.Fprintf(output, "Lite ID       Peer          Blockchain    Target Blocks     Way  | Data       Lost     ACK      Acknowledged RTT        Window     Speed          %%       Started              Status\n%s", textB)
			}

			if textF == "" && textB == "" {
				fmt.Fprintf(output, "No transfers.\n")
			}

		default:
			fmt.Fprintf(output, "Unknown command.\n")
		}
	}
}

// NetworkListOutput provides a user friendly output
func NetworkListOutput() (text string) {

	interfaceList, err := net.Interfaces()
	if err != nil {
		return "Error " + err.Error()
	}

	// iterate through all interfaces
	for _, ifaceSingle := range interfaceList {
		text += "Interface " + ifaceSingle.Name + ":\n"
		//text += "  MAC:        " + ifaceSingle.HardwareAddr.String() + "\n"

		addresses, err := ifaceSingle.Addrs()
		if err != nil {
			text += "  Error getting addresses: " + err.Error() + "\n\n"
			continue
		}

		// iterate through all IPs of the interfaces
		for _, address := range addresses {
			text += "  IP:         " + address.(*net.IPNet).IP.String() + "\n"
		}

		// Subscribed Multicast IPs of adapters are not really newsworthy
		//addresses2, err := ifaceSingle.MulticastAddrs()
		//if err != nil {
		//	text += "  Error getting multicast addresses: " + err.Error() + "\n\n"
		//	continue
		//}

		//for _, address := range addresses2 {
		//	text += "  Multicast:  " + address.(*net.IPAddr).IP.String() + "\n"
		//}

		text += "\n"
	}

	return text
}

const dateFormat = "2006-01-02 15:04:05"

func textPeerConnections(peer *core.PeerInfo) (text string) {
	connectionsActive := peer.GetConnections(true)
	connectionsInactive := peer.GetConnections(false)

	mapConnectionsA := make(map[string][]*core.Connection)
	mapConnectionsI := make(map[string][]*core.Connection)
	var listAdapters []string

	// for better human readability, sort all connections based on the network name
	for _, c := range connectionsActive {
		adapterName := c.Network.GetAdapterName()

		list, ok := mapConnectionsA[adapterName]
		if ok {
			mapConnectionsA[adapterName] = append(list, c)
		} else {
			mapConnectionsA[adapterName] = []*core.Connection{c}
			listAdapters = append(listAdapters, adapterName)
		}
	}

	for _, c := range connectionsInactive {
		adapterName := c.Network.GetAdapterName()

		_, ok1 := mapConnectionsA[adapterName]
		if !ok1 {
			if _, ok2 := mapConnectionsI[adapterName]; !ok2 {
				listAdapters = append(listAdapters, adapterName)
			}
		}

		list, ok := mapConnectionsI[adapterName]
		if ok {
			mapConnectionsI[adapterName] = append(list, c)
		} else {
			mapConnectionsI[adapterName] = []*core.Connection{c}
		}
	}

	sort.Strings(listAdapters)

	text += "  Status     Local                                               ->  Remote                                              Last Packet In       Last Packet Out      RTT     Ports I/E  \n"

	for _, adapterName := range listAdapters {
		text += "  -- adapter '" + adapterName + "' --\n"

		list, _ := mapConnectionsA[adapterName]
		for _, c := range list {
			listenAddress, _, _, _, _ := c.Network.GetListen()
			rttA := "N/A"
			if c.RoundTripTime > 0 {
				rttA = c.RoundTripTime.Round(time.Millisecond).String()
			}

			portEA := strconv.Itoa(int(c.PortInternal))
			if c.PortExternal > 0 {
				portEA += " / " + strconv.Itoa(int(c.PortExternal))
			}

			text += fmt.Sprintf("  %-9s  %-50s  ->  %-50s  %-19s  %-19s  %-6s  %-9s  \n", connectionStatusToA(c.Status), listenAddress.String(), addressToA(c.Address), c.LastPacketIn.Format(dateFormat), c.LastPacketOut.Format(dateFormat), rttA, portEA)
		}

		list, _ = mapConnectionsI[adapterName]
		for _, c := range list {
			listenAddress, _, _, _, _ := c.Network.GetListen()
			rttA := "N/A"
			if c.RoundTripTime > 0 {
				rttA = c.RoundTripTime.Round(time.Millisecond).String()
			}

			portEA := strconv.Itoa(int(c.PortInternal))
			if c.PortExternal > 0 {
				portEA += " / " + strconv.Itoa(int(c.PortExternal))
			}

			text += fmt.Sprintf("  %-9s  %-50s  ->  %-50s  %-19s  %-19s  %-6s  %-9s  \n", connectionStatusToA(c.Status), listenAddress.String(), addressToA(c.Address), c.LastPacketIn.Format(dateFormat), c.LastPacketOut.Format(dateFormat), rttA, portEA)
		}
	}

	return text
}

// addressToA is UDPAddr.String without IPv6 zone
func addressToA(a *net.UDPAddr) (result string) {
	if a == nil || len(a.IP) == 0 {
		return "<nil>"
	}
	return net.JoinHostPort(a.IP.String(), strconv.Itoa(a.Port))
}

// proxyAddress returns the host and port of the proxy of the setting Proxy, without the username and password of the setting. It returns an empty text if no proxy is set.
func proxyAddress(setting string) (address string) {
	parsed, err := url.Parse(setting)
	if err != nil {
		return ""
	}

	return parsed.Host
}

// connectionStatusToA translates the connection status to a readable text
func connectionStatusToA(status int) (result string) {
	switch status {
	case core.ConnectionActive:
		return "active"
	case core.ConnectionInactive:
		return "inactive"
	case core.ConnectionRemoved:
		return "removed"
	default:
		return "unknown"
	}
}

func GetPeerlistSorted(backend *core.Backend) (peers []*core.PeerInfo) {
	peers = backend.PeerlistGet()
	sort.Slice(peers, func(i, j int) bool {
		if peers[i].IsRootPeer && !peers[j].IsRootPeer {
			return true
		} else if peers[j].IsRootPeer && !peers[i].IsRootPeer {
			return false
		}
		return (string(peers[i].PublicKey) > string(peers[j].PublicKey))
	})

	return peers
}

// ---- command-line helper functions ----

// commandArgument returns the command of a line of input, in lower case, and its argument. The commands download, upload and search are followed by a space and their argument, which is returned as it was entered.
// The other commands take no argument: the line is the command.
func commandArgument(line string) (command, argument string) {
	if word, text, found := strings.Cut(line, " "); found {
		for _, command := range []string{"download", "upload", "search"} {
			if strings.EqualFold(word, command) {
				return command, strings.TrimSpace(text)
			}
		}
	}

	return strings.ToLower(line), ""
}

// timeRetryUserInput defines how long the code waits for user input from reader before trying again
// The termination signal takes effect once the reader is drained and returns io.EOF.
const timeRetryUserInput = 500 * time.Millisecond

// readUserText reads user text from the buffer. Blocking, unless termination signal is raised!
func readUserText(reader *bufio.Reader, terminateSignal <-chan struct{}) (text string, valid, terminate bool) {
	for {
		if text, err := reader.ReadString('\n'); err == nil {
			return strings.TrimSpace(text), true, false
		}

		// check for termination signal
		select {
		case <-terminateSignal:
			return "", false, true
		default:
		}

		time.Sleep(timeRetryUserInput)
	}
}

func getUserOptionString(reader *bufio.Reader, terminateSignal <-chan struct{}) (response string, valid, terminate bool) {
	return readUserText(reader, terminateSignal)
}

func getUserOptionBool(reader *bufio.Reader, terminateSignal <-chan struct{}) (response bool, valid, terminate bool) {
	responseA, valid, terminate := readUserText(reader, terminateSignal)
	if !valid || terminate {
		return false, valid, terminate
	}

	responseI, err := strconv.Atoi(responseA)
	if err != nil || (responseI != 0 && responseI != 1) {
		return false, false, false
	}

	return responseI == 1, true, false
}

func getUserOptionInt(reader *bufio.Reader, terminateSignal <-chan struct{}) (response int, valid, terminate bool) {
	responseA, valid, terminate := readUserText(reader, terminateSignal)
	if !valid || terminate {
		return 0, valid, terminate
	}

	responseI, err := strconv.Atoi(responseA)
	if err != nil {
		return 0, false, false
	}

	return responseI, true, false
}

func shortenText(text string, maxLength uint64) string {
	if uint64(len(text)) < maxLength {
		return text
	}

	return text[:maxLength/2] + "..." + text[uint64(len(text))-maxLength/2:]
}
