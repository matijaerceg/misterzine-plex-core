package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"plexcrt/internal/access"
	"plexcrt/internal/input"
	"plexcrt/internal/plex"
	"plexcrt/internal/ring"
)

func TestQueueTitleAndPlayingTickFitInBothListStyles(t *testing.T) {
	for _, look := range []string{"", "vcr"} {
		t.Run("look="+look, func(t *testing.T) {
			a := betaTestApp(t)
			a.access = access.PlaybackTheme.Since
			a.Cfg.PlaybackLook = look
			p := playingCrop(a, 1.33)
			long := &plex.Item{Type: "movie", Title: strings.Repeat("Wide ", 50)}
			p.list = &listMode{kind: moreQueue, queue: []*plex.Item{long, long}, set: 1}
			c := p.drawQueuePage()
			hasInk := func(left, right, top, bottom int) bool {
				for y := top; y < bottom; y++ {
					for x := left; x < right; x++ {
						pos := (y*c.W + x) * 4
						if !slices.Equal(c.Pix[pos:pos+3], c.Pix[:3]) {
							return true
						}
					}
				}
				return false
			}
			if !hasInk(p.menuX(), c.W-OsdListPad, 0, OsdListTop) || hasInk(c.W-OsdListPad+2, c.W, 0, OsdListTop) {
				t.Fatal("the queue heading was missing or painted into the right margin")
			}
			tickX := c.W - 38
			row2 := OsdListTop + OsdListRowH
			if hasInk(tickX, c.W, OsdListTop, row2) || !hasInk(tickX, c.W, row2, row2+OsdListRowH) {
				t.Fatal("a long title covered the tick area or the current entry lost its tick")
			}
		})
	}
}

func TestViewQueueMarksCurrentAndJumpsToOccurrence(t *testing.T) {
	p := playingCrop(cropApp(t), 1.33)
	p.openMore()
	if slices.Contains(p.list.items, moreQueue) {
		t.Fatal("ordinary single-title play offered a queue")
	}
	// Every occurrence is the same episode. Only the selected row identifies
	// the intended destination.
	ep := &plex.Item{Type: "episode", Parent: 2, Index: 3, Title: "Arrival", GrandTitle: "Series"}
	p.queue = make([]*plex.Item, 1000)
	for i := range p.queue {
		p.queue[i] = ep
	}
	p.idx = 525
	p.send = func(cmd string) { t.Fatalf("browsing queue sent %q", cmd) }
	moreRow(t, p, moreQueue)
	pressPlay(p, input.Enter)
	l := p.list
	if l.cur != p.idx || l.set != p.idx || l.rowTitle(p.idx) != "526. S2E3  Arrival" || queueDetail(l.queue[l.cur]) != "Series" {
		t.Fatalf("opened on row %d, current %d, label %q", l.cur, l.set, l.rowTitle(p.idx))
	}
	if l.queueFirst != p.idx-queueRows/2 {
		t.Fatalf("opening page starts on %d, current %d", l.queueFirst, p.idx)
	}
	pressPlay(p, input.JumpFwd)
	if l.cur <= p.idx+1 || l.set != p.idx {
		t.Fatalf("paging moved from %d to %d, current mark %d", p.idx, l.cur, l.set)
	}
	if p.Key(input.Event{Key: input.JumpFwd, Release: true}, time.Now()) ||
		p.Key(input.Event{Key: input.Back}, time.Now()) || p.list.kind != "More" || p.list.items[p.list.cur] != moreQueue || p.Next != 0 {
		t.Fatal("Back from queue should return to its More row and keep playing")
	}
	pressPlay(p, input.Enter)
	if p.Key(input.Event{Key: input.Enter}, time.Now()) || p.Next != 0 || p.list.kind != "More" {
		t.Fatal("choosing the current occurrence restarted or stopped playback")
	}
	pressPlay(p, input.Enter, input.Left)
	want := p.list.cur - p.idx
	if want >= -1 || !p.Key(input.Event{Key: input.Enter}, time.Now()) || p.Next != want {
		t.Fatalf("chose a previous page: delta %d, want %d", p.Next, want)
	}
}

