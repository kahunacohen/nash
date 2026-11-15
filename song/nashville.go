package song

import (
	"regexp"
	"strings"
)

// TokenKind is the type of one item in a progression line.
type TokenKind string

const (
	TokenAnnotation  TokenKind = "annotation"   // (3x), (Repeat & Fade)
	TokenBar         TokenKind = "bar"          // |
	TokenChord       TokenKind = "chord"        // 1-, 6^7, 57, b7, 4/1
	TokenDoubleBar   TokenKind = "double-bar"   // ||
	TokenRepeatBar   TokenKind = "repeat-bar"   // %
	TokenRepeatEnd   TokenKind = "repeat-end"   // :||
	TokenRepeatStart TokenKind = "repeat-start" // ||:
	TokenSection     TokenKind = "section"      // |I| |V| |C| ...
	TokenText        TokenKind = "text"         // anything not recognised
)

// Chord is a parsed Nashville chord. See the chord grammar in README.md.
type Chord struct {
	Accidental     string // "", "b" or "#"
	Bass           string // slash bass degree, "" if none
	BassAccidental string
	Extension      string // "7", "9", "11", ...
	Major          bool   // ^ (drawn as △)
	Minor          bool   // -
	Quality        string // "", "o", "ø", "+"
	Root           string // "1".."7"
	Sus            string // "", "sus", "sus2", "sus4"
}

// Token is one item in a progression line. Col is its 0-based start column in the source line,
// so the renderer can keep the alignment the author typed.
type Token struct {
	Chord *Chord
	Col   int
	Kind  TokenKind
	Text  string
}

var (
	chordRe   = regexp.MustCompile(`^([b#]?)([1-7])(-?)(\^|o|ø|\+)?(sus[24]?)?(\d{1,2})?(?:/([b#]?)([1-7]))?$`)
	sectionRe = regexp.MustCompile(`^\|([A-Za-z0-9]{1,3})\|$`)
)

// ParseChord parses one chord token, or returns nil if it does not match the grammar.
func ParseChord(s string) *Chord {
	m := chordRe.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	c := &Chord{Accidental: m[1], Root: m[2], Minor: m[3] == "-", Sus: m[5], Extension: m[6], Bass: m[8], BassAccidental: m[7]}
	if m[4] == "^" {
		c.Major = true
	} else {
		c.Quality = m[4]
	}
	return c
}

// TokenizeLine splits one progression line into tokens.
// Words inside parentheses are joined into one annotation token.
func TokenizeLine(line string) []Token {
	var toks []Token
	runes := []rune(line)
	i := 0
	for i < len(runes) {
		if runes[i] == ' ' || runes[i] == '\t' {
			i++
			continue
		}
		start := i
		if runes[i] == '(' {
			for i < len(runes) && runes[i] != ')' {
				i++
			}
			if i < len(runes) {
				i++
			}
		} else {
			for i < len(runes) && runes[i] != ' ' && runes[i] != '\t' {
				i++
			}
		}
		toks = append(toks, classify(string(runes[start:i]), start))
	}
	return toks
}

func classify(w string, col int) Token {
	t := Token{Col: col, Text: w}
	switch {
	case strings.HasPrefix(w, "("):
		t.Kind = TokenAnnotation
	case w == "||:":
		t.Kind = TokenRepeatStart
	case w == ":||":
		t.Kind = TokenRepeatEnd
	case w == "||":
		t.Kind = TokenDoubleBar
	case w == "|":
		t.Kind = TokenBar
	case w == "%":
		t.Kind = TokenRepeatBar
	case sectionRe.MatchString(w):
		t.Kind = TokenSection
		t.Text = sectionRe.FindStringSubmatch(w)[1]
	default:
		if c := ParseChord(w); c != nil {
			t.Kind, t.Chord = TokenChord, c
		} else {
			t.Kind = TokenText
		}
	}
	return t
}
