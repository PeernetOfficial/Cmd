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

// userCommands runs a console that prints plain text, see console.run.
func userCommands(backend *core.Backend, input io.Reader, output io.Writer, terminateSignal chan struct{}) {
	newConsole(backend, output, consoleStyle{}).run(input, terminateSignal)
}

// run runs the console: it prints the text of the start and executes the lines of the input, see loop.
func (c *console) run(input io.Reader, terminateSignal chan struct{}) {
	defer func() { // unmonitor hashes in case of terminate signal
		for hash := range c.monitored {
			hashMonitorControl([]byte(hash), 1, nil)
		}
	}()

	c.start()
	c.loop(input, terminateSignal)
}

// loop executes each line of the input as a command, until the terminate signal is raised. A console with a prompt prints it while it waits for a line.
func (c *console) loop(input io.Reader, terminateSignal chan struct{}) {
	reader := bufio.NewReader(input)

	for {
		if c.terminal != nil {
			c.terminal.promptShow()
		}

		line, _, terminate := readUserText(reader, terminateSignal)
		if terminate {
			return
		}

		if c.terminal != nil {
			c.terminal.entered()
		}

		c.command(line)
	}
}

// command executes a line of input. A line that starts with no command, and a command without an argument that it needs, are answered with a message.
func (c *console) command(line string) {
	command, argument := commandArgument(line)

	switch {
	case command == "" && argument == "":
		return

	case command == "":
		fmt.Fprintf(c.output, "%s '%s'. help lists the commands.\n", c.colour(colourRed, "Unknown command"), argument)
		return

	case (commands[command] == command) != (argument == ""):
		c.usage(command)
		return
	}

	backend, output := c.backend, c.output
	arguments := strings.Fields(argument)

	switch command {
	case "help", "?":
		fmt.Fprint(output, c.textHelp())

	case "net":
		fmt.Fprint(output, NetworkListOutput())

	case "debug key new":
		publicKey, privateKey, err := core.NewPrivateKey()
		if err != nil {
			fmt.Fprintf(output, "Error: %s\n", err.Error())
			break
		}

		fmt.Fprintf(output, "Private Key: %s\nPublic Key:  %s\n", hex.EncodeToString(privateKey.Seed()), hex.EncodeToString(publicKey))

	case "debug key":
		privateKey, publicKey := backend.ExportPrivateKey()
		fmt.Fprintf(output, "Private Key: %s\nPublic Key:  %s\n", hex.EncodeToString(privateKey.Seed()), hex.EncodeToString(publicKey))

	case "peers":
		c.peers()

	case "chat":
		peerA, text, _ := strings.Cut(argument, " ")
		if text = strings.TrimSpace(text); text == "" {
			c.usage(command)
			break
		}

		publicKey, valid := c.peerArgument(peerA, backend.PeerlistGet())
		if !valid {
			break
		}

		peer := backend.PeerlistLookup(publicKey)
		if peer == nil {
			fmt.Fprintf(output, "%s\n", c.colour(colourRed, "The peer is not in the peer list."))
			break
		}

		peer.Chat(text)
		fmt.Fprintf(output, "Chat to %s: sent.\n", c.textPeerShort(publicKey))

	case "status":
		c.status()

	case "debug hash":
		fmt.Fprintf(output, "blake3 hash: %s\n", hex.EncodeToString(core.Data2Hash([]byte(argument))))

	case "debug log":
		targets := map[string]int{"file": 0, "console": 1, "both": 2, "none": 3}

		target, valid := targets[strings.ToLower(argument)]
		if !valid {
			c.usage(command)
			break
		}

		backend.Config.LogTarget = target
		fmt.Fprintf(output, "Error messages go to: %s.\n", strings.ToLower(argument))

	case "debug connect":
		publicKey, valid := c.peerArgument(argument, backend.PeerlistGet())
		if !valid {
			break
		}

		// is self?
		if publicKey.Equal(backend.SelfPublicKey()) {
			fmt.Fprintf(output, "Target node is self.\n")
			break
		}

		debugCmdConnect(backend, publicKey, output)

	case "debug find blockchain":
		publicKey, valid := c.peerArgument(argument, backend.PeerlistGet())
		if !valid {
			break
		}

		debugCmdFindBlockchain(backend, publicKey, output)

	case "debug find keyword":
		debugCmdFindKeyword(backend, argument, output)

	case "debug watch searches", "debug watch incoming":
		on, valid := argumentOnOff(argument)
		if !valid {
			c.usage(command)
			break
		}

		key, what := keyMonitorAllSearches, "outgoing DHT searches"
		if command == "debug watch incoming" {
			key, what = keyMonitorAllRequests, "incoming information requests"
		}

		if on {
			hashMonitorControl([]byte(key), 0, output)
			c.monitored[key] = struct{}{}
			fmt.Fprintf(output, "All %s are printed.\n", what)
		} else {
			hashMonitorControl([]byte(key), 1, output)
			delete(c.monitored, key)
			fmt.Fprintf(output, "The %s are not printed any more.\n", what)
		}

	case "debug bucket refresh":
		on, valid := argumentOnOff(argument)
		if !valid {
			c.usage(command)
			break
		}

		// Switching the refresh off can be useful when debugging outgoing DHT searches.
		dht.DisableBucketRefresh = !on
		fmt.Fprintf(output, "Refresh of the buckets: %s.\n", strings.ToLower(argument))

	case "debug watch":
		hash, err := hex.DecodeString(argument)
		if err != nil || len(hash) != 256/8 {
			fmt.Fprintf(output, "Invalid hash. Hex-encoded 64 character hash expected.\n")
			break
		}

		if hashMonitorControl(hash, 2, output) {
			c.monitored[string(hash)] = struct{}{}
			fmt.Fprintf(output, "The hash was added to the monitoring list.\n")
		} else {
			delete(c.monitored, string(hash))
			fmt.Fprintf(output, "The hash was removed from the monitoring list.\n")
		}

	case "debug probe":
		if len(arguments) != 2 {
			c.usage(command)
			break
		}

		publicKey, valid := c.peerArgument(arguments[0], backend.PeerlistGet())
		if !valid {
			break
		}

		fileHash, valid := webapi.DecodeBlake3Hash(arguments[1])
		if !valid {
			fmt.Fprintf(output, "Invalid file hash.\n")
			break
		}

		peer, err := webapi.PeerConnectPublicKey(backend, publicKey, time.Second*10)
		if err != nil {
			fmt.Fprintf(output, "Could not connect to peer: %s\n", err.Error())
			break
		}

		go transferCompareFile(peer, fileHash, output)

	case "debug block":
		if len(arguments) != 2 && len(arguments) != 3 {
			c.usage(command)
			break
		}

		publicKey, valid := c.peerArgument(arguments[0], backend.PeerlistGet())
		if !valid {
			break
		}

		blockNumber, err := strconv.ParseUint(arguments[1], 10, 64)
		if err != nil {
			fmt.Fprintf(output, "Invalid block number.\n")
			break
		}

		blockchainPublicKey := publicKey
		if len(arguments) == 3 {
			if blockchainPublicKey, valid = c.peerArgument(arguments[2], backend.PeerlistGet()); !valid {
				break
			}
		}

		peer, err := webapi.PeerConnectPublicKey(backend, publicKey, time.Second*10)
		if err != nil {
			fmt.Fprintf(output, "Could not connect to peer: %s\n", err.Error())
			break
		}

		// The blockchain of the peer is requested in the version that the peer reports.
		if len(arguments) == 2 {
			go blockTransfer(peer, peer.PublicKey, peer.BlockchainVersion, blockNumber, output)
		} else {
			go blockTransferStored(backend, peer, blockchainPublicKey, blockNumber, output)
		}

	case "exit":
		backend.LogError("userCommands", "graceful exit via user terminal command\n")
		os.Exit(core.ExitGraceful)

	case "debug index":
		results := backend.SearchIndex.Search(argument)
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
		// A number names a search result of the console. Any other argument is a URI.
		if strings.Trim(argument, "0123456789") == "" {
			if result, valid := c.resultArgument(argument); valid {
				go downloadRecord(backend, result.file, result.version, result.blockNumber, config.DownloadFolder, output)
			}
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
			c.usage(command)
			break
		}

		go uploadFile(backend, path, output)

	case "search":
		go searchFiles(c, backend.FindFiles, argument)

	case "info":
		if strings.Trim(argument, "0123456789") != "" {
			c.usage(command)
		} else if result, valid := c.resultArgument(argument); valid {
			fmt.Fprint(output, textResultInfo(&result))
		}

	case "transfers":
		c.transfers()
	}
}

