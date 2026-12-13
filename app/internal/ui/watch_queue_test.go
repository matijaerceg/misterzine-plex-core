package ui

import (
	"slices"
	"testing"

	"plexcrt/internal/plex"
)

func TestWatchQueueOrdersPicksBeforeAutomaticEpisodes(t *testing.T) {
	a := &App{Plex: &plex.Client{}}
	one := &plex.Item{Type: "episode", Title: "Episode one"}
	two := &plex.Item{Type: "episode", Title: "Episode two"}
	short := &plex.Item{Type: "movie", Title: "Cartoon"}
	film := &plex.Item{Type: "movie", Title: "Feature"}
	q := a.sessionQueue()
	q.reset([]*plex.Item{one, two}, 0, queueMode{})
	a.enqueueItem(short, false)
	a.enqueueItem(film, false)
	a.enqueueItem(two, true) // a deliberate repeat of the automatic episode
	want := []*plex.Item{one, two, short, film, two}
	if !slices.Equal(q.items, want) || !q.manuallyAdded(1) || q.manuallyAdded(4) {
		t.Fatal("Play next or Add to queue lost the order or identity of an occurrence")
	}
	q.offset = 37
	if q.remove(0) || q.move(1, 0) || !q.move(1, 3) || !q.remove(1) {
		t.Fatal("edits must be confined to upcoming titles")
	}
	if !slices.Equal(q.items, []*plex.Item{one, film, two, two}) || !q.manuallyAdded(2) || q.manuallyAdded(3) ||
		q.index != 0 || q.offset != 37 {
		t.Fatal("editing changed the stopped position or the wrong duplicate")
	}
}

func TestQueueFiltersKeepOccurrenceBookmarks(t *testing.T) {
	a := &App{Plex: &plex.Client{}, Cfg: &Config{FourThree: true}}
	wide := &plex.Item{Aspect: 1.78}
	film := &plex.Item{Library: "1"}
	other := &plex.Item{Library: "2"}
	q := a.sessionQueue()
	q.reset([]*plex.Item{wide, film, wide, other, film}, 1, queueMode{playlist: true})
	q.queueStop = queueStop{offset: 375, versionID: "first"}
	q.entries[3].interrupted = &queueStop{offset: 120, versionID: "second"}
	a.filterQueue()
	if q.index != 0 || q.offset != 375 || q.versionID != "first" || !q.started ||
		!slices.Equal(q.items, []*plex.Item{film, other, film}) {
		t.Fatal("removing history or upcoming titles changed the current stop")
	}
	a.Cfg.SetLibraryHidden("1", true)
	a.filterQueue()
	if len(q.items) != 1 || q.items[0] != other || q.started || q.startOffset(0) != 120 || q.stopAt(0).versionID != "second" {
		t.Fatal("removing the current film should reveal the interrupted title's own stop")
	}
}

func TestWatchQueueBuildingAndSourceOrder(t *testing.T) {
	a := &App{Plex: &plex.Client{}}
	one, two := &plex.Item{Type: "movie"}, &plex.Item{Type: "episode"}
	q := a.sessionQueue()
	a.enqueueItem(one, false)
	a.enqueueItem(two, true)
	if q.started || !slices.Equal(q.items, []*plex.Item{two, one}) || !q.remove(0) || !q.remove(0) || len(q.items) != 0 {
		t.Fatal("building a queue should leave its first entry editable")
	}
	for _, origin := range []queueMode{{playlist: true}, {shuffled: true}} {
		saved := []*plex.Item{one, two}
		q.reset(saved, 0, origin)
		a.enqueueItem(one, false)
		a.enqueueItem(two, true)
		if !slices.Equal(q.items, []*plex.Item{one, two, two, one}) || !q.move(2, 1) ||
			!slices.Equal(saved, []*plex.Item{one, two}) || q.manuallyAdded(1) || !q.manuallyAdded(2) {
			t.Fatal("playlist or show shuffle lost its original order or customized occurrences")
		}
	}
}

func TestWatchQueueAfterCountdownAndClientChange(t *testing.T) {
	a := &App{Plex: &plex.Client{}}
	one, two := &plex.Item{Type: "episode"}, &plex.Item{Type: "episode"}
	film := &plex.Item{Type: "movie"}
	q := a.sessionQueue()
	q.reset([]*plex.Item{one, two}, 0, queueMode{})
	q.index, q.started = 1, false // the user declined automatic playback
	a.enqueueItem(film, false)
	if !slices.Equal(q.items, []*plex.Item{one, film, two}) || q.remove(0) || !q.remove(1) || !q.remove(1) || len(q.items) != 0 {
		t.Fatal("edits after an episode ends should preserve history until the last pending title is removed")
	}
	a.enqueueItem(film, false)
	a.Plex = &plex.Client{}
	if q := a.sessionQueue(); len(q.items) != 0 || q.offset != 0 || q.started {
		t.Fatal("a new profile or server inherited a previous client's queue")
	}
}

func TestInterruptedOccurrenceFollowsQueueEdits(t *testing.T) {
	a := &App{Plex: &plex.Client{}}
	q := a.sessionQueue()
	one := &plex.Item{Type: "episode", RatingKey: "one"}
	two := &plex.Item{Type: "episode", RatingKey: "two"}
	pick := &plex.Item{Type: "movie", RatingKey: "film"}
	q.reset([]*plex.Item{one, two}, 0, queueMode{})
	q.offset, q.versionID = 123, "first edition"
	a.enqueueItem(pick, false)
	draft := q.playFirst(two, q.firstMatch(two), false)
	if !slices.Equal(q.items, []*plex.Item{one, pick, two}) || q.stopAt(0).offset != 123 || q.entries[0].interrupted != nil {
		t.Fatal("a draft for an unconfirmed Play changed the live queue")
	}
	if !slices.Equal(draft.items, []*plex.Item{two, one, pick}) || !draft.manuallyAdded(0) || draft.manuallyAdded(1) {
		t.Fatal("promoting an automatic episode must move it once and keep the interrupted episode")
	}
	draft.started = true
	want := queueStop{offset: 123, versionID: "first edition"}
	if !draft.move(1, 2) || draft.stopAt(2) == nil || *draft.stopAt(2) != want || draft.stopAt(1) != nil {
		t.Fatal("the interrupted episode's stop did not follow its move")
	}
	*q = *draft
	extra := &plex.Item{Type: "movie", RatingKey: "extra"}
	a.enqueueItem(extra, false)
	if !slices.Equal(q.items, []*plex.Item{two, pick, one, extra}) {
		t.Fatal("adding another film jumped ahead of the episode the viewer kept")
	}
	if !q.remove(2) || q.stopAt(1) != nil || q.entries[0].interrupted != nil {
		t.Fatal("removing an interrupted episode transferred its stop to a different occurrence")
	}
	q.clear()
	if len(q.entries) != 0 || q.started {
		t.Fatal("clearing a queue left occurrence state")
	}
}

func TestPlaybackQueueOnlyForIntentionalSingleton(t *testing.T) {
	a := &App{Plex: &plex.Client{}}
	q := a.sessionQueue()
	film := &plex.Item{Type: "movie"}
	q.reset([]*plex.Item{film}, 0, queueMode{})
	if q.playbackItems() != nil || len(q.items) != 1 {
		t.Fatal("a standalone play needs a resume point but no in-player queue shortcut")
	}
	q.clear()
	a.enqueueItem(film, false)
	if !slices.Equal(q.playbackItems(), []*plex.Item{film}) {
		t.Fatal("a deliberately queued single title has no in-player queue")
	}
}
