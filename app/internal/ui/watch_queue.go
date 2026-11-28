package ui

import (
	"slices"

	"plexcrt/internal/plex"
)

// watchQueue belongs to one signed-in client for the lifetime of the app.
// index identifies an occurrence, even when a playlist repeats a title.
type watchQueue struct {
	client    *plex.Client
	items     []*plex.Item
	added     []bool // parallel to items; true for a title chosen with a Queue action
	index     int
	offset    int    // last stopped position of this occurrence, in seconds
	versionID string // edition played at that position, independent of the browsed item's selection
	started   bool
	origin    queueMode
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

func (q *watchQueue) reset(items []*plex.Item, index int, origin queueMode) {
	q.clear()
	q.items = slices.Clone(items)
	q.added = make([]bool, len(items))
	q.index, q.started, q.origin = index, true, origin
}

func (q *watchQueue) manuallyAdded(index int) bool {
	return index >= 0 && index < len(q.added) && q.added[index]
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
	at := q.firstEditable()
	if !next {
		// A saved playlist or shuffled show was explicitly chosen in full.
		// In a regular season, put the user's picks before automatic episodes.
		if q.origin.playlist || q.origin.shuffled {
			at = len(q.items)
		} else {
			for i := len(q.items) - 1; i >= at; i-- {
				if q.manuallyAdded(i) {
					at = i + 1
					break
				}
			}
		}
	}
	q.items = slices.Insert(q.items, at, it)
	q.added = slices.Insert(q.added, at, true)
}

func (q *watchQueue) remove(index int) bool {
	if index < q.firstEditable() || index >= len(q.items) {
		return false
	}
	q.items = slices.Delete(q.items, index, index+1)
	q.added = slices.Delete(q.added, index, index+1)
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
	it, added := q.items[from], q.added[from]
	q.items = slices.Insert(slices.Delete(q.items, from, from+1), to, it)
	q.added = slices.Insert(slices.Delete(q.added, from, from+1), to, added)
	return true
}
