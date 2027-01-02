/*
File Name:  Command Line_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/PeernetOfficial/core"
)

// TestProxyAddress checks the text that the command status prints for the setting Proxy: the host and port of the proxy, without the username and password.
func TestProxyAddress(t *testing.T) {
	tests := []struct {
		setting  string
		expected string
	}{
		{"", ""},
		{"socks5://127.0.0.1:1080", "127.0.0.1:1080"},
		{"socks5://proxy.example:1080", "proxy.example:1080"},
		{"socks5://[2001:db8::1]:1080", "[2001:db8::1]:1080"},
		{"socks5://user:secret@proxy.example:1080", "proxy.example:1080"},
		{"socks5://us%40er:***@127.0.0.1:1080", "127.0.0.1:1080"},
		{"socks5://user:secret@%zz:1080", ""},
	}

	for _, test := range tests {
		if address := proxyAddress(test.setting); address != test.expected {
			t.Errorf("%q: address %q, expected %q", test.setting, address, test.expected)
		}
	}
}

// TestCommandArgument tests the command and the argument of a line of input: the command is the longest one that the line starts with, in any case,
// and the argument is the text after it as it was entered. A line that starts with no command has none.
func TestCommandArgument(t *testing.T) {
	tests := []struct {
		line, command, argument string
	}{
		{"download peer://AB/1/Folder/File Name.txt", "download", "peer://AB/1/Folder/File Name.txt"},
		{"DOWNLOAD   peer://ab/0/id  ", "download", "peer://ab/0/id"},
		{"download ", "download", ""},
		{"download", "download", ""},
		{"  download  x", "download", "x"},
		{"downloads x", "", "downloads x"},
		{`upload C:\My Files\Report 2026.PDF`, "upload", `C:\My Files\Report 2026.PDF`},
		{"Upload   /home/user/a file  ", "upload", "/home/user/a file"},
		{"search Zebrafish Handbook 2026", "search", "Zebrafish Handbook 2026"},
		{"SEARCH   Straße  ", "search", "Straße"},
		{"search", "search", ""},
		{"searches X", "", "searches X"},
		{"Peers", "peers", ""},
		{"peer list", "peer", "list"},
		{"peer 4a93", "peer", "4a93"},
		{"transfer list", "", "transfer list"},
		{"transfers", "transfers", ""},
		{"transfers all", "transfers all", ""},
		{" Transfers ALL ", "transfers all", ""},
		{"transfers allx", "transfers", "allx"},
		{"status", "status", ""},
		{"status now", "status", "now"},
		{"chat 4a93 Hello  World", "chat", "4a93 Hello  World"},
		{"debug key", "debug key", ""},
		{"Debug Key New", "debug key new", ""},
		{"debug key newer", "debug key", "newer"},
		{"debug watch searches ON", "debug watch searches", "ON"},
		{"debug watch incoming off", "debug watch incoming", "off"},
		{"debug watch AB12", "debug watch", "AB12"},
		{"debug watch searching", "debug watch", "searching"},
		{"debug", "", "debug"},
		{"debug  key", "", "debug  key"},
		{"?", "?", ""},
		{"??", "", "??"},
		{"help", "help", ""},
		{"exit", "exit", ""},
		{"frobnicate", "", "frobnicate"},
		{"Straße", "", "Straße"},
		{"", "", ""},
		{"   ", "", ""},
	}

	for _, test := range tests {
		if command, argument := commandArgument(test.line); command != test.command || argument != test.argument {
			t.Errorf("line %q: command %q argument %q, expected %q and %q", test.line, command, argument, test.command, test.argument)
		}
	}
}

// TestCommandsHelp tests that the command help lists each command of the console once, with the arguments that the console names for it, and that the text of the start lists commands of the console.
func TestCommandsHelp(t *testing.T) {
	listed := make(map[string]int)

	for _, line := range strings.Split(helpAll, "\n") {
		if !strings.HasPrefix(line, "  ") {
			continue
		}

		usage, _, found := strings.Cut(strings.TrimPrefix(line, "  "), "  ")
		if !found {
			t.Errorf("help: the line %q has no description", line)
		}

		command, _ := commandArgument(usage)
		if command == "" || commands[command] != usage {
			t.Errorf("help: the line %q names no command with its arguments: command %q with %q", line, command, commands[command])
		}
		listed[command]++
	}

	for command := range commands {
		if command != "?" && listed[command] != 1 {
			t.Errorf("help: the command %q is listed %d times", command, listed[command])
		}
	}

	for _, line := range strings.Split(strings.TrimSuffix(helpStart, "\n"), "\n") {
		if line == "" {
			continue
		}

		usage, _, _ := strings.Cut(strings.TrimPrefix(line, "  "), "  ")
		if command, _ := commandArgument(usage); !strings.HasPrefix(line, "  ") || command == "" || commands[command] != usage {
			t.Errorf("start: the line %q names no command with its arguments", line)
		}
	}
}

// testConsole returns a console without a backend that writes to the buffer.
func testConsole() (c *console, output *bytes.Buffer) {
	output = &bytes.Buffer{}

	return newConsole(nil, output, consoleStyle{}), output
}

// TestConsoleCommandInput tests the lines that the console answers before it executes a command: a line without a command, a command that lacks its argument, and one that takes none and got one.
func TestConsoleCommandInput(t *testing.T) {
	tests := []struct {
		line, expected string
	}{
		{"", ""},
		{"   ", ""},
		{"frobnicate", "Unknown command 'frobnicate'. help lists the commands.\n"},
		{"transfer list", "Unknown command 'transfer list'. help lists the commands.\n"},
		{"net list", "Usage: net\n"},
		{"transfers running", "Usage: transfers\n"},
		{"transfers all files", "Usage: transfers all\n"},
		{"peer", "Usage: peer <peer>\n"},
		{"  Get Block ", "Unknown command 'Get Block'. help lists the commands.\n"},
		{"download", "Usage: download <n | URI>\n"},
		{"upload", "Usage: upload <path>\n"},
		{`upload ""`, "Usage: upload <path>\n"},
		{"search ", "Usage: search <text>\n"},
		{"chat", "Usage: chat <peer> <text>\n"},
		{"chat 4a93", "Usage: chat <peer> <text>\n"},
		{"chat 4a93 " + strings.Repeat("x", 1165), "The text is too long. It has 1165 bytes, a chat takes up to 1164.\n"},
		{"chat 4a93 " + strings.Repeat("ß", 583), "The text is too long. It has 1166 bytes, a chat takes up to 1164.\n"},
		{"status now", "Usage: status\n"},
		{"peers all", "Usage: peers\n"},
		{"exit now", "Usage: exit\n"},
		{"help me", "Usage: help\n"},
		{"debug key newer", "Usage: debug key\n"},
		{"debug watch searches", "Usage: debug watch searches on|off\n"},
		{"debug watch searches 1", "Usage: debug watch searches on|off\n"},
		{"debug watch incoming yes", "Usage: debug watch incoming on|off\n"},
		{"debug bucket refresh", "Usage: debug bucket refresh on|off\n"},
		{"debug bucket refresh 0", "Usage: debug bucket refresh on|off\n"},
		{"debug log", "Usage: debug log file|console|both|none\n"},
		{"debug log 2", "Usage: debug log file|console|both|none\n"},
		{"debug block 4a93", "Usage: debug block <peer> <n> [chain]\n"},
		{"debug block 4a93 1 4a93 4a93", "Usage: debug block <peer> <n> [chain]\n"},
		{"debug probe 4a93", "Usage: debug probe <peer> <file hash>\n"},
		{"debug watch xyz", "Invalid hash. Hex-encoded 64 character hash expected.\n"},
		{"debug watch 4a93", "Invalid hash. Hex-encoded 64 character hash expected.\n"},
		{"download http://example.com/file", "Invalid URI: URI: invalid Peer ID\n"},
		{"help", helpAll},
		{"?", helpAll},
		{"HELP", helpAll},
		{"debug hash Zebrafish handbook", "blake3 hash: " + hex.EncodeToString(core.Data2Hash([]byte("Zebrafish handbook"))) + "\n"},
	}

	for _, test := range tests {
		c, output := testConsole()
		c.command(test.line)

		if output.String() != test.expected {
			t.Errorf("line %q: output %q, expected %q", test.line, output.String(), test.expected)
		}
	}
}

// TestArgumentOnOff tests the argument of the commands that switch something on or off.
func TestArgumentOnOff(t *testing.T) {
	tests := []struct {
		argument  string
		on, valid bool
	}{
		{"on", true, true},
		{"ON", true, true},
		{"off", false, true},
		{"Off", false, true},
		{"", false, false},
		{"1", false, false},
		{"0", false, false},
		{"on off", false, false},
		{"onn", false, false},
	}

	for _, test := range tests {
		if on, valid := argumentOnOff(test.argument); on != test.on || valid != test.valid {
			t.Errorf("argument %q: on %t valid %t, expected %t and %t", test.argument, on, valid, test.on, test.valid)
		}
	}
}

// testPeerID returns a public key of 32 bytes that starts with the bytes and is filled with the byte.
func testPeerID(start []byte, fill byte) (publicKey ed25519.PublicKey) {
	publicKey = bytes.Repeat([]byte{fill}, ed25519.PublicKeySize)
	copy(publicKey, start)

	return publicKey
}

// TestPeerArgument tests the argument of a command that names a peer: a Peer ID names the peer, whether it is in the peer list or not,
// and the first characters of a Peer ID name the one peer of the peer list whose Peer ID starts with them. Any other argument is answered with a message.
// The first characters may have the end of the short form of a Peer ID as the console prints it, see textPeerShort: it is copied from the output with it.
func TestPeerArgument(t *testing.T) {
	keys := []ed25519.PublicKey{
		testPeerID([]byte{0x4a, 0x93, 0xe8}, 0x11),
		testPeerID([]byte{0x4a, 0x93, 0x0f}, 0x22),
		testPeerID([]byte{0x4a, 0x00}, 0x33),
		testPeerID([]byte{0x4a, 0x01}, 0x44),
		testPeerID([]byte{0x4a, 0x02}, 0x55),
		testPeerID([]byte{0x4a, 0x03}, 0x66),
		testPeerID([]byte{0xcf, 0xcc}, 0x77),
	}

	var peers []*core.PeerInfo
	for _, key := range []int{6, 3, 0, 5, 1, 4, 2} {
		peers = append(peers, &core.PeerInfo{PublicKey: keys[key]})
	}

	unknown := testPeerID([]byte{0xab}, 0x88)

	tests := []struct {
		argument string
		expected ed25519.PublicKey
		message  string
	}{
		{hex.EncodeToString(keys[0]), keys[0], ""},
		{strings.ToUpper(hex.EncodeToString(keys[6])), keys[6], ""},
		{hex.EncodeToString(unknown), unknown, ""},
		{"c", keys[6], ""},
		{"CFCC", keys[6], ""},
		{"4a93e", keys[0], ""},
		{"4A930", keys[1], ""},
		{"4a02", keys[4], ""},
		{hex.EncodeToString(keys[0])[:63], keys[0], ""},
		{"4a93", nil, "'4a93' names 2 peers of the peer list: 4a930f22.., 4a93e811... Enter more characters.\n"},
		{"4a0", nil, "'4a0' names 4 peers of the peer list: 4a003333.., 4a014444.., 4a025555.., 4a036666... Enter more characters.\n"},
		{"4A", nil, "'4a' names 6 peers of the peer list: 4a003333.., 4a014444.., 4a025555.., 4a036666.., and 2 more. Enter more characters.\n"},
		{"ab", nil, "No direct connection exists to a peer whose Peer ID starts with 'ab'.\n"},
		{"4a93e9", nil, "No direct connection exists to a peer whose Peer ID starts with '4a93e9'.\n"},
		{"93e8", nil, "No direct connection exists to a peer whose Peer ID starts with '93e8'.\n"},
		{hex.EncodeToString(unknown)[:63], nil, "No direct connection exists to a peer whose Peer ID starts with '" + hex.EncodeToString(unknown)[:63] + "'.\n"},
		{"list", nil, "'list' is no Peer ID: a Peer ID is hex-encoded and 64 characters long. Its first characters name a peer of the peer list.\n"},
		{"4a93e8g", nil, "'4a93e8g' is no Peer ID: a Peer ID is hex-encoded and 64 characters long. Its first characters name a peer of the peer list.\n"},
		{hex.EncodeToString(keys[0]) + "11", nil, "No direct connection exists to a peer whose Peer ID starts with '" + hex.EncodeToString(keys[0]) + "11'.\n"},

		// The short form of a Peer ID, with the Unicode character or with dots at its end.
		{"cfcc7777…", keys[6], ""},
		{"cfcc7777..", keys[6], ""},
		{"CFCC7777...", keys[6], ""},
		{"4a93e811…", keys[0], ""},
		{"c…", keys[6], ""},
		{hex.EncodeToString(keys[1]) + "…", keys[1], ""},
		{"4a93…", nil, "'4a93' names 2 peers of the peer list: 4a930f22.., 4a93e811... Enter more characters.\n"},
		{"ab..", nil, "No direct connection exists to a peer whose Peer ID starts with 'ab'.\n"},
		{hex.EncodeToString(unknown) + "..", unknown, ""},
		{hex.EncodeToString(unknown)[:63] + "..", nil, "No direct connection exists to a peer whose Peer ID starts with '" + hex.EncodeToString(unknown)[:63] + "'.\n"},
		{"…", nil, "'…' is no Peer ID: a Peer ID is hex-encoded and 64 characters long. Its first characters name a peer of the peer list.\n"},
		{"..", nil, "'..' is no Peer ID: a Peer ID is hex-encoded and 64 characters long. Its first characters name a peer of the peer list.\n"},
		{"cf…cc", nil, "'cf…cc' is no Peer ID: a Peer ID is hex-encoded and 64 characters long. Its first characters name a peer of the peer list.\n"},
		{"..cfcc", nil, "'..cfcc' is no Peer ID: a Peer ID is hex-encoded and 64 characters long. Its first characters name a peer of the peer list.\n"},
		{"LIST..", nil, "'list..' is no Peer ID: a Peer ID is hex-encoded and 64 characters long. Its first characters name a peer of the peer list.\n"},
	}

	for _, test := range tests {
		c, output := testConsole()
		publicKey, valid := c.peerArgument(test.argument, peers)

		if valid != (test.expected != nil) || !bytes.Equal(publicKey, test.expected) {
			t.Errorf("argument %q: public key %x valid %t, expected %x", test.argument, []byte(publicKey), valid, []byte(test.expected))
		}
		if output.String() != test.message {
			t.Errorf("argument %q: message %q, expected %q", test.argument, output.String(), test.message)
		}
	}

	// The end of the short form alone names no peer, also with one peer in the peer list.
	c, output := testConsole()
	if publicKey, valid := c.peerArgument("…", peers[:1]); valid || publicKey != nil || !strings.HasPrefix(output.String(), "'…' is no Peer ID: ") {
		t.Errorf("end of the short form with one peer: public key %x valid %t message %q", []byte(publicKey), valid, output.String())
	}

	// Without a peer list a Peer ID names its peer, and its first characters name none.
	c, output = testConsole()
	if publicKey, valid := c.peerArgument(hex.EncodeToString(unknown), nil); !valid || !publicKey.Equal(unknown) || output.Len() != 0 {
		t.Errorf("no peers: public key %x valid %t message %q", []byte(publicKey), valid, output.String())
	}
	if publicKey, valid := c.peerArgument("ab", nil); valid || publicKey != nil || output.String() != "No direct connection exists to a peer whose Peer ID starts with 'ab'.\n" {
		t.Errorf("no peers: public key %x valid %t message %q", []byte(publicKey), valid, output.String())
	}
}

// TestChatText tests the size of the text of a chat: a text of 1164 bytes is taken, which the console shows by looking for the peer that the command names.
// A longer text is answered with a message before that.
func TestChatText(t *testing.T) {
	tests := []struct {
		text     string
		expected string
	}{
		{"Hello  World", "No direct connection exists to a peer whose Peer ID starts with '4a93'.\n"},
		{strings.Repeat("x", 1164), "No direct connection exists to a peer whose Peer ID starts with '4a93'.\n"},
		{strings.Repeat("ß", 582), "No direct connection exists to a peer whose Peer ID starts with '4a93'.\n"},
		{strings.Repeat("x", 1165), "The text is too long. It has 1165 bytes, a chat takes up to 1164.\n"},
		{"x" + strings.Repeat("ß", 582), "The text is too long. It has 1165 bytes, a chat takes up to 1164.\n"},
	}

	for _, test := range tests {
		var output bytes.Buffer
		newConsole(&core.Backend{}, &output, consoleStyle{}).command("chat 4a93 " + test.text)

		if output.String() != test.expected {
			t.Errorf("text of %d bytes: output %q, expected %q", len(test.text), output.String(), test.expected)
		}
	}
}

// TestTextChat tests the line that the command chat prints for a text to a peer: that it was sent, or the reason why it was not.
func TestTextChat(t *testing.T) {
	publicKey := testPeerID([]byte{0x4a, 0x93, 0xe8}, 0x11)

	tests := []struct {
		reason        string
		plain, styled string
	}{
		{"", "Chat to 4a93e811..: sent.\n", "Chat to 4a93e811…: sent.\n"},
		{"The peer was not found.", "Chat to 4a93e811..: not sent. The peer was not found.\n", "Chat to 4a93e811…: \x1b[31mnot sent.\x1b[0m The peer was not found.\n"},
		{"No connection to the peer.", "Chat to 4a93e811..: not sent. No connection to the peer.\n", "Chat to 4a93e811…: \x1b[31mnot sent.\x1b[0m No connection to the peer.\n"},
	}

	for _, test := range tests {
		plain, _ := testConsoleStyle(consoleStyle{})
		styled, _ := testConsoleStyle(consoleStyle{colour: true, glyphs: true})

		if text := plain.textChat(publicKey, test.reason); text != test.plain {
			t.Errorf("reason %q: plain line %q, expected %q", test.reason, text, test.plain)
		}
		if text := styled.textChat(publicKey, test.reason); text != test.styled {
			t.Errorf("reason %q: line with colour and Unicode characters %q, expected %q", test.reason, text, test.styled)
		}
	}
}
