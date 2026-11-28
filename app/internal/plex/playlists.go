package plex

import (
	"context"
	"net/url"
)

// VideoPlaylists lists the active user's regular and smart video playlists.
func (c *Client) VideoPlaylists(ctx context.Context) ([]*Item, error) {
	// Plex's flat playlist view includes lists nested inside playlist folders.
	q := url.Values{"type": {"15"}, "playlistType": {"video"}}
	return c.orderedItems(ctx, "/playlists", q, func(x *xmlItem) *Item {
		if x.XMLName.Local != "Playlist" || x.PlaylistType != "video" || x.RatingKey == "" {
			return nil
		}
		it := x.item()
		if it.Thumb == "" {
			it.Thumb = x.Composite
		}
		return it
	})
}

// PlaylistItems keeps the server's order, including repeat appearances of
// the same movie or episode. Smart playlists are resolved by the server.
func (c *Client) PlaylistItems(ctx context.Context, playlistKey string) ([]*Item, error) {
	path := "/playlists/" + url.PathEscape(playlistKey) + "/items"
	return c.orderedItems(ctx, path, url.Values{}, func(x *xmlItem) *Item {
		if x.XMLName.Local != "Video" || x.RatingKey == "" {
			return nil
		}
		it := x.item()
		if !it.Playable() {
			return nil
		}
		return it
	})
}
