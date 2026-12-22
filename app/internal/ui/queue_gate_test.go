package ui

import (
	"slices"
	"testing"
	"time"

	"plexcrt/internal/access"
	"plexcrt/internal/input"
	"plexcrt/internal/plex"
)

// gateQueue puts the shipped gate back for one test: playlists and the
// queue are a beta feature, shown only with Show beta features on.
func gateQueue(t *testing.T) {
	t.Helper()
	old := queueFeature
	queueFeature = access.Playlists
	t.Cleanup(func() { queueFeature = old })
}

func menuTypes(a *App) []string {
	items, _ := a.menuItems()
	types := make([]string, len(items))
	for i, it := range items {
		types[i] = it.Type
	}
	return types
}

func TestPlaylistsAndQueueAreABetaFeature(t *testing.T) {
	if !access.Playlists.Beta || access.Playlists.Premium {
		t.Fatal("playlists and the queue should be free and in beta")
	}
	gateQueue(t)
	a := &App{Plex: &plex.Client{}, Cfg: &Config{}}
	film, other := &plex.Item{Type: "movie", RatingKey: "1", ViewOffset: 40}, &plex.Item{Type: "movie", RatingKey: "2"}
	q := a.sessionQueue()
	q.reset([]*plex.Item{film, other}, 0, queueMode{playlist: true})
	q.queueStop = queueStop{offset: 375}

	if types := menuTypes(a); slices.Contains(types, "playlists") || slices.Contains(types, "queue") {
		t.Fatalf("the menu offered a beta entry with the toggle off: %v", types)
	}
	if got := a.queueActions([]string{"Play"}); !slices.Equal(got, []string{"Play"}) {
		t.Fatalf("a title page offered the queue with the toggle off: %v", got)
	}
	if got := a.detailResumeOffset(film); got != 40 {
		t.Fatalf("resume used the hidden queue's stop: %d", got)
	}
	p := &Playing{app: a, item: film, queue: q.items, send: func(string) {}}
	if items, _ := p.moreRows(nil, nil, -1); slices.Contains(items, moreQueue) {
		t.Fatal("More offered the queue with the toggle off")
	}
	p.Key(input.Event{Key: input.Down}, time.Now())
	if p.list != nil {
		t.Fatal("Down opened the queue with the toggle off")
	}

	a.Cfg.ShowBeta = true
	if types := menuTypes(a); !slices.Contains(types, "playlists") || !slices.Contains(types, "queue") {
		t.Fatalf("the menu lacks the beta entries with the toggle on: %v", types)
	}
	if got := a.queueActions([]string{"Play"}); !slices.Equal(got, []string{"Play", queueAction, viewQueueAction}) {
		t.Fatalf("a title page lacks the queue rows with the toggle on: %v", got)
	}
	if got := a.detailResumeOffset(film); got != 375 {
		t.Fatalf("resume ignored the queue's stop: %d", got)
	}
	if items, _ := p.moreRows(nil, nil, -1); !slices.Contains(items, moreQueue) {
		t.Fatal("More lacks the queue with the toggle on")
	}
	p.Key(input.Event{Key: input.Down}, time.Now())
	if p.list == nil || p.list.kind != moreQueue {
		t.Fatal("Down did not open the queue with the toggle on")
	}

	// Turning the toggle off drops the lineup: nothing can show it again.
	a.Cfg.ShowBeta = false
	a.accessChanged()
	if len(a.sessionQueue().items) != 0 {
		t.Fatal("the hidden queue was kept")
	}
}

// With the toggle off a stopped shuffle never asks about a queue the viewer
// cannot see: the next title simply replaces it, as it always did.
func TestHiddenQueueNeverAsksToKeepIt(t *testing.T) {
	for _, shown := range []bool{false, true} {
		gateQueue(t)
		r := newVersionRig(t, 300)
		a := r.a
		a.Cfg.ShowBeta = shown
		ep, film := r.item(t, "ep1"), r.item(t, "film")
		a.playSettled(ep, 0, []*plex.Item{ep, r.item(t, "ep2")}, 0, nil, queueMode{shuffled: true}, "")
		if !sameParts(r.playedParts(), "pep1-12") {
			t.Fatalf("the shuffle did not start: %v", r.playedParts())
		}
		a.PlayAt(film, 0)
		ch, _ := a.top().(*Chooser)
		if asked := ch != nil && slices.Contains(ch.items, "Replace queue"); asked != shown {
			t.Fatalf("show beta features %t: asked to keep the queue = %t", shown, asked)
		}
	}
}
