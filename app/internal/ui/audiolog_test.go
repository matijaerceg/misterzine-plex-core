package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func audioLogFile(t *testing.T, text string) *os.File {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(t.TempDir(), "jfplay.log"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAudioLogLinesCopiesTheWorkersAudioLines(t *testing.T) {
	f := audioLogFile(t, strings.Join([]string{
		"app: playback request: offset=0 s cap=4000 kbit/s force_transcode=false small_transcode=false",
		"[2026-12-24 14:23:03.363] jfplay: opening media URL (hidden)",
		"[2026-12-24 14:23:04.901] jfplay: audio in: aac (LC), 48000 Hz, 2 channels (stereo), fltp; sent to the core as 48000 Hz stereo, surround boost off",
		"[2026-12-24 14:23:05.022] jfplay: audio: ran empty +0, dropped late +1013 samples, silence +0 samples; pictures late +0, re-anchors +1; at 0.0 s, queue 178 ms, read ahead 2.1 s, paused=0 seeking=0 overlay=1",
		"[2026-12-24 14:23:06.025] jfplay: PAL-DIAG-1 core profile=0 match=0 raster=720x480",
		"[2026-12-24 14:24:33.099] jfplay: audio signal: aac (LC), 48000 Hz, 2 channels (stereo), fltp; 90.1 s decoded; peak -11.4 dBFS, to the core -11.4 dBFS; at full scale 0 samples, boost limiter shaped 0, steps of half the range 0 (largest 3%); decoder notes 0; format changes 0, timestamp jumps 0 (largest offset absorbed 0 ms)",
		"[2026-12-24 14:24:33.100] jfplay: audio summary: 88.3 s played; ran empty 0 times, dropped late 1013 samples (21 ms), silence 0 samples (0 ms); pictures late 0, re-anchors 1; event lines 1",
		"",
	}, "\n"))
	want := []string{
		"audio in: aac (LC), 48000 Hz, 2 channels (stereo), fltp; sent to the core as 48000 Hz stereo, surround boost off",
		"audio: ran empty +0, dropped late +1013 samples, silence +0 samples; pictures late +0, re-anchors +1; at 0.0 s, queue 178 ms, read ahead 2.1 s, paused=0 seeking=0 overlay=1",
		"audio signal: aac (LC), 48000 Hz, 2 channels (stereo), fltp; 90.1 s decoded; peak -11.4 dBFS, to the core -11.4 dBFS; at full scale 0 samples, boost limiter shaped 0, steps of half the range 0 (largest 3%); decoder notes 0; format changes 0, timestamp jumps 0 (largest offset absorbed 0 ms)",
		"audio summary: 88.3 s played; ran empty 0 times, dropped late 1013 samples (21 ms), silence 0 samples (0 ms); pictures late 0, re-anchors 1; event lines 1",
	}
	if got := audioLogLines(f, audioLogMax); !reflect.DeepEqual(got, want) {
		t.Fatalf("audio lines:\n%q\nwant\n%q", got, want)
	}
}

func TestAudioLogLinesKeepsTheLastOnes(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&b, "[2026-12-24 14:23:%02d.000] jfplay: audio: ran empty +%d\n", i, i)
	}
	b.WriteString("[2026-12-24 14:24:00.000] jfplay: audio summary: 60.0 s played\n")
	got := audioLogLines(audioLogFile(t, b.String()), 5)
	want := []string{"audio: ran empty +36", "audio: ran empty +37", "audio: ran empty +38", "audio: ran empty +39", "audio summary: 60.0 s played"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("kept %q, want %q", got, want)
	}
}

func TestAudioLogLinesWithoutAudioLines(t *testing.T) {
	if got := audioLogLines(audioLogFile(t, "app: transcode: Conversion OK.\njfplay: opening media URL (hidden)\n"), audioLogMax); len(got) != 0 {
		t.Fatalf("lines from a log without any: %q", got)
	}
	if got := audioLogLines(nil, audioLogMax); got != nil {
		t.Fatalf("lines without a log: %q", got)
	}
}

// A playback's audio lines reach the app's log when the playback ends.
func TestFinishedPlaybackHandsOverItsAudioLines(t *testing.T) {
	f := newPlayServer(t, playVideoTranscode)
	p := f.player(t)
	status := p.Status
	p.exec = func(_ string, _ ...string) *exec.Cmd {
		return exec.Command("sh", "-c", "printf 'state=playing\\nposition=10\\nduration=300\\n' > '"+status+"'; "+
			"echo '[2026-12-24 14:24:33.100] jfplay: audio summary: 10.0 s played; ran empty 0 times' >&2; sleep 0.4; exit 0")
	}
	var mu sync.Mutex
	var got []string
	p.AudioLog = func(line string) {
		mu.Lock()
		got = append(got, line)
		mu.Unlock()
	}
	s, err := p.Start(playItem(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := waitDone(t, s); err != nil {
		t.Fatalf("playback: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0] != "audio summary: 10.0 s played; ran empty 0 times" {
		t.Fatalf("handed over %q", got)
	}
}
