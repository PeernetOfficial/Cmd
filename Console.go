/*
File Name:  Console.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The console of the client: the commands that it takes with their arguments, and the texts that it prints at its start and for the command help.
*/

package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/protocol"
)

// console is one console of the client: the terminal that the client was started in, or one connection to /console of the web API.
type console struct {
	backend *core.Backend
	output  io.Writer
	style   consoleStyle

	// terminal is the output of a console with a prompt, nil for a console without one.
	terminal *terminalWriter

	// monitored are the hashes that the console watches, see the commands debug watch. They are unwatched when the console ends.
	monitored map[string]struct{}

	// mutex synchronizes the fields below it, which the commands of the console change while they run.
	mutex sync.Mutex

	// results are the last files that the searches of the console have printed, see resultAdd. resultsDropped is the count of those before them, which are not kept any more.
	// resultsHinted is whether the hint to the commands that take the number of a result was printed.
	results        []searchResult
	resultsDropped uint64
	resultsHinted  bool

	// uploadHinted is whether the line that says what the URI of an upload is for was printed.
	uploadHinted bool
}

// commands are the commands of the console, each with its arguments as the help prints them. A command that takes no argument is the text of its own name.
var commands = map[string]string{
	"upload":        "upload <path>",
	"search":        "search <text>",
	"download":      "download <n | URI>",
	"info":          "info <n>",
	"transfers":     "transfers",
	"transfers all": "transfers all",

	"status": "status",
	"peers":  "peers",
	"peer":   "peer <peer>",
	"net":    "net",
	"chat":   "chat <peer> <text>",

	"debug key":             "debug key",
	"debug key new":         "debug key new",
	"debug connect":         "debug connect <peer>",
	"debug find blockchain": "debug find blockchain <peer>",
	"debug find keyword":    "debug find keyword <text>",
	"debug index":           "debug index <text>",
	"debug watch searches":  "debug watch searches on|off",
	"debug watch incoming":  "debug watch incoming on|off",
	"debug watch":           "debug watch <hash>",
	"debug bucket refresh":  "debug bucket refresh on|off",
	"debug block":           "debug block <peer> <n> [chain]",
	"debug probe":           "debug probe <peer> <file hash>",
	"debug hash":            "debug hash <text>",
	"debug log":             "debug log file|console|both|none",

	"help": "help",
	"?":    "?",
	"exit": "exit",
}

// helpStart is the list of commands that the console prints at its start: the commands for files, and the two that lead to the other ones.
const helpStart = "" +
	"  upload <path>         Share a file\n" +
	"  search <text>         Find files by name\n" +
	"  download <n | URI>    Download search result n, or the file of a peer:// URI\n" +
	"\n" +
	"  status                State of the client: peers, transfers, addresses\n" +
	"  help                  All commands\n"

// helpAll is the text of the command help: every command of the console.
const helpAll = "" +
	"Files\n" +
	"  upload <path>                      Share a file\n" +
	"  search <text>                      Find files by name\n" +
	"  download <n | URI>                 Download search result n, or the file of a peer:// URI\n" +
	"  info <n>                           Search result n in full, with its peer:// URI\n" +
	"  transfers                          Files that are transferred with other peers now\n" +
	"  transfers all                      Each transfer with its packet counters\n" +
	"\n" +
	"Network\n" +
	"  status                             State of the client: peers, blockchain, transfers, addresses\n" +
	"  peers                              Peer list\n" +
	"  peer <peer>                        One peer with its connections\n" +
	"  net                                Listen addresses and network adapters\n" +
	"  chat <peer> <text>                 Send a text to a peer\n" +
	"\n" +
	"Debug\n" +
	"  debug key                          Own key pair. Prints the private key\n" +
	"  debug key new                      Create a key pair and print it\n" +
	"  debug connect <peer>               Connect to a peer through a lookup of its Peer ID\n" +
	"  debug find blockchain <peer>       Peers that store a blockchain\n" +
	"  debug find keyword <text>          Peers that announced a keyword\n" +
	"  debug index <text>                 Search the local search index\n" +
	"  debug watch searches on|off        Print all outgoing DHT searches\n" +
	"  debug watch incoming on|off        Print all incoming information requests\n" +
	"  debug watch <hash>                 Print packets and requests for a hash; again to stop\n" +
	"  debug bucket refresh on|off        Refresh of the buckets of the routing table\n" +
	"  debug block <peer> <n> [chain]     Get block n from a peer, of its blockchain or of the chain\n" +
	"  debug probe <peer> <file hash>     Compare a remote file with the local one\n" +
	"  debug hash <text>                  blake3 hash of the text\n" +
	"  debug log file|console|both|none   Where error messages go\n" +
	"\n" +
	"  help                               This list\n" +
	"  exit                               Exit\n" +
	"\n" +
	"<peer> and [chain] are a Peer ID, or its first characters if they name one peer of the peer list.\n"