// peers prints the peers of the peer list, each with its connections.
func (c *console) peers() {
	for _, peer := range GetPeerlistSorted(c.backend) {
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

		fmt.Fprintf(c.output, "* Peer ID %s%s\n  User Agent: %s\n  Blockchain: version %d, height %d\n\n%s\n  Packets sent:      %d\n  Packets received:  %d\n\n", hex.EncodeToString(peer.PublicKey), info, userAgent, peer.BlockchainVersion, peer.BlockchainHeight, textPeerConnections(peer), peer.StatsPacketSent, peer.StatsPacketReceived)
	}
}

// status prints the Peer ID of the client, its listen addresses and its peers.
func (c *console) status() {
	backend, output := c.backend, c.output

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
}

// transfers prints the transfers of files and of blocks with other peers.
func (c *console) transfers() {
	var textF, textB string

	for _, session := range c.backend.LiteSessions() {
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
		fmt.Fprintf(c.output, "Lite ID       Peer          Hash          Way  File Size  Offset     Limit                | Data       Lost     ACK      Acknowledged RTT        Window     Speed          %%       Started              Status\n%s", textF)
	}
	if textB != "" {
		fmt.Fprintf(c.output, "Lite ID       Peer          Blockchain    Target Blocks     Way  | Data       Lost     ACK      Acknowledged RTT        Window     Speed          %%       Started              Status\n%s", textB)
	}

	if textF == "" && textB == "" {
		fmt.Fprintf(c.output, "No transfers.\n")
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

func shortenText(text string, maxLength uint64) string {
	if uint64(len(text)) < maxLength {
		return text
	}

	return text[:maxLength/2] + "..." + text[uint64(len(text))-maxLength/2:]
}