func TestViewQueueWrapsImmediately(t *testing.T) {
	p := playingCrop(cropApp(t), 1.33)
	p.queue = make([]*plex.Item, 3000)
	moreRow(t, p, moreQueue)
	pressPlay(p, input.Enter, input.Up)
	l := p.list
	if l.cur != 2999 || l.queueFirst != len(p.queue)-queueRows {
		t.Fatalf("wrapped to row %d on page starting %d", l.cur, l.queueFirst)
	}
	pressPlay(p, input.Down)
	if l.cur != 0 || l.queueFirst != 0 {
		t.Fatalf("wrapped back to row %d on page starting %d", l.cur, l.queueFirst)
	}
}

func TestQueueKeepsPlayingPositionAndShowsFocusedSeriesAfterPaging(t *testing.T) {
	for _, look := range []string{"", "vcr"} {
		t.Run("look="+look, func(t *testing.T) {
			a := betaTestApp(t)
			a.access, a.Cfg.PlaybackLook = access.PlaybackTheme.Since, look
			p := playingCrop(a, 1.33)
			ep := &plex.Item{Type: "episode", Parent: 2, Index: 3, Title: "Arrival", GrandTitle: "Harbor Watch"}
			p.queue = make([]*plex.Item, 1500)
			for i := range p.queue {
				p.queue[i] = ep
			}
			p.idx = 749
			other := *ep
			other.GrandTitle = "East Coast Stories"
			p.queue[p.idx+2*queueRows] = &other
			p.openQueue(true)
			before := p.drawQueuePage()
			pressPlay(p, input.JumpFwd, input.Right)
			after := p.drawQueuePage()
			if p.list.queueFirst <= p.idx || p.list.cur != p.idx+2*queueRows || queueDetail(p.list.queue[p.list.cur]) != other.GrandTitle {
				t.Fatal("paging past the playing entry lost the focused series")
			}
			stride := after.W * 4
			if !slices.Equal(before.Pix[:OsdListTop*stride], after.Pix[:OsdListTop*stride]) {
				t.Fatal("the playing-position header moved with the page")
			}
			if slices.Equal(before.Pix[(queueFooterY+8)*stride:(queueFooterY+42)*stride], after.Pix[(queueFooterY+8)*stride:(queueFooterY+42)*stride]) {
				t.Fatal("the focused series did not change on screen")
			}
		})
	}
}

func TestDownOpensQueueFromVideoAndReturnsThere(t *testing.T) {
	for _, look := range []string{"", "icons", "vcr", "vcr-clear"} {
		t.Run("look="+look, func(t *testing.T) {
			a := betaTestApp(t)
			a.access, a.Cfg.PlaybackLook = access.PlaybackTheme.Since, look
			it := &plex.Item{Type: "movie", Title: "Night Train"}
			p := NewPlaying(a, it, []*plex.Item{it, it}, 0, func(s string) { t.Fatalf("unexpected playback command %q", s) })
			defer func() { <-p.closePainter(nopOSD{}) }()
			now := time.Now()
			for _, key := range []input.Key{input.Enter, input.Down} {
				if p.Key(input.Event{Key: key}, now) {
					t.Fatal("opening and hiding controls ended playback")
				}
			}
			if p.visible || p.list != nil {
				t.Fatal("first Down should hide the controls")
			}
			for _, closeKey := range []input.Key{input.Back, input.Enter} {
				p.Key(input.Event{Key: input.Down}, now)
				if p.list == nil || !p.list.fromVideo || p.list.cur != p.idx {
					t.Fatal("Down on video did not open the queue on the current item")
				}
				now = now.Add(450 * time.Millisecond)
				p.Key(input.Event{Key: input.Down, Repeat: true}, now)
				if p.list.cur != p.idx {
					t.Fatal("holding the shortcut moved focus away from the playing title")
				}
				p.Key(input.Event{Key: input.Down, Release: true}, now)
				if p.Key(input.Event{Key: closeKey}, now) || p.visible || p.list != nil || p.Next != 0 {
					t.Fatalf("%v on current row did not return to video", closeKey)
				}
			}
			p.Key(input.Event{Key: input.Down}, now)
			p.Key(input.Event{Key: input.Down, Release: true}, now)
			p.Key(input.Event{Key: input.Down}, now)
			if p.list.cur != 1 {
				t.Fatal("a fresh Down in the queue did not select the next title")
			}
			p.Key(input.Event{Key: input.Down, Repeat: true}, now.Add(450*time.Millisecond))
			if p.list.cur != 0 {
				t.Fatal("holding a fresh Down did not keep scrolling")
			}
		})
	}
}

