package ui

import (
	"slices"
	"time"

	"plexcrt/internal/access"
	"plexcrt/internal/gfx"
	"plexcrt/internal/input"
	"plexcrt/internal/plex"
)

const (
	queueAction     = "Queue..."
	addToQueue      = "Add to queue"
	viewQueueAction = "View queue"
)

// A single ordinary film has a resume point on its own page. Surface a
// queue when the viewer chose one or there are other titles to navigate.
func (q *watchQueue) hasLineup() bool {
	return len(q.items) > 1 || q.deliberate()
}

// queueFeature gates the playlists and the queue: their menu entries, the
// title pages' queue rows and the playback queue list. Playback itself
// runs the same lineup either way.
var queueFeature = access.Playlists

func (a *App) queueEnabled() bool { return a != nil && a.allowed(queueFeature) }

func (a *App) queueActions(actions []string) []string {
	if !a.queueEnabled() {
		return actions
	}
	if a.sessionQueue().hasLineup() {
		return append(actions, queueAction, viewQueueAction)
	}
	return append(actions, addToQueue)
}

// After adding, one OK opens the lineup. After clearing, the same place
// on the detail page lets the viewer add their first title again.
func queueFocus(actions []string) int {
	if i := slices.Index(actions, viewQueueAction); i >= 0 {
		return i
	}
	return max(0, slices.Index(actions, addToQueue))
}

func (a *App) chooseEnqueue(it *plex.Item, added func()) {
	if a.Plex == nil || it == nil || !it.Playable() {
		return
	}
	add := func(next bool) {
		a.enqueueItem(it, next)
		a.Notice = "Added to queue"
		if next {
			a.Notice = "Queued to play next"
		}
		a.NoticeAt = time.Now()
		added()
	}
	if !a.sessionQueue().hasLineup() {
		add(false)
		return
	}
	a.Push(NewChooser(a, a.top(), "Queue", []string{addToQueue, "Play next"}, -1, func(i int) {
		add(i == 1)
	}))
}

type queueBrowser struct {
	app         *App
	cur         int
	lastIndex   int
	lastReports <-chan struct{} // each played session owns a distinct reports channel
	onClose     func()
}

func (a *App) openQueue() {
	a.openQueueFrom(nil)
}

func (a *App) openQueueFrom(onClose func()) {
	q := a.sessionQueue()
	cur := q.index
	if showStartQueue(q) {
		cur = -1 // Start queue above the first editable title
	}
	a.Push(&queueBrowser{app: a, cur: cur, lastIndex: q.index, lastReports: a.playReports, onClose: onClose})
}

func (s *queueBrowser) left() {
	if s.onClose != nil {
		s.onClose()
	}
}

func showStartQueue(q *watchQueue) bool {
	return len(q.items) > 0 && q.index == 0 && !q.started
}

func (s *queueBrowser) syncCursor(q *watchQueue) {
	// A replay can end on the same index we opened on. Cancelling the
	// version chooser never starts a session and keeps the selected row.
	if s.lastIndex != q.index || s.lastReports != s.app.playReports {
		s.cur = q.index
		s.lastIndex = q.index
		s.lastReports = s.app.playReports
	}
	s.cur = max(-btoi(showStartQueue(q)), min(s.cur, len(q.items))) // Clear queue follows the last item
}

