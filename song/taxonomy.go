package song

import (
	"sort"
	"strings"
	"unicode"
)

// Taxonomy holds the closed lists (genres, feels) and the artist aliases from taxonomy.yaml.
// A nil *Taxonomy means "no taxonomy file": genre and feel are not checked.
type Taxonomy struct {
	Artists map[string][]string `yaml:"artists"` // canonical name → other spellings
	Feels   []string            `yaml:"feels"`
	Genres  []string            `yaml:"genres"`
}

// DefaultTaxonomy is what `nash init` writes.
func DefaultTaxonomy() Taxonomy {
	return Taxonomy{
		Genres: []string{"blues", "rock", "jazz", "soul", "funk", "country", "folk", "pop", "reggae", "gospel", "latin"},
		Feels:  []string{"slow", "medium", "fast", "shuffle", "swing", "straight", "ballad", "half-time", "waltz"},
	}
}

// LookupGenre returns the list spelling of g (case-insensitive) and whether it exists.
func (t *Taxonomy) LookupGenre(g string) (string, bool) { return lookup(t.Genres, g) }

// LookupFeel returns the list spelling of f (case-insensitive) and whether it exists.
func (t *Taxonomy) LookupFeel(f string) (string, bool) { return lookup(t.Feels, f) }

// SuggestGenre returns close genre names for an unknown value.
func (t *Taxonomy) SuggestGenre(g string) []string { return suggest(t.Genres, g) }

// SuggestFeel returns close feel names for an unknown value.
func (t *Taxonomy) SuggestFeel(f string) []string { return suggest(t.Feels, f) }

// CanonicalArtist resolves an alias to its canonical name. The bool is true when a is an alias.
// Matching uses NormalizeArtist, so "beatles" and "Beatles!" both match the alias "Beatles".
func (t *Taxonomy) CanonicalArtist(a string) (string, bool) {
	if t == nil || a == "" {
		return a, false
	}
	n := NormalizeArtist(a)
	for canon, aliases := range t.Artists {
		if a == canon {
			return canon, false
		}
		for _, al := range aliases {
			if NormalizeArtist(al) == n && a != canon {
				return canon, true
			}
		}
	}
	return a, false
}

// NormalizeArtist is the form used to compare artists: lowercase, no leading "the",
// no punctuation or spaces. "The Beatles" → "beatles", "B.B. King" → "bbking".
func NormalizeArtist(a string) string {
	a = strings.ToLower(strings.TrimSpace(a))
	a = strings.TrimPrefix(a, "the ")
	var b strings.Builder
	for _, r := range a {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func lookup(list []string, v string) (string, bool) {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return x, true
		}
	}
	return "", false
}

// suggest returns list entries within edit distance 2 of v, or that start with v (or v with them).
func suggest(list []string, v string) []string {
	v = strings.ToLower(v)
	var out []string
	for _, x := range list {
		lx := strings.ToLower(x)
		if Distance(lx, v) <= 2 || (len(v) >= 2 && (strings.HasPrefix(lx, v) || strings.HasPrefix(v, lx))) {
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

// Distance is the edit distance between a and b, where swapping two neighbouring letters
// counts as one edit ("beatels" → "beatles" is 1).
func Distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}