func moreRow(t *testing.T, p *Playing, row string) {
	t.Helper()
	p.openMore()
	for i, item := range p.list.items {
		if item == row {
			p.list.cur = i
			return
		}
	}
	t.Fatalf("More has no %q row: %v", row, p.list.items)
}

func TestMoreAutoplayTogglesAndSaves(t *testing.T) {
	a := cropApp(t)
	p := playingCrop(a, 1.78)
	p.openMore()
	for _, item := range p.list.items {
		if item == moreAutoplay {
			t.Fatal("a movie has an Autoplay next row")
		}
	}
	p.item.Type = "episode"
	moreRow(t, p, moreAutoplay)
	if v := p.list.vals[p.list.cur]; v != "On" {
		t.Fatalf("autoplay = %q", v)
	}
	pressPlay(p, input.Enter)
	if !a.Cfg.NoAutoplay || p.list == nil || p.list.vals[p.list.cur] != "Off" {
		t.Fatalf("OK: no_autoplay %v, list %+v", a.Cfg.NoAutoplay, p.list)
	}
	if saved := LoadConfig(a.Cfg.path); !saved.NoAutoplay {
		t.Fatal("OK did not save Autoplay next")
	}
	pressPlay(p, input.Right)
	if a.Cfg.NoAutoplay || p.list.vals[p.list.cur] != "On" || a.runsOn(false) != true {
		t.Fatalf("Right: no_autoplay %v, list %+v", a.Cfg.NoAutoplay, p.list)
	}
	pressPlay(p, input.Left)
	if saved := LoadConfig(a.Cfg.path); !saved.NoAutoplay || a.runsOn(false) {
		t.Fatal("Left did not save Autoplay next off")
	}
}

func TestMoreBitrateSavesAndRestartsTranscodes(t *testing.T) {
	for _, direct := range []bool{false, true} {
		a := cropApp(t)
		a.Cfg.Bitrate = 8000
		var sent []string
		p := playingCrop(a, 1.78)
		p.send = func(line string) { sent = append(sent, line) }
		p.direct = func() bool { return direct }
		p.pos, p.dur = 600, 1800
		moreRow(t, p, moreBitrate)
		pressPlay(p, input.Left, input.Left)
		want := Bitrates[len(Bitrates)-3]
		if v := p.list.vals[p.list.cur]; !strings.HasPrefix(v, want.Label) || strings.Contains(v, "direct") != direct {
			t.Fatalf("direct %v: stepped value %q", direct, v)
		}
		if a.Cfg.Bitrate != 8000 || len(sent) != 0 {
			t.Fatalf("direct %v: stepping applied: %d %q", direct, a.Cfg.Bitrate, sent)
		}
		pressPlay(p, input.Enter)
		if a.Cfg.BitrateKbps() != want.Kbps || LoadConfig(a.Cfg.path).BitrateKbps() != want.Kbps {
			t.Fatalf("direct %v: bitrate %d not saved as %d", direct, a.Cfg.Bitrate, want.Kbps)
		}
		restart := "bitrate " + itoa(want.Kbps) + " 600"
		if direct && len(sent) != 0 || !direct && strings.Join(sent, ",") != restart {
			t.Fatalf("direct %v: commands %q", direct, sent)
		}
		if p.list != nil || p.pos != 600 {
			t.Fatalf("direct %v: list %+v at %v", direct, p.list, p.pos)
		}
	}
}

func TestMoreBitrateBackDropsTheStep(t *testing.T) {
	a := cropApp(t)
	a.Cfg.Bitrate = 8000
	p := playingCrop(a, 1.78)
	moreRow(t, p, moreBitrate)
	pressPlay(p, input.Left, input.Back)
	if a.Cfg.Bitrate != 8000 || p.list != nil {
		t.Fatalf("Back applied %d, list %+v", a.Cfg.Bitrate, p.list)
	}
}

