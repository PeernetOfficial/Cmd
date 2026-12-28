/*
File Name:  Console Terminal.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The output of a console on a terminal: a prompt, colour, and Unicode characters for bars, arrows and shortened text.
A console whose output is no terminal, like a connection to /console of the web API or a file that the output is redirected to, prints plain text in ASCII without a prompt.
*/

package main

import (
	"io"
	"os"
	"strings"
	"sync"
	"unicode/utf8"
)

// consoleStyle is what a console uses in its output.
type consoleStyle struct {
	colour bool // Colour and bold text, as ANSI escape sequences.
	glyphs bool // Unicode characters for bars, arrows and shortened text. ASCII characters stand in their place otherwise.
	prompt bool // A prompt in front of the input.
}

// terminalStyle returns what a console uses whose output and input are the files: all of it on a terminal, nothing of it otherwise.
// The prompt needs a terminal as input as well, which shows what is entered. Colour is not used if the environment variable NO_COLOR is set.
func terminalStyle(output, input *os.File) (style consoleStyle) {
	terminal, unicode := terminalOutput(output)
	if !terminal {
		return consoleStyle{}
	}

	return consoleStyle{colour: os.Getenv("NO_COLOR") == "", glyphs: unicode, prompt: terminalInput(input)}
}

// localeUTF8 returns whether the locale of the environment has the character set UTF-8. The locale is the first of the variables LC_ALL, LC_CTYPE and LANG that is set.
func localeUTF8(getenv func(name string) string) bool {
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if locale := strings.ToLower(getenv(name)); locale != "" {
			return strings.Contains(locale, "utf-8") || strings.Contains(locale, "utf8")
		}
	}

	return false
}

// The ANSI codes of the colours.
const (
	colourBold   = "1"
	colourRed    = "31"
	colourGreen  = "32"
	colourYellow = "33"
	colourCyan   = "36"
	colourGrey   = "90"
)

// colour returns the text in the colour if the console uses colour, and the text as it is otherwise.
func (c *console) colour(code, text string) string {
	if !c.style.colour || text == "" {
		return text
	}

	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// glyph returns the Unicode text if the console uses Unicode characters, and the ASCII text otherwise.
func (c *console) glyph(unicode, ascii string) string {
	if c.style.glyphs {
		return unicode
	}

	return ascii
}

// textNone returns the text that stands for a value that is not there.
func (c *console) textNone() string {
	return c.glyph("—", "-")
}

// textBar returns a bar of the width in characters, of which the part of the percent is filled.
func (c *console) textBar(percent float64, width int) string {
	filled := min(max(int(percent*float64(width)/100), 0), width)

	return c.colour(colourGreen, strings.Repeat(c.glyph("█", "#"), filled)) + c.colour(colourGrey, strings.Repeat(c.glyph("░", "-"), width-filled))
}

// textPad returns the text with spaces after it up to the width in characters.
func textPad(text string, width int) string {
	return text + strings.Repeat(" ", max(width-utf8.RuneCountInString(text), 0))
}

// textPadLeft returns the text with spaces in front of it up to the width in characters.
func textPadLeft(text string, width int) string {
	return strings.Repeat(" ", max(width-utf8.RuneCountInString(text), 0)) + text
}

// promptText is the prompt.
const promptText = "> "

// terminalWriter writes the output of a console to a terminal on which a prompt stands in front of the input.
// Output that is written while the prompt stands replaces the line of the prompt, and the prompt is printed again below it.
type terminalWriter struct {
	writer io.Writer
	prompt string // The prompt as it is printed.

	sync.Mutex
	state int // Where the prompt is, see the prompt states.
}

// The prompt states of a terminal.
const (
	promptNone     = iota // No prompt: a line of input was entered, and the output of its command follows.
	promptShown           // The prompt stands at the start of the line of the cursor.
	promptReplaced        // Output has replaced the prompt and has not ended its line. The prompt is printed again once it has.
)

// Write writes the output. The count that it returns is the one of the data.
func (terminal *terminalWriter) Write(data []byte) (n int, err error) {
	terminal.Lock()
	defer terminal.Unlock()

	text := string(data)
	ended := strings.HasSuffix(text, "\n")

	if terminal.state == promptShown {
		// Carriage return and Erase in Line: the line of the prompt is cleared.
		text = "\r\x1b[K" + text
		terminal.state = promptReplaced
	}

	if terminal.state == promptReplaced && ended {
		text += terminal.prompt
		terminal.state = promptShown
	}

	_, err = io.WriteString(terminal.writer, text)

	return len(data), err
}

// promptShow prints the prompt: the console waits for a line of input.
func (terminal *terminalWriter) promptShow() {
	terminal.Lock()
	defer terminal.Unlock()

	if terminal.state != promptShown {
		io.WriteString(terminal.writer, terminal.prompt)
		terminal.state = promptShown
	}
}

// entered is called when a line of input was entered: the terminal has moved the cursor to the start of the next line, which has no prompt.
func (terminal *terminalWriter) entered() {
	terminal.Lock()
	defer terminal.Unlock()

	terminal.state = promptNone
}
