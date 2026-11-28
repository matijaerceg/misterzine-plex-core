package ui

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"plexcrt/internal/input"
	"plexcrt/internal/plex"
)

func TestPlaylistPlaysFromSelectedOccurrence(t *testing.T) {
	r := newVersionRig(t, 1000)
	r.a.Cfg.NoAutoplay = true
	film, episode := r.item(t, "film"), r.item(t, "ep1")
	film.ViewOffset, episode.ViewOffset = 40, 80
	items := []*plex.Item{film, episode, film, episode}
	r.a.PlayPlaylist(items, 2, false)
	r.pick(t, 1) // settle the first film's edition; the later title plays without asking
	if got := r.playedParts(); !sameParts(got, "pfilm-12", "pep1-12") {
		t.Fatalf("played %v, want the second occurrence of the film and the following episode", got)
	}
	if len(r.a.sessionQueue().items) != 0 {
		t.Fatal("finishing the final occurrence should clear the queue")
	}
	logs := r.logs.String()
	for _, name := range []string{"Title film (film)", "Title ep1 (ep1)"} {
		if !strings.Contains(logs, "play "+name+" at 0") {
			t.Errorf("playlist did not start %s from the beginning:\n%s", name, logs)
		}
	}
}

func TestQueueResumesStoppedOccurrenceAfterPlexMarksWatched(t *testing.T) {
	r := newVersionRig(t, 950)
	film, ep := r.item(t, "film"), r.item(t, "ep1")
	r.a.PlayPlaylist([]*plex.Item{film, ep, film, ep}, 2, false)
	r.pick(t, 2)
	q := r.a.sessionQueue()
	if len(q.items) != 4 || !q.started || q.index != 2 || q.offset != 950 || film.ViewOffset != 0 {
		t.Fatalf("stopped occurrence %d at %d; title resume %d", q.index, q.offset, film.ViewOffset)
	}
	r.a.useVersion(film, "film-12")
	r.a.noteVersion(film, "film-12")
	r.a.takeFresh(film, r.item(t, "film"))
	if film.VersionID != "film-12" {
		t.Fatalf("browsed edition after refresh = %q", film.VersionID)
	}
	r.a.playSessionQueue(q.index)
	if !strings.Contains(r.logs.String(), "play Title film (film) at 950") || !sameParts(r.playedParts(), "pfilm-13", "pfilm-13") {
		t.Fatalf("queue resume lost the occurrence's position or version:\n%s", r.logs.String())
	}
}

func TestQueueManualChoicePrecedesSeasonAutoplay(t *testing.T) {
	r := newVersionRig(t, 1000)
	r.a.Cfg.NoAutoplay = true
	first, second, film := r.item(t, "ep1"), r.item(t, "ep2"), r.item(t, "film")
	q := r.a.sessionQueue()
	q.reset([]*plex.Item{first, second}, 0, queueMode{})
	q.offset = 300
	film.ViewOffset = 400
	r.a.enqueueItem(film, false)
	r.a.playSessionQueue(0)
	if _, ok := r.a.top().(*Chooser); ok {
		r.pick(t, 1)
	}
	if !sameParts(r.playedParts(), "pep1-12", "pfilm-12") || !strings.Contains(r.logs.String(), "play Title film (film) at 0") {
		t.Fatalf("wanted the queued film from its beginning:\n%s", r.logs.String())
	}
	if q.index != 2 || q.items[q.index] != second || q.started || q.offset != 0 {
		t.Fatalf("implicit episode should wait for Play: index=%d started=%v offset=%d", q.index, q.started, q.offset)
	}
}

func TestQueueVersionChoiceKeepsCurrentLineupUntilConfirmed(t *testing.T) {
	r := newVersionRig(t, 400)
	film, ep := r.item(t, "film"), r.item(t, "ep1")
	r.a.enqueueItem(ep, false)
	q := r.a.sessionQueue()
	r.a.PlayAt(film, 0)
	r.chooser(t)
	r.a.Pop()
	if len(q.items) != 1 || q.items[0] != ep || q.started {
		t.Fatal("cancelling the new film replaced the queued episode")
	}
	r.a.PlayAt(film, 0)
	r.pick(t, 1)
	if len(q.items) != 1 || q.items[0] != film || !q.started || q.offset != 400 {
		t.Fatal("starting the new film did not replace the lineup and remember its stop")
	}
}

