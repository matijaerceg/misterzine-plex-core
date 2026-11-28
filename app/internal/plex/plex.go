// Package plex is the thin server client: hubs, sections, item lists and
// pre-sized artwork, all as XML over the server's local HTTP port.
package plex

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"plexcrt/internal/chapters"
)

// Client talks to one server.
type Client struct {
	Host     string // http://ip:32400
	Token    string
	CacheDir string
	ClientID string
	http     *http.Client
	slow     *http.Client // for the hub endpoints, which a large library answers slowly
	refused  atomic.Bool  // the server has answered this client 401 (Refused)
}

// ErrUnauthorized is a 401 from the server: it no longer accepts the
// token. The UI returns to sign-in on it (errors.Is).
var ErrUnauthorized = errors.New("plex: token refused")

// httpError is a non-2xx answer from the server; the path only, never the
// query or the token.
type httpError struct {
	path   string
	status int
}

func (e *httpError) Error() string { return fmt.Sprintf("%s: HTTP %d", e.path, e.status) }

// Is makes errors.Is(err, ErrUnauthorized) true for a 401.
func (e *httpError) Is(target error) bool {
	return target == ErrUnauthorized && e.status == http.StatusUnauthorized
}

// failed is the error for an answer with status, noting a refusal.
func (c *Client) failed(path string, status int) error {
	if status == http.StatusUnauthorized {
		c.refused.Store(true)
	}
	return &httpError{path, status}
}

// Refused reports whether the server has answered any of this client's
// requests 401: its token, not some other client's, has been refused.
func (c *Client) Refused() bool { return c.refused.Load() }

