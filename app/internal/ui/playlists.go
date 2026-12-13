package ui

import (
	"context"
	"time"

	"plexcrt/internal/gfx"
	"plexcrt/internal/input"
	"plexcrt/internal/plex"
)

// playlistBrowser shows the server's saved video playlists, or the ordered
// videos in one selected playlist. Each level keeps its own cursor on Back.
type playlistBrowser struct {
	app     *App
	list    *plex.Item // nil on the catalogue
	items   []*plex.Item
	cur     int
	resume  *watchQueue     // retained lineup for this saved playlist
	reports <-chan struct{} // last playback session seen by this screen
}

const (
	playlistListY   = ListY0 + 8
	playlistRows    = (SafeBottom - 28 - playlistListY) / MenuRowH
	playlistActions = 2 // Play all and Shuffle precede the videos
)

// OpenPlaylists opens the active profile's playlists on the selected server.
func (a *App) OpenPlaylists() {
	client := a.Plex
	if client == nil {
		return
	}
	a.requestServerWithTimeout(0, func(ctx context.Context) (func(), error) {
		lists, err := client.VideoPlaylists(ctx)
		return func() { a.Push(&playlistBrowser{app: a, items: lists}) }, err
	})
}

func (p *playlistBrowser) open(list *plex.Item) {
	a := p.app
	client := a.Plex
	a.requestServerWithTimeout(0, func(ctx context.Context) (func(), error) {
		items, err := client.PlaylistItems(ctx, list.RatingKey)
		return func() {
			visible := make([]*plex.Item, 0, len(items))
			for _, it := range items {
				if a.Keep(it) && a.libraryShown(it) {
					visible = append(visible, it)
				}
			}
			page := &playlistBrowser{app: a, list: list, items: visible}
			page.syncResume()
			a.Push(page)
		}, err
	})
}

// A new playback report identifies a real start, even when another attempt
// was cancelled in a confirmation or version chooser beforehand.
func (p *playlistBrowser) syncResume() {
	if p.list == nil {
		return
	}
	q := p.app.sessionQueue()
	if p.list.RatingKey != "" && q.origin.playlistKey == p.list.RatingKey && len(q.items) > 0 {
		if p.resume == nil || p.reports != p.app.playReports {
			p.cur = 0
		}
		p.resume = q
	} else if p.resume != nil {
		p.resume = nil
		p.cur = max(0, p.cur-1)
	}
	p.reports = p.app.playReports
}

// listRow maps the displayed row to Play all (0), Shuffle (1), or a video.
// A retained queue adds Resume before those rows, at -1.
func (p *playlistBrowser) listRow(row int) int {
	if p.resume != nil {
		return row - 1
	}
	return row
}

func (p *playlistBrowser) rows() int {
	n := len(p.items)
	if p.list != nil && len(p.items) != 0 {
		n += playlistActions
	}
	if p.resume != nil {
		n++
	}
	return n
}

func (p *playlistBrowser) Key(ev input.Event, now time.Time) {
	if ev.Release {
		return
	}
	p.syncResume()
	if ev.Key == input.Right && !ev.Repeat {
		if name := p.longName(); name != "" {
			p.app.Push(&FullText{app: p.app, title: "Playlist name", lines: playlistNameLines(p.app.F.Body, name, SafeW)})
		}
		return
	}
	n := p.rows()
	if n == 0 {
		return
	}
	p.cur = browseListCursor(p.cur, n, ev.Key)
	if ev.Key != input.Enter || ev.Repeat {
		return
	}
	if p.list == nil {
		p.open(p.items[p.cur])
		return
	}
	row := p.listRow(p.cur)
	if row == -1 {
		p.app.playSessionQueue(p.resume.index)
		return
	}
	p.app.playSavedPlaylist(p.list.RatingKey, p.items, max(0, row-playlistActions), row == 1)
}