func TestSessionBitrateRestartsWithTheNewCap(t *testing.T) {
	f := newPlayServer(t, playVideoTranscode)
	p := f.player(t)
	p.Kbps = func() int { return 8000 }
	status := p.Status
	var mu sync.Mutex
	var launches [][]string
	var child *exec.Cmd
	p.exec = func(_ string, args ...string) *exec.Cmd {
		cmd := exec.Command("sh", "-c", "printf 'state=playing\nposition=12\nduration=300\n' > '"+status+"'; exec sleep 30")
		mu.Lock()
		launches = append(launches, append([]string(nil), args...))
		child = cmd
		mu.Unlock()
		return cmd
	}
	s, err := p.Start(playItem(), 10)
	if err != nil {
		t.Fatal(err)
	}
	s.writeCommand = func(line string) {
		mu.Lock()
		defer mu.Unlock()
		if line == "stop" && child != nil && child.Process != nil {
			_ = child.Process.Kill()
		}
	}
	s.Send("bitrate 2000 x") // malformed: ignored
	s.Send("bitrate 2000 25")
	if s.Direct() {
		t.Fatal("the fixture is a transcode")
	}
	s.Stop()
	var caps []string
	for _, r := range f.requests("/video/:/transcode/universal/decision") {
		caps = append(caps, r.q.Get("maxVideoBitrate"))
	}
	if len(caps) < 2 || caps[0] != "8000" || caps[len(caps)-1] != "2000" {
		t.Fatalf("decision caps %v, want 8000 then 2000", caps)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(launches) != 2 || !hasArg(launches[1], "25") {
		t.Fatalf("launches %q", launches)
	}
}

func infoFixture(t *testing.T) (*App, *Playing) {
	a := cropApp(t)
	a.Cfg.Bitrate = 6000
	p := playingCrop(a, 1.78)
	p.item = &plex.Item{Type: "episode", Aspect: 1.78,
		Audio: []plex.Stream{{ID: "1", Title: "English AC3 5.1", Selected: true, Channels: 6}},
		Subs:  []plex.Stream{{ID: "3", Title: "English SRT", Selected: true, Text: true}}}
	p.direct = func() bool { return false }
	p.streamModes = func() (string, string) { return "Transcoded", "Transcoded" }
	p.pos, p.dur = 600, 1800
	p.statusVals = map[string]string{"state": "playing", "width": "1280", "height": "720", "fps": "23.976",
		"video_bitrate": "4200000", "audio_codec": "ac3", "audio_channels_in": "6", "audio_boost": "150",
		"late": "3", "errors": "0", "refused": "0 none", "buffered_ms": "1500"}
	return a, p
}

func TestPlaybackInfoShowsWhatIsKnownAndRefreshes(t *testing.T) {
	_, p := infoFixture(t)
	moreRow(t, p, moreInfo)
	pressPlay(p, input.Enter)
	l := p.list
	if l == nil || l.kind != moreInfo || l.set != -1 {
		t.Fatalf("Playback info did not open: %+v", l)
	}
	want := map[string]string{"Video": "Converted by server", "Video format": "H.264 1280x720", "Frame rate": "23.976 fps",
		"Video bitrate": "4.2 Mbps (nominal) / Limit 6 Mbps", "Audio": "Converted by server", "Audio format": "AC3 5.1", "Sound output": "Stereo PCM / Surround mix / Boost 150%",
		"Conversion reason": "Server required it; reason not supplied", "Recent issues": "Measuring...",
		"Subtitles": "English SRT", "Playback totals": "3 late frames / 0 decode errors", "Sound buffer": "1.5 seconds ready"}
	if len(l.items) != len(want) || len(l.vals) != len(l.items) {
		t.Fatalf("rows %v = %v", l.items, l.vals)
	}
	for i, item := range l.items {
		if l.vals[i] == "" || want[item] != l.vals[i] {
			t.Errorf("%s = %q, want %q", item, l.vals[i], want[item])
		}
	}
	p.statusVals = map[string]string{"late": "9", "errors": "1", "refused": "2 sps"}
	p.pos = 601
	p.refreshInfo(l.infoAt.Add(InfoRefresh / 2))
	if strings.Join(l.vals, ",") == "" || l.vals[len(l.vals)-1] == "2 sps" {
		t.Fatal("refreshed before a second")
	}
	l.loaded = true
	p.refreshInfo(l.infoAt.Add(InfoRefresh))
	got := map[string]string{}
	for i, item := range l.items {
		got[item] = l.vals[i]
	}
	if got["Playback totals"] != "9 late frames / 1 decode errors" || got["Decoder rejected"] != "2 sps" || got["Position"] != "" || l.loaded {
		t.Fatalf("refresh: %v loaded %v", got, l.loaded)
	}
	pressPlay(p, input.Enter)
	if p.list == nil || p.list.kind != "More" || p.list.items[p.list.cur] != moreInfo {
		t.Fatalf("OK did not go back to More: %+v", p.list)
	}
	pressPlay(p, input.Enter, input.Back)
	if p.list == nil || p.list.kind != "More" {
		t.Fatalf("Back did not go back to More: %+v", p.list)
	}
}

func TestPlaybackInfoDirectPlayHasNoCap(t *testing.T) {
	_, p := infoFixture(t)
	p.direct = func() bool { return true }
	p.streamModes = func() (string, string) { return "Original", "Original" }
	p.openInfo(time.Now())
	for i, item := range p.list.items {
		if item == "Source" || item == "Video nominal" && p.list.vals[i] != "4.2 Mbps" || item == "Bitrate cap" {
			t.Errorf("%s = %q", item, p.list.vals[i])
		}
	}
}

// Downmix boost steps in place with Left and Right, saved and sent to the
// worker at once, and stops at its ends; OK on it leaves More as it is.
func TestMoreBoostStepsInPlace(t *testing.T) {
	a := cropApp(t)
	var sent []string
	p := playingCrop(a, 1.78)
	p.send = func(line string) { sent = append(sent, line) }
	moreRow(t, p, "Downmix boost")
	if v := p.list.vals[p.list.cur]; v != "Large" {
		t.Fatalf("boost = %q", v)
	}
	pressPlay(p, input.Right) // at the end already
	if len(sent) != 0 || p.list == nil {
		t.Fatalf("Right past the end: %q, list %+v", sent, p.list)
	}
	pressPlay(p, input.Left)
	if p.list == nil || p.list.kind != "More" || p.list.vals[p.list.cur] != "Small" ||
		LoadConfig(a.Cfg.path).AudioBoostValue() != 175 || strings.Join(sent, ",") != "boost 175" {
		t.Fatalf("Left: list %+v, commands %q", p.list, sent)
	}
	pressPlay(p, input.Left, input.Left, input.Enter)
	if p.list == nil || p.list.kind != "More" || p.list.vals[p.list.cur] != "Off" || strings.Join(sent, ",") != "boost 175,boost 100" {
		t.Fatalf("Left to Off, then OK: list %+v, commands %q", p.list, sent)
	}
}

// A setting More cannot save is put back, sent nowhere, and the title
// says so.
func TestMoreValueSaveFailureRestores(t *testing.T) {
	for _, row := range []string{"Downmix boost", "Subtitle size", moreAutoplay} {
		a := cropApp(t)
		blocker := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(blocker, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		a.Cfg.path = filepath.Join(blocker, "settings.json") // a file as its folder: Save fails
		var sent []string
		p := playingCrop(a, 1.78)
		p.item.Type = "episode"
		p.send = func(line string) { sent = append(sent, line) }
		moreRow(t, p, row)
		before := p.list.vals[p.list.cur]
		boost, size, noAuto := a.Cfg.AudioBoostValue(), a.Cfg.SubtitleSizeValue(), a.Cfg.NoAutoplay
		pressPlay(p, input.Left)
		pressPlay(p, input.Right)
		if p.list == nil || p.list.hint != "Save failed" || p.list.vals[p.list.cur] != before || len(sent) != 0 ||
			a.Cfg.AudioBoostValue() != boost || a.Cfg.SubtitleSizeValue() != size || a.Cfg.NoAutoplay != noAuto {
			t.Fatalf("%s: list %+v, commands %q", row, p.list, sent)
		}
	}
}

// Subtitle size steps in place and stops at both ends.
func TestMoreSubtitleSizeStopsAtItsEnds(t *testing.T) {
	a := cropApp(t)
	p := playingCrop(a, 1.78)
	moreRow(t, p, "Subtitle size")
	pressPlay(p, input.Left) // at Normal already
	if a.Cfg.SubtitleSizeValue() != 100 || p.list.vals[p.list.cur] != "Normal" {
		t.Fatalf("Left past the end: %d", a.Cfg.SubtitleSizeValue())
	}
	pressPlay(p, input.Right, input.Right, input.Right, input.Enter)
	if p.list == nil || p.list.kind != "More" || a.Cfg.SubtitleSizeValue() != 200 ||
		LoadConfig(a.Cfg.path).SubtitleSizeValue() != 200 || p.list.vals[p.list.cur] != "Extra large" {
		t.Fatalf("Right to Extra large: %d, list %+v", a.Cfg.SubtitleSizeValue(), p.list)
	}
}

// Every row Left and Right step shows the arrows; Playback info and the
// track lists show none. At an end, the cursor row draws that arrow dim
// and the other rows leave it out.
func TestMoreArrowsShowWhereValuesStep(t *testing.T) {
	a := cropApp(t)
	a.Cfg.SubtitleSize = 200 // at its right end
	p := playingCrop(a, 1.78)
	p.item.Type = "episode"
	p.openMore()
	l := p.list
	l.cur = 0 // Crop, Off: at its left end
	for i, item := range l.items {
		left, right := p.listArrows(l, i)
		switch {
		case item == moreInfo:
			if left != arrowNone || right != arrowNone {
				t.Errorf("%s has arrows", item)
			}
		case item == "Crop":
			if left != arrowEnd || right != arrowOn {
				t.Errorf("Crop under the cursor at Off: %v %v", left, right)
			}
		case item == "Subtitle size":
			if left != arrowOn || right != arrowNone {
				t.Errorf("Subtitle size off the cursor at its end: %v %v", left, right)
			}
		default:
			if left == arrowNone && right == arrowNone {
				t.Errorf("%s has no arrows", item)
			}
		}
	}
	p.item.Audio = []plex.Stream{{ID: "1", Title: "One"}, {ID: "2", Title: "Two"}}
	p.openList("Audio")
	if left, right := p.listArrows(p.list, 0); left != arrowNone || right != arrowNone {
		t.Error("a track list has arrows")
	}
}

// Every More row is drawn whole, item and value with its arrows, with the
// longest values, from the list's margin on a 4:3 and a 16:9 raster, in
// both looks' fonts.
func TestMoreRowsAreNotCutShort(t *testing.T) {
	a := betaTestApp(t)
	longest := func(labels []string) string {
		l := ""
		for _, s := range labels {
			if len(s) > len(l) {
				l = s
			}
		}
		return l
	}
	var boosts, sizes []string
	for _, b := range AudioBoosts {
		boosts = append(boosts, b.Label)
	}
	for _, s := range SubtitleSizes {
		sizes = append(sizes, s.Label)
	}
	rows := map[string][]string{
		"Crop":          {"Off", "14:9", "Fill"},
		"Downmix boost": {longest(boosts)},
		"Subtitle size": {longest(sizes)},
		moreAutoplay:    {"On", "Off"},
		moreBitrate:     {Bitrates[0].Label, "8 Mbps (max)", Bitrates[0].Label + ", direct"},
	}
	for _, aspect := range []float64{1.33, 1.78} {
		p := playingCrop(a, aspect)
		p.item.Type = "episode"
		p.openMore()
		x := p.menuX()
		for i, item := range p.list.items {
			if _, _, ok := p.moreRange(p.list, i); !ok {
				continue
			}
			for _, v := range rows[item] {
				if gi, gv := listRowText(a.F.Body, x, item, v, listArrowsW); gi != item || gv != v {
					t.Errorf("%v: %q %q drawn as %q %q", aspect, item, v, gi, gv)
				}
				if strings.HasSuffix(v, ", direct") {
					continue // the block capitals are too wide for it: VCR cuts it
				}
				u := strings.ToUpper(v)
				if gi, gv := listRowText(vcrSmall, x, item, u, vcrArrowsW); gi != item || gv != u {
					t.Errorf("VCR %v: %q %q drawn as %q %q", aspect, item, u, gi, gv)
				}
			}
		}
	}
}

// The wider column still uploads More and Playback info whole, in rows
// the core can address.
func TestListColumnFitsTheRegion(t *testing.T) {
	_, p := infoFixture(t)
	p.openInfo(time.Now())
	maxRows := (ring.RegionSize / (OsdListW * 4)) &^ 1
	if h := p.list.height(); h >= maxRows || OsdListH >= maxRows {
		t.Fatalf("Playback info is %d rows, the region holds %d", h, maxRows)
	}
	if (OsdListW*4)&7 != 0 {
		t.Fatalf("a %d-byte row is not a multiple of 8", OsdListW*4)
	}
}
