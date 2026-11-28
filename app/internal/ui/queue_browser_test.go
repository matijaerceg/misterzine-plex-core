package ui

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"plexcrt/internal/gfx"
	"plexcrt/internal/input"
	"plexcrt/internal/plex"
)

func pickQueueAction(t *testing.T, a *App, label string) {
	t.Helper()
	ch, ok := a.top().(*Chooser)
	if !ok {
		t.Fatalf("wanted a chooser for %q, got %T", label, a.top())
	}
	at := slices.Index(ch.items, label)
	if at < 0 {
		t.Fatalf("missing %q in %v", label, ch.items)
	}
	now := time.Now()
	for ch.cur < at {
		a.key(input.Event{Key: input.Down}, now)
	}
	a.key(input.Event{Key: input.Enter}, now)
}

func TestQueueBrowserFollowsPlaybackReturningToSameIndex(t *testing.T) {
	r := newVersionRig(t, 0)
	a := r.a
	a.T = gfx.NewTextCache(0, nil)
	a.Player.exec = func(_ string, args ...string) *exec.Cmd {
		position := "375"
		if strings.Contains(args[len(args)-1], "/parts/pfilm-") {
			position = "1000"
		}
		return exec.Command("sh", "-c", `printf 'state=playing\nposition=%s\nduration=1000\n' "$1" > "$2"`, "worker", position, a.Player.Status)
	}
	film, episode := r.item(t, "film"), r.item(t, "ep1")
	q := a.sessionQueue()
	q.reset([]*plex.Item{film, episode}, 1, queueMode{playlist: true})
	a.openQueue()
	screen := a.top().(*queueBrowser)
	now := time.Now()
	a.key(input.Event{Key: input.Up}, now)
	a.key(input.Event{Key: input.Enter}, now)
	r.chooser(t)
	a.key(input.Event{Key: input.Back}, now)
	screen.syncCursor(q)
	if screen.cur != 0 || q.index != 1 {
		t.Fatal("cancelling the version picker lost focus on the chosen movie")
	}
	a.key(input.Event{Key: input.Enter}, now)
	r.pick(t, 1)
	screen.syncCursor(q)
	if q.index != 1 || q.offset != 375 || screen.cur != 1 {
		t.Fatalf("replayed movie followed by stopped episode: queue %d at %d, focus %d", q.index, q.offset, screen.cur)
	}
}

func TestQueueBrowserNumbersDuplicateOccurrences(t *testing.T) {
	it := &plex.Item{Type: "movie", Title: "Intermission"}
	if first, second := numberedQueueItem(0, it), numberedQueueItem(11, it); first != "1. Intermission" || second != "12. Intermission" {
		t.Fatalf("same video in two queue positions: %q and %q", first, second)
	}
}

func TestQueueActionsFromMovieAndEpisode(t *testing.T) {
	a := betaTestApp(t)
	a.Plex = plex.New("", "", "", "test-device")
	now := time.Now()
	film := &plex.Item{Type: "movie", Title: "Feature", RatingKey: "film"}
	p := &Preplay{app: a, item: film}
	p.rebuild()
	a.Push(p)
	p.cur = slices.Index(p.actions, addToQueue)
	if p.cur != 1 {
		t.Fatal("Add to queue should be directly below Play on the first movie")
	}
	a.key(input.Event{Key: input.Enter}, now)
	if a.top() != p || !slices.Equal(a.sessionQueue().items, []*plex.Item{film}) || a.Notice != "Added to queue" ||
		p.actions[p.cur] != viewQueueAction {
		t.Fatal("adding the first film should leave View queue focused on the same detail page")
	}
	p.periodic.pending = make(chan viewResult, 1)
	p.periodic.pending <- viewResult{items: []*plex.Item{{Type: "movie", Title: "Feature", RatingKey: "film", ViewOffset: 30}}}
	p.pollRefresh(now)
	if p.actions[p.cur] != viewQueueAction {
		t.Fatal("a background refresh moved focus off View queue")
	}
	a.key(input.Event{Key: input.Enter}, now)
	if q, ok := a.top().(*queueBrowser); !ok || q.cur != -1 {
		t.Fatal("OK after adding should open the queue on Start queue")
	}
	a.key(input.Event{Key: input.Back}, now)
	a.Pop()

	ep := &plex.Item{Type: "episode", Title: "Pilot", RatingKey: "episode", ChaptersLoaded: true}
	season := &Season{app: a, eps: []*plex.Item{ep}}
	season.rebuild()
	if !slices.Contains(season.actions, queueAction) {
		t.Fatal("episode is missing its Queue action")
	}
	season.do(queueAction)
	if ch := a.top().(*Chooser); ch.items[ch.cur] != addToQueue {
		t.Fatal("building a queue must default to appending titles")
	}
	a.key(input.Event{Key: input.Enter}, now)
	if !slices.Equal(a.sessionQueue().items, []*plex.Item{film, ep}) || season.actions[season.act] != viewQueueAction {
		t.Fatal("accepting the default should preserve the order in which the titles were added")
	}
	season.do(queueAction)
	pickQueueAction(t, a, "Play next")
	if !slices.Equal(a.sessionQueue().items, []*plex.Item{ep, film, ep}) || a.Notice != "Queued to play next" {
		t.Fatal("Play next did not put the episode ahead of the unstarted movie")
	}
}

