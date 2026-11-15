package library

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"nash/song"
)

// similar reports whether two normalized values are probably the same thing typed differently:
// equal, or within a small edit distance (1 for short values, 2 for values of 8+ characters).
// Values shorter than 4 characters are only similar when equal ("Ray" and "Roy" are different).
func similar(a, b string) bool {
	if a == b {
		return true
	}
	n := min(len([]rune(a)), len([]rune(b)))
	if n < 4 {
		return false
	}
	limit := 1
	if n >= 8 {
		limit = 2
	}
	return song.Distance(a, b) <= limit
}

// spelling is one way a value is written, with the songs that use it.
type spelling struct {
	entries []*Entry
	value   string
	weight  int // songs using it; +1000 when it is a canonical name in taxonomy.yaml
}

// warnSimilarParams configures warnSimilar.
type warnSimilarParams struct {
	describe  func(s, best *spelling) string // warning text for spelling s
	field     string                         // front-matter key, for the line number
	norm      func(string) string            // normalized form used for comparison
	prefer    func(a, b string) bool         // tie-break between equally used spellings
	spellings []*spelling
}

// warnSimilar groups spellings whose normalized forms are similar and warns on every spelling
// except the preferred one. Preferred is: the normalized form used by the most songs (so a typo
// loses to two ways of writing the right name), then the most used spelling, then prefer.
func warnSimilar(p warnSimilarParams) {
	spellings := p.spellings
	formWeight := map[string]int{}
	for _, sp := range spellings {
		formWeight[p.norm(sp.value)] += sp.weight
	}
	sort.Slice(spellings, func(i, j int) bool {
		if fi, fj := formWeight[p.norm(spellings[i].value)], formWeight[p.norm(spellings[j].value)]; fi != fj {
			return fi > fj
		}
		if spellings[i].weight != spellings[j].weight {
			return spellings[i].weight > spellings[j].weight
		}
		return p.prefer(spellings[i].value, spellings[j].value)
	})
	norm, field, describe := p.norm, p.field, p.describe
	done := map[*spelling]bool{}
	for i, best := range spellings {
		if done[best] {
			continue
		}
		for _, other := range spellings[i+1:] {
			if done[other] || !similar(norm(best.value), norm(other.value)) {
				continue
			}
			done[other] = true
			for _, e := range other.entries {
				e.Problems = append(e.Problems, song.Problem{File: e.Path, Line: firstLine(e.Song, field), Severity: song.SeverityWarning,
					Message: describe(other, best)})
			}
		}
	}
}

// artistVariants warns when artists are written in ways that look like the same artist
// ("Beatles" / "The Beatles", "BB King" / "B.B. King", "B.B. Kng" / "B.B. King").
// The most used spelling wins; a canonical name in taxonomy.yaml wins ties.
func artistVariants(l *Library) {
	byValue := map[string]*spelling{}
	var all []*spelling
	get := func(v string) *spelling {
		if sp, ok := byValue[v]; ok {
			return sp
		}
		sp := &spelling{value: v}
		byValue[v] = sp
		all = append(all, sp)
		return sp
	}
	if l.Taxonomy != nil {
		for canon := range l.Taxonomy.Artists {
			get(canon).weight += 1000
		}
	}
	for _, e := range l.Entries {
		if e.Song == nil || e.Song.Artist == "" {
			continue
		}
		if _, alias := l.Taxonomy.CanonicalArtist(e.Song.Artist); alias {
			continue // already warned by Validate
		}
		sp := get(e.Song.Artist)
		sp.weight++
		sp.entries = append(sp.entries, e)
	}
	warnSimilar(warnSimilarParams{
		spellings: all, norm: song.NormalizeArtist, field: "artist", prefer: fuller,
		describe: func(s, best *spelling) string {
			return fmt.Sprintf("artist %q looks like %q (%s); use one spelling, or add an alias in taxonomy.yaml",
				s.value, best.value, usage(best))
		},
	})
}

// titleVariants warns when two songs have titles that look the same
// ("Thrill is Gone" / "The Thrill Is Gone"). Exact duplicates are errors, found in crossCheck.
func titleVariants(l *Library) {
	byValue := map[string]*spelling{}
	var all []*spelling
	for _, e := range l.Entries {
		if e.Song == nil || e.Song.Title == "" {
			continue
		}
		k := strings.ToLower(e.Song.Title)
		sp, ok := byValue[k]
		if !ok {
			sp = &spelling{value: e.Song.Title}
			byValue[k] = sp
			all = append(all, sp)
		}
		sp.weight++
		sp.entries = append(sp.entries, e)
	}
	norm := func(t string) string { return alnum(TitleSortKey(&song.Song{Title: t})) }
	warnSimilar(warnSimilarParams{
		spellings: all, norm: norm, field: "title", prefer: fuller,
		describe: func(s, best *spelling) string {
			return fmt.Sprintf("title %q looks like %q in %s; is it the same song?", s.value, best.value, files(best))
		},
	})
}

// tagVariants warns when tags look like the same tag ("Minor" / "minor", "acoustc" / "acoustic").
func tagVariants(l *Library) {
	byValue := map[string]*spelling{}
	var all []*spelling
	for _, e := range l.Entries {
		if e.Song == nil {
			continue
		}
		for _, t := range e.Song.Tags {
			sp, ok := byValue[t]
			if !ok {
				sp = &spelling{value: t}
				byValue[t] = sp
				all = append(all, sp)
			}
			sp.weight++
			sp.entries = append(sp.entries, e)
		}
	}
	warnSimilar(warnSimilarParams{
		spellings: all, norm: func(t string) string { return alnum(strings.ToLower(t)) }, field: "tags", prefer: lowerFirst,
		describe: func(s, best *spelling) string {
			return fmt.Sprintf("tag %q looks like %q (%s); use one spelling", s.value, best.value, usage(best))
		},
	})
}

// fuller prefers the longer spelling ("The Beatles" over "Beatles", "B.B. King" over "BB King").
func fuller(a, b string) bool {
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	return a < b
}

// lowerFirst prefers the lowercase spelling ("acoustic" over "Acoustic").
func lowerFirst(a, b string) bool {
	la, lb := a == strings.ToLower(a), b == strings.ToLower(b)
	if la != lb {
		return la
	}
	return a < b
}

func usage(sp *spelling) string {
	n := len(sp.entries)
	switch {
	case n == 0:
		return "canonical name in taxonomy.yaml"
	case n == 1:
		return "used in 1 song"
	}
	return fmt.Sprintf("used in %d songs", n)
}

func files(sp *spelling) string {
	var names []string
	for _, e := range sp.entries {
		names = append(names, filepath.Base(e.Path))
	}
	return strings.Join(names, ", ")
}

func alnum(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