// newConsole returns a console that writes to the output with the style. A console with a prompt writes through it, see terminalWriter.
func newConsole(backend *core.Backend, output io.Writer, style consoleStyle) (c *console) {
	c = &console{backend: backend, output: output, style: style, monitored: make(map[string]struct{})}

	if style.prompt {
		c.terminal = &terminalWriter{writer: output, prompt: c.colour(colourCyan, strings.TrimSuffix(promptText, " ")) + " "}
		c.output = c.terminal
	}

	return c
}

// textHelp returns the text of the command help, with the names of its groups in bold.
func (c *console) textHelp() (text string) {
	for _, line := range strings.SplitAfter(helpAll, "\n") {
		if name := strings.TrimSuffix(line, "\n"); name != "" && !strings.Contains(name, " ") {
			line = c.colour(colourBold, name) + "\n"
		}
		text += line
	}

	return text
}

// commandArgument returns the command of a line of input and its argument: the text after the command, as it was entered, without the spaces around it.
// The command is the longest one that the line starts with, without regard to case. It is empty for a line that starts with no command: the argument is the line then.
func commandArgument(line string) (command, argument string) {
	line = strings.TrimSpace(line)

	for name := range commands {
		if len(name) > len(command) && len(line) >= len(name) && strings.EqualFold(line[:len(name)], name) && (len(line) == len(name) || line[len(name)] == ' ') {
			command = name
		}
	}

	return command, strings.TrimSpace(line[len(command):])
}

// usage prints the arguments that the command takes.
func (c *console) usage(command string) {
	fmt.Fprintf(c.output, "Usage: %s\n", commands[command])
}

// argumentOnOff returns whether the argument is on or off.
func argumentOnOff(argument string) (on, valid bool) {
	switch strings.ToLower(argument) {
	case "on":
		return true, true
	case "off":
		return false, true
	}

	return false, false
}

// textPeerShort returns the Peer ID in its short form: its first 8 characters, and the sign that it is cut.
func (c *console) textPeerShort(publicKey ed25519.PublicKey) string {
	return hex.EncodeToString(publicKey)[:8] + c.glyph("…", "..")
}

// peerArgumentList is the highest count of peers that are listed for an argument that names several peers.
const peerArgumentList = 4