// Up and Down wrap through a nonempty list; L and R step a page at a time.
func browseListCursor(cur, n int, key input.Key) int {
	switch key {
	case input.Up:
		return (cur + n - 1) % n
	case input.Down:
		return (cur + 1) % n
	case input.JumpBack:
		return max(0, cur-playlistRows)
	case input.JumpFwd:
		return min(n-1, cur+playlistRows)
	}
	return cur
}

func (p *playlistBrowser) rowTitle(row int) string {
	if p.list == nil {
		return p.items[row].Title
	}
	row = p.listRow(row)
	switch row {
	case -1:
		offset := p.resume.startOffset(p.resume.index)
		if offset == 0 {
			return "Continue playlist"
		}
		return "Resume playlist at " + clock(offset)
	case 0:
		return "Play all"
	case 1:
		return "Shuffle"
	}
	return queueItemLabel(p.items[row-playlistActions])
}

func queueItemLabel(it *plex.Item) string {
	if it.Type == "episode" {
		return it.Label()
	}
	return it.Caption()
}

// The series shares the footer with the control hint, leaving the full row
// width for the episode number and title.
func (p *playlistBrowser) footer() string {
	if p.list == nil {
		return ""
	}
	row := p.listRow(p.cur)
	if row == -1 {
		it := p.resume.items[p.resume.index]
		title := numberedQueueItem(p.resume.index, it)
		if it.Type == "episode" && it.GrandTitle != "" {
			title += " - " + it.GrandTitle
		}
		return title
	}
	if row < playlistActions {
		return ""
	}
	hint := "OK to play from here"
	it := p.items[row-playlistActions]
	if it.Type == "episode" && it.GrandTitle != "" {
		return hint + "    |    " + it.GrandTitle
	}
	return hint
}

func (p *playlistBrowser) Draw(c *gfx.Canvas, now time.Time) bool {
	p.syncResume()
	a, f := p.app, p.app.F
	c.Fill(0, 0, c.W, c.H, gfx.Bg)
	title := "Playlists"
	if p.list != nil {
		title = p.list.Title
	}
	a.text(c, MenuX, SafeY, f.Title, gfx.White, fitPlaylistName(f.Title, title, MenuWidth-betaBadgeW))
	n := p.rows()
	if n == 0 {
		if p.list == nil {
			a.text(c, MenuX, playlistListY, f.Body, gfx.GreyHi, "No video playlists for this profile.")
			a.text(c, MenuX, playlistListY+MenuRowH, f.Small, gfx.GreyLo, "Create one in Plex, then reopen Playlists.")
		} else {
			a.text(c, MenuX, playlistListY, f.Body, gfx.GreyHi, "No videos to show in this playlist.")
		}
	}

	first := centredFirst(p.cur, playlistRows, n)
	for row := first; row < min(n, first+playlistRows); row++ {
		y := playlistListY + (row-first)*MenuRowH
		if p.list != nil && p.listRow(row) == playlistActions && first < row {
			c.Fill(MenuX, y-6, MenuWidth, 2, gfx.Bar)
		}
		col := gfx.GreyHi
		if row == p.cur {
			col = gfx.White
			menuFocusBar(c, MenuX, y, f.Body.Height())
		}
		label := p.rowTitle(row)
		if p.list == nil {
			label = fitPlaylistName(f.Body, label, MenuWidth)
		} else {
			label = f.Body.Fit(label, MenuWidth)
		}
		a.text(c, MenuX, y, f.Body, col, label)
	}
	menuScrollbar(c, playlistListY, playlistRows*MenuRowH, first, playlistRows, n)
	footerW := MenuWidth
	if p.longName() != "" {
		const hint = "Right for full name"
		a.textRight(c, MenuRight, SafeBottom-22, f.SmallBold, gfx.GreyHi, hint)
		footerW -= f.SmallBold.Width(hint) + 16
	}
	if footer := p.footer(); footer != "" {
		a.text(c, MenuX, SafeBottom-22, f.SmallBold, gfx.GreyHi, f.SmallBold.Fit(footer, footerW))
	}
	return false
}
