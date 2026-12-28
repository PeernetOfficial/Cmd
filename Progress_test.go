/*
File Name:  Progress_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/blockchain"
)

// TestPercentOf tests the percent that a part is of a size.
func TestPercentOf(t *testing.T) {
	tests := []struct {
		part, size uint64
		expected   float64
	}{
		{0, 0, 100},
		{0, 1000, 0},
		{1, 1000, 0.1},
		{250, 1000, 25},
		{999, 1000, 99.9},
		{1000, 1000, 100},
		{1001, 1000, 100},
		{5, 0, 100},
		{1 << 62, 1 << 63, 50},
	}

	for _, test := range tests {
		if percent := percentOf(test.part, test.size); percent != test.expected {
			t.Errorf("%d of %d: %v, expected %v", test.part, test.size, percent, test.expected)
		}
	}
}

// TestTextRate tests the text of a speed.
func TestTextRate(t *testing.T) {
	tests := []struct {
		bytes    uint64
		elapsed  time.Duration
		expected string
	}{
		{1536000, 3 * time.Second, "500 KB/s"},
		{1000, 0, "0 B/s"},
		{1000, -time.Second, "0 B/s"},
		{0, time.Second, "0 B/s"},
		{1023, time.Second, "1023 B/s"},
		{1024, 2 * time.Second, "512 B/s"},
		{5 << 20, 500 * time.Millisecond, "10 MB/s"},
		{2516582, time.Second, "2.4 MB/s"},
	}

	for _, test := range tests {
		if text := textRate(test.bytes, test.elapsed); text != test.expected {
			t.Errorf("%d bytes in %s: %q, expected %q", test.bytes, test.elapsed, text, test.expected)
		}
	}
}

// TestTextDuration tests the text of a time that something took, and of a time that is left.
func TestTextDuration(t *testing.T) {
	tests := []struct {
		duration   time.Duration
		took, left string
	}{
		{-time.Second, "0.0s", "0s left"},
		{0, "0.0s", "0s left"},
		{time.Millisecond, "0.0s", "1s left"},
		{99 * time.Millisecond, "0.0s", "1s left"},
		{100 * time.Millisecond, "0.1s", "1s left"},
		{time.Second, "1.0s", "1s left"},
		{3449 * time.Millisecond, "3.4s", "4s left"},
		{9999 * time.Millisecond, "9.9s", "10s left"},
		{10 * time.Second, "10s", "10s left"},
		{59*time.Second + 999*time.Millisecond, "59s", "1m left"},
		{59 * time.Second, "59s", "59s left"},
		{time.Minute, "1m 0s", "1m left"},
		{time.Minute + time.Second, "1m 1s", "2m left"},
		{10*time.Minute + 12*time.Second, "10m 12s", "11m left"},
		{59 * time.Minute, "59m 0s", "59m left"},
		{59*time.Minute + 1*time.Second, "59m 1s", "1h 0m left"},
		{time.Hour, "1h 0m", "1h 0m left"},
		{2*time.Hour + 14*time.Minute + 59*time.Second, "2h 14m", "2h 15m left"},
		{24*time.Hour - time.Second, "23h 59m", "24h 0m left"},
		{24 * time.Hour, "1d 0h", "24h 0m left"},
		{76*time.Hour + 30*time.Minute, "3d 4h", "76h 30m left"},
	}

	for _, test := range tests {
		if took, left := textDuration(test.duration), textLeft(test.duration); took != test.took || left != test.left {
			t.Errorf("%s: %q and %q, expected %q and %q", test.duration, took, left, test.took, test.left)
		}
	}
}

// TestTextLeftOf tests the text of a time left that is computed: it is empty for a time of 1000 hours or more, and for one that is no number.
func TestTextLeftOf(t *testing.T) {
	tests := []struct {
		nanoseconds float64
		expected    string
	}{
		{0, "0s left"},
		{1, "1s left"},
		{float64(90 * time.Second), "2m left"},
		{float64(1000*time.Hour - time.Second), "1000h 0m left"},
		{float64(1000*time.Hour - time.Minute), "999h 59m left"},
		{float64(1000 * time.Hour), ""},
		{1e19, ""},
		{1e300, ""},
		{math.Inf(1), ""},
		{math.NaN(), ""},
	}

	for _, test := range tests {
		if text := textLeftOf(test.nanoseconds); text != test.expected {
			t.Errorf("%v nanoseconds: %q, expected %q", test.nanoseconds, text, test.expected)
		}
	}
}

// TestTextProgress tests the line of a download or an upload: the columns have the same place whatever they hold, and the name stands at the end.
func TestTextProgress(t *testing.T) {
	c, _ := testConsole()

	tests := []struct {
		command                       string
		percent                       float64
		done, rate, peers, left, name string
		expected                      string
	}{
		{"download", 10.9, "143 MB of 1.4 GB", "2.4 MB/s", "4 peers", "9m left", "Zebrafish handbook 2026 (scan).zip",
			"download   10%  ##------------------  143 MB of 1.4 GB      2.4 MB/s  4 peers   9m left     Zebrafish handbook 2026 (scan).zip\n"},
		{"download", 99.99, "1023 KB of 1023 KB", "1023 KB/s", "12 peers", "2h 5m left", "a",
			"download   99%  ###################-  1023 KB of 1023 KB   1023 KB/s  12 peers  2h 5m left  a\n"},
		{"download", 0, "0 B of 5 B", "0 B/s", "0 peers", "", "a b",
			"download    0%  --------------------  0 B of 5 B               0 B/s  0 peers" + strings.Repeat(" ", 15) + "a b\n"},
		{"download", 100, "1.4 GB in 10m 12s", "2.3 MB/s", "", "", "Zebrafish handbook 2026 (scan).zip",
			"download  100%  ####################  1.4 GB in 10m 12s     2.3 MB/s" + strings.Repeat(" ", 24) + "Zebrafish handbook 2026 (scan).zip\n"},
		{"upload", 47, "668 MB of 1.4 GB", "134 MB/s", "", "", "Straße 😂.zip",
			"upload     47%  #########-----------  668 MB of 1.4 GB      134 MB/s" + strings.Repeat(" ", 24) + "Straße 😂.zip\n"},
		{"upload", 100, "1.4 GB in 10s", "137 MB/s", "", "", "",
			"upload    100%  ####################  1.4 GB in 10s         137 MB/s" + strings.Repeat(" ", 24) + "\n"},
		{"download", 50, "1023 KB of 1023 KB", "1023 KB/s", "100 peers", "23h 59m left", "a",
			"download   50%  ##########----------  1023 KB of 1023 KB   1023 KB/s  100 peers  23h 59m left  a\n"},
	}

	for _, test := range tests {
		if text := c.textProgress(test.command, test.percent, test.done, test.rate, test.peers, test.left, test.name); text != test.expected {
			t.Errorf("line of %s at %v%%:\n%q, expected\n%q", test.command, test.percent, text, test.expected)
		}
	}

	// On a console with colour and Unicode characters the command and the bar have a colour.
	c, _ = testConsoleStyle(consoleStyle{colour: true, glyphs: true})

	expected := "\x1b[36mdownload\x1b[0m   25%  \x1b[32m█████\x1b[0m\x1b[90m░░░░░░░░░░░░░░░\x1b[0m  1 B of 4 B" + strings.Repeat(" ", 15) + "1 B/s  1 peer    3s left     a\n"
	if text := c.textProgress("download", 25, "1 B of 4 B", "1 B/s", "1 peer", "3s left", "a"); text != expected {
		t.Errorf("line with colour:\n%q, expected\n%q", text, expected)
	}

	expected = "\x1b[36mupload  \x1b[0m"
	if text := c.textCommand("upload"); text != expected {
		t.Errorf("command with colour: %q, expected %q", text, expected)
	}
}

// TestProgressDue tests when a line of progress is printed: at every further tenth of the percent below 100, and after a minute without a line.
func TestProgressDue(t *testing.T) {
	tests := []struct {
		tenth    int
		percent  float64
		since    time.Duration
		expected bool
	}{
		{0, 0, time.Second, false},
		{0, 9.99, 59 * time.Second, false},
		{0, 10, time.Second, true},
		{0, 35, time.Second, true},
		{1, 10, time.Second, false},
		{1, 19.9, time.Second, false},
		{1, 20, time.Second, true},
		{3, 34, 59*time.Second + 999*time.Millisecond, false},
		{3, 34, time.Minute, true},
		{3, 34, time.Hour, true},
		{8, 90, time.Second, true},
		{9, 99.9, time.Second, false},
		{9, 100, time.Second, false},
		{0, 100, time.Second, false},
		{9, 100, time.Minute, true},
		{10, 100, time.Minute, true},
		{5, 20, time.Second, false},
	}

	for _, test := range tests {
		if due := progressDue(test.tenth, test.percent, test.since); due != test.expected {
			t.Errorf("tenth %d, %v%%, %s since the last line: %t, expected %t", test.tenth, test.percent, test.since, due, test.expected)
		}
	}
}

// testProgress runs the lines of progress of a command for a file of the size in a synctest bubble and returns them.
// state returns what is done and the count of peers at a time after the start. The result arrives after the duration.
func testProgress(t *testing.T, command string, size uint64, duration time.Duration, state func(elapsed time.Duration) (done uint64, peers int)) (lines []string) {
	synctest.Test(t, func(t *testing.T) {
		c, output := testConsole()
		start := time.Now()

		ended := make(chan string, 1)
		go func() {
			time.Sleep(duration)
			ended <- "result"
		}()

		result := progressLines(c, command, "file.bin", size, func() (done uint64, peers int) { return state(time.Since(start)) }, ended)
		if result != "result" {
			t.Errorf("result of the lines of progress: %q", result)
		}

		if output.Len() > 0 {
			lines = strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
		}
	})

	return lines
}

// testProgressLine returns a line of progress of the file of the tests.
func testProgressLine(command string, percent int, bar, done, rate, peers, left string) string {
	columns := fmt.Sprintf("%-18s  %10s", done, rate)
	if peers != "" {
		columns += fmt.Sprintf("  %-8s  %s", peers, left)
	}

	return fmt.Sprintf("%-8s  %3d%%  %s  %-52s  file.bin", command, percent, bar, columns)
}

// TestProgressLines tests the lines of progress of a download and of an upload over their time.
func TestProgressLines(t *testing.T) {
	const MB = 1 << 20

	// A download of 1000 MB at 10 MB per second from 3 peers, then from 1: a line at every tenth, with the speed since the line before and the time that is left at that speed.
	lines := testProgress(t, "download", 1000*MB, 100500*time.Millisecond, func(elapsed time.Duration) (uint64, int) {
		if elapsed < 55*time.Second {
			return uint64(elapsed/time.Second) * 10 * MB, 3
		}
		return uint64(elapsed/time.Second) * 10 * MB, 1
	})

	testLines(t, "download at 10 MB per second", lines, []string{
		testProgressLine("download", 10, "##------------------", "100 MB of 1000 MB", "10 MB/s", "3 peers", "2m left"),
		testProgressLine("download", 20, "####----------------", "200 MB of 1000 MB", "10 MB/s", "3 peers", "2m left"),
		testProgressLine("download", 30, "######--------------", "300 MB of 1000 MB", "10 MB/s", "3 peers", "2m left"),
		testProgressLine("download", 40, "########------------", "400 MB of 1000 MB", "10 MB/s", "3 peers", "1m left"),
		testProgressLine("download", 50, "##########----------", "500 MB of 1000 MB", "10 MB/s", "3 peers", "50s left"),
		testProgressLine("download", 60, "############--------", "600 MB of 1000 MB", "10 MB/s", "1 peer", "40s left"),
		testProgressLine("download", 70, "##############------", "700 MB of 1000 MB", "10 MB/s", "1 peer", "30s left"),
		testProgressLine("download", 80, "################----", "800 MB of 1000 MB", "10 MB/s", "1 peer", "20s left"),
		testProgressLine("download", 90, "##################--", "900 MB of 1000 MB", "10 MB/s", "1 peer", "10s left"),
	})

	// A download that continues at 34 percent and gets nothing for 2 minutes, then 30 percent in one step: a line after each minute without one, then the line of the tenth.
	lines = testProgress(t, "download", 1000, 150500*time.Millisecond, func(elapsed time.Duration) (uint64, int) {
		switch {
		case elapsed < 30*time.Second:
			return 340, 2
		case elapsed < 130*time.Second:
			return 350, 0
		default:
			return 650, 1
		}
	})

	testLines(t, "download that continues", lines, []string{
		testProgressLine("download", 35, "#######-------------", "350 B of 1000 B", "0 B/s", "0 peers", "1h 5m left"),
		testProgressLine("download", 35, "#######-------------", "350 B of 1000 B", "0 B/s", "0 peers", ""),
		testProgressLine("download", 65, "#############-------", "650 B of 1000 B", "30 B/s", "1 peer", "12s left"),
	})

	// An upload: no peers and no time left. It is at 100 percent for the last 3 seconds, without a line.
	lines = testProgress(t, "upload", 5000, 8500*time.Millisecond, func(elapsed time.Duration) (uint64, int) {
		return min(uint64(elapsed/time.Second)*1000, 5000), -1
	})

	testLines(t, "upload", lines, []string{
		testProgressLine("upload", 20, "####----------------", "1000 B of 4.9 KB", "1000 B/s", "", ""),
		testProgressLine("upload", 40, "########------------", "2.0 KB of 4.9 KB", "1000 B/s", "", ""),
		testProgressLine("upload", 60, "############--------", "2.9 KB of 4.9 KB", "1000 B/s", "", ""),
		testProgressLine("upload", 80, "################----", "3.9 KB of 4.9 KB", "1000 B/s", "", ""),
	})

	// Nothing is printed for a transfer that ends within a second, and for one that is whole from the start.
	if lines = testProgress(t, "download", 1000, 900*time.Millisecond, func(elapsed time.Duration) (uint64, int) { return 999, 1 }); len(lines) != 0 {
		t.Errorf("transfer of less than a second: %q", lines)
	}
	if lines = testProgress(t, "upload", 0, 59500*time.Millisecond, func(elapsed time.Duration) (uint64, int) { return 0, -1 }); len(lines) != 0 {
		t.Errorf("transfer of a file without data: %q", lines)
	}

	// A time left of 1000 hours or more is not printed: 1 EB at 1 byte per second.
	lines = testProgress(t, "download", 1<<60, 61500*time.Millisecond, func(elapsed time.Duration) (uint64, int) { return uint64(elapsed / time.Second), 1 })

	testLines(t, "download that takes years", lines, []string{testProgressLine("download", 0, "--------------------", "60 B of 1.0 EB", "1 B/s", "1 peer", "")})

	// What is done falls: the speed is 0.
	lines = testProgress(t, "download", 1000, 61500*time.Millisecond, func(elapsed time.Duration) (uint64, int) {
		if elapsed < 30*time.Second {
			return 500, 1
		}
		return 400, 1
	})

	testLines(t, "download whose stored part falls", lines, []string{testProgressLine("download", 40, "########------------", "400 B of 1000 B", "0 B/s", "1 peer", "")})
}

// TestTextDownload tests the lines at the start of a download, and the lines of one that stopped.
func TestTextDownload(t *testing.T) {
	c, _ := testConsole()
	file := &blockchain.BlockRecordFile{Hash: bytes.Repeat([]byte{0xab}, 32), Size: 1503238553}

	if text, expected := textDownloadStart(c, "Zebrafish handbook 2026 (scan).zip", file, 0), "download  Zebrafish handbook 2026 (scan).zip, 1.4 GB\n          hash abababababababababababababababababababababababababababababababab\n"; text != expected {
		t.Errorf("start of a download: %q, expected %q", text, expected)
	}
	if text, expected := textDownloadStart(c, "a", file, 511705088), "download  a, 1.4 GB, 488 MB stored\n          hash abababababababababababababababababababababababababababababababab\n"; text != expected {
		t.Errorf("start of a download that continues: %q, expected %q", text, expected)
	}

	expected := "download  stopped at 34%: no peer is left that stores a fragment that is missing.  a b.zip\n          488 MB of 1.4 GB are stored. The download continues from there when the command is entered again.\n"
	if text := textDownloadStopped(c, "a b.zip", file.Size, 511705088, core.ErrFileDownloadIncomplete); text != expected {
		t.Errorf("download that stopped: %q, expected %q", text, expected)
	}

	expected = "download  stopped at 0%: no peer was found that stores data of the file.  a\n          0 B of 1000 B are stored. The download continues from there when the command is entered again.\n"
	if text := textDownloadStopped(c, "a", 1000, 0, core.ErrFileDownloadNoPeer); text != expected {
		t.Errorf("download that stopped without data: %q, expected %q", text, expected)
	}

	expected = "download  stopped at 99%: error of the test.  a\n          999 B of 1000 B are stored. The download continues from there when the command is entered again.\n"
	if text := textDownloadStopped(c, "a", 1000, 999, errors.New("error of the test")); text != expected {
		t.Errorf("download that stopped with another error: %q, expected %q", text, expected)
	}

	expected = "download  a download of the file is running.  a\n"
	if text := textDownloadStopped(c, "a", 1000, 340, fmt.Errorf("wrapped: %w", core.ErrFileDownloadRunning)); text != "download  wrapped: file download: a download of the file is running.  a\n" {
		t.Errorf("download of a file whose download runs, wrapped error: %q", text)
	}
	if text := textDownloadStopped(c, "a", 1000, 340, core.ErrFileDownloadRunning); text != expected {
		t.Errorf("download of a file whose download runs: %q, expected %q", text, expected)
	}

	c, _ = testConsoleStyle(consoleStyle{colour: true})

	expected = "\x1b[36mdownload\x1b[0m  \x1b[31mstopped at 34%: error of the test.\x1b[0m  a\n          340 B of 1000 B are stored. The download continues from there when the command is entered again.\n"
	if text := textDownloadStopped(c, "a", 1000, 340, errors.New("error of the test")); text != expected {
		t.Errorf("download that stopped, with colour: %q, expected %q", text, expected)
	}
}
