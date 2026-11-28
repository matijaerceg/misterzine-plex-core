package plex

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestVideoPlaylists(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/playlists" || q.Get("type") != "15" || q.Get("playlistType") != "video" || r.Header.Get("X-Plex-Token") != "test-profile" {
			http.NotFound(w, r)
			return
		}
		switch q.Get("X-Plex-Container-Start") {
		case "0":
			io.WriteString(w, `<MediaContainer size="3" totalSize="4">
				<Playlist type="playlist" playlistType="video" smart="0" ratingKey="11" title="Caf&#233; Night" leafCount="17" duration="2592000000" composite="/playlists/11/composite"/>
				<Playlist type="playlist" playlistType="audio" ratingKey="12"/>
				<Playlist type="playlist" playlistType="photo" ratingKey="13"/>
			</MediaContainer>`)
		case "3":
			io.WriteString(w, `<MediaContainer size="1" totalSize="4" offset="3">
				<Playlist type="playlist" playlistType="video" smart="1" ratingKey="14" title="Recent Shorts" thumb="/image/14" composite="/playlists/14/composite"/>
			</MediaContainer>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := New(server.URL, "test-profile", t.TempDir(), "")
	lists, err := c.VideoPlaylists(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) != 2 {
		t.Fatalf("listed %d video playlists", len(lists))
	}
	if first := lists[0]; first.Type != "playlist" || first.RatingKey != "11" || first.Title != "Cafe Night" ||
		first.Leaves != 17 || first.Duration != 2592000 || first.Thumb != "/playlists/11/composite" {
		t.Errorf("first playlist: %+v", first)
	}
	if smart := lists[1]; smart.RatingKey != "14" || smart.Thumb != "/image/14" {
		t.Errorf("smart playlist: %+v", smart)
	}
}

func TestPlaylistItemsKeepOrderAcrossPages(t *testing.T) {
	// This server omits totalSize. A track occupies a row on page one, and
	// the same movie opens the playlist and appears again on page two.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/playlists/42/items" || r.Header.Get("X-Plex-Token") != "test-profile" {
			http.NotFound(w, r)
			return
		}
		start, _ := strconv.Atoi(q.Get("X-Plex-Container-Start"))
		size, _ := strconv.Atoi(q.Get("X-Plex-Container-Size"))
		if size != 500 || start != 0 && start != size {
			http.Error(w, "wrong page", http.StatusBadRequest)
			return
		}
		if start == 0 {
			fmt.Fprintf(w, `<MediaContainer size="%d">`, size)
			for i := 0; i < size-1; i++ {
				fmt.Fprintf(w, `<Video type="movie" ratingKey="%d" title="Film %d"/>`, 1000+i, i)
			}
			io.WriteString(w, `<Track type="track" ratingKey="987"/></MediaContainer>`)
			return
		}
		io.WriteString(w, `<MediaContainer size="4" offset="500">
			<Video type="movie" ratingKey="1000" title="Film 0"/>
			<Video type="clip" ratingKey="1550"/>
			<Video type="movie" title="No local metadata"/>
			<Video type="episode" ratingKey="1551" grandparentTitle="Example Show" parentIndex="2" index="5"/>
		</MediaContainer>`)
	}))
	defer server.Close()
	c := New(server.URL, "test-profile", t.TempDir(), "")
	items, err := c.PlaylistItems(context.Background(), "42")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 501 {
		t.Fatalf("%d playable items, want 501", len(items))
	}
	for i, it := range items[:499] {
		if it.RatingKey != strconv.Itoa(1000+i) {
			t.Fatalf("item %d has rating key %q", i, it.RatingKey)
		}
	}
	if again := items[499]; again.RatingKey != "1000" || again == items[0] {
		t.Errorf("lost the second copy of film 0")
	}
	if ep := items[500]; ep.RatingKey != "1551" || ep.GrandTitle != "Example Show" || ep.Parent != 2 || ep.Index != 5 {
		t.Errorf("last episode: %+v", ep)
	}
}

func TestPlaylistPagingHeaders(t *testing.T) {
	for _, wrongOffset := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("X-Plex-Container-Start") {
			case "0":
				w.Header().Set("X-Plex-Container-Start", "0")
				w.Header().Set("X-Plex-Container-Total-Size", "3")
				io.WriteString(w, `<MediaContainer size="1"><Video type="movie" ratingKey="11"/></MediaContainer>`)
			case "1":
				offset := "1"
				if wrongOffset {
					offset = "0"
				}
				w.Header().Set("X-Plex-Container-Start", offset)
				io.WriteString(w, `<MediaContainer size="1"><Video type="movie" ratingKey="11"/></MediaContainer>`)
			case "2":
				w.Header().Set("X-Plex-Container-Start", "2")
				io.WriteString(w, `<MediaContainer size="1"><Video type="episode" ratingKey="12"/></MediaContainer>`)
			default:
				http.NotFound(w, r)
			}
		}))
		c := New(server.URL, "", t.TempDir(), "device")
		items, err := c.PlaylistItems(context.Background(), "42")
		server.Close()
		if wrongOffset {
			if err == nil || items != nil {
				t.Fatal("a repeated page offset must fail without returning a partial list")
			}
		} else if err != nil || len(items) != 3 || items[0].RatingKey != "11" || items[1].RatingKey != "11" || items[2].RatingKey != "12" {
			t.Fatalf("header-only pagination lost playlist occurrences: items=%v, err=%v", items, err)
		}
	}
}

func TestPlaylistItemsLaterPageFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("X-Plex-Container-Start") == "0" {
			io.WriteString(w, `<MediaContainer size="1" totalSize="2"><Video type="movie" ratingKey="101"/></MediaContainer>`)
			return
		}
		http.Error(w, "profile expired", http.StatusUnauthorized)
	}))
	defer server.Close()
	c := New(server.URL, "test-profile", t.TempDir(), "")
	items, err := c.PlaylistItems(context.Background(), "42")
	if items != nil || !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("partly loaded queue: items=%v, error=%v", items, err)
	}
}

func TestPlaylistItemsCancelsRequest(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	c := New(server.URL, "test-profile", t.TempDir(), "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := c.PlaylistItems(ctx, "42")
		done <- err
	}()
	<-started
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled listing returned %v", err)
	}
}
