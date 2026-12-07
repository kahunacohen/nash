package song

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	keyRe = regexp.MustCompile(`^[A-G][#b]?m?$`)
	// Beats per bar 1-16, note value a power of two up to 16 (4/4, 6/8, 12/8, 7/4 ...).
	timeRe = regexp.MustCompile(`^([1-9]|1[0-6])/(1|2|4|8|16)$`)
	// looseKeyRe accepts common other spellings that CanonicalKey can rewrite.
	looseKeyRe = regexp.MustCompile(`^(?i)([a-g])\s*(#|b|sharp|flat)?\s*(m|min|minor|-|maj|major)?$`)
)

// ValidKey reports whether k is in canonical form ([A-G][#b]?m?).
func ValidKey(k string) bool { return keyRe.MatchString(k) }

// CanonicalKey rewrites a loosely written key ("bm", "B minor", "Bb major") into canonical form.
// It returns "" when k cannot be understood.
func CanonicalKey(k string) string {
	m := looseKeyRe.FindStringSubmatch(strings.TrimSpace(k))
	if m == nil {
		return ""
	}
	out := strings.ToUpper(m[1])
	switch strings.ToLower(m[2]) {
	case "#", "sharp":
		out += "#"
	case "b", "flat":
		out += "b"
	}
	switch strings.ToLower(m[3]) {
	case "m", "min", "minor", "-":
		out += "m"
	}
	return out
}

// usualKeys are the keys used in practice, in order of preference for the same pitch.
// Other spellings of a pitch (A#, Gbm, E#) are valid notes but almost never used as a key,
// so they get a warning that names the usual spelling.
var usualKeys = []string{
	"C", "G", "D", "A", "E", "B", "F#", "C#", "F", "Bb", "Eb", "Ab", "Db", "Gb", "Cb",
	"Am", "Em", "Bm", "F#m", "C#m", "G#m", "D#m", "A#m", "Dm", "Gm", "Cm", "Fm", "Bbm", "Ebm", "Abm",
}

