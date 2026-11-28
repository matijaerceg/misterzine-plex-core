package ui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"plexcrt/internal/input"
	"plexcrt/internal/plex"
)

func TestBrowsePlaylistKeepsFilteredOrderAndParentSelection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/playlists":
			io.WriteString(w, `<MediaContainer size="2">
				<Playlist ratingKey="first" type="playlist" playlistType="video" title="First"/>
				<Playlist ratingKey="double" type="playlist" playlistType="video" title="Double feature"/>
			</MediaContainer>`)
		case "/playlists/double/items":
			io.WriteString(w, `<MediaContainer size="5">
				<Video type="episode" ratingKey="ep" grandparentTitle="Series" parentIndex="1" index="2" title="Arrival"/>
				<Video type="movie" ratingKey="wide" title="Widescreen"><Media aspectRatio="2.35"/></Video>
				<Video type="movie" ratingKey="film" title="Feature"/>
				<Video type="movie" ratingKey="other" librarySectionID="hidden" title="Hidden"/>
				<Video type="episode" ratingKey="ep" grandparentTitle="Series" parentIndex="1" index="2" title="Arrival"/>
			</MediaContainer>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a, root := outageTestApp()
	a.Cfg = &Config{FourThree: true, HiddenLibraries: []string{"hidden"}}
	a.Plex = plex.New(srv.URL, "", "", "test-device")

	a.OpenPlaylists()
	settleServerRequest(t, a)
	catalogue := a.top().(*playlistBrowser)
	now := time.Now()
	a.key(input.Event{Key: input.Down}, now)
	a.key(input.Event{Key: input.Enter}, now)
	settleServerRequest(t, a)
	list := a.top().(*playlistBrowser)
	want := []string{"Play all", "Shuffle", "S1E2  Arrival", "Feature", "S1E2  Arrival"}
	if list.rows() != len(want) {
		t.Fatalf("got %d rows, want %d", list.rows(), len(want))
	}
	for i, label := range want {
		if got := list.rowTitle(i); got != label {
			t.Errorf("row %d = %q, want %q", i, got, label)
		}
	}
	a.key(input.Event{Key: input.Up}, now)
	if list.cur != len(want)-1 {
		t.Fatal("Up from Play all should reach the last video")
	}
	a.forEachItem("ep", func(it *plex.Item) { it.ViewCount = 1 })
	if list.items[0].ViewCount != 1 || list.items[2].ViewCount != 1 {
		t.Fatal("both appearances of the episode should update after playback")
	}
	a.key(input.Event{Key: input.Back}, now)
	if a.top() != catalogue || catalogue.rowTitle(catalogue.cur) != "Double feature" {
		t.Fatal("Back lost the selected playlist")
	}
	a.key(input.Event{Key: input.Back}, now)
	if a.top() != root {
		t.Fatal("Back did not leave playlists")
	}
}

func TestPlaylistEpisodeRowLeavesSeriesInFooter(t *testing.T) {
	f := appFonts()
	it := &plex.Item{Type: "episode", Title: "Arrival", Parent: 4, Index: 12,
		GrandTitle: "The Long Adventures" + strings.Repeat(" of Mystery Valley", 8)}
	p := &playlistBrowser{list: &plex.Item{}, items: []*plex.Item{it}, cur: playlistActions}
	if row := f.Body.Fit(p.rowTitle(p.cur), MenuWidth); row != "S4E12  Arrival" {
		t.Fatalf("episode title in the CRT row = %q", row)
	}
	footer := f.SmallBold.Fit(p.footer(), MenuWidth)
	if !strings.Contains(footer, "OK to play from here") || !strings.Contains(footer, "The Long Adventures") || !strings.HasSuffix(footer, "...") {
		t.Fatalf("footer with a long show title = %q", footer)
	}
}

func TestBrowsePlaylistRetryEmptyCatalogue(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, `<MediaContainer size="0"/>`)
	}))
	defer srv.Close()
	a, root := outageTestApp()
	a.Plex = plex.New(srv.URL, "", "", "test-device")
	a.OpenPlaylists()
	settleServerRequest(t, a)
	if req, ok := a.top().(*serverRequest); !ok || !req.failed {
		t.Fatal("unavailable server did not offer retry")
	}
	a.key(input.Event{Key: input.Enter}, time.Now())
	settleServerRequest(t, a)
	list := a.top().(*playlistBrowser)
	a.key(input.Event{Key: input.Enter}, time.Now())
	if a.top() != list || list.rows() != 0 {
		t.Fatal("an empty catalogue should stay in place until Back")
	}
	a.key(input.Event{Key: input.Back}, time.Now())
	if a.top() != root {
		t.Fatal("Back did not leave the empty catalogue")
	}
}
