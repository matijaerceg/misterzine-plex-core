package ui

import (
	"strings"

	"plexcrt/internal/gfx"
)

// Plex has folded server titles into the single-byte glyphs of the CRT font.
func playlistNamePrefix(f *gfx.Font, name string, width int) int {
	for i := 0; i < len(name); i++ {
		width -= f.Width(name[i : i+1])
		if width < 0 {
			return i
		}
	}
	return len(name)
}

// Keep the end as well as the beginning: related playlists are often
// distinguished by a suffix such as a year or volume number.
func fitPlaylistName(f *gfx.Font, name string, width int) string {
	if playlistNamePrefix(f, name, width) == len(name) {
		return name
	}
	tail, tailW := len(name), 0
	for tail > 0 {
		w := f.Width(name[tail-1 : tail])
		if tailW+w > width/3 {
			break
		}
		tail--
		tailW += w
	}
	// Break between words where possible; a single long word still keeps
	// both ends. Include spaces beside the ellipsis in the width budget.
	const gap = " ... "
	end := playlistNamePrefix(f, name, width-tailW-f.Width(gap))
	if end < len(name) && name[end] != ' ' {
		if space := strings.LastIndexByte(name[:end], ' '); space > 0 {
			end = space
		}
	}
	if tail > 0 && name[tail-1] != ' ' {
		if space := strings.IndexByte(name[tail:], ' '); space >= 0 && tail+space+1 < len(name) {
			tail += space + 1
		}
	}
	return strings.TrimRight(name[:end], " ") + gap + strings.TrimLeft(name[tail:], " ")
}

// The full name screen also wraps uninterrupted strings (such as a filename)
// so no part of an otherwise legal title disappears at the edge.
func playlistNameLines(f *gfx.Font, name string, width int) []string {
	var lines []string
	for name != "" {
		end := max(1, playlistNamePrefix(f, name, width))
		if end < len(name) {
			if space := strings.LastIndexByte(name[:end+1], ' '); space > 0 {
				end = space
			}
		}
		lines = append(lines, name[:end])
		name = strings.TrimLeft(name[end:], " ")
	}
	return lines
}

// longName is the title Right can expand from the current screen.
func (p *playlistBrowser) longName() string {
	if p.list != nil {
		if playlistNamePrefix(p.app.F.Title, p.list.Title, MenuWidth-betaBadgeW) < len(p.list.Title) {
			return p.list.Title
		}
	} else if len(p.items) > 0 {
		name := p.items[p.cur].Title
		if playlistNamePrefix(p.app.F.Body, name, MenuWidth) < len(name) {
			return name
		}
	}
	return ""
}