func TestPlaylistShuffleKeepsOrderAndDuplicateOccurrences(t *testing.T) {
	r := newVersionRig(t, 1000)
	r.a.Cfg.NoAutoplay = true
	film, episode := r.item(t, "film"), r.item(t, "ep1")
	items := []*plex.Item{film, episode, film, r.item(t, "ep2")}
	saved := slices.Clone(items)
	r.a.PlayPlaylist(items, 0, true)
	if !slices.Equal(items, saved) {
		t.Fatal("shuffle changed the saved order")
	}
	parts := r.playedParts()
	slices.Sort(parts)
	if !sameParts(parts, "pep1-12", "pep2-12", "pfilm-12", "pfilm-12") {
		t.Fatalf("shuffle played %v, want every saved occurrence", parts)
	}
}

func TestPlaylistInterruptionsStopTheLineup(t *testing.T) {
	for _, tc := range []struct {
		name, worker string
		back, notice bool
		wantOffset   int
	}{
		{"worker error", "exit 1", false, true, 0},
		{"status error", `printf 'state=error\nerror=Unavailable\n' > "$1"`, false, true, 0},
		{"Back during startup", "sleep 0.2", true, false, 0},
		// jfplay exits zero and writes "ended" for a FIFO stop or SIGTERM.
		{"external stop halfway", `printf 'state=ended\nposition=500\nduration=1000\n' > "$1"`, false, false, 500},
		{"external stop at the end", `printf 'state=ended\nnatural_end=0\nposition=999.99\nduration=1000\n' > "$1"`, false, false, 999},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newResumeRig(t, 1000, 0, 0)
			r.free()
			r.a.Player.exec = func(string, ...string) *exec.Cmd {
				return exec.Command("sh", "-c", tc.worker, "worker", r.a.Player.Status)
			}
			if tc.back {
				keys := make(chan input.Event, 1)
				keys <- input.Event{Key: input.Back}
				r.a.events = keys
			}
			first, second := filmCopy(), filmCopy()
			second.Title = "Second"
			r.a.PlayPlaylist([]*plex.Item{first, second}, 0, false)
			if strings.Contains(r.logs.String(), "play Second (") {
				t.Fatalf("advanced after %s", tc.name)
			}
			if tc.notice && r.a.Notice == "" {
				t.Fatalf("%s was not shown", tc.name)
			}
			q := r.a.sessionQueue()
			if len(q.items) != 2 || q.index != 0 || !q.started || q.offset != tc.wantOffset {
				t.Fatalf("queue lost its place after %s: index %d, offset %d, size %d", tc.name, q.index, q.offset, len(q.items))
			}
		})
	}
}

func TestPlaylistWorkerCompletionWithUnknownDuration(t *testing.T) {
	s := &Session{}
	for _, tc := range []struct {
		end  string
		want bool
	}{
		{"1", true},  // drained
		{"0", false}, // stopped at the same timestamp
	} {
		status := map[string]string{"state": "ended", "position": "3.5", "duration": "0", "natural_end": tc.end}
		if got := s.playlistReachedEnd(status); got != tc.want {
			t.Errorf("natural_end=%s: playlistReachedEnd = %t, want %t", tc.end, got, tc.want)
		}
	}
}

func TestPlaylistTerminalPosition(t *testing.T) {
	for _, tc := range []struct {
		name             string
		duration         float64
		position, worker string
		direct, want     bool
	}{
		{"short clip stopped", 5, "0.1", "5", true, false},
		{"short clip drained", 5, "4.975", "5", true, true},
		{"transcode restarted at offset", 1000, "999.8", "1450", false, true},
		{"direct version has its own duration", 1050, "999.8", "1000", true, true},
		{"missing duration", 0, "10", "0", false, false},
		{"missing position", 1000, "", "1000", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Session{direct: tc.direct, state: plex.PlayState{Duration: tc.duration}}
			status := map[string]string{"position": tc.position, "duration": tc.worker}
			if got := s.playlistReachedEnd(status); got != tc.want {
				t.Errorf("playlistReachedEnd = %t, want %t", got, tc.want)
			}
		})
	}
}
