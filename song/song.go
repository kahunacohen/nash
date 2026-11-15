// Package song parses one song file (YAML front matter + Markdown body) into a Song.
// It does no I/O: callers pass the file bytes and the path used in messages.
package song

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Severity tells whether a Problem stops the song from being used.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Fix is a safe text replacement in one line of a song file, used by `validate --fix`.
type Fix struct {
	Col  int    // 1-based column where the search for Old starts
	Line int    // 1-based line in the file
	New  string // replacement text
	Old  string // text to replace
}

// Problem is one validation finding.
type Problem struct {
	File     string
	Fix      *Fix
	Line     int // 1-based; 0 when the problem is about the whole file
	Message  string
	Severity Severity
}

func (p Problem) String() string {
	loc := p.File
	if p.Line > 0 {
		loc = fmt.Sprintf("%s:%d", p.File, p.Line)
	}
	return fmt.Sprintf("%s: %s: %s", loc, p.Severity, p.Message)
}

// Pos is where a scalar front-matter value appears in the file.
type Pos struct {
	Col   int
	Line  int
	Value string
}

// Section is one `## Name` part of the body.
type Section struct {
	Fence     string   // info string of the first fenced block ("nashville"), "" if none
	FenceLine int      // line of the opening fence, 0 if none
	Fenced    bool     // the section content came from a fenced block
	Line      int      // line of the `## Name` heading
	LineNos   []int    // file line number of each entry in Lines
	Lines     []string // fenced content if fenced, else the plain text lines
	Name      string
	Unclosed  bool // the fenced block has no closing fence
}

// Song is a parsed song file.
type Song struct {
	Artist     string
	Feel       []string
	Genre      string
	Key        string
	Path       string
	Pos        map[string][]Pos // front-matter key → value positions (one per list item)
	Sections   []Section
	SortArtist string
	SortTitle  string
	Tags       []string
	Tempo      int
	Time       string
	Title      string
}

// FrontMatterKeys lists the allowed front-matter keys, in template order.
var FrontMatterKeys = []string{"title", "artist", "key", "tempo", "time", "genre", "feel", "tags", "sort_title", "sort_artist"}

// Section returns the first section with the given name (case-insensitive), or nil.
func (s *Song) Section(name string) *Section {
	for i := range s.Sections {
		if strings.EqualFold(s.Sections[i].Name, name) {
			return &s.Sections[i]
		}
	}
	return nil
}

// Lyrics returns the lyric lines, or nil.
func (s *Song) Lyrics() []string {
	if sec := s.Section("Lyrics"); sec != nil {
		return sec.Lines
	}
	return nil
}

var fenceRe = regexp.MustCompile("^(```+|~~~+)\\s*(\\S*)")

// Parse reads a song file. It returns a nil Song only when the front matter cannot be read.
// Field-level checks (key format, taxonomy, ...) are done by Validate, not here.
func Parse(path string, data []byte) (*Song, []Problem) {
	var probs []Problem
	errAt := func(line int, format string, args ...any) {
		probs = append(probs, Problem{File: path, Line: line, Severity: SeverityError, Message: fmt.Sprintf(format, args...)})
	}

	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		errAt(1, "missing front matter: the file must start with a '---' line")
		return nil, probs
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		errAt(1, "front matter is not closed: add a '---' line after the fields")
		return nil, probs
	}

	s := &Song{Path: path, Pos: map[string][]Pos{}}
	var doc yaml.Node
	fm := strings.Join(lines[1:end], "\n")
	if err := yaml.NewDecoder(bytes.NewBufferString(fm)).Decode(&doc); err != nil && strings.TrimSpace(fm) != "" {
		errAt(1, "front matter is not valid YAML: %v", err)
		return nil, probs
	}
	if len(doc.Content) > 0 {
		// Field errors are reported but the song is kept, so Validate can still check the
		// other fields. The errors keep the song out of list, find and book.
		var extra []Problem
		decodeFrontMatter(s, doc.Content[0], &extra, errAt)
		for _, p := range extra {
			p.File = path
			probs = append(probs, p)
		}
	}
	if s.Title == "" {
		errAt(1, "title is missing in front matter")
	}

	parseBody(s, lines, end+1, errAt)
	return s, probs
}