func TestDetailReturnsToAddAfterClearingAndHidesOrdinarySoloPlay(t *testing.T) {
	a := betaTestApp(t)
	a.Plex = &plex.Client{}
	film := &plex.Item{Type: "movie", Title: "Feature"}
	p := &Preplay{app: a, item: film}
	q := a.sessionQueue()
	q.reset([]*plex.Item{film}, 0, queueMode{})
	if q.hasLineup() {
		t.Fatal("ordinary standalone playback should resume from the movie's own page")
	}
	q.clear()
	p.rebuild()
	a.Push(p)
	press := func(k input.Key) { a.key(input.Event{Key: k}, time.Now()) }
	press(input.Down) // Add to queue
	press(input.Enter)
	press(input.Enter) // View queue
	press(input.Up)    // Start queue wraps to Clear queue
	press(input.Enter)
	pickQueueAction(t, a, "Clear queue")
	if a.Notice != "Queue cleared" {
		t.Fatalf("clearing left a stale message: %q", a.Notice)
	}
	press(input.Back)
	if a.top() != p || p.actions[p.cur] != addToQueue || slices.Contains(p.actions, viewQueueAction) {
		t.Fatal("the original detail page should again offer to add the first title")
	}
}

func TestFirstAddAfterStoppingStandaloneMovie(t *testing.T) {
	for _, sameMovie := range []bool{false, true} {
		name := "another movie starts a fresh queue"
		if sameMovie {
			name = "the same movie keeps its place once"
		}
		t.Run(name, func(t *testing.T) {
			a := betaTestApp(t)
			a.Plex = &plex.Client{}
			stopped := &plex.Item{Type: "movie", RatingKey: "last", Title: "Last night"}
			q := a.sessionQueue()
			q.reset([]*plex.Item{stopped}, 0, queueMode{})
			q.offset, q.versionID = 375, "evening-edition"
			selected := &plex.Item{Type: "movie", RatingKey: "tonight", Title: "Tonight"}
			if sameMovie {
				refreshed := *stopped
				selected = &refreshed
			}
			p := &Preplay{app: a, item: selected}
			p.rebuild()
			a.Push(p)
			p.cur = slices.Index(p.actions, addToQueue)
			if p.cur < 0 {
				t.Fatal("missing first Add to queue action")
			}
			pressOK := func() { a.key(input.Event{Key: input.Enter}, time.Now()) }
			pressOK() // Add to queue
			pressOK() // View queue
			screen, ok := a.top().(*queueBrowser)
			if !ok || !slices.Equal(q.items, []*plex.Item{selected}) || !q.manuallyAdded(0) {
				t.Fatalf("expected only the chosen film in the queue, got %d entries", len(q.items))
			}
			if sameMovie {
				if screen.cur != 0 || !q.started || q.offset != 375 || q.versionID != "evening-edition" {
					t.Fatal("adding the stopped film lost its resume position or edition")
				}
			} else if screen.cur != -1 || q.started || q.offset != 0 || q.versionID != "" {
				t.Fatal("the new queue inherited the previous film's position")
			}
		})
	}
}

func TestQueueBrowserEditsUpcomingAndConfirmsClear(t *testing.T) {
	a := betaTestApp(t)
	a.Plex = plex.New("", "", "", "test-device")
	q := a.sessionQueue()
	hasEntry := func() bool {
		items, _ := a.menuItems()
		return slices.ContainsFunc(items, func(it *plex.Item) bool { return it.Type == "queue" })
	}
	if hasEntry() {
		t.Fatal("empty queue is in the drawer")
	}
	past := &plex.Item{Type: "movie", Title: "Earlier"}
	current := &plex.Item{Type: "movie", Title: "Current"}
	first := &plex.Item{Type: "movie", Title: "First pending"}
	second := &plex.Item{Type: "movie", Title: "Second pending"}
	q.reset([]*plex.Item{past, current, first, second}, 1, queueMode{})
	if !hasEntry() {
		t.Fatal("filled queue is missing from the drawer")
	}
	a.openQueue()
	screen := a.top().(*queueBrowser)
	if screen.cur != q.index {
		t.Fatal("opening did not focus the stopped video")
	}
	now := time.Now()
	press := func(key input.Key) { a.key(input.Event{Key: key}, now) }
	press(input.Down)
	press(input.Enter)
	if slices.Contains(a.top().(*Chooser).items, "Move up") {
		t.Fatal("first upcoming item could move ahead of stopped video")
	}
	pickQueueAction(t, a, "Move down")
	if screen.cur != 3 || !slices.Equal(q.items, []*plex.Item{past, current, second, first}) {
		t.Fatal("row or selection did not follow Move down")
	}
	press(input.Enter)
	a.Notice, a.NoticeAt = "Added to queue", now
	pickQueueAction(t, a, "Remove from queue")
	if screen.cur != 2 || !slices.Equal(q.items, []*plex.Item{past, current, second}) {
		t.Fatal("Remove should focus the nearest video")
	}
	if a.Notice != "Removed from queue" || a.NoticeAt.Before(now) {
		t.Fatalf("removing left a stale message: %q", a.Notice)
	}
	press(input.Down)
	press(input.Enter)
	pickQueueAction(t, a, "Keep queue")
	if len(q.items) != 3 {
		t.Fatal("default confirmation cleared the queue")
	}
	press(input.Enter)
	pickQueueAction(t, a, "Clear queue")
	if len(q.items) != 0 || hasEntry() {
		t.Fatal("clear did not remove the lineup and its drawer entry")
	}
}