func (s *queueBrowser) Key(ev input.Event, now time.Time) {
	q := s.app.sessionQueue()
	s.syncCursor(q)
	if ev.Release || len(q.items) == 0 {
		return
	}
	head := btoi(showStartQueue(q))
	s.cur = browseListCursor(s.cur+head, head+len(q.items)+1, ev.Key) - head
	if ev.Key != input.Enter || ev.Repeat {
		return
	}
	if s.cur == -1 {
		s.app.playSessionQueue(q.index)
		return
	}
	if s.cur == len(q.items) {
		s.app.Push(NewChooser(s.app, s, "Clear the queue?", []string{"Keep queue", "Clear queue"}, -1, func(i int) {
			if i == 1 {
				q.clear()
				s.cur = 0
				s.app.Notice, s.app.NoticeAt = "Queue cleared", time.Now()
			}
		}))
		return
	}

	at := s.cur
	firstPending := q.firstEditable()
	if at < firstPending {
		s.app.playSessionQueue(at)
		return
	}
	play := "Play from here"
	if offset := q.startOffset(at); offset > 0 {
		play = "Resume at " + clock(offset)
	} else if at == q.index && !showStartQueue(q) {
		play = "Start queue"
	}
	actions := []string{play}
	if at > firstPending {
		actions = append(actions, "Move up")
	}
	if at+1 < len(q.items) {
		actions = append(actions, "Move down")
	}
	actions = append(actions, "Remove from queue")
	s.app.Push(NewChooser(s.app, s, "Queue item", actions, -1, func(i int) {
		switch actions[i] {
		case "Move up":
			if q.move(at, at-1) {
				s.cur = at - 1
			}
		case "Move down":
			if q.move(at, at+1) {
				s.cur = at + 1
			}
		case "Remove from queue":
			if q.remove(at) {
				s.cur = max(0, min(at, len(q.items)-1))
				s.app.Notice, s.app.NoticeAt = "Removed from queue", time.Now()
			}
		default:
			s.app.playSessionQueue(at)
		}
	}))
}

func (s *queueBrowser) Draw(c *gfx.Canvas, now time.Time) bool {
	a, f := s.app, s.app.F
	q := a.sessionQueue()
	s.syncCursor(q)
	c.Fill(0, 0, c.W, c.H, gfx.Bg)
	a.text(c, MenuX, SafeY, f.Title, gfx.White, "Queue")
	if len(q.items) == 0 {
		a.text(c, MenuX, playlistListY, f.Body, gfx.GreyHi, "Your queue is empty.")
		a.text(c, MenuX, playlistListY+MenuRowH, f.Small, gfx.GreyLo, "Choose Add to queue on a movie or episode.")
		a.text(c, MenuX, SafeBottom-22, f.SmallBold, gfx.GreyHi, "Back to return")
		return false
	}
	head := btoi(showStartQueue(q))
	total := head + len(q.items) + 1
	first := centredFirst(s.cur+head, playlistRows, total)
	for i := first; i < min(total, first+playlistRows); i++ {
		y := playlistListY + (i-first)*MenuRowH
		row := i - head
		col, label, width := gfx.GreyHi, "Clear queue", MenuWidth
		if row == len(q.items) {
			c.Fill(MenuX, y-6, MenuWidth, 2, gfx.Bar)
		} else if row < 0 {
			label = "Start queue"
		} else {
			if head == 1 && row == 0 && first == 0 {
				c.Fill(MenuX, y-6, MenuWidth, 2, gfx.Bar)
			}
			label = numberedQueueItem(row, q.items[row])
			if row < q.index {
				col = gfx.GreyLo
			}
			state := ""
			if offset := q.startOffset(row); offset > 0 {
				state = "Resume " + clock(offset)
			} else if row == q.index {
				state = "Start here"
				if head == 1 {
					state = "First up"
				}
			}
			if state != "" {
				w := f.SmallBold.Width(state)
				a.text(c, MenuRight-w, y+2, f.SmallBold, gfx.Amber, state)
				width -= w + 16
			}
		}
		if row == s.cur {
			col = gfx.White
			menuFocusBar(c, MenuX, y, f.Body.Height())
		}
		a.text(c, MenuX, y, f.Body, col, f.Body.Fit(label, width))
	}
	menuScrollbar(c, playlistListY, playlistRows*MenuRowH, first, playlistRows, total)
	if s.cur >= 0 && s.cur < len(q.items) {
		hint := "OK for actions"
		if s.cur < q.firstEditable() {
			hint = "OK to play from here"
			if s.cur == q.index && q.startOffset(s.cur) > 0 {
				hint = "OK to resume queue"
			}
		}
		if it := q.items[s.cur]; it.Type == "episode" && it.GrandTitle != "" {
			hint += "    |    " + it.GrandTitle
		}
		a.text(c, MenuX, SafeBottom-22, f.SmallBold, gfx.GreyHi, f.SmallBold.Fit(hint, MenuWidth))
	}
	return false
}

func numberedQueueItem(index int, it *plex.Item) string {
	return itoa(index+1) + ". " + queueItemLabel(it)
}
