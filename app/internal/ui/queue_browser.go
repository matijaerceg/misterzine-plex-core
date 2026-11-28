package ui

import (
	"time"

	"plexcrt/internal/gfx"
	"plexcrt/internal/input"
	"plexcrt/internal/plex"
)

const queueAction = "Queue..."

func (a *App) chooseEnqueue(it *plex.Item) {
	if a.Plex == nil || it == nil || !it.Playable() {
		return
	}
	a.Push(NewChooser(a, a.top(), "Queue", []string{"Play next", "Add to queue"}, -1, func(i int) {
		a.enqueueItem(it, i == 0)
		a.Notice = "Added to queue"
		if i == 0 {
			a.Notice = "Queued to play next"
		}
		a.NoticeAt = time.Now()
	}))
}

type queueBrowser struct {
	app         *App
	cur         int
	lastIndex   int
	lastReports <-chan struct{} // each played session owns a distinct reports channel
}

func (a *App) openQueue() {
	start := a.sessionQueue().index
	a.Push(&queueBrowser{app: a, cur: start, lastIndex: start, lastReports: a.playReports})
}

func (s *queueBrowser) syncCursor(q *watchQueue) {
	// A replay can end on the same index we opened on. Cancelling the
	// version chooser never starts a session and keeps the selected row.
	if s.lastIndex != q.index || s.lastReports != s.app.playReports {
		s.cur = q.index
		s.lastIndex = q.index
		s.lastReports = s.app.playReports
	}
	s.cur = max(0, min(s.cur, len(q.items))) // Clear queue follows the last item
}

func (s *queueBrowser) Key(ev input.Event, now time.Time) {
	q := s.app.sessionQueue()
	s.syncCursor(q)
	if ev.Release || len(q.items) == 0 {
		return
	}
	s.cur = browseListCursor(s.cur, len(q.items)+1, ev.Key)
	if ev.Key != input.Enter || ev.Repeat {
		return
	}
	if s.cur == len(q.items) {
		s.app.Push(NewChooser(s.app, s, "Clear the queue?", []string{"Keep queue", "Clear queue"}, -1, func(i int) {
			if i == 1 {
				q.clear()
				s.cur = 0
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
	if at == q.index {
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
		return false
	}
	total := len(q.items) + 1
	first := centredFirst(s.cur, playlistRows, total)
	for row := first; row < min(total, first+playlistRows); row++ {
		y := playlistListY + (row-first)*MenuRowH
		col, label, width := gfx.GreyHi, "Clear queue", MenuWidth
		if row == len(q.items) {
			c.Fill(MenuX, y-6, MenuWidth, 2, gfx.Bar)
		} else {
			label = numberedQueueItem(row, q.items[row])
			if row < q.index {
				col = gfx.GreyLo
			}
			if row == q.index {
				state := "Start here"
				if q.started {
					state = "Resume here"
				}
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
	if s.cur < len(q.items) {
		hint := "OK for actions"
		if s.cur < q.firstEditable() {
			hint = "OK to play from here"
			if s.cur == q.index {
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
