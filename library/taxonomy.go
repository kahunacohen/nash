package library

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"nash/song"
)

// TaxonomyFile is the name of the taxonomy file in the songs folder.
const TaxonomyFile = "taxonomy.yaml"

// LoadTaxonomy reads <dir>/taxonomy.yaml. It returns nil, nil when the file does not exist.
func LoadTaxonomy(dir string) (*song.Taxonomy, error) {
	path := filepath.Join(dir, TaxonomyFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t song.Taxonomy
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil && !errors.Is(err, io.EOF) { // empty file = empty taxonomy
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &t, nil
}

// TaxonomyYAML renders a taxonomy as the file `nash init` writes.
func TaxonomyYAML(t song.Taxonomy) string {
	var b strings.Builder
	b.WriteString("# Closed lists for song front matter. `nash validate` reports values not listed here.\n")
	b.WriteString("# Add a value to a list to allow it.\n")
	b.WriteString("genres: [" + strings.Join(t.Genres, ", ") + "]\n")
	b.WriteString("feels: [" + strings.Join(t.Feels, ", ") + "]\n\n")
	b.WriteString("# Artist aliases: canonical name -> other spellings.\n")
	b.WriteString("# `nash validate` warns when a song uses an alias; `nash validate --fix` rewrites it.\n")
	if len(t.Artists) == 0 {
		b.WriteString("artists:\n")
		b.WriteString("#  B.B. King: [BB King, Riley King]\n")
		b.WriteString("#  The Beatles: [Beatles]\n")
		return b.String()
	}
	b.WriteString("artists:\n")
	names := make([]string, 0, len(t.Artists))
	for n := range t.Artists {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		b.WriteString("  " + n + ": [" + strings.Join(t.Artists[n], ", ") + "]\n")
	}
	return b.String()
}
