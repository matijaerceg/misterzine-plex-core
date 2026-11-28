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
	app   *App
	list  *plex.Item // nil on the catalogue
	items []*plex.Item
	cur   int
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
			a.Push(&playlistBrowser{app: a, list: list, items: visible})
		}, err
	})
}

func (p *playlistBrowser) rows() int {
	if p.list != nil && len(p.items) != 0 {
		return playlistActions + len(p.items)
	}
	return len(p.items)
}

func (p *playlistBrowser) Key(ev input.Event, now time.Time) {
	n := p.rows()
	if n == 0 || ev.Release {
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
	p.app.PlayPlaylist(p.items, max(0, p.cur-playlistActions), p.cur == 1)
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
	switch row {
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
	if p.list == nil || p.cur < playlistActions {
		return ""
	}
	hint := "OK to play from here"
	it := p.items[p.cur-playlistActions]
	if it.Type == "episode" && it.GrandTitle != "" {
		return hint + "    |    " + it.GrandTitle
	}
	return hint
}

func (p *playlistBrowser) Draw(c *gfx.Canvas, now time.Time) bool {
	a, f := p.app, p.app.F
	c.Fill(0, 0, c.W, c.H, gfx.Bg)
	title := "Playlists"
	if p.list != nil {
		title = p.list.Title
	}
	a.text(c, MenuX, SafeY, f.Title, gfx.White, f.Title.Fit(title, MenuWidth-betaBadgeW))
	n := p.rows()
	if n == 0 {
		if p.list == nil {
			a.text(c, MenuX, playlistListY, f.Body, gfx.GreyHi, "No video playlists for this profile.")
			a.text(c, MenuX, playlistListY+MenuRowH, f.Small, gfx.GreyLo, "Create one in Plex, then reopen Playlists.")
		} else {
			a.text(c, MenuX, playlistListY, f.Body, gfx.GreyHi, "No videos to show in this playlist.")
		}
		return false
	}

	first := centredFirst(p.cur, playlistRows, n)
	for row := first; row < min(n, first+playlistRows); row++ {
		y := playlistListY + (row-first)*MenuRowH
		if p.list != nil && row == playlistActions && first < row {
			c.Fill(MenuX, y-6, MenuWidth, 2, gfx.Bar)
		}
		col := gfx.GreyHi
		if row == p.cur {
			col = gfx.White
			menuFocusBar(c, MenuX, y, f.Body.Height())
		}
		a.text(c, MenuX, y, f.Body, col, f.Body.Fit(p.rowTitle(row), MenuWidth))
	}
	menuScrollbar(c, playlistListY, playlistRows*MenuRowH, first, playlistRows, n)
	if footer := p.footer(); footer != "" {
		a.text(c, MenuX, SafeBottom-22, f.SmallBold, gfx.GreyHi, f.SmallBold.Fit(footer, MenuWidth))
	}
	return false
}
