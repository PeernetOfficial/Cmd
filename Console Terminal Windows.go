//go:build windows

/*
File Name:  Console Terminal Windows.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// terminalOutput returns whether the file is a console that takes ANSI escape sequences: it switches the processing of them on, which a console of Windows has off at its start.
// A console of Windows shows Unicode characters.
func terminalOutput(file *os.File) (terminal, unicode bool) {
	handle := windows.Handle(file.Fd())

	var mode uint32
	if windows.GetConsoleMode(handle, &mode) != nil {
		return false, false
	}

	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING == 0 && windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) != nil {
		return false, false
	}

	return true, true
}

// terminalInput returns whether the file is a console.
func terminalInput(file *os.File) bool {
	var mode uint32

	return windows.GetConsoleMode(windows.Handle(file.Fd()), &mode) == nil
}
