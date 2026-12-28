/*
File Name:  Progress.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The lines that a download and an upload print: one layout for both, and the rule for when a line of progress is printed.
*/

package main

import (
	"fmt"
	"time"
)

// progressCheck is the time between two checks of whether a line of progress is printed.
const progressCheck = time.Second

// progressQuiet is the longest time between two lines of progress.
const progressQuiet = time.Minute

// progressBarWidth is the width of the bar of a line of progress in characters.
const progressBarWidth = 20

// progressIndent stands in front of a further line of a download or an upload: the width of the command at the start of its first line.
const progressIndent = "          "

// percentOf returns the percent that the part is of the size, at most 100. A size of 0 is 100 percent.
func percentOf(part, size uint64) float64 {
	if part >= size {
		return 100
	}

	return float64(part) * 100 / float64(size)
}

// textRate returns the speed at which the bytes were transferred in the time as text.
func textRate(bytes uint64, elapsed time.Duration) string {
	if elapsed <= 0 {
		return "0 B/s"
	}

	return textSize(uint64(float64(bytes)/elapsed.Seconds())) + "/s"
}

// textDuration returns a time that something took as text, in its two highest units: tenths of a second below 10 seconds, then seconds, minutes and seconds, hours and minutes, days and hours.
func textDuration(duration time.Duration) string {
	seconds := int64(max(duration, 0) / time.Second)

	switch {
	case seconds < 10:
		tenths := int64(max(duration, 0) / (100 * time.Millisecond))
		return fmt.Sprintf("%d.%ds", tenths/10, tenths%10)
	case seconds < 60:
		return fmt.Sprintf("%ds", seconds)
	case seconds < 60*60:
		return fmt.Sprintf("%dm %ds", seconds/60, seconds%60)
	case seconds < 24*60*60:
		return fmt.Sprintf("%dh %dm", seconds/60/60, seconds/60%60)
	default:
		return fmt.Sprintf("%dd %dh", seconds/60/60/24, seconds/60/60%24)
	}
}

// textLeft returns the time that is left as text: in seconds below a minute, in minutes below an hour, and in hours and minutes from there on. It is rounded up.
func textLeft(duration time.Duration) string {
	seconds := int64((duration + time.Second - 1) / time.Second)
	minutes := (seconds + 59) / 60

	switch {
	case seconds < 60:
		return fmt.Sprintf("%ds left", seconds)
	case minutes < 60:
		return fmt.Sprintf("%dm left", minutes)
	default:
		return fmt.Sprintf("%dh %dm left", minutes/60, minutes%60)
	}
}

// leftMax is the time left from which on none is printed.
const leftMax = 1000 * time.Hour

// textLeftOf returns a time left of the count of nanoseconds as text, see textLeft. It is empty for a time of leftMax or more, and for one that is no number:
// such a time says nothing, and it does not fit a time.Duration from 292 years on.
func textLeftOf(nanoseconds float64) string {
	if !(nanoseconds < float64(leftMax)) {
		return ""
	}

	return textLeft(time.Duration(nanoseconds))
}

// textPeers returns a count of peers as text.
func textPeers(count int) string {
	if count == 1 {
		return "1 peer"
	}

	return fmt.Sprintf("%d peers", count)
}

// textCommand returns the name of a command as it stands at the start of a line of its output.
func (c *console) textCommand(command string) string {
	return c.colour(colourCyan, textPad(command, len(progressIndent)-2))
}

// textProgress returns a line of a download or an upload: the command and the columns of the progress, see textProgressColumns.
func (c *console) textProgress(command string, percent float64, done, rate, peers, left, name string) string {
	return c.textCommand(command) + "  " + c.textProgressColumns(percent, done, rate, peers, left, name)
}

// textProgressColumns returns the columns of a line of progress: the percent with a bar, what is done, the speed, and the name at the end, which has any length.
// A line of a download that runs has the count of peers and the time that is left between them. The columns have the same place in every line.
func (c *console) textProgressColumns(percent float64, done, rate, peers, left, name string) string {
	columns := textPad(done, 18) + "  " + textPadLeft(rate, 10)
	if peers != "" {
		columns += "  " + textPad(peers, 8) + "  " + left
	}

	return fmt.Sprintf("%3d%%  %s  %s  %s\n", int(percent), c.textBar(percent, progressBarWidth), textPad(columns, 52), name)
}

// progressDue returns whether a line of progress is printed: the percent has reached a further tenth below 100, or the time since the last line is progressQuiet.
// tenth is the tenth of the percent of the last line.
func progressDue(tenth int, percent float64, sinceLast time.Duration) bool {
	return int(percent/10) > tenth && percent < 100 || sinceLast >= progressQuiet
}

// progressLines prints the lines of progress of a download or an upload of a file of the size until its result arrives on ended, and returns the result.
// state returns the count of bytes that are done, and the count of peers that send the file. A negative count of peers is one that is not printed: the line has no time left then either.
// The speed of a line is the one since the line before.
func progressLines[T any](c *console, command, name string, size uint64, state func() (done uint64, peers int), ended <-chan T) (result T) {
	ticker := time.NewTicker(progressCheck)
	defer ticker.Stop()

	doneLast, _ := state()
	timeLast := time.Now()
	tenth := int(percentOf(doneLast, size) / 10)

	for {
		select {
		case result = <-ended:
			return result

		case now := <-ticker.C:
			done, peers := state()
			percent := percentOf(done, size)

			if !progressDue(tenth, percent, now.Sub(timeLast)) {
				continue
			}

			added, elapsed := done-min(done, doneLast), now.Sub(timeLast)

			var textPeer, left string
			if peers >= 0 {
				textPeer = textPeers(peers)

				if added > 0 && done < size {
					left = textLeftOf(float64(size-done) / float64(added) * float64(elapsed))
				}
			}

			fmt.Fprint(c.output, c.textProgress(command, percent, textSize(done)+" of "+textSize(size), textRate(added, elapsed), textPeer, left, name))

			doneLast, timeLast, tenth = done, now, int(percent/10)
		}
	}
}
