package ui

import (
	"slices"

	"plexcrt/internal/plex"
)

// watchQueue belongs to one signed-in client for the lifetime of the app.
// index identifies an occurrence, even when a playlist repeats a title.
type watchQueue struct {
	client  *plex.Client
	items   []*plex.Item
	entries []queueEntry // per occurrence, in the same order as items
	index   int
	queueStop
	started bool
	origin  queueMode
}

type queueStop struct {
	offset    int    // position in seconds
	versionID string // edition that position belongs to
}

type queueEntry struct {
	added       bool
	interrupted *queueStop // immutable while waiting for this occurrence to resume
}

func (e queueEntry) chosen() bool {
	return e.added || e.interrupted != nil
}

// Render thread only. A new connection may be a different profile or server
// with the same library keys. Its first view always starts with an empty queue.
func (a *App) sessionQueue() *watchQueue {
	if a.Plex != a.lineup.client {
		a.lineup = watchQueue{client: a.Plex}
	}
	return &a.lineup
}

func (q *watchQueue) clear() {
	*q = watchQueue{client: q.client}
}

// Apply changed browsing filters to the local order, including history
// reachable with Previous. A removed stop never belongs to its successor.
func (a *App) filterQueue() {
	q := a.sessionQueue()
	kept, index := 0, q.index
	for i, it := range q.items {
		if !a.Keep(it) || !a.libraryShown(it) {
			if i < q.index {
				index--
			} else if i == q.index {
				q.started, q.queueStop = false, queueStop{}
			}
			continue
		}
		q.items[kept], q.entries[kept] = it, q.entries[i]
		kept++
	}
	if index == kept {
		q.clear()
		return
	}
	q.index = index
	q.items = slices.Delete(q.items, kept, len(q.items))
	q.entries = slices.Delete(q.entries, kept, len(q.entries))
}

func (q *watchQueue) reset(items []*plex.Item, index int, origin queueMode) {
	q.clear()
	q.items = slices.Clone(items)
	q.entries = make([]queueEntry, len(items))
	q.index, q.started, q.origin = index, true, origin
}

func (q *watchQueue) manuallyAdded(index int) bool {
	return index >= 0 && index < len(q.entries) && q.entries[index].added
}

// deliberate reports whether replacing the queue would discard a title the
// viewer chose, including a stopped playlist or a manually assembled lineup.
func (q *watchQueue) deliberate() bool {
	return len(q.items) > 0 && (q.origin.playlist || q.origin.shuffled || slices.ContainsFunc(q.entries[q.index:], queueEntry.chosen))
}

func (q *watchQueue) firstMatch(it *plex.Item) int {
	for i := q.index; i < len(q.items); i++ {
		if q.items[i] == it || it.RatingKey != "" && q.items[i].RatingKey == it.RatingKey {
			return i
		}
	}
	return -1
}

func (q *watchQueue) stopAt(index int) *queueStop {
	if index == q.index && q.started {
		return &q.queueStop
	}
	return q.entries[index].interrupted
}

// The queue browser and player use the same starting point for an occurrence.
func (q *watchQueue) startOffset(index int) int {
	if stop := q.stopAt(index); stop != nil {
		return stop.offset
	}
	return startOf(q.items[index], q.origin.playlist || q.origin.shuffled || q.manuallyAdded(index))
}

// Stage a title page's Play without mutating the live queue during the
// beta/edition chooser. A pending match moves ahead of the interrupted title.
func (q *watchQueue) playFirst(it *plex.Item, match int, resume bool) *watchQueue {
	pending := *q
	pending.items, pending.entries = slices.Clone(q.items), slices.Clone(q.entries)
	if match != q.index {
		if q.started {
			stop := q.queueStop
			pending.entries[q.index].interrupted = &stop
		}
		var bookmark *queueStop
		if match >= 0 {
			bookmark = q.entries[match].interrupted
			pending.remove(match)
		}
		pending.insertPick(q.index, it)
		pending.entries[q.index].interrupted = bookmark
		pending.started, pending.queueStop = false, queueStop{}
	} else {
		pending.items[q.index] = it // use the open detail's latest metadata
	}
	if !resume {
		pending.versionID = ""
		pending.entries[q.index].interrupted = nil
	}
	return &pending
}

func (q *watchQueue) insertPick(at int, it *plex.Item) {
	q.items = slices.Insert(q.items, at, it)
	q.entries = slices.Insert(q.entries, at, queueEntry{added: true})
}

func (q *watchQueue) playbackItems() []*plex.Item {
	if q.hasLineup() {
		return q.items
	}
	return nil
}

// The current occurrence stays in place when stopped. If a season ended on
// a countdown, index is already the next unplayed episode and is editable.
func (q *watchQueue) firstEditable() int {
	if q.started {
		return q.index + 1
	}
	return q.index
}

func (a *App) enqueueItem(it *plex.Item, next bool) {
	if a.Plex == nil || it == nil || !it.Playable() {
		return
	}
	q := a.sessionQueue()
	// A standalone stop is hidden from Queue. The first Add should list
	// only the chosen film, keeping its place if it is the one just stopped.
	if len(q.items) == 1 && !q.hasLineup() {
		if q.firstMatch(it) == q.index {
			q.items[q.index] = it
			q.entries[q.index].added = true
			return
		}
		q.clear()
	}
	at := q.firstEditable()
	if !next {
		// A saved playlist or shuffled show was explicitly chosen in full.
		// In a regular season, put the user's picks before automatic episodes.
		if q.origin.playlist || q.origin.shuffled {
			at = len(q.items)
		} else {
			for i := len(q.items) - 1; i >= at; i-- {
				if q.entries[i].chosen() {
					at = i + 1
					break
				}
			}
		}
	}
	q.insertPick(at, it)
}

func (q *watchQueue) remove(index int) bool {
	if index < q.firstEditable() || index >= len(q.items) {
		return false
	}
	q.items = slices.Delete(q.items, index, index+1)
	q.entries = slices.Delete(q.entries, index, index+1)
	if q.index == len(q.items) {
		q.clear() // only history remains
	}
	return true
}

func (q *watchQueue) move(from, to int) bool {
	first := q.firstEditable()
	if from < first || to < first || from >= len(q.items) || to >= len(q.items) || from == to {
		return false
	}
	it, entry := q.items[from], q.entries[from]
	q.items = slices.Insert(slices.Delete(q.items, from, from+1), to, it)
	q.entries = slices.Insert(slices.Delete(q.entries, from, from+1), to, entry)
	return true
}
