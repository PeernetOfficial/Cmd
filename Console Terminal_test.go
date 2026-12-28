/*
File Name:  Console Terminal_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
)

// testConsoleStyle returns a console with the style and without a backend that writes to the buffer.
func testConsoleStyle(style consoleStyle) (c *console, output *bytes.Buffer) {
	output = &bytes.Buffer{}

	return newConsole(nil, output, style), output
}

// TestConsoleStyle tests the texts of a console with each style: colour as ANSI escape sequences around a text, Unicode characters or the ASCII characters in their place.
func TestConsoleStyle(t *testing.T) {
	key := testPeerID([]byte{0x4a, 0x93, 0xe8, 0x1d, 0x3a}, 0x11)

	plain, _ := testConsoleStyle(consoleStyle{})
	colour, _ := testConsoleStyle(consoleStyle{colour: true})
	glyphs, _ := testConsoleStyle(consoleStyle{glyphs: true})
	both, _ := testConsoleStyle(consoleStyle{colour: true, glyphs: true})

	tests := []struct {
		name                        string
		text                        func(c *console) string
		plain, colour, glyphs, both string
	}{
		{"red", func(c *console) string { return c.colour(colourRed, "text") }, "text", "\x1b[31mtext\x1b[0m", "text", "\x1b[31mtext\x1b[0m"},
		{"bold", func(c *console) string { return c.colour(colourBold, "Files") }, "Files", "\x1b[1mFiles\x1b[0m", "Files", "\x1b[1mFiles\x1b[0m"},
		{"no text", func(c *console) string { return c.colour(colourGreen, "") }, "", "", "", ""},
		{"glyph", func(c *console) string { return c.glyph("→", "->") }, "->", "->", "→", "→"},
		{"none", func(c *console) string { return c.textNone() }, "-", "-", "—", "—"},
		{"peer", func(c *console) string { return c.textPeerShort(key) }, "4a93e81d..", "4a93e81d..", "4a93e81d…", "4a93e81d…"},
		{"bar 0", func(c *console) string { return c.textBar(0, 10) }, "----------", "\x1b[90m----------\x1b[0m", "░░░░░░░░░░", "\x1b[90m░░░░░░░░░░\x1b[0m"},
		{"bar 9.9", func(c *console) string { return c.textBar(9.9, 10) }, "----------", "\x1b[90m----------\x1b[0m", "░░░░░░░░░░", "\x1b[90m░░░░░░░░░░\x1b[0m"},
		{"bar 10", func(c *console) string { return c.textBar(10, 10) }, "#---------", "\x1b[32m#\x1b[0m\x1b[90m---------\x1b[0m", "█░░░░░░░░░", "\x1b[32m█\x1b[0m\x1b[90m░░░░░░░░░\x1b[0m"},
		{"bar 47", func(c *console) string { return c.textBar(47, 20) }, "#########-----------", "\x1b[32m#########\x1b[0m\x1b[90m-----------\x1b[0m", "█████████░░░░░░░░░░░", "\x1b[32m█████████\x1b[0m\x1b[90m░░░░░░░░░░░\x1b[0m"},
		{"bar 99.9", func(c *console) string { return c.textBar(99.9, 4) }, "###-", "\x1b[32m###\x1b[0m\x1b[90m-\x1b[0m", "███░", "\x1b[32m███\x1b[0m\x1b[90m░\x1b[0m"},
		{"bar 100", func(c *console) string { return c.textBar(100, 4) }, "####", "\x1b[32m####\x1b[0m", "████", "\x1b[32m████\x1b[0m"},
		{"bar 250", func(c *console) string { return c.textBar(250, 4) }, "####", "\x1b[32m####\x1b[0m", "████", "\x1b[32m████\x1b[0m"},
		{"bar -50", func(c *console) string { return c.textBar(-50, 4) }, "----", "\x1b[90m----\x1b[0m", "░░░░", "\x1b[90m░░░░\x1b[0m"},
	}

	for _, test := range tests {
		for n, c := range []*console{plain, colour, glyphs, both} {
			if text, expected := test.text(c), []string{test.plain, test.colour, test.glyphs, test.both}[n]; text != expected {
				t.Errorf("%s, style %+v: %q, expected %q", test.name, c.style, text, expected)
			}
		}
	}
}

// TestTextPad tests the spaces that fill a text up to a width: the width counts characters.
func TestTextPad(t *testing.T) {
	tests := []struct {
		text        string
		width       int
		right, left string
	}{
		{"", 0, "", ""},
		{"", 3, "   ", "   "},
		{"ab", 5, "ab   ", "   ab"},
		{"abcde", 5, "abcde", "abcde"},
		{"abcdef", 5, "abcdef", "abcdef"},
		{"4a93e81d…", 10, "4a93e81d… ", " 4a93e81d…"},
		{"—", 3, "—  ", "  —"},
		{"Straße", 7, "Straße ", " Straße"},
	}

	for _, test := range tests {
		if right, left := textPad(test.text, test.width), textPadLeft(test.text, test.width); right != test.right || left != test.left {
			t.Errorf("%q to %d: %q and %q, expected %q and %q", test.text, test.width, right, left, test.right, test.left)
		}
	}
}

// TestLocaleUTF8 tests whether the locale of an environment has the character set UTF-8: the first of LC_ALL, LC_CTYPE and LANG that is set decides.
func TestLocaleUTF8(t *testing.T) {
	tests := []struct {
		all, ctype, lang string
		expected         bool
	}{
		{"", "", "", false},
		{"", "", "en_US.UTF-8", true},
		{"", "", "en_US.utf8", true},
		{"", "", "C.UTF-8", true},
		{"", "", "C", false},
		{"", "", "POSIX", false},
		{"", "", "de_DE.ISO-8859-1", false},
		{"", "de_DE.UTF-8", "C", true},
		{"", "C", "en_US.UTF-8", false},
		{"C", "en_US.UTF-8", "en_US.UTF-8", false},
		{"en_US.UTF-8", "C", "C", true},
	}

	for _, test := range tests {
		getenv := func(name string) string {
			return map[string]string{"LC_ALL": test.all, "LC_CTYPE": test.ctype, "LANG": test.lang}[name]
		}

		if result := localeUTF8(getenv); result != test.expected {
			t.Errorf("LC_ALL %q LC_CTYPE %q LANG %q: %t, expected %t", test.all, test.ctype, test.lang, result, test.expected)
		}
	}
}

// TestTerminalStyleFile tests the style of a console whose output is a file: plain text without a prompt.
func TestTerminalStyleFile(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "output.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	if style := terminalStyle(file, file); style != (consoleStyle{}) {
		t.Errorf("style of a file: %+v", style)
	}
	if terminalInput(file) {
		t.Errorf("a file is a terminal as input")
	}
}

// TestTextHelp tests the text of the command help: the text of every command, with the names of the groups in bold on a console with colour.
func TestTextHelp(t *testing.T) {
	plain, _ := testConsoleStyle(consoleStyle{glyphs: true})
	if text := plain.textHelp(); text != helpAll {
		t.Errorf("help without colour: %q", text)
	}

	colour, _ := testConsoleStyle(consoleStyle{colour: true})
	text := colour.textHelp()

	for _, group := range []string{"Files", "Network", "Debug"} {
		if !strings.Contains(text, "\x1b[1m"+group+"\x1b[0m\n  ") {
			t.Errorf("help with colour: the group %s is not bold", group)
		}
	}
	if strings.Count(text, "\x1b[") != 6 {
		t.Errorf("help with colour: %d escape sequences, expected 6", strings.Count(text, "\x1b["))
	}
	if stripped := strings.NewReplacer("\x1b[1m", "", "\x1b[0m", "").Replace(text); stripped != helpAll {
		t.Errorf("help with colour, without the escape sequences: %q", stripped)
	}
}

// TestTerminalWriter tests the output of a console with a prompt. The prompt after output has an empty line above it.
// Output that is written while the prompt stands replaces its line, and the empty line and the prompt are printed again once that output has ended its line.
// Further output at the prompt starts on that empty line. Output after a line of input was entered is written as it is.
func TestTerminalWriter(t *testing.T) {
	var output bytes.Buffer
	terminal := &terminalWriter{writer: &output, prompt: "> "}

	step := func(name, expected string, action func()) {
		t.Helper()
		output.Reset()
		action()

		if output.String() != expected {
			t.Errorf("%s: %q, expected %q", name, output.String(), expected)
		}
	}

	write := func(text string) func() {
		return func() {
			if n, err := fmt.Fprint(terminal, text); n != len(text) || err != nil {
				t.Errorf("write of %q: %d bytes, error %v", text, n, err)
			}
		}
	}

	// The sequences at the prompt: the line of the prompt is cleared, and with an empty line that was added above it the cursor moves up to it.
	const replace, replaceUp = "\r\x1b[K", "\r\x1b[K\x1b[A"

	step("prompt without output before it", "> ", terminal.promptShow)
	terminal.entered()

	step("output before the prompt", "start\n", write("start\n"))
	step("prompt", "\n> ", terminal.promptShow)
	step("prompt again", "", terminal.promptShow)
	step("empty write at the prompt", "", write(""))

	// The empty line above the prompt is the end of the output of the command: output at the prompt starts below it. Further output starts on the empty line that was added.
	step("line at the prompt", replace+"line 1\n\n> ", write("line 1\n"))
	step("lines at the prompt", replaceUp+"line 2\nline 3\n\n> ", write("line 2\nline 3\n"))
	step("part of a line at the prompt", replaceUp+"part", write("part"))
	step("further part", " more", write(" more"))
	step("prompt while a line is open", "> ", terminal.promptShow)
	step("line after it", replace+"line 4\n\n> ", write("line 4\n"))
	step("part of a line at the prompt", replaceUp+"part", write("part"))
	step("end of the line", " end\n\n> ", write(" end\n"))
	step("line and part of a line at the prompt", replaceUp+"line 5\npart", write("line 5\npart"))
	step("line and part of a line", " end\nline 6\npart", write(" end\nline 6\npart"))
	step("end of the line", " end\n\n> ", write(" end\n"))

	// Output at the prompt that ends with an empty line: none is added, and further output starts below it.
	step("lines at the prompt, the last one empty", replaceUp+"line 7\n\n> ", write("line 7\n\n"))
	step("line after them", replace+"line 8\n\n> ", write("line 8\n"))
	step("empty line at the prompt", replaceUp+"\n> ", write("\n"))
	step("line after it", replace+"line 9\n\n> ", write("line 9\n"))
	step("line at the prompt", replaceUp+"line 10\n\n> ", write("line 10\n"))
	step("empty line after it, as a write of its own", replaceUp+"\n> ", write("\n"))
	step("line after it", replace+"line 10b\n\n> ", write("line 10b\n"))

	terminal.entered()
	step("output of a command", "Usage: status\n", write("Usage: status\n"))
	step("part of a line of a command", "part", write("part"))
	step("more output of a command", " end\nline\n", write(" end\nline\n"))
	step("empty write", "", write(""))
	step("prompt after the command", "\n> ", terminal.promptShow)
	step("line at the prompt", replace+"line 11\n\n> ", write("line 11\n"))
	step("line after it", replaceUp+"line 12\n\n> ", write("line 12\n"))

	// A line of input without output: the prompt stands below it, and output at the prompt replaces it.
	terminal.entered()
	step("no output of a command, prompt", "> ", terminal.promptShow)
	step("line at the prompt", replace+"line 13\n\n> ", write("line 13\n"))

	terminal.entered()
	step("no output of a command, prompt", "> ", terminal.promptShow)

	step("part of a line at the prompt", replace+"part", write("part"))
	terminal.entered()
	step("its end after a line was entered", " end\n", write(" end\n"))
	step("prompt", "\n> ", terminal.promptShow)

	// Output of a command that ends with an empty line, in one write and in two: the prompt stands below it.
	terminal.entered()
	step("output with an empty line at its end", "table\n\n", write("table\n\n"))
	step("prompt", "> ", terminal.promptShow)
	step("line at the prompt", replace+"line 14\n\n> ", write("line 14\n"))

	terminal.entered()
	step("output", "table\n", write("table\n"))
	step("empty line", "\n", write("\n"))
	step("prompt", "> ", terminal.promptShow)

	// The output before a line of input does not count for the one after it.
	terminal.entered()
	step("output of one empty line", "\n", write("\n"))
	step("prompt", "\n> ", terminal.promptShow)

	terminal.entered()
	step("output of one character", "x", write("x"))
	step("end of its line", "\n", write("\n"))
	step("prompt", "\n> ", terminal.promptShow)
}

// testConsoleLoop runs the console with the style on the lines of input and returns its output: the text of each step. A step is the output up to the point where the console waits for input.
// After the input the text is written to the console from outside, as a command does that runs on.
func testConsoleLoop(t *testing.T, style consoleStyle, input, outside string) (text string) {
	synctest.Test(t, func(t *testing.T) {
		c, output := testConsoleStyle(style)
		terminate := make(chan struct{})

		ended := make(chan struct{})
		go func() {
			c.loop(strings.NewReader(input), terminate)
			close(ended)
		}()

		synctest.Wait()
		fmt.Fprint(c.output, outside)

		close(terminate)
		<-ended

		text = output.String()
	})

	return text
}

// TestConsoleLoop tests the input and output of a console, with and without a prompt.
func TestConsoleLoop(t *testing.T) {
	input := "frobnicate\n\nstatus now\n"

	if text, expected := testConsoleLoop(t, consoleStyle{}, input, "Download ended.\n"), "Unknown command 'frobnicate'. help lists the commands.\nUsage: status\nDownload ended.\n"; text != expected {
		t.Errorf("console without a prompt: %q, expected %q", text, expected)
	}

	// The prompt after the output of a command has an empty line above it, and the one after a line without a command has none.
	expected := "> Unknown command 'frobnicate'. help lists the commands.\n\n> > Usage: status\n\n> \r\x1b[KDownload ended.\n\n> "
	if text := testConsoleLoop(t, consoleStyle{prompt: true}, input, "Download ended.\n"); text != expected {
		t.Errorf("console with a prompt: %q, expected %q", text, expected)
	}

	expected = "\x1b[36m>\x1b[0m \x1b[31mUnknown command\x1b[0m 'frobnicate'. help lists the commands.\n\n\x1b[36m>\x1b[0m \r\x1b[KDownload ended.\n\n\x1b[36m>\x1b[0m "
	if text := testConsoleLoop(t, consoleStyle{prompt: true, colour: true}, "frobnicate\n", "Download ended.\n"); text != expected {
		t.Errorf("console with a prompt and colour: %q, expected %q", text, expected)
	}
}
