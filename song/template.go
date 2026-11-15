package song

import (
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// NewParams are the front-matter values for a new song file.
type NewParams struct {
	Artist string
	Feel   []string
	Genre  string
	Key    string
	Tags   []string
	Tempo  int
	Time   string
	Title  string
}

// NewFile returns the content of a new song file: filled front matter and empty sections.
// Every allowed key is written (empty when not given) so the author sees what can be set.
func NewFile(p NewParams) string {
	var b strings.Builder
	b.WriteString("---\n")
	field := func(k, v string) {
		if v == "" {
			b.WriteString(k + ":\n")
			return
		}
		b.WriteString(k + ": " + scalar(v) + "\n")
	}
	field("title", p.Title)
	field("artist", p.Artist)
	field("key", p.Key)
	if p.Tempo > 0 {
		b.WriteString("tempo: " + strconv.Itoa(p.Tempo) + "\n") // a number, not a quoted string
	} else {
		field("tempo", "")
	}
	field("time", p.Time)
	field("genre", p.Genre)
	b.WriteString("feel: " + flowList(p.Feel) + "\n")
	b.WriteString("tags: " + flowList(p.Tags) + "\n")
	b.WriteString("---\n\n")
	b.WriteString("## Progression\n```nashville\n|I|\n\n|V|\n\n|C|\n```\n\n")
	b.WriteString("## Lyrics\n```\n\n```\n")
	return b.String()
}

// scalar returns v as a YAML scalar, quoted only when needed.
func scalar(v string) string {
	out, err := yaml.Marshal(v)
	if err != nil {
		return strconv.Quote(v)
	}
	return strings.TrimSuffix(string(out), "\n")
}

func flowList(vs []string) string {
	q := make([]string, len(vs))
	for i, v := range vs {
		q[i] = scalar(v)
	}
	return "[" + strings.Join(q, ", ") + "]"
}
