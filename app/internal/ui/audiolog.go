package ui

import (
	"io"
	"os"
	"strings"
)

// The worker writes what the core's audio counters did into the playback
// log (arm/audio_watch.h): a line when the audio ran empty, was dropped as
// late or had a gap, and a summary when the playback ends. Beside them it
// writes the audio format that arrived and the decoded sound's levels
// (arm/audio_signal.h), in lines that carry the same mark. That log is
// started again by the next playback, so the lines are copied into the app's
// own log, where a report shows them for every playback it still holds.
const (
	audioLogMark  = "jfplay: audio"
	audioLogMax   = 12        // lines copied a playback: the last ones, the summary among them
	audioLogBytes = 256 << 10 // the tail of the playback log searched for them
)

// audioLogLines is the worker's audio lines in a playback log, without its
// time stamps, oldest first: at most max of them, the last ones.
func audioLogLines(f *os.File, max int) []string {
	if f == nil || max <= 0 {
		return nil
	}
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	start := info.Size() - audioLogBytes
	if start < 0 {
		start = 0
	}
	data := make([]byte, info.Size()-start)
	n, err := f.ReadAt(data, start)
	if err != nil && err != io.EOF {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(data[:n]), "\n") {
		i := strings.Index(line, audioLogMark)
		if i < 0 {
			continue
		}
		out = append(out, strings.TrimSpace(line[i+len("jfplay: "):]))
	}
	if len(out) > max {
		out = out[len(out)-max:]
	}
	return out
}