// New makes a client; the token is never logged.
func New(host, token, cacheDir, clientID string) *Client {
	os.MkdirAll(cacheDir, 0o755)
	if clientID == "" {
		clientID = "mister-plexcrt-0001"
	}
	return &Client{Host: host, Token: token, CacheDir: cacheDir, ClientID: clientID,
		http: &http.Client{Timeout: 10 * time.Second},
		slow: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) req(path string, q url.Values) (*http.Request, error) {
	u := c.Host + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	r, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("X-Plex-Token", c.Token)
	r.Header.Set("X-Plex-Client-Identifier", c.ClientID)
	r.Header.Set("X-Plex-Product", Product)
	r.Header.Set("X-Plex-Device-Name", "MiSTer CRT")
	r.Header.Set("Accept", "application/xml")
	return r, nil
}

// Get fetches a path and returns the body.
func (c *Client) Get(path string, q url.Values) ([]byte, error) {
	return c.fetch(c.http, path, q)
}

// getSlow is Get with the longer timeout of the hub endpoints.
func (c *Client) getSlow(path string, q url.Values) ([]byte, error) {
	return c.fetch(c.slow, path, q)
}

func (c *Client) fetch(cl *http.Client, path string, q url.Values) ([]byte, error) {
	return c.fetchContext(context.Background(), cl, path, q)
}

func (c *Client) fetchContext(ctx context.Context, cl *http.Client, path string, q url.Values) ([]byte, error) {
	data, _, err := c.fetchWithHeaders(ctx, cl, path, q)
	return data, err
}

func (c *Client) fetchWithHeaders(ctx context.Context, cl *http.Client, path string, q url.Values) ([]byte, http.Header, error) {
	r, err := c.req(path, q)
	if err != nil {
		return nil, nil, err
	}
	resp, err := cl.Do(r.WithContext(ctx))
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, nil, c.failed(path, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	return data, resp.Header, err
}

// Item is a video, directory or playlist as the app sees it.
type Item struct {
	RatingKey      string
	Key            string // children path for directories
	Type           string // movie, show, season, episode, collection, playlist
	Subtype        string // what a collection holds: movie or show
	Title          string
	SortTitle      string
	Year           int
	Duration       int // seconds
	ViewOffset     int // seconds
	ViewCount      int
	Summary        string
	Thumb          string
	Art            string
	Theme          string  // show theme audio path
	GrandTitle     string  // show title for episodes
	GrandKey       string  // the show's rating key for episodes
	ParentKey      string  // the season's rating key for episodes, the show's for seasons
	Children       int     // seasons of a show
	Leaves         int     // episodes of a show or season, or items in a playlist
	Viewed         int     // of which watched
	Still          string  // an episode's own picture (Thumb is the show's poster)
	Logo           string  // clear logo, when the metadata was fetched in full
	Aspect         float64 // picture aspect of the chosen version (1.33, 1.78, 2.35), 0 unknown
	Index          int     // episode number
	Parent         int     // season number
	Rating         float64
	Tagline        string
	Edition        string // a movie edition's name ("Director's Cut"); each edition is its own item
	Genres         []string
	Colors         [4]uint32          // the server's poster palette (top-left, top-right, bottom-right, bottom-left), 0 if none
	Markers        []Marker           // intro and credits, when the server has found them
	Chapters       []chapters.Chapter // scene boundaries for the chosen version
	ChaptersLoaded bool               // a full metadata request completed, including an empty list
	PartID         string             // the chosen version's first part, whose streams can be chosen
	Indexes        string             // the part's preview indexes: "sd" when the server has made them (PartIndex)
	Audio          []Stream           // its audio streams
	Subs           []Stream           // its subtitle streams
	Library        string             // the key of its library, when the server says (search results do)
	// Versions are the item's versions when it has two or more (nil for
	// one), and VersionID the chosen one's ID ("" for the first). PartID,
	// Indexes, Aspect, Audio and Subs are the chosen version's (UseVersion).
	Versions  []Version
	VersionID string
}

// Marker is a span the server has found: "intro" or "credits", in seconds.
type Marker struct {
	Type       string
	Start, End float64
}

// Stream is an audio or subtitle track of a media part.
type Stream struct {
	ID       string
	Title    string // "English (DTS 5.1)"
	Selected bool
	Channels int // source audio channels; zero for subtitle tracks or unknown
	// Text marks a subtitle track the app can draw from an SRT file
	// (SubtitleText); ASS/SSA, picture subtitles, and tracks the
	// server offers no file for, can only be burned into a transcode.
	Text bool
}

// Fold maps text to the printable ASCII the glyph atlases hold: dashes,
// quotes and ellipses to their plain forms, Latin letters (Latin-1 and
// Latin Extended-A) to their base letter, anything else to a space.
func Fold(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7E {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 0x20 && r <= 0x7E:
			b.WriteRune(r)
		case r == '\t' || r == '\n' || r == 0xA0:
			b.WriteByte(' ')
		case r == 0x2013 || r == 0x2014 || r == 0x2212 || r == 0x2010 || r == 0x2011:
			b.WriteByte('-')
		case r == 0x2018 || r == 0x2019 || r == 0x2032 || r == 0x201A:
			b.WriteByte('\'')
		case r == 0x201C || r == 0x201D || r == 0x201E || r == 0x2033:
			b.WriteByte('"')
		case r == 0x2026:
			b.WriteString("...")
		case r == 0x2022 || r == 0xB7:
			b.WriteByte('-')
		case r >= 0xC0 && r <= 0xFF:
			b.WriteByte(latin1[r-0xC0])
		case r == 0x152:
			b.WriteString("OE")
		case r == 0x153:
			b.WriteString("oe")
		case r == 0x132:
			b.WriteString("IJ")
		case r == 0x133:
			b.WriteString("ij")
		case r >= 0x100 && r <= 0x17F:
			b.WriteByte(latinA[r-0x100])
		case r >= 0x218 && r <= 0x21B: // Romanian S and T with a comma
			b.WriteByte("SsTt"[r-0x218])
		default:
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// latin1 holds the base letters of U+00C0..U+00FF.
var latin1 = []byte("AAAAAAACEEEEIIIIDNOOOOOxOUUUUYTsaaaaaaaceeeeiiiidnooooo/ouuuuyty")

// latinA holds the base letters of U+0100..U+017F (Latin Extended-A: the
// Central European, Baltic and Turkish letters), a row of 16 a line.
var latinA = []byte("AaAaAaCcCcCcCcDd" + "DdEeEeEeEeEeGgGg" + "GgGgHhHhIiIiIiIi" + "IiIiJjKkkLlLlLlL" +
	"lLlNnNnNnnNnOoOo" + "OoOoRrRrRrSsSsSs" + "SsTtTtTtUuUuUuUu" + "UuUuWwYyYZzZzZzs")

// Playable reports whether Enter should play rather than browse.
func (it *Item) Playable() bool { return it.Type == "movie" || it.Type == "episode" }

// IsFolder reports whether the item is a folder of a library's folder
// view: a Directory with no rating key and no type, whose Key lists it.
func (it *Item) IsFolder() bool { return it.RatingKey == "" && it.Type == "" && it.Key != "" }

// Label is the list title: "S1E3 Title" for episodes.
func (it *Item) Label() string {
	if it.Type == "episode" {
		return fmt.Sprintf("S%dE%d  %s", it.Parent, it.Index, it.Title)
	}
	return it.Title
}

// Caption is the title with the edition, if any: "Film - Director's Cut".
// The glyph atlases are ASCII, so a hyphen rather than a middle dot.
func (it *Item) Caption() string {
	if it.Edition == "" {
		return it.Title
	}
	return it.Title + " - " + it.Edition
}

// Hub is a home-screen row.
type Hub struct {
	Title string
	Key   string
	Ident string // hubIdentifier: home.continue, home.movies.recent, ...
	Items []*Item
}

// IsContinueWatching reports whether the hub is one of the two that make
// up the Continue Watching row: in progress, and the next episodes.
func (h *Hub) IsContinueWatching() bool {
	return strings.HasPrefix(h.Ident, "home.continue") || strings.HasPrefix(h.Ident, "home.ondeck")
}

// Section is a library.
type Section struct {
	Key, Title, Type string
}

type xmlItem struct {
	XMLName          xml.Name
	RatingKey        string `xml:"ratingKey,attr"`
	Key              string `xml:"key,attr"`
	Type             string `xml:"type,attr"`
	Subtype          string `xml:"subtype,attr"`
	PlaylistType     string `xml:"playlistType,attr"`
	Composite        string `xml:"composite,attr"`
	Title            string `xml:"title,attr"`
	SortTitle        string `xml:"titleSort,attr"`
	Year             int    `xml:"year,attr"`
	Duration         int64  `xml:"duration,attr"` // ms: a month-long playlist passes the DE10's 32-bit int
	ViewOffset       int64  `xml:"viewOffset,attr"`
	ViewCount        int    `xml:"viewCount,attr"`
	Summary          string `xml:"summary,attr"`
	Thumb            string `xml:"thumb,attr"`
	Art              string `xml:"art,attr"`
	Theme            string `xml:"theme,attr"`
	GrandparentTitle string `xml:"grandparentTitle,attr"`
	GrandparentThumb string `xml:"grandparentThumb,attr"`
	GrandparentKey   string `xml:"grandparentRatingKey,attr"`
	ParentKey        string `xml:"parentRatingKey,attr"`
	ChildCount       int    `xml:"childCount,attr"`
	LeafCount        int    `xml:"leafCount,attr"`
	ViewedLeafCount  int    `xml:"viewedLeafCount,attr"`
	LibrarySectionID string `xml:"librarySectionID,attr"`
	Images           []struct {
		Type string `xml:"type,attr"`
		URL  string `xml:"url,attr"`
	} `xml:"Image"`
	Medias       []xmlMedia   `xml:"Media"`
	Chapters     []xmlChapter `xml:"Chapter"`
	Index        int          `xml:"index,attr"`
	ParentIndex  int          `xml:"parentIndex,attr"`
	Rating       float64      `xml:"rating,attr"`
	Tagline      string       `xml:"tagline,attr"`
	EditionTitle string       `xml:"editionTitle,attr"`
	Genres       []struct {
		Tag string `xml:"tag,attr"`
	} `xml:"Genre"`
	Markers []struct {
		Type  string  `xml:"type,attr"`
		Start float64 `xml:"startTimeOffset,attr"`
		End   float64 `xml:"endTimeOffset,attr"`
	} `xml:"Marker"`
	Blur []struct {
		TL string `xml:"topLeft,attr"`
		TR string `xml:"topRight,attr"`
		BR string `xml:"bottomRight,attr"`
		BL string `xml:"bottomLeft,attr"`
	} `xml:"UltraBlurColors"`
}

// xmlMedia is one version of an item's file(s), xmlPart one file of it and
// xmlStream a stream of the part, with the details the server probed.
type xmlMedia struct {
	ID         string       `xml:"id,attr"`
	Aspect     float64      `xml:"aspectRatio,attr"`
	Bitrate    int          `xml:"bitrate,attr"` // kbit/s
	FrameRate  string       `xml:"videoFrameRate,attr"`
	Resolution string       `xml:"videoResolution,attr"` // 1080, 720, 480, sd, 4k
	VideoCodec string       `xml:"videoCodec,attr"`
	Width      int          `xml:"width,attr"`
	Height     int          `xml:"height,attr"`
	Parts      []xmlPart    `xml:"Part"`
	Chapters   []xmlChapter `xml:"Chapter"`
}

type xmlPart struct {
	ID        string       `xml:"id,attr"`
	Key       string       `xml:"key,attr"`
	File      string       `xml:"file,attr"`
	Container string       `xml:"container,attr"`
	Duration  int64        `xml:"duration,attr"` // ms
	Indexes   string       `xml:"indexes,attr"`
	Streams   []xmlStream  `xml:"Stream"`
	Chapters  []xmlChapter `xml:"Chapter"`
}

type xmlStream struct {
	ID        string  `xml:"id,attr"`
	Type      int     `xml:"streamType,attr"`
	Index     int     `xml:"index,attr"`
	Title     string  `xml:"displayTitle,attr"`
	Ext       string  `xml:"extendedDisplayTitle,attr"`
	Lang      string  `xml:"language,attr"`
	Tag       string  `xml:"languageTag,attr"`
	Codec     string  `xml:"codec,attr"`
	Selected  int     `xml:"selected,attr"`
	Default   int     `xml:"default,attr"`
	Channels  int     `xml:"channels,attr"`
	Key       string  `xml:"key,attr"`
	Profile   string  `xml:"profile,attr"`
	Level     float64 `xml:"level,attr"`
	BitDepth  int     `xml:"bitDepth,attr"`
	Bitrate   int     `xml:"bitrate,attr"` // kbit/s
	Width     int     `xml:"width,attr"`
	Height    int     `xml:"height,attr"`
	FrameRate float64 `xml:"frameRate,attr"`
	ScanType  string  `xml:"scanType,attr"`
	CABAC     string  `xml:"cabac,attr"`
}

// textCodecs are the subtitle formats the app can draw. ASS/SSA stays with
// the server: converting it to SRT loses layout and can expose drawings as text.
var textCodecs = map[string]bool{"srt": true, "subrip": true, "vtt": true,
	"webvtt": true, "ttml": true, "smi": true, "sami": true, "mov_text": true, "text": true}

// textSubtitle reports whether a subtitle stream is a text track the
// server hands over as a file: a text format with a key to fetch it by.
func textSubtitle(st xmlStream) bool {
	return st.Type == StreamSubtitle && st.Key != "" && textCodecs[strings.ToLower(st.Codec)]
}

// tracks is a part's audio and subtitle streams as the app lists them.
func tracks(part xmlPart) (audio, subs []Stream) {
	for _, st := range part.Streams {
		title := st.Ext // "Commentary (English AC3 Stereo)"; the plain title lacks the name
		if title == "" {
			title = st.Title
		}
		title = Fold(title)
		if strings.TrimSpace(strings.NewReplacer("(", "", ")", "", "SRT", "", "ASS", "").Replace(title)) == "" ||
			strings.HasPrefix(strings.TrimSpace(title), "(") {
			// a name in a script the atlases lack: the language in English
			// (from its tag), then the codec
			lang := Fold(st.Lang)
			if strings.TrimSpace(lang) == "" {
				lang = LangName(st.Tag)
			}
			title = strings.TrimSpace(lang + " " + strings.ToUpper(st.Codec))
		}
		s := Stream{ID: st.ID, Title: title, Selected: st.Selected == 1, Channels: st.Channels, Text: textSubtitle(st)}
		switch st.Type {
		case StreamAudio:
			audio = append(audio, s)
		case StreamSubtitle:
			subs = append(subs, s)
		}
	}
	return audio, subs
}

func (x *xmlItem) item() *Item {
	it := &Item{RatingKey: x.RatingKey, Key: x.Key, Type: x.Type, Subtype: x.Subtype, Title: Fold(x.Title), SortTitle: Fold(x.SortTitle), Year: x.Year,
		Duration: int(x.Duration / 1000), ViewOffset: int(x.ViewOffset / 1000), ViewCount: x.ViewCount,
		Summary: Fold(x.Summary), Thumb: x.Thumb, Art: x.Art, Theme: x.Theme, GrandTitle: Fold(x.GrandparentTitle),
		Index: x.Index, Parent: x.ParentIndex, Rating: x.Rating, Tagline: Fold(x.Tagline), Edition: strings.TrimSpace(Fold(x.EditionTitle)), GrandKey: x.GrandparentKey,
		ParentKey: x.ParentKey, Children: x.ChildCount, Leaves: x.LeafCount, Viewed: x.ViewedLeafCount, Library: x.LibrarySectionID}
	if it.Type == "episode" && x.GrandparentThumb != "" {
		it.Still = x.Thumb
		it.Thumb = x.GrandparentThumb // the poster wall wants the show's poster
	}
	for _, im := range x.Images {
		if im.Type == "clearLogo" {
			it.Logo = im.URL
		}
	}
	if len(x.Medias) > 0 {
		it.Aspect = x.Medias[0].Aspect
		if len(x.Medias[0].Parts) > 0 {
			part := x.Medias[0].Parts[0]
			it.PartID, it.Indexes = part.ID, part.Indexes
			it.Audio, it.Subs = tracks(part)
		}
	}
	it.Versions = x.versions()
	it.Chapters = x.chaptersFor(0)
	for _, g := range x.Genres {
		it.Genres = append(it.Genres, g.Tag)
	}
	for _, m := range x.Markers {
		it.Markers = append(it.Markers, Marker{Type: m.Type, Start: m.Start / 1000, End: m.End / 1000})
	}
	if len(x.Blur) > 0 {
		b := x.Blur[0]
		for i, h := range []string{b.TL, b.TR, b.BR, b.BL} {
			if v, err := strconv.ParseUint(h, 16, 32); err == nil {
				it.Colors[i] = uint32(v)
			}
		}
	}
	return it
}

type xmlContainer struct {
	Size   int       `xml:"size,attr"`
	Total  int       `xml:"totalSize,attr"`
	Offset *int      `xml:"offset,attr"`
	Items  []xmlItem `xml:",any"`
	Hubs   []struct {
		Title string    `xml:"title,attr"`
		Key   string    `xml:"key,attr"`
		Ident string    `xml:"hubIdentifier,attr"`
		Items []xmlItem `xml:",any"`
	} `xml:"Hub"`
}

// Sections lists movie and show libraries.
func (c *Client) Sections() ([]Section, error) {
	data, err := c.Get("/library/sections", nil)
	if err != nil {
		return nil, err
	}
	var mc xmlContainer
	if err := xml.Unmarshal(data, &mc); err != nil {
		return nil, err
	}
	var out []Section
	for _, d := range mc.Items {
		if d.Type == "movie" || d.Type == "show" {
			out = append(out, Section{Key: d.Key, Title: d.Title, Type: d.Type})
		}
	}
	return out, nil
}

// Items fetches a listing path (section view, children key) with a size cap.
func (c *Client) Items(path string, q url.Values, max int) ([]*Item, error) {
	return c.ItemsContext(context.Background(), path, q, max)
}

func (c *Client) ItemsContext(ctx context.Context, path string, q url.Values, max int) ([]*Item, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("X-Plex-Container-Start", "0")
	q.Set("X-Plex-Container-Size", strconv.Itoa(max))
	data, err := c.fetchContext(ctx, c.http, path, q)
	if err != nil {
		return nil, err
	}
	var mc xmlContainer
	if err := xml.Unmarshal(data, &mc); err != nil {
		return nil, err
	}
	var out []*Item
	for i := range mc.Items {
		x := &mc.Items[i]
		if x.XMLName.Local != "Video" && x.XMLName.Local != "Directory" {
			continue
		}
		out = append(out, x.item())
	}
	return out, nil
}

// ShowAspect is the picture aspect of a show's first regular episode (0
// when the server has not measured it), one small request per show.
// Specials (season 0) sort first and are often a different shape, so they
// only answer for a show whose first page holds nothing else.
func (c *Client) ShowAspect(ratingKey string) (float64, error) {
	q := url.Values{}
	q.Set("excludeFields", "summary,tagline")
	q.Set("excludeElements", "Genre,Director,Writer,Role,Country,Producer,Guid,Collection,Label,Field,Image,Stream,Marker,UltraBlurColors")
	items, err := c.Items("/library/metadata/"+ratingKey+"/allLeaves", q, 10)
	if err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}
	for _, it := range items {
		if it.Parent != 0 {
			return it.Aspect, nil
		}
	}
	return items[0].Aspect, nil
}

// ShowEpisodes lists every episode of a show, all its seasons and specials
// in the server's order, a page at a time. Tags such as cast and crew are
// left out: a long show's listing is large enough without them.
func (c *Client) ShowEpisodes(ratingKey string) ([]*Item, error) {
	path := "/library/metadata/" + ratingKey + "/allLeaves"
	return c.orderedItems(context.Background(), path, url.Values{}, func(x *xmlItem) *Item {
		if x.XMLName.Local == "Video" {
			return x.item()
		}
		return nil
	})
}

// orderedItems reads the whole listing or returns an error. The server's
// paging offsets count its rows, including any that choose skips.
func (c *Client) orderedItems(ctx context.Context, path string, q url.Values, choose func(*xmlItem) *Item) ([]*Item, error) {
	const page, pages = 500, 100 // a server that never ends its listing is refused
	q.Set("excludeElements", "Genre,Director,Writer,Role,Country,Producer,Guid,Collection,Label,Field")
	q.Set("X-Plex-Container-Size", strconv.Itoa(page))
	var out []*Item
	start, total := 0, 0
	for range pages {
		q.Set("X-Plex-Container-Start", strconv.Itoa(start))
		data, headers, err := c.fetchWithHeaders(ctx, c.http, path, q)
		if err != nil {
			return nil, err
		}
		var mc xmlContainer
		if err := xml.Unmarshal(data, &mc); err != nil {
			return nil, err
		}
		if mc.Offset != nil && *mc.Offset != start {
			return nil, fmt.Errorf("%s: requested offset %d, received %d", path, start, *mc.Offset)
		}
		// PMS can report the paging bounds in HTTP headers without including
		// them in the XML. A repeated rating key is a valid playlist entry.
		if v := headers.Get("X-Plex-Container-Start"); v != "" {
			offset, err := strconv.Atoi(v)
			if err != nil || offset != start {
				return nil, fmt.Errorf("%s: requested offset %d, received offset header %q", path, start, v)
			}
		}
		if mc.Total > 0 {
			total = mc.Total
		} else if v := headers.Get("X-Plex-Container-Total-Size"); v != "" {
			total, err = strconv.Atoi(v)
			if err != nil || total < 0 {
				return nil, fmt.Errorf("%s: invalid total size header %q", path, v)
			}
		}
		for i := range mc.Items {
			if it := choose(&mc.Items[i]); it != nil {
				out = append(out, it)
			}
		}
		n := mc.Size
		if n == 0 {
			n = len(mc.Items)
		}
		start += n
		// Some endpoints return everything in one response. With a total,
		// servers may instead cap each page below the amount requested.
		if total == 0 && n != page || total > 0 && start >= total {
			return out, nil
		}
		if n == 0 {
			return nil, fmt.Errorf("%s: listing ended before item %d", path, total)
		}
	}
	return nil, fmt.Errorf("%s: listing exceeded %d pages", path, pages)
}

// FirstEpisodeAspects is the picture aspect of every show in a TV library
// that has a first episode of some season, keyed by the show's rating key
// and taken from its lowest season: one request for the whole library.
// Specials (season 0) are ignored, so a show with only specials is left
// for ShowAspect.
func (c *Client) FirstEpisodeAspects(sectionKey string) (map[string]float64, error) {
	q := url.Values{}
	q.Set("type", "4")
	q.Set("episode.index", "1")
	q.Set("excludeFields", "summary,tagline")
	q.Set("excludeElements", "Genre,Director,Writer,Role,Country,Producer,Guid,Collection,Label,Field,Image,Stream,Marker,UltraBlurColors")
	q.Set("X-Plex-Container-Start", "0")
	q.Set("X-Plex-Container-Size", "20000")
	data, err := c.Get("/library/sections/"+sectionKey+"/all", q)
	if err != nil {
		return nil, err
	}
	var mc xmlContainer
	if err := xml.Unmarshal(data, &mc); err != nil {
		return nil, err
	}
	out := map[string]float64{}
	season := map[string]int{}
	for i := range mc.Items {
		x := &mc.Items[i]
		if x.GrandparentKey == "" || x.ParentIndex == 0 || len(x.Medias) == 0 || x.Medias[0].Aspect == 0 {
			continue
		}
		if s, seen := season[x.GrandparentKey]; seen && s <= x.ParentIndex {
			continue
		}
		season[x.GrandparentKey] = x.ParentIndex
		out[x.GrandparentKey] = x.Medias[0].Aspect
	}
	return out, nil
}

// Page fetches items [start, start+size) of a listing and the total count.
func (c *Client) Page(path string, q url.Values, start, size int) ([]*Item, int, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("X-Plex-Container-Start", strconv.Itoa(start))
	q.Set("X-Plex-Container-Size", strconv.Itoa(size))
	data, err := c.Get(path, q)
	if err != nil {
		return nil, 0, err
	}
	var mc xmlContainer
	if err := xml.Unmarshal(data, &mc); err != nil {
		return nil, 0, err
	}
	xs := mc.Items
	if len(xs) == 0 && len(mc.Hubs) > 0 {
		xs = mc.Hubs[0].Items // a hub listing (a section's continue watching)
	}
	var out []*Item
	for i := range xs {
		x := &xs[i]
		if x.XMLName.Local != "Video" && x.XMLName.Local != "Directory" {
			continue
		}
		out = append(out, x.item())
	}
	// a hub listing counts its items; a page past the end of a listing has
	// none, and keeps the listing's size
	total := mc.Total
	if total == 0 || len(mc.Items) == 0 && len(mc.Hubs) > 0 {
		total = len(out)
	}
	return out, total, nil
}

// FolderListing is the path and query of a folder view's listing, for
// Page: a library's root folders when key is "", else the folder the
// server named by key. The key of a folder Directory is given as a path
// with its query ("/library/sections/1/folder?parent=12"), at times as a
// whole URL; the host is dropped, the path and query kept as given.
func FolderListing(section, key string) (string, url.Values) {
	if key == "" {
		return "/library/sections/" + section + "/folder", url.Values{}
	}
	u, err := url.Parse(key)
	if err != nil || u.Path == "" {
		return key, url.Values{}
	}
	return u.Path, u.Query()
}

// Letter is one entry of a section's first-character index.
type Letter struct {
	Key  string
	Size int
}

// FirstChars returns the A-Z index of a section (for the alphabet jump).
func (c *Client) FirstChars(section string, q url.Values) ([]Letter, error) {
	data, err := c.Get("/library/sections/"+section+"/firstCharacter", q)
	if err != nil {
		return nil, err
	}
	var mc struct {
		Dirs []struct {
			Key  string `xml:"key,attr"`
			Size int    `xml:"size,attr"`
		} `xml:"Directory"`
	}
	if err := xml.Unmarshal(data, &mc); err != nil {
		return nil, err
	}
	var out []Letter
	for _, d := range mc.Dirs {
		out = append(out, Letter{d.Key, d.Size})
	}
	return out, nil
}

// Item fetches one item's metadata, with its markers.
func (c *Client) Item(ratingKey string) (*Item, error) {
	return c.ItemContext(context.Background(), ratingKey)
}

func (c *Client) ItemContext(ctx context.Context, ratingKey string) (*Item, error) {
	items, err := c.ItemsContext(ctx, "/library/metadata/"+ratingKey, chapterMetadataQuery(url.Values{"includeMarkers": {"1"}}), 1)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("item %s not found", ratingKey)
	}
	items[0].ChaptersLoaded = true
	return items[0], nil
}

// Hubs returns the home rows: continue watching, then recently added per library.
func (c *Client) Hubs(count int) ([]*Hub, error) {
	q := url.Values{"count": {strconv.Itoa(count)}, "excludeFields": {"summary,tagline"},
		"excludeElements": {"Genre,Director,Writer,Role,Country,Producer,Guid,Collection,Label,Field,UltraBlurColors"}}
	data, err := c.getSlow("/hubs", q)
	if err != nil {
		return nil, err
	}
	var mc xmlContainer
	if err := xml.Unmarshal(data, &mc); err != nil {
		return nil, err
	}
	var out []*Hub
	for _, h := range mc.Hubs {
		if len(h.Items) == 0 {
			continue
		}
		// home.continue, home.ondeck, home.movies.recent, home.television.recent;
		// music, photos and playlists are not for this client
		ident := h.Ident
		if strings.Contains(ident, "music") || strings.Contains(ident, "photo") || strings.Contains(ident, "playlist") {
			continue
		}
		// Continue Watching holds everything in progress (films included);
		// On Deck adds the next unwatched episodes. They are shown as one
		// row: Continue Watching first, then what On Deck adds to it.
		hub := &Hub{Title: Fold(h.Title), Key: h.Key, Ident: ident}
		if !hub.IsContinueWatching() {
			continue // the recently added rows come per library (SectionRecent)
		}
		for i := range h.Items {
			x := &h.Items[i]
			if x.XMLName.Local != "Video" && x.XMLName.Local != "Directory" {
				continue
			}
			hub.Items = append(hub.Items, x.item())
		}
		if strings.HasPrefix(ident, "home.ondeck") {
			hub.Title = "Continue Watching"
			if cw := findHub(out, "home.continue"); cw != nil {
				cw.Items = mergeItems(cw.Items, hub.Items)
				continue
			}
		}
		if strings.HasPrefix(ident, "home.continue") {
			hub.Title = "Continue Watching"
			if od := findHub(out, "home.ondeck"); od != nil {
				od.Items = mergeItems(hub.Items, od.Items)
				continue
			}
		}
		out = append(out, hub)
	}
	// The two hubs are capped at count each, so on a busy server a show
	// whose last episode was just finished (On Deck only) falls past the
	// row's end. The server's own Continue Watching list holds both, in
	// its order by recency; it replaces the merge where the server has it.
	if items, err := c.continueWatchingItems(count, false); err == nil {
		cw := findHub(out, "home.")
		if cw == nil && len(items) > 0 {
			cw = &Hub{Title: "Continue Watching", Key: "/hubs/continueWatching/items", Ident: "home.continue"}
			out = append([]*Hub{cw}, out...)
		}
		if cw != nil {
			cw.Ident, cw.Title, cw.Items = "home.continue", "Continue Watching", items
			if len(items) == 0 {
				out = removeHub(out, cw)
			}
		}
	}
	return out, nil
}

func removeHub(hubs []*Hub, h *Hub) []*Hub {
	var out []*Hub
	for _, x := range hubs {
		if x != h {
			out = append(out, x)
		}
	}
	return out
}

// continueWatchingItems reads the server's Continue Watching list in its
// order: the first max items (all with max 0), without Media when bare.
func (c *Client) continueWatchingItems(max int, bare bool) ([]*Item, error) {
	q := url.Values{"excludeFields": {"summary,tagline"},
		"excludeElements": {"Genre,Director,Writer,Role,Country,Producer,Guid,Collection,Label,Field,UltraBlurColors"}}
	if bare {
		q.Set("excludeElements", q.Get("excludeElements")+",Media")
	}
	if max > 0 {
		q.Set("X-Plex-Container-Start", "0")
		q.Set("X-Plex-Container-Size", strconv.Itoa(max))
	}
	data, err := c.getSlow("/hubs/continueWatching/items", q)
	if err != nil {
		return nil, err
	}
	var mc xmlContainer
	if err := xml.Unmarshal(data, &mc); err != nil {
		return nil, err
	}
	out := []*Item{}
	for i := range mc.Items {
		x := &mc.Items[i]
		if x.XMLName.Local != "Video" && x.XMLName.Local != "Directory" {
			continue
		}
		if max > 0 && len(out) == max {
			break
		}
		out = append(out, x.item())
	}
	return out, nil
}

func findHub(hubs []*Hub, prefix string) *Hub {
	for _, h := range hubs {
		if strings.HasPrefix(h.Ident, prefix) {
			return h
		}
	}
	return nil
}

// mergeItems appends the items of b that a does not already hold.
func mergeItems(a, b []*Item) []*Item {
	seen := map[string]bool{}
	for _, it := range a {
		seen[it.RatingKey] = true
	}
	for _, it := range b {
		if !seen[it.RatingKey] {
			a = append(a, it)
			seen[it.RatingKey] = true
		}
	}
	return a
}

// SectionRecent returns a library's recently added hub (recently aired for
// a show library without one), or nil.
func (c *Client) SectionRecent(section string, count int) (*Hub, error) {
	q := url.Values{"count": {strconv.Itoa(count)}, "excludeFields": {"summary,tagline"},
		"excludeElements": {"Genre,Director,Writer,Role,Country,Producer,Guid,Collection,Label,Field,UltraBlurColors"}}
	data, err := c.getSlow("/hubs/sections/"+section, q)
	if err != nil {
		return nil, err
	}
	var mc xmlContainer
	if err := xml.Unmarshal(data, &mc); err != nil {
		return nil, err
	}
	var pick *Hub
	for _, h := range mc.Hubs {
		ident := h.Ident
		added := strings.Contains(ident, "recentlyadded")
		if !added && !(strings.Contains(ident, "recentlyaired") && pick == nil) {
			continue
		}
		hub := &Hub{Title: Fold(h.Title), Key: h.Key, Ident: ident}
		for i := range h.Items {
			x := &h.Items[i]
			if x.XMLName.Local != "Video" && x.XMLName.Local != "Directory" {
				continue
			}
			hub.Items = append(hub.Items, x.item())
		}
		if len(hub.Items) == 0 {
			continue
		}
		pick = hub
		if added {
			break
		}
	}
	return pick, nil
}

// Put sends a PUT to a path (stream selection, Continue Watching).
func (c *Client) Put(path string, q url.Values) error {
	return c.PutContext(context.Background(), path, q)
}

func (c *Client) PutContext(ctx context.Context, path string, q url.Values) error {
	r, err := c.req(path, q)
	if err != nil {
		return err
	}
	r.Method = "PUT"
	resp, err := c.http.Do(r.WithContext(ctx))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return c.failed(path, resp.StatusCode)
	}
	return nil
}

// SelectAudio makes an audio stream the part's default (what plays).
func (c *Client) SelectAudio(partID, streamID string) error {
	return c.Put("/library/parts/"+partID, url.Values{"audioStreamID": {streamID}, "allParts": {"1"}})
}

// SelectSubtitle makes a subtitle stream the part's default; "0" for none.
func (c *Client) SelectSubtitle(partID, streamID string) error {
	return c.Put("/library/parts/"+partID, url.Values{"subtitleStreamID": {streamID}, "allParts": {"1"}})
}

// Scrobble marks an item watched (true) or unwatched (false).
func (c *Client) Scrobble(ratingKey string, watched bool) error {
	return c.ScrobbleContext(context.Background(), ratingKey, watched)
}

func (c *Client) ScrobbleContext(ctx context.Context, ratingKey string, watched bool) error {
	path := "/:/scrobble"
	if !watched {
		path = "/:/unscrobble"
	}
	_, err := c.fetchContext(ctx, c.http, path, url.Values{"key": {ratingKey}, "identifier": {"com.plexapp.plugins.library"}})
	return err
}

// ContinueWatching returns the rating keys in the server's Continue
// Watching list: everything in progress and the next episodes, the two
// hubs of the Home row together and without the row's cap. A server
// without the list answers with an error.
func (c *Client) ContinueWatching() (map[string]bool, error) {
	items, err := c.continueWatchingItems(0, true)
	if err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for _, it := range items {
		if it.RatingKey != "" {
			keys[it.RatingKey] = true
		}
	}
	return keys, nil
}

// RemoveFromContinueWatching takes an item out of Continue Watching. The
// server keeps its resume point, and playing it again puts it back
// (Plex Media Server 1.43).
func (c *Client) RemoveFromContinueWatching(ratingKey string) error {
	return c.Put("/actions/removeFromContinueWatching", url.Values{"ratingKey": {ratingKey}})
}

// PartIndex fetches a part's preview index: a Roku BIF file of small
// frames, one every ten seconds. It is a few megabytes, so it gets the
// longer timeout.
func (c *Client) PartIndex(partID string) ([]byte, error) {
	return c.fetch(c.slow, "/library/parts/"+url.PathEscape(partID)+"/indexes/sd", url.Values{"interval": {"10000"}})
}

// Art fetches a transcoded picture (poster or backdrop) at w x h, cropped by
// the server to cover the box, cached on disk as JPEG. Returns the file path.
func (c *Client) Art(thumb string, w, h int) (string, error) {
	return c.picture(thumb, w, h, false)
}

// Logo fetches a clear logo as a PNG with alpha that fits inside w x h
// (never upscaled), cached on disk. Returns the file path.
func (c *Client) Logo(logo string, w, h int) (string, error) {
	return c.picture(logo, w, h, true)
}

// ArtData is Art without writing to the disk cache: the cached copy's
// bytes when there is one, else the server's, kept in memory only.
func (c *Client) ArtData(thumb string, w, h int) ([]byte, error) {
	return c.pictureData(thumb, w, h, false)
}

// LogoData is Logo without writing to the disk cache.
func (c *Client) LogoData(logo string, w, h int) ([]byte, error) {
	return c.pictureData(logo, w, h, true)
}

// pictureSource is where a picture is cached on disk and the query that
// fetches it from the server.
func (c *Client) pictureSource(src string, w, h int, logo bool) (string, url.Values, error) {
	if src == "" {
		return "", nil, fmt.Errorf("no art")
	}
	ext, q := ".jpg", url.Values{"width": {strconv.Itoa(w)}, "height": {strconv.Itoa(h)}, "minSize": {"1"},
		"upscale": {"1"}, "format": {"jpeg"}, "url": {src}}
	if logo {
		ext, q = ".png", url.Values{"width": {strconv.Itoa(w)}, "height": {strconv.Itoa(h)}, "minSize": {"0"},
			"upscale": {"0"}, "format": {"png"}, "url": {src}}
	}
	// Identical artwork paths on different servers or profiles must not share
	// cached bytes. Only the digest is written, never the credentials.
	sum := sha1.Sum([]byte(fmt.Sprintf("%s\x00%s\x00%s|%dx%d", c.Host, c.Token, src, w, h)))
	return filepath.Join(c.CacheDir, hex.EncodeToString(sum[:8])+ext), q, nil
}

func (c *Client) pictureData(src string, w, h int, logo bool) ([]byte, error) {
	path, q, err := c.pictureSource(src, w, h, logo)
	if err != nil {
		return nil, err
	}
	if data, err := os.ReadFile(path); err == nil {
		return data, nil
	}
	return c.Get("/photo/:/transcode", q)
}

func (c *Client) picture(src string, w, h int, logo bool) (string, error) {
	path, q, err := c.pictureSource(src, w, h, logo)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	data, err := c.Get("/photo/:/transcode", q)
	if err != nil {
		return "", err
	}
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", err
	}
	return path, os.Rename(tmp, path)
}