// decodeFrontMatter fills s from the YAML mapping. Line numbers are converted to file lines
// (YAML line 1 is file line 2, after the opening '---').
func decodeFrontMatter(s *Song, m *yaml.Node, probs *[]Problem, errAt func(int, string, ...any)) bool {
	if m.Kind != yaml.MappingNode {
		errAt(m.Line+1, "front matter must be a list of 'key: value' lines")
		return false
	}
	ok := true
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		line := k.Line + 1
		str := func(dst *string) {
			if v.Kind != yaml.ScalarNode {
				errAt(line, "%s must be a single value", k.Value)
				ok = false
				return
			}
			if v.Tag == "!!null" {
				return
			}
			*dst = strings.TrimSpace(v.Value)
			s.Pos[k.Value] = []Pos{{Line: v.Line + 1, Col: v.Column, Value: v.Value}}
		}
		list := func(dst *[]string) {
			switch v.Kind {
			case yaml.ScalarNode:
				if v.Tag != "!!null" && strings.TrimSpace(v.Value) != "" {
					*dst = []string{strings.TrimSpace(v.Value)}
					s.Pos[k.Value] = []Pos{{Line: v.Line + 1, Col: v.Column, Value: v.Value}}
				}
			case yaml.SequenceNode:
				for _, item := range v.Content {
					if item.Kind != yaml.ScalarNode {
						errAt(item.Line+1, "%s items must be single values", k.Value)
						ok = false
						continue
					}
					*dst = append(*dst, strings.TrimSpace(item.Value))
					s.Pos[k.Value] = append(s.Pos[k.Value], Pos{Line: item.Line + 1, Col: item.Column, Value: item.Value})
				}
			default:
				errAt(line, "%s must be a list, for example [a, b]", k.Value)
				ok = false
			}
		}
		switch k.Value {
		case "title":
			str(&s.Title)
		case "artist":
			str(&s.Artist)
		case "key":
			str(&s.Key)
		case "time":
			str(&s.Time)
		case "genre":
			str(&s.Genre)
		case "sort_title":
			str(&s.SortTitle)
		case "sort_artist":
			str(&s.SortArtist)
		case "feel":
			list(&s.Feel)
		case "tags":
			list(&s.Tags)
		case "tempo":
			if v.Tag == "!!null" {
				continue
			}
			if v.Kind != yaml.ScalarNode || v.Tag != "!!int" {
				errAt(line, "tempo must be a whole number of beats per minute, got %q", v.Value)
				ok = false
				continue
			}
			if err := v.Decode(&s.Tempo); err != nil {
				errAt(line, "tempo: %v", err)
				ok = false
			}
			s.Pos[k.Value] = []Pos{{Line: v.Line + 1, Col: v.Column, Value: v.Value}}
		default:
			msg := fmt.Sprintf("unknown front-matter key %q (allowed: %s)", k.Value, strings.Join(FrontMatterKeys, ", "))
			var fix *Fix
			if lower, found := lookup(FrontMatterKeys, k.Value); found {
				// Only a case difference ("Artist:"): safe to fix.
				msg = fmt.Sprintf("front-matter key %q must be lowercase: %q", k.Value, lower)
				fix = &Fix{Line: line, Col: k.Column, Old: k.Value, New: lower}
			} else if near := suggest(FrontMatterKeys, k.Value); len(near) > 0 {
				msg = fmt.Sprintf("unknown front-matter key %q%s", k.Value, didYouMean(near))
			}
			*probs = append(*probs, Problem{Line: line, Severity: SeverityError, Message: msg, Fix: fix})
			ok = false
		}
	}
	return ok
}

// parseBody splits the Markdown body into `##` sections.
func parseBody(s *Song, lines []string, start int, errAt func(int, string, ...any)) {
	var cur *Section
	var plain []string
	var plainNos []int
	inFence := false
	fenceMark := ""
	flush := func() {
		if cur != nil {
			if !cur.Fenced {
				cur.Lines, cur.LineNos = plain, plainNos
			}
			cur.Lines, cur.LineNos = trimBlank(cur.Lines, cur.LineNos)
			s.Sections = append(s.Sections, *cur)
		}
		cur, plain, plainNos = nil, nil, nil
	}
	for i := start; i < len(lines); i++ {
		ln := i + 1
		l := lines[i]
		if inFence {
			if strings.HasPrefix(strings.TrimSpace(l), fenceMark) {
				inFence = false
				cur.Unclosed = false
				continue
			}
			cur.Lines = append(cur.Lines, strings.ReplaceAll(l, "\t", "    "))
			cur.LineNos = append(cur.LineNos, ln)
			continue
		}
		if m := fenceRe.FindStringSubmatch(l); m != nil {
			if cur == nil {
				cur = &Section{Line: ln}
			}
			if cur.Fenced {
				// A second block in the same section: keep its lines after a blank line.
				cur.Lines = append(cur.Lines, "")
				cur.LineNos = append(cur.LineNos, ln)
			} else {
				cur.Fenced, cur.Fence, cur.FenceLine = true, m[2], ln
			}
			cur.Unclosed = true
			inFence, fenceMark = true, m[1]
			continue
		}
		if strings.HasPrefix(l, "## ") {
			flush()
			cur = &Section{Name: strings.TrimSpace(l[3:]), Line: ln}
			continue
		}
		if strings.HasPrefix(l, "# ") {
			errAt(ln, "remove the '# ' heading: the title belongs in the front matter only")
			continue
		}
		if cur != nil && !cur.Fenced {
			plain = append(plain, l)
			plainNos = append(plainNos, ln)
		}
	}
	flush()
}

// trimBlank drops blank lines at the start and end, keeping the line numbers in step.
func trimBlank(ls []string, nos []int) ([]string, []int) {
	for len(ls) > 0 && strings.TrimSpace(ls[0]) == "" {
		ls, nos = ls[1:], nos[1:]
	}
	for len(ls) > 0 && strings.TrimSpace(ls[len(ls)-1]) == "" {
		ls, nos = ls[:len(ls)-1], nos[:len(nos)-1]
	}
	return ls, nos
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// Slug turns a title into a file name stem: "The Thrill is Gone" → "the-thrill-is-gone".
func Slug(title string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(title), "-"), "-")
}