// pitchClass returns 0-11 for a canonical key's tonic (C = 0).
func pitchClass(k string) int {
	note := strings.TrimSuffix(k, "m")
	pc := map[byte]int{'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}[note[0]]
	switch note[1:] {
	case "#":
		pc++
	case "b":
		pc--
	}
	return (pc + 12) % 12
}

// UsualKey returns the usual spelling of a valid but unusual key ("A#" → "Bb", "Gbm" → "F#m"),
// or "" when k is already usual. k must pass ValidKey.
func UsualKey(k string) string {
	minor := strings.HasSuffix(k, "m")
	for _, u := range usualKeys {
		if u == k {
			return ""
		}
	}
	for _, u := range usualKeys {
		if strings.HasSuffix(u, "m") == minor && pitchClass(u) == pitchClass(k) {
			return u
		}
	}
	return ""
}

// ValidTime reports whether t is a time signature like 4/4, 6/8, 12/8.
func ValidTime(t string) bool { return timeRe.MatchString(t) }

// Validate checks one parsed song. tax may be nil (then genre and feel are not checked).
// Problems that need other songs (duplicate titles, artist variants) are found by the library.
func Validate(s *Song, tax *Taxonomy) []Problem {
	var probs []Problem
	add := func(sev Severity, line int, fix *Fix, format string, args ...any) {
		probs = append(probs, Problem{File: s.Path, Line: line, Severity: sev, Fix: fix, Message: fmt.Sprintf(format, args...)})
	}
	posOf := func(key string) Pos {
		if p := s.Pos[key]; len(p) > 0 {
			return p[0]
		}
		return Pos{Line: 1}
	}

	if s.Key != "" {
		p := posOf("key")
		switch {
		case ValidKey(s.Key):
			if u := UsualKey(s.Key); u != "" {
				add(SeverityWarning, p.Line, nil, "key %q is unusual: it is normally written %q", s.Key, u)
			}
		case CanonicalKey(s.Key) != "":
			c := CanonicalKey(s.Key)
			add(SeverityError, p.Line, &Fix{Line: p.Line, Col: p.Col, Old: p.Value, New: c}, "key %q: write it as %q", s.Key, c)
		default:
			add(SeverityError, p.Line, nil, "key %q is not valid: use a note A-G, then optional # or b, then optional m (e.g. Bm, F#, Eb). Chord types such as 7 do not belong in a key", s.Key)
		}
	}
	if _, set := s.Pos["tempo"]; s.Tempo < 0 || (set && s.Tempo == 0) {
		add(SeverityError, posOf("tempo").Line, nil, "tempo must be a positive number, got %d", s.Tempo)
	} else if s.Tempo > 0 && (s.Tempo < 30 || s.Tempo > 300) {
		add(SeverityWarning, posOf("tempo").Line, nil, "tempo %d BPM is outside the usual range 30-300", s.Tempo)
	}
	if s.Time != "" && !ValidTime(s.Time) {
		add(SeverityError, posOf("time").Line, nil, "time %q is not valid: use beats/note with beats 1-16 and note 1, 2, 4, 8 or 16 (e.g. 4/4, 6/8, 12/8)", s.Time)
	}

	if tax != nil {
		if s.Genre != "" {
			p := posOf("genre")
			if canon, ok := tax.LookupGenre(s.Genre); !ok {
				add(SeverityError, p.Line, nil, "genre %q is not in taxonomy.yaml%s", s.Genre, didYouMean(tax.SuggestGenre(s.Genre)))
			} else if canon != s.Genre {
				add(SeverityError, p.Line, &Fix{Line: p.Line, Col: p.Col, Old: p.Value, New: canon}, "genre %q: use the taxonomy spelling %q", s.Genre, canon)
			}
		}
		for i, f := range s.Feel {
			p := s.Pos["feel"][i]
			if canon, ok := tax.LookupFeel(f); !ok {
				add(SeverityError, p.Line, nil, "feel %q is not in taxonomy.yaml%s", f, didYouMean(tax.SuggestFeel(f)))
			} else if canon != f {
				add(SeverityError, p.Line, &Fix{Line: p.Line, Col: p.Col, Old: p.Value, New: canon}, "feel %q: use the taxonomy spelling %q", f, canon)
			}
		}
		if canon, alias := tax.CanonicalArtist(s.Artist); alias {
			p := posOf("artist")
			add(SeverityWarning, p.Line, &Fix{Line: p.Line, Col: p.Col, Old: p.Value, New: canon}, "artist %q is an alias: use %q", s.Artist, canon)
		}
	}

	if s.Title != "" {
		stem := strings.TrimSuffix(filepath.Base(s.Path), filepath.Ext(s.Path))
		if want := Slug(s.Title); stem != want {
			add(SeverityWarning, 0, nil, "file name %q does not match the title; expected %s.md", filepath.Base(s.Path), want)
		}
	}

	for _, sec := range s.Sections {
		if sec.Unclosed {
			add(SeverityError, sec.FenceLine, nil, "code block is not closed: add a closing fence")
		}
	}
	prog := s.Section("Progression")
	switch {
	case prog == nil:
		add(SeverityWarning, 0, nil, "missing '## Progression' section")
	case !prog.Fenced || prog.Fence != "nashville":
		add(SeverityError, prog.Line, nil, "the Progression must be in a code block that starts with ```nashville")
	default:
		probs = append(probs, validateProgression(s, prog)...)
	}
	if s.Section("Lyrics") == nil {
		add(SeverityWarning, 0, nil, "missing '## Lyrics' section")
	}
	return probs
}

func validateProgression(s *Song, prog *Section) []Problem {
	var probs []Problem
	path := s.Path
	open, openLine := 0, 0
	sawChord := false
	for i, l := range prog.Lines {
		line := prog.LineNos[i]
		for _, t := range TokenizeLine(l) {
			switch t.Kind {
			case TokenText:
				probs = append(probs, Problem{File: path, Line: line, Severity: SeverityWarning,
					Message: fmt.Sprintf("progression token %q is not a known chord or symbol; it will print as plain text", t.Text)})
			case TokenChord:
				sawChord = true
			case TokenTie:
				if !sawChord {
					probs = append(probs, Problem{File: path, Line: line, Severity: SeverityWarning, Message: "'_' has no chord before it to hold"})
				}
			case TokenSplitBar:
				sawChord = true
				for _, msg := range splitBarProblems(t, s.Time) {
					probs = append(probs, Problem{File: path, Line: line, Severity: SeverityWarning, Message: msg})
				}
			case TokenRepeatStart:
				if open > 0 {
					probs = append(probs, Problem{File: path, Line: line, Severity: SeverityWarning, Message: fmt.Sprintf("'||:' opened again before the '||:' on line %d was closed", openLine)})
				}
				open, openLine = 1, line
			case TokenRepeatEnd:
				if open == 0 {
					probs = append(probs, Problem{File: path, Line: line, Severity: SeverityWarning, Message: "':||' has no matching '||:'"})
				}
				open = 0
			}
		}
	}
	if open > 0 {
		probs = append(probs, Problem{File: path, Line: openLine, Severity: SeverityWarning, Message: "'||:' has no matching ':||'"})
	}
	return probs
}

// splitBarProblems checks one split bar. time is the song's time signature, "" if not set.
func splitBarProblems(t Token, time string) []string {
	var msgs []string
	if !t.Closed() {
		msgs = append(msgs, fmt.Sprintf("split bar %q has no closing ']'", t.Text))
	}
	chords := 0
	for i, it := range t.Items {
		switch it.Kind {
		case TokenChord:
			chords++
		case TokenBeat:
			if i == 0 {
				msgs = append(msgs, fmt.Sprintf("split bar %q starts with a beat dot: put a chord before the dots", t.Text))
			}
		default:
			msgs = append(msgs, fmt.Sprintf("split bar %q: %q is not a chord or beat dot; it will print as plain text", t.Text, it.Text))
		}
	}
	if chords == 0 {
		msgs = append(msgs, fmt.Sprintf("split bar %q has no chords", t.Text))
		return msgs
	}
	beats, explicit := t.Beats()
	if !ValidTime(time) {
		return msgs
	}
	want := barBeats(time)
	switch {
	case want == nil:
	case explicit && !slices.Contains(want, beats):
		msgs = append(msgs, fmt.Sprintf("split bar %q has %d beats, but a bar of %s has %s", t.Text, beats, time, joinInts(want, " or ")))
	case !explicit && chords > slices.Max(want):
		msgs = append(msgs, fmt.Sprintf("split bar %q has %d chords, but a bar of %s has only %d beats", t.Text, chords, time, slices.Max(want)))
	}
	return msgs
}

// barBeats returns the beat counts that fill one bar of a valid time signature, or nil. Compound meters
// (6/8, 9/8, 12/8) can be counted in eighths or in dotted quarters, so both counts are allowed.
func barBeats(time string) []int {
	num, den, _ := strings.Cut(time, "/")
	n, err := strconv.Atoi(num)
	if err != nil {
		return nil
	}
	if den == "8" && n > 3 && n%3 == 0 {
		return []int{n, n / 3}
	}
	return []int{n}
}

func joinInts(ns []int, sep string) string {
	s := make([]string, len(ns))
	for i, n := range ns {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, sep)
}

func didYouMean(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return fmt.Sprintf(" (did you mean %s?)", strings.Join(s, ", "))
}
