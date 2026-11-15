package library

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"nash/song"
)

// SortBy is the order of songs in list, find and book output.
type SortBy string

const (
	SortArtist SortBy = "artist"
	SortKey    SortBy = "key"
	SortTempo  SortBy = "tempo"
	SortTitle  SortBy = "title"
)

// Valid reports whether s is a known sort order.
func (s SortBy) Valid() bool {
	switch s {
	case SortArtist, SortKey, SortTempo, SortTitle:
		return true
	}
	return false
}

// Filter selects songs. Empty fields match everything; all set fields must match.
type Filter struct {
	Artist   string   // substring of the normalized canonical artist
	Feels    []string // every feel must be on the song
	Genre    string   // exact, case-insensitive
	Key      string   // exact, case-insensitive
	Lyrics   string   // substring of any lyric line
	Tags     []string // every tag must be on the song
	TempoMax int      // 0 = no upper limit
	TempoMin int      // 0 = no lower limit
	Text     string   // free text: title, artist, genre, feel, tags or lyrics
	Title    string   // substring
}

// ParseTempoRange reads "90" or "80-100".
func ParseTempoRange(s string) (lo, hi int, err error) {
	if s == "" {
		return 0, 0, nil
	}
	a, b, isRange := strings.Cut(s, "-")
	lo, err = strconv.Atoi(strings.TrimSpace(a))
	if err != nil {
		return 0, 0, fmt.Errorf("tempo %q: use a number or a range like 80-100", s)
	}
	if !isRange {
		return lo, lo, nil
	}
	hi, err = strconv.Atoi(strings.TrimSpace(b))
	if err != nil || hi < lo {
		return 0, 0, fmt.Errorf("tempo %q: use a number or a range like 80-100", s)
	}
	return lo, hi, nil
}

// Match reports whether s passes the filter. canonArtist is the alias-resolved artist.
func (f Filter) Match(s *song.Song, canonArtist string) bool {
	has := func(field, sub string) bool {
		return strings.Contains(strings.ToLower(field), strings.ToLower(sub))
	}
	if f.Title != "" && !has(s.Title, f.Title) {
		return false
	}
	if f.Artist != "" {
		q := song.NormalizeArtist(f.Artist)
		if !strings.Contains(song.NormalizeArtist(canonArtist), q) && !strings.Contains(song.NormalizeArtist(s.Artist), q) {
			return false
		}
	}
	if f.Key != "" && !strings.EqualFold(s.Key, f.Key) {
		return false
	}
	if f.Genre != "" && !strings.EqualFold(s.Genre, f.Genre) {
		return false
	}
	if !containsAll(s.Feel, f.Feels) || !containsAll(s.Tags, f.Tags) {
		return false
	}
	if f.TempoMin > 0 && s.Tempo < f.TempoMin {
		return false
	}
	if f.TempoMax > 0 && s.Tempo > f.TempoMax {
		return false
	}
	if f.Lyrics != "" && len(MatchingLyrics(s, f.Lyrics)) == 0 {
		return false
	}
	if f.Text != "" {
		fields := append([]string{s.Title, s.Artist, canonArtist, s.Genre}, s.Feel...)
		fields = append(fields, s.Tags...)
		found := len(MatchingLyrics(s, f.Text)) > 0
		for _, x := range fields {
			found = found || has(x, f.Text)
		}
		if !found {
			return false
		}
	}
	return true
}

// MatchingLyrics returns the lyric lines that contain q (case-insensitive).
func MatchingLyrics(s *song.Song, q string) []string {
	var out []string
	q = strings.ToLower(q)
	for _, l := range s.Lyrics() {
		if strings.Contains(strings.ToLower(l), q) {
			out = append(out, l)
		}
	}
	return out
}

func containsAll(have, want []string) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			if strings.EqualFold(h, w) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// TitleSortKey is the title without a leading "The", "A" or "An", in lowercase.
// sort_title in the front matter overrides it.
func TitleSortKey(s *song.Song) string {
	t := s.Title
	if s.SortTitle != "" {
		t = s.SortTitle
	}
	return dropArticle(strings.ToLower(strings.TrimSpace(t)), "the ", "a ", "an ")
}

// ArtistSortKey is the canonical artist without a leading "The", in lowercase.
// sort_artist in the front matter overrides it.
func ArtistSortKey(s *song.Song, canonArtist string) string {
	if s.SortArtist != "" {
		return strings.ToLower(s.SortArtist)
	}
	return dropArticle(strings.ToLower(strings.TrimSpace(canonArtist)), "the ")
}

func dropArticle(s string, articles ...string) string {
	for _, a := range articles {
		if strings.HasPrefix(s, a) && len(s) > len(a) {
			return strings.TrimSpace(s[len(a):])
		}
	}
	return s
}

// Sort orders songs in place. Songs without an artist go last when sorting by artist.
func Sort(songs []*song.Song, by SortBy, canon func(*song.Song) string) {
	sort.SliceStable(songs, func(i, j int) bool {
		a, b := songs[i], songs[j]
		ta, tb := TitleSortKey(a), TitleSortKey(b)
		switch by {
		case SortArtist:
			aa, ab := ArtistSortKey(a, canon(a)), ArtistSortKey(b, canon(b))
			if aa != ab {
				if aa == "" || ab == "" {
					return ab == ""
				}
				return aa < ab
			}
		case SortKey:
			if a.Key != b.Key {
				return a.Key < b.Key
			}
		case SortTempo:
			if a.Tempo != b.Tempo {
				return a.Tempo < b.Tempo
			}
		}
		return ta < tb
	})
}