// peerArgument returns the public key that an argument of a command names: the argument is a Peer ID, or the first characters of the Peer ID of exactly one of the peers.
// An argument that names no peer or several of them is answered with a message.
func (c *console) peerArgument(argument string, peers []*core.PeerInfo) (publicKey ed25519.PublicKey, valid bool) {
	if publicKey, err := core.PublicKeyFromPeerID(argument); err == nil {
		return publicKey, true
	}

	argument = strings.ToLower(argument)

	if strings.Trim(argument, "0123456789abcdef") != "" {
		fmt.Fprintf(c.output, "%s: a Peer ID is hex-encoded and 64 characters long. Its first characters name a peer of the peer list.\n", c.colour(colourRed, "'"+argument+"' is no Peer ID"))
		return nil, false
	}

	var matches []ed25519.PublicKey
	for _, peer := range peers {
		if strings.HasPrefix(hex.EncodeToString(peer.PublicKey), argument) {
			matches = append(matches, peer.PublicKey)
		}
	}

	switch len(matches) {
	case 0:
		fmt.Fprintf(c.output, "%s has a Peer ID that starts with '%s'.\n", c.colour(colourRed, "No peer of the peer list"), argument)
		return nil, false

	case 1:
		return matches[0], true
	}

	slices.SortFunc(matches, func(a, b ed25519.PublicKey) int { return strings.Compare(string(a), string(b)) })

	var list []string
	for _, match := range matches[:min(len(matches), peerArgumentList)] {
		list = append(list, c.textPeerShort(match))
	}
	if len(matches) > peerArgumentList {
		list = append(list, fmt.Sprintf("and %d more", len(matches)-peerArgumentList))
	}

	fmt.Fprintf(c.output, "%s of the peer list: %s. Enter more characters.\n", c.colour(colourRed, fmt.Sprintf("'%s' names %d peers", argument, len(matches))), strings.Join(list, ", "))
	return nil, false
}

// textListening returns what the client listens on as text: the UDP ports of its listen addresses, and the IP versions that it listens on.
func textListening(ports []int, featureSupport byte) (text string) {
	if len(ports) == 0 {
		return "no network"
	}

	ports = slices.Compact(slices.Sorted(slices.Values(ports)))

	text = "UDP port "
	if len(ports) > 1 {
		text = "UDP ports "
	}
	for n, port := range ports {
		if n > 0 {
			text += ", "
		}
		text += strconv.Itoa(port)
	}

	ipv4, ipv6 := featureSupport&(1<<protocol.FeatureIPv4Listen) > 0, featureSupport&(1<<protocol.FeatureIPv6Listen) > 0

	switch {
	case ipv4 && ipv6:
		text += ", IPv4 and IPv6"
	case ipv4:
		text += ", IPv4"
	case ipv6:
		text += ", IPv6"
	}

	return text
}

// listenPorts returns the UDP ports of the listen addresses of the client.
func listenPorts(backend *core.Backend) (ports []int) {
	for _, network := range append(backend.GetNetworks(4), backend.GetNetworks(6)...) {
		address, _, _, _, _ := network.GetListen()
		ports = append(ports, address.Port)
	}

	return ports
}

// downloadFolderPath returns the path of the download folder as the console prints it: the absolute path.
func downloadFolderPath(folder string) string {
	if path, err := filepath.Abs(folder); err == nil {
		return path
	}

	return folder
}

// start prints the text at the start of a console: the version of the client, its Peer ID, what it listens on, its download folder, the first commands, and the peers if there are any.
func (c *console) start() {
	text := fmt.Sprintf("%s  %s\n", appName, core.Version)
	text += fmt.Sprintf("Peer ID    %s\n", hex.EncodeToString(c.backend.SelfPublicKey()))
	text += fmt.Sprintf("Listening  %s\n", textListening(listenPorts(c.backend), c.backend.FeatureSupport()))
	text += fmt.Sprintf("Downloads  %s\n\n", downloadFolderPath(config.DownloadFolder))
	text += helpStart + "\n"

	if count := c.backend.PeerlistCount(); count == 1 {
		text += c.colour(colourGreen, "Connected") + " to 1 peer.\n"
	} else if count > 1 {
		text += fmt.Sprintf("%s to %d peers.\n", c.colour(colourGreen, "Connected"), count)
	}

	fmt.Fprint(c.output, text)
}

// connected is done once the line about the first peer is printed, see filterNewPeer.
var connected sync.Once

// filterNewPeer prints a line when the first peer is added to the peer list: the client is connected to the network. It is printed once, to every console.
func filterNewPeer(peer *core.PeerInfo, connection *core.Connection) {
	connected.Do(func() {
		fmt.Fprintf(peer.Backend.Stdout, "Connected to the first peer.\n")
	})
}
