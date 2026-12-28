//go:build !windows

/*
File Name:  Console Terminal Unix.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import "os"

// terminalOutput returns whether the file is a terminal that takes ANSI escape sequences: a character device, unless the environment variable TERM names a terminal without them.
// It shows Unicode characters if the locale has the character set UTF-8.
func terminalOutput(file *os.File) (terminal, unicode bool) {
	if !terminalInput(file) || os.Getenv("TERM") == "dumb" {
		return false, false
	}

	return true, localeUTF8(os.Getenv)
}

// terminalInput returns whether the file is a terminal: a character device.
func terminalInput(file *os.File) bool {
	info, err := file.Stat()

	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