// langNames are English names for language tags whose native names are
// written in scripts the fonts do not cover.
var langNames = map[string]string{
	"ar": "Arabic", "el": "Greek", "he": "Hebrew", "iw": "Hebrew", "ja": "Japanese", "ko": "Korean",
	"zh": "Chinese", "yue": "Cantonese", "ru": "Russian", "uk": "Ukrainian", "bg": "Bulgarian",
	"sr": "Serbian", "mk": "Macedonian", "be": "Belarusian", "kk": "Kazakh", "th": "Thai",
	"hi": "Hindi", "bn": "Bengali", "ta": "Tamil", "te": "Telugu", "ml": "Malayalam", "kn": "Kannada",
	"mr": "Marathi", "gu": "Gujarati", "pa": "Punjabi", "ur": "Urdu", "fa": "Persian", "ps": "Pashto",
	"ka": "Georgian", "hy": "Armenian", "am": "Amharic", "km": "Khmer", "lo": "Lao", "my": "Burmese",
	"si": "Sinhala", "ne": "Nepali", "mn": "Mongolian", "bo": "Tibetan", "vi": "Vietnamese",
	"ms": "Malay", "id": "Indonesian", "tl": "Filipino", "fil": "Filipino", "sw": "Swahili",
	"tr": "Turkish", "az": "Azerbaijani", "uz": "Uzbek", "ky": "Kyrgyz", "tg": "Tajik",
}

// LangName is the English name of a language tag ("ar", "zh-Hant"), or
// "Language xx" when unknown; "" for no tag.
func LangName(tag string) string {
	if tag == "" {
		return ""
	}
	base := strings.ToLower(strings.SplitN(tag, "-", 2)[0])
	if n, ok := langNames[base]; ok {
		return n
	}
	return "Language " + strings.ToUpper(base)
}

func (c *Client) RemoveFromContinueWatchingContext(ctx context.Context, key string) error {
	return c.PutContext(ctx, "/actions/removeFromContinueWatching", url.Values{"ratingKey": {key}})
}
