package ui

import (
	"plexcrt/internal/gfx"
	"plexcrt/internal/plex"
)

const (
	queueShortcut = "Down twice for queue"
	queueRows     = 8
	queueFooterY  = OsdListTop + queueRows*OsdListRowH
)

// queueShown reports whether this playback offers its queue list: there is
// a lineup, and the feature is on.
func (p *Playing) queueShown() bool { return len(p.queue) > 0 && p.app.queueEnabled() }

func (p *Playing) openQueue(fromVideo bool) {
	first := max(0, min(p.idx-queueRows/2, len(p.queue)-queueRows))
	p.list = &listMode{kind: moreQueue, queue: p.queue, set: p.idx, cur: p.idx,
		queueFirst: first, fromVideo: fromVideo, downHeld: fromVideo}
	p.dirty = true
}

// Moving within a page can use the hardware focus bar alone if the footer
// still describes the same series and action.
func (l *listMode) moveQueue(next int, page bool) {
	if next == l.cur {
		return
	}
	first := l.queueFirst
	if page {
		first += next - l.cur
	}
	first = max(0, min(min(first, next), len(l.queue)-queueRows))
	first = max(first, next-queueRows+1)
	if l.loaded && (first != l.queueFirst || next == l.set || l.cur == l.set ||
		queueDetail(l.queue[next]) != queueDetail(l.queue[l.cur])) {
		l.loaded = false
	}
	l.queueFirst, l.cur = first, next
}

func queueDetail(it *plex.Item) string {
	if it.Type == "episode" && it.GrandTitle != "" {
		return it.GrandTitle
	}
	title := it.Caption()
	if it.Year > 0 {
		title += " (" + itoa(it.Year) + ")"
	}
	return title
}

func (p *Playing) showQueuePage(osd OSD) {
	l := p.list
	osd.Dot(0, 0, 0, false)
	if !l.loaded || p.last != "list" {
		c := p.drawQueuePage()
		l.loaded, p.last = true, "list"
		p.setJitter(osd, true)
		p.painter.do(func() {
			osd.Upload(0, c, 240)
			osd.ShowAt(0, SafeY, c.W, c.H, 0)
		})
	}
	y := SafeY + OsdListTop + (l.cur-l.queueFirst)*OsdListRowH
	osd.Bar(p.menuX()-MenuBarGap-BarW, y+2, BarW, p.app.F.Body.Height()-4, p.barColour(), true)
}

func (p *Playing) drawQueuePage() *gfx.Canvas {
	l := p.list
	c := gfx.NewCanvas(OsdListW, OsdListH)
	x, right := p.menuX(), c.W-OsdListPad
	vcr := p.app.vcr()
	bg, title, item, muted := gfx.Bg, gfx.White, gfx.GreyHi, gfx.Grey
	if vcr {
		bg, title, item, muted = vcrBlue, vcrText, vcrText, vcrLo
	}
	c.Fill(0, 0, c.W, c.H, bg)
	text := func(x, y, width int, f *gfx.Font, col gfx.Color, s string) {
		if vcr {
			c.PixelText(x, y, vcrSmall, col, vcrShadow, vcrSmall.Fit(s, width))
		} else {
			c.Text(x, y, f, col, f.Fit(s, width))
		}
	}
	f := p.app.F
	// The playing position stays anchored even when the checked row is many
	// pages away. Reserve the space beside it before fitting the heading.
	position := "Playing " + itoa(l.set+1) + " / " + itoa(len(l.queue))
	var positionFont fitter = f.Body
	if vcr {
		positionFont = vcrSmall
	}
	position = positionFont.Fit(position, right-x-88)
	positionX := right - positionFont.Width(position)
	text(x, 16, positionX-x-12, f.Title, title, "Queue")
	text(positionX, 18, right-positionX, f.Body, muted, position)
	for i := l.queueFirst; i < min(l.queueFirst+queueRows, len(l.queue)); i++ {
		y := OsdListTop + (i-l.queueFirst)*OsdListRowH
		text(x, y, listItemW(x, 0), f.Body, item, l.rowTitle(i))
		if i == l.set {
			if vcr {
				c.PixelText(c.W-34, y, vcrSmall, vcrText, vcrShadow, string(gfx.PixelTick))
			} else {
				tick(c, c.W-30, y+f.Body.Height()/2, gfx.GreyHi)
			}
		}
	}
	c.Fill(x, queueFooterY+2, right-x, 2, muted)
	text(x, queueFooterY+10, right-x, f.Body, title, queueDetail(l.queue[l.cur]))
	hint := "Up/Down select"
	if len(l.queue) > queueRows {
		hint = "Left/Right page"
	}
	if l.cur == l.set {
		hint += "    OK return"
	} else {
		hint += "    OK play"
	}
	text(x, queueFooterY+45, right-x, f.SmallBold, muted, hint)
	return c
}
