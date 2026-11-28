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
