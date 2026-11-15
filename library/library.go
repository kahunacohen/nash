// Package library loads a folder of song files and checks them as a set.
package library

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nash/song"
)

// Entry is one song file with its problems. Song is nil when the file could not be parsed.
type Entry struct {
	Path     string
	Problems []song.Problem
	Song     *song.Song
}

// HasErrors reports whether any problem of the entry is an error.
func (e Entry) HasErrors() bool {
	for _, p := range e.Problems {
		if p.Severity == song.SeverityError {
			return true
		}
	}
	return e.Song == nil
}

// Library is all songs in a folder, plus the folder's taxonomy.
type Library struct {
	Dir      string
	Entries  []*Entry
	Problems []song.Problem // problems not tied to one file (e.g. taxonomy.yaml missing)
	Taxonomy *song.Taxonomy // nil when taxonomy.yaml is missing
}

// Load reads every *.md file under dir (hidden folders are skipped), parses and validates it,
// then runs the checks that need all songs (duplicate titles, artist spellings).
func Load(dir string) (*Library, error) {
	lib := &Library{Dir: dir}
	tax, err := LoadTaxonomy(dir)
	if err != nil {
		return nil, err
	}
	lib.Taxonomy = tax
	if tax == nil {
		lib.Problems = append(lib.Problems, song.Problem{File: filepath.Join(dir, TaxonomyFile), Severity: song.SeverityWarning,
			Message: "no taxonomy.yaml: genre and feel are free text and are not checked; run `nash init --taxonomy` to create one"})
	}

	var paths []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != dir && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".md") && !strings.EqualFold(d.Name(), "README.md") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	for _, p := range paths {
		e, err := LoadFile(p, tax)
		if err != nil {
			return nil, err
		}
		lib.Entries = append(lib.Entries, e)
	}
	crossCheck(lib)
	return lib, nil
}

// LoadFile parses and validates one file on its own.
func LoadFile(path string, tax *song.Taxonomy) (*Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s, probs := song.Parse(path, data)
	if s != nil {
		probs = append(probs, song.Validate(s, tax)...)
	}
	return &Entry{Path: path, Song: s, Problems: probs}, nil
}

// Songs returns the songs that have no errors.
func (l *Library) Songs() []*song.Song {
	var out []*song.Song
	for _, e := range l.Entries {
		if !e.HasErrors() {
			out = append(out, e.Song)
		}
	}
	return out
}

// Canonical returns the artist name used for filtering and sorting (alias resolved).
func (l *Library) Canonical(s *song.Song) string {
	c, _ := l.Taxonomy.CanonicalArtist(s.Artist)
	return c
}

// crossCheck adds problems that need all songs: duplicate titles and artist spelling variants.
func crossCheck(l *Library) {
	byTitle := map[string][]*Entry{}
	for _, e := range l.Entries {
		if e.Song != nil && e.Song.Title != "" {
			k := strings.ToLower(e.Song.Title)
			byTitle[k] = append(byTitle[k], e)
		}
	}
	for _, es := range byTitle {
		if len(es) < 2 {
			continue
		}
		for _, e := range es {
			var others []string
			for _, o := range es {
				if o != e {
					others = append(others, filepath.Base(o.Path))
				}
			}
			e.Problems = append(e.Problems, song.Problem{File: e.Path, Line: firstLine(e.Song, "title"), Severity: song.SeverityError,
				Message: "title " + quote(e.Song.Title) + " is also used in " + strings.Join(others, ", ")})
		}
	}
	artistVariants(l)
	titleVariants(l)
	tagVariants(l)
}

func firstLine(s *song.Song, key string) int {
	if p := s.Pos[key]; len(p) > 0 {
		return p[0].Line
	}
	return 0
}

func quote(s string) string { return "\"" + s + "\"" }
